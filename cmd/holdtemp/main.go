// SPDX-License-Identifier: AGPL-3.0-or-later

// Command holdtemp is the Holdtemp hub: it collects cooler and hot-holding
// temperatures from cheap Bluetooth sensors, runs the cooling log, alerts the
// owner and prints inspection-ready reports.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata" // time zones on systems without zoneinfo

	"github.com/lobojoel2003/holdtemp/drivers"
	"github.com/lobojoel2003/holdtemp/internal/config"
	"github.com/lobojoel2003/holdtemp/internal/demo"
	"github.com/lobojoel2003/holdtemp/internal/hub"
	"github.com/lobojoel2003/holdtemp/internal/model"
	"github.com/lobojoel2003/holdtemp/internal/notify"
	"github.com/lobojoel2003/holdtemp/internal/report"
	"github.com/lobojoel2003/holdtemp/internal/sources"
	"github.com/lobojoel2003/holdtemp/internal/store"
	"github.com/lobojoel2003/holdtemp/internal/temp"
	"github.com/lobojoel2003/holdtemp/internal/version"
	"github.com/lobojoel2003/holdtemp/internal/web"
)

const usage = `Holdtemp — cooler and cooling logs from cheap sensors for small kitchens.

Usage:
  holdtemp serve   [-config holdtemp.yaml]   run the hub (web app, sensors, alerts)
  holdtemp demo    [-listen :8080]           try it with a simulated kitchen and a week of data
  holdtemp collect -broker tcp://hub:1883    forward nearby BLE sensors to a hub over MQTT
  holdtemp scan    [-duration 30s]           list supported BLE sensors in range
  holdtemp report  -from DATE -to DATE       write the inspection report (HTML) or CSV
  holdtemp config                            print an annotated example configuration
  holdtemp healthcheck [-url URL]            exit 0 if a hub answers (for containers)
  holdtemp version                           print version and build information

Run "holdtemp <command> -h" for a command's flags.
Docs: https://github.com/lobojoel2003/Holdtemp
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	cmd, args := os.Args[1], os.Args[2:]
	var err error
	switch cmd {
	case "serve":
		err = cmdServe(args)
	case "demo":
		err = cmdDemo(args)
	case "collect":
		err = cmdCollect(args)
	case "scan":
		err = cmdScan(args)
	case "report":
		err = cmdReport(args)
	case "config":
		fmt.Print(config.Example)
	case "healthcheck":
		err = cmdHealthcheck(args)
	case "version", "-v", "--version":
		fmt.Println(version.String())
	case "help", "-h", "--help":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "holdtemp: unknown command %q\n\n%s", cmd, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "holdtemp:", err)
		os.Exit(1)
	}
}

func newLogger(level string) *slog.Logger {
	var l slog.Level
	if err := l.UnmarshalText([]byte(level)); err != nil {
		l = slog.LevelInfo
	}
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: l}))
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// findConfig picks the config file: the flag, $HOLDTEMP_CONFIG,
// ./holdtemp.yaml, then /etc/holdtemp/holdtemp.yaml.
func findConfig(flagValue string) string {
	if flagValue != "" {
		return flagValue
	}
	if v := os.Getenv("HOLDTEMP_CONFIG"); v != "" {
		return v
	}
	for _, p := range []string{"holdtemp.yaml", "/etc/holdtemp/holdtemp.yaml"} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func signalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

// ---------- serve ----------

func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	cfgPath := fs.String("config", "", "configuration file (default: $HOLDTEMP_CONFIG, ./holdtemp.yaml or /etc/holdtemp/holdtemp.yaml)")
	listen := fs.String("listen", "", "listen address, overrides http.listen")
	level := fs.String("log-level", envOr("HOLDTEMP_LOG_LEVEL", "info"), "debug, info, warn or error")
	fs.Parse(args)
	log := newLogger(*level)

	path := findConfig(*cfgPath)
	cfg, err := config.Load(path)
	if err != nil {
		return err
	}
	if *listen != "" {
		cfg.HTTP.Listen = *listen
	}
	ctx, stop := signalContext()
	defer stop()
	return run(ctx, cfg, log, path, nil, nil)
}

type runtimeInfo struct {
	mu       sync.Mutex
	bleState string
	bleError string
}

func (ri *runtimeInfo) setBLE(state, err string) {
	ri.mu.Lock()
	ri.bleState, ri.bleError = state, err
	ri.mu.Unlock()
}

// run wires everything together and blocks until ctx is done. seed, if
// given, runs after the database is ready and before the hub loads its
// state; started runs once the hub is up.
func run(ctx context.Context, cfg *config.Config, log *slog.Logger, cfgPath string, seed func(context.Context, *store.Store) error, started func(context.Context, *hub.Hub)) error {
	log.Info("starting holdtemp", "version", version.Version, "build", version.Build, "commit", version.Short(), "config", orNone(cfgPath))
	st, err := store.Open(ctx, cfg.Database.Driver, cfg.Database.DSN)
	if err != nil {
		return err
	}
	defer st.Close()
	log.Info("database ready", "driver", cfg.Database.Driver, "dsn", redactDSN(cfg.Database.DSN))

	disp, err := notify.New(cfg.Notify, cfg.Kitchen.Location(), nil, log)
	if err != nil {
		return err
	}
	if seed != nil {
		if _, err := hub.New(ctx, hub.Options{Config: cfg, Store: st, Logger: log}); err != nil { // seeds units
			return err
		}
		if err := seed(ctx, st); err != nil {
			return err
		}
	}
	h, err := hub.New(ctx, hub.Options{Config: cfg, Store: st, Notifier: disp, Logger: log})
	if err != nil {
		return err
	}
	srv, err := web.New(ctx, h, log)
	if err != nil {
		return err
	}
	ri := &runtimeInfo{bleState: "off"}
	srv.Info = func() map[string]any {
		ri.mu.Lock()
		defer ri.mu.Unlock()
		return map[string]any{
			"ble":      map[string]any{"enabled": cfg.BLE.Enabled, "supported": sources.BLESupported, "state": ri.bleState, "error": ri.bleError},
			"mqtt":     map[string]any{"enabled": cfg.MQTT.Enabled, "broker": cfg.MQTT.Broker},
			"channels": disp.Channels(),
		}
	}
	srv.TestNotify = func(ctx context.Context, channel string) error {
		return disp.Test(ctx, channel, hub.TestMessage(h.Kitchen().Name))
	}

	var wg sync.WaitGroup
	start := func(f func()) { wg.Add(1); go func() { defer wg.Done(); f() }() }
	start(func() { disp.Run(ctx) })
	start(func() { h.Run(ctx) })
	if cfg.BLE.Enabled {
		start(func() { runBLE(ctx, cfg, h, log, ri) })
	}
	if cfg.MQTT.Enabled {
		start(func() {
			if err := sources.RunMQTT(ctx, cfg.MQTT, h, log); err != nil {
				log.Error("mqtt stopped", "err", err)
			}
		})
	}

	if started != nil {
		start(func() { started(ctx, h) })
	}

	hs := &http.Server{Addr: cfg.HTTP.Listen, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	ln, err := net.Listen("tcp", cfg.HTTP.Listen)
	if err != nil {
		return err
	}
	log.Info("web app ready", "url", appURL(cfg.HTTP.Listen))
	errc := make(chan error, 1)
	go func() { errc <- hs.Serve(ln) }()
	select {
	case <-ctx.Done():
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	}
	log.Info("shutting down")
	sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	hs.Shutdown(sctx)
	wg.Wait()
	return nil
}

func runBLE(ctx context.Context, cfg *config.Config, h *hub.Hub, log *slog.Logger, ri *runtimeInfo) {
	if !sources.BLESupported {
		log.Info("built-in BLE scanning is only available on Linux; use `holdtemp collect`, MQTT or HTTP gateways")
		ri.setBLE("unsupported", "")
		return
	}
	warned := false
	for {
		ri.setBLE("scanning", "")
		log.Info("scanning for BLE sensors", "adapter", cfg.BLE.Adapter)
		err := sources.ScanBLE(ctx, cfg.BLE.Adapter, cfg.BLE.Allow, func(r model.Reading) { h.Ingest(ctx, r) })
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			ri.setBLE("error", err.Error())
			if !warned {
				log.Warn("BLE scanning unavailable, retrying every minute", "err", err)
				warned = true
			} else {
				log.Debug("BLE still unavailable", "err", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
	}
}

func appURL(listen string) string {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return "http://" + listen
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, port)
}

func orNone(s string) string {
	if s == "" {
		return "(none, using defaults)"
	}
	return s
}

func redactDSN(dsn string) string {
	if i := strings.Index(dsn, "://"); i >= 0 {
		if j := strings.Index(dsn[i+3:], "@"); j >= 0 {
			return dsn[:i+3] + "…@" + dsn[i+3+j+1:]
		}
	}
	return dsn
}

// ---------- demo ----------

func cmdDemo(args []string) error {
	fs := flag.NewFlagSet("demo", flag.ExitOnError)
	listen := fs.String("listen", ":8080", "listen address")
	dbPath := fs.String("db", "", "database file (default: a temporary file, deleted on exit)")
	level := fs.String("log-level", envOr("HOLDTEMP_LOG_LEVEL", "info"), "debug, info, warn or error")
	fs.Parse(args)
	log := newLogger(*level)

	cfg := demo.Config(*listen)
	if *dbPath == "" {
		dir, err := os.MkdirTemp("", "holdtemp-demo-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		*dbPath = filepath.Join(dir, "demo.db")
	} else if _, err := os.Stat(*dbPath); err == nil {
		return fmt.Errorf("%s already exists; the demo needs a fresh database", *dbPath)
	}
	cfg.Database.DSN = *dbPath
	if err := cfg.Validate(); err != nil {
		return err
	}
	ctx, stop := signalContext()
	defer stop()
	now := time.Now()
	sims := demo.Sensors(now)
	fmt.Fprintf(os.Stderr, "\n  Holdtemp demo: a simulated kitchen with a week of history.\n  Open %s in a browser. Press Ctrl+C to stop.\n\n", appURL(*listen))
	seed := func(ctx context.Context, st *store.Store) error {
		if err := demo.Seed(ctx, st, now); err != nil {
			return fmt.Errorf("seeding demo data: %w", err)
		}
		return nil
	}
	live := func(ctx context.Context, h *hub.Hub) { sources.Simulate(ctx, sims, 5*time.Second, h) }
	return run(ctx, cfg, log, "", seed, live)
}

// ---------- collect ----------

func cmdCollect(args []string) error {
	fs := flag.NewFlagSet("collect", flag.ExitOnError)
	broker := fs.String("broker", envOr("HOLDTEMP_MQTT_BROKER", "tcp://localhost:1883"), "MQTT broker URL")
	user := fs.String("username", os.Getenv("HOLDTEMP_MQTT_USERNAME"), "MQTT username")
	pass := fs.String("password", os.Getenv("HOLDTEMP_MQTT_PASSWORD"), "MQTT password")
	prefix := fs.String("prefix", "holdtemp", "topic prefix (readings go to <prefix>/readings/<sensor>)")
	adapter := fs.String("adapter", "hci0", "Bluetooth adapter")
	every := fs.Duration("every", 10*time.Second, "publish each sensor at most this often")
	allow := fs.String("allow", "", "comma separated MAC addresses to forward (default: all supported sensors)")
	level := fs.String("log-level", envOr("HOLDTEMP_LOG_LEVEL", "info"), "debug, info, warn or error")
	fs.Parse(args)
	log := newLogger(*level)
	ctx, stop := signalContext()
	defer stop()
	c := &sources.Collector{
		MQTT:    config.MQTT{Broker: *broker, Username: *user, Password: *pass, TopicPrefix: *prefix},
		Adapter: *adapter, Allow: splitList(*allow), Every: *every, Log: log,
	}
	log.Info("collector starting", "version", version.Version, "broker", *broker, "adapter", *adapter)
	return c.Run(ctx)
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// ---------- scan ----------

func cmdScan(args []string) error {
	fs := flag.NewFlagSet("scan", flag.ExitOnError)
	adapter := fs.String("adapter", "hci0", "Bluetooth adapter")
	duration := fs.Duration("duration", 30*time.Second, "how long to listen")
	fs.Parse(args)
	ctx, stop := signalContext()
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, *duration)
	defer cancel()
	fmt.Fprintf(os.Stderr, "Listening for supported sensors for %s…\n", *duration)
	var mu sync.Mutex
	seen := map[string]model.Reading{}
	err := sources.ScanBLE(ctx, *adapter, nil, func(r model.Reading) {
		mu.Lock()
		defer mu.Unlock()
		if _, ok := seen[r.SensorID]; !ok {
			fmt.Printf("  found %-17s  %-26s  %6s  %4d dBm\n", r.SensorID, r.Model, temp.Format(r.TempC, temp.F), r.RSSI)
		}
		seen[r.SensorID] = r
	})
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	fmt.Printf("\n%d sensor(s). Put one of these ids in a unit's sensor field, or pick it in Settings → Units.\n", len(ids))
	for _, id := range ids {
		r := seen[id]
		fmt.Printf("  %s  %s  %s / %s\n", drivers.NormalizeMAC(id), r.Model, temp.Format(r.TempC, temp.F), temp.Format(r.TempC, temp.C))
	}
	return nil
}

// ---------- healthcheck ----------

func cmdHealthcheck(args []string) error {
	fs := flag.NewFlagSet("healthcheck", flag.ExitOnError)
	url := fs.String("url", envOr("HOLDTEMP_HEALTH_URL", "http://127.0.0.1:8080/healthz"), "health endpoint")
	fs.Parse(args)
	c := &http.Client{Timeout: 5 * time.Second}
	resp, err := c.Get(*url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health check: HTTP %d", resp.StatusCode)
	}
	return nil
}

// ---------- report ----------

func cmdReport(args []string) error {
	fs := flag.NewFlagSet("report", flag.ExitOnError)
	cfgPath := fs.String("config", "", "configuration file")
	fromS := fs.String("from", "", "first day, YYYY-MM-DD (default: 6 days ago)")
	toS := fs.String("to", "", "last day, YYYY-MM-DD (default: today)")
	lang := fs.String("lang", "", "en, es or zh (default: kitchen.language)")
	unit := fs.String("unit", "", "F or C (default: kitchen.temp_unit)")
	out := fs.String("o", "", "output file (default: stdout)")
	csvKind := fs.String("csv", "", "write CSV instead: readings, checks, cooling or alerts")
	fs.Parse(args)
	cfg, err := config.Load(findConfig(*cfgPath))
	if err != nil {
		return err
	}
	ctx := context.Background()
	st, err := store.Open(ctx, cfg.Database.Driver, cfg.Database.DSN)
	if err != nil {
		return err
	}
	defer st.Close()
	h, err := hub.New(ctx, hub.Options{Config: cfg, Store: st, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		return err
	}
	k := h.Kitchen()
	loc := k.Location()
	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	from, to := today.AddDate(0, 0, -6), today.AddDate(0, 0, 1)
	if *fromS != "" {
		if from, err = time.ParseInLocation("2006-01-02", *fromS, loc); err != nil {
			return fmt.Errorf("-from: %w", err)
		}
	}
	if *toS != "" {
		t, err := time.ParseInLocation("2006-01-02", *toS, loc)
		if err != nil {
			return fmt.Errorf("-to: %w", err)
		}
		to = t.AddDate(0, 0, 1)
	}
	if !from.Before(to) {
		return errors.New("-from must be on or before -to")
	}
	var w io.Writer = os.Stdout
	if *out != "" {
		f, err := os.Create(*out)
		if err != nil {
			return err
		}
		defer f.Close()
		w = f
	}
	if *csvKind != "" {
		return report.WriteCSV(ctx, w, st, *csvKind, from, to, loc)
	}
	o := report.Options{From: from, To: to, Lang: k.Language, Unit: k.Unit(), Loc: loc, Kitchen: k.Name,
		CheckTimes: cfg.Report.CheckTimes, StoreEvery: cfg.Sensors.StoreEvery, Footer: cfg.Report.Footer,
		Version: version.Version, Now: time.Now(), Template: cfg.Report.Template}
	if *lang != "" {
		o.Lang = *lang
	}
	if *unit != "" {
		if o.Unit, err = temp.ParseUnit(*unit); err != nil {
			return err
		}
	}
	r, err := report.Build(ctx, st, o)
	if err != nil {
		return err
	}
	return report.Render(w, r, o)
}
