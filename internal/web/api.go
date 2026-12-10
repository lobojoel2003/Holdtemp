// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/lobojoel2003/holdtemp/internal/hub"
	"github.com/lobojoel2003/holdtemp/internal/model"
	"github.com/lobojoel2003/holdtemp/internal/report"
	"github.com/lobojoel2003/holdtemp/internal/sources"
	"github.com/lobojoel2003/holdtemp/internal/temp"
	"github.com/lobojoel2003/holdtemp/internal/version"
)

// ---------- units and sensors ----------

func (s *Server) handleUnits(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.hub.Units())
}

func (s *Server) handleCreateUnit(w http.ResponseWriter, r *http.Request) {
	var in hub.UnitInput
	if !decode(w, r, &in) {
		return
	}
	u, err := s.hub.CreateUnit(r.Context(), in)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, u)
}

func (s *Server) handleUpdateUnit(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in hub.UnitInput
	if !decode(w, r, &in) {
		return
	}
	u, err := s.hub.UpdateUnit(r.Context(), id, in)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) handleArchiveUnit(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.hub.ArchiveUnit(r.Context(), id); err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleSeries(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	hours, err := strconv.Atoi(r.URL.Query().Get("hours"))
	if err != nil || hours < 1 || hours > 24*31 {
		hours = 24
	}
	n, err := strconv.Atoi(r.URL.Query().Get("points"))
	if err != nil || n < 12 || n > 1000 {
		n = 288
	}
	bucket := time.Duration(hours) * time.Hour / time.Duration(n)
	if bucket < time.Minute {
		bucket = time.Minute
	}
	to := s.hub.Now()
	pts, err := s.hub.Store().Series(r.Context(), id, to.Add(-time.Duration(hours)*time.Hour), to.Add(time.Minute), bucket)
	if err != nil {
		s.fail(w, err)
		return
	}
	if pts == nil {
		pts = []model.Point{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"bucket_s": int(bucket / time.Second), "points": pts})
}

func (s *Server) handleSensors(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.hub.Sensors())
}

func (s *Server) handleUpdateSensor(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Label   string  `json:"label"`
		OffsetC float64 `json:"offset_c"`
		Ignored bool    `json:"ignored"`
	}
	if !decode(w, r, &in) {
		return
	}
	x, err := s.hub.UpdateSensor(r.Context(), r.PathValue("id"), in.Label, in.OffsetC, in.Ignored)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, x)
}

// ---------- checks ----------

func (s *Server) handleChecks(w http.ResponseWriter, r *http.Request) {
	from, to, err := s.dateRange(r, 1)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	cs, err := s.hub.Store().ListChecks(r.Context(), from, to, nil)
	if err != nil {
		s.fail(w, err)
		return
	}
	if len(cs) > 500 {
		cs = cs[:500]
	}
	if cs == nil {
		cs = []*model.Check{}
	}
	writeJSON(w, http.StatusOK, cs)
}

func (s *Server) handleLogCheck(w http.ResponseWriter, r *http.Request) {
	var in hub.CheckInput
	if !decode(w, r, &in) {
		return
	}
	c, err := s.hub.LogCheck(r.Context(), in)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

// ---------- cooling ----------

func (s *Server) handleCooling(w http.ResponseWriter, r *http.Request) {
	from, to, err := s.dateRange(r, 3)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	bs, err := s.hub.Store().ListBatches(r.Context(), false, from, to)
	if err != nil {
		s.fail(w, err)
		return
	}
	recent := []hub.BatchView{}
	for _, b := range bs {
		if b.Status != model.BatchActive {
			recent = append(recent, hub.View(b))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"active": s.hub.ActiveBatches(), "recent": recent})
}

func (s *Server) handleBatch(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	b, err := s.hub.Store().GetBatch(r.Context(), id)
	if err != nil {
		s.fail(w, err)
		return
	}
	pts, err := s.hub.Store().ListCoolingPoints(r.Context(), id)
	if err != nil {
		s.fail(w, err)
		return
	}
	if pts == nil {
		pts = []*model.CoolingPoint{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"batch": hub.View(b), "points": pts})
}

func (s *Server) handleStartCooling(w http.ResponseWriter, r *http.Request) {
	var in hub.CoolingStart
	if !decode(w, r, &in) {
		return
	}
	b, err := s.hub.StartCooling(r.Context(), in)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, hub.View(b))
}

func (s *Server) handleCoolingTemp(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		TempC float64 `json:"temp_c"`
		Staff string  `json:"staff"`
	}
	if !decode(w, r, &in) {
		return
	}
	b, err := s.hub.LogCoolingTemp(r.Context(), id, in.TempC, in.Staff)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, hub.View(b))
}

func (s *Server) handleResolveCooling(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Action string   `json:"action"`
		Staff  string   `json:"staff"`
		Note   string   `json:"note"`
		TempC  *float64 `json:"temp_c"`
	}
	if !decode(w, r, &in) {
		return
	}
	b, nb, err := s.hub.ResolveCooling(r.Context(), id, in.Action, in.Staff, in.Note, in.TempC)
	if err != nil {
		s.fail(w, err)
		return
	}
	out := map[string]any{"batch": hub.View(b)}
	if nb != nil {
		out["restarted"] = hub.View(nb)
	}
	writeJSON(w, http.StatusOK, out)
}

// ---------- alerts ----------

func (s *Server) handleAlerts(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("open") == "1" {
		writeJSON(w, http.StatusOK, s.hub.OpenAlerts())
		return
	}
	from, to, err := s.dateRange(r, 7)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	as, err := s.hub.Store().ListAlerts(r.Context(), from, to)
	if err != nil {
		s.fail(w, err)
		return
	}
	if as == nil {
		as = []*model.Alert{}
	}
	writeJSON(w, http.StatusOK, as)
}

func (s *Server) handleAck(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Staff  string `json:"staff"`
		Action string `json:"action"`
		Note   string `json:"note"`
	}
	if !decode(w, r, &in) {
		return
	}
	a, err := s.hub.AckAlert(r.Context(), id, in.Staff, in.Action, in.Note)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

// ---------- settings and notifications ----------

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.hub.Settings())
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var in hub.Settings
	if !decode(w, r, &in) {
		return
	}
	out, err := s.hub.UpdateSettings(r.Context(), in)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleTestNotify(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Channel string `json:"channel"`
	}
	if !decode(w, r, &in) {
		return
	}
	if s.TestNotify == nil {
		writeErr(w, http.StatusBadRequest, "no notification channels are configured")
		return
	}
	if err := s.TestNotify(r.Context(), in.Channel); err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---------- report and export ----------

func (s *Server) reportOptions(r *http.Request) (report.Options, error) {
	from, to, err := s.dateRange(r, 7)
	if err != nil {
		return report.Options{}, err
	}
	k := s.hub.Kitchen()
	lang := r.URL.Query().Get("lang")
	if lang != "en" && lang != "es" && lang != "zh" {
		lang = k.Language
	}
	u, err := temp.ParseUnit(r.URL.Query().Get("unit"))
	if err != nil {
		u = k.Unit()
	}
	return report.Options{
		From: from, To: to, Lang: lang, Unit: u, Loc: k.Location(), Kitchen: k.Name,
		CheckTimes: s.cfg.Report.CheckTimes, StoreEvery: s.cfg.Sensors.StoreEvery, Footer: s.cfg.Report.Footer,
		Version: version.Version, Now: s.hub.Now(), Template: s.cfg.Report.Template,
	}, nil
}

func (s *Server) handleReport(w http.ResponseWriter, r *http.Request) {
	o, err := s.reportOptions(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	rep, err := report.Build(r.Context(), s.hub.Store(), o)
	if err != nil {
		s.fail(w, err)
		return
	}
	var buf bytes.Buffer
	if err := report.Render(&buf, rep, o); err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	buf.WriteTo(w)
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	kind, ok := strings.CutSuffix(r.PathValue("file"), ".csv")
	if !ok {
		writeErr(w, http.StatusNotFound, "exports are CSV files: readings.csv, checks.csv, cooling.csv or alerts.csv")
		return
	}
	from, to, err := s.dateRange(r, 7)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var buf bytes.Buffer
	if err := report.WriteCSV(r.Context(), &buf, s.hub.Store(), kind, from, to, s.hub.Kitchen().Location()); err != nil {
		if strings.HasPrefix(err.Error(), "unknown export") {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		s.fail(w, err)
		return
	}
	name := "holdtemp-" + kind + "-" + from.Format("2006-01-02") + "-to-" + to.AddDate(0, 0, -1).Format("2006-01-02") + ".csv"
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	buf.WriteTo(w)
}

// ---------- ingest ----------

func readBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	b, err := io.ReadAll(r.Body)
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeErr(w, http.StatusRequestEntityTooLarge, "body too large")
		} else {
			writeErr(w, http.StatusBadRequest, "reading body failed")
		}
		return nil, false
	}
	return b, true
}

func (s *Server) ingest(w http.ResponseWriter, r *http.Request, rs []model.Reading, err error) {
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	for _, rd := range rs {
		s.hub.Ingest(r.Context(), rd)
	}
	writeJSON(w, http.StatusAccepted, map[string]int{"accepted": len(rs)})
}

func (s *Server) handleIngest(w http.ResponseWriter, r *http.Request) {
	b, ok := readBody(w, r)
	if !ok {
		return
	}
	u, err := temp.ParseUnit(r.URL.Query().Get("unit"))
	if err != nil {
		u = temp.C
	}
	rs, err := sources.ParseBatch(b, "http", u, s.hub.Now())
	s.ingest(w, r, rs, err)
}

func (s *Server) handleIngestRuuviGateway(w http.ResponseWriter, r *http.Request) {
	b, ok := readBody(w, r)
	if !ok {
		return
	}
	rs, err := sources.ParseRuuviGatewayHTTP(b, s.hub.Now())
	s.ingest(w, r, rs, err)
}

func (s *Server) handleIngestRuuviStation(w http.ResponseWriter, r *http.Request) {
	b, ok := readBody(w, r)
	if !ok {
		return
	}
	rs, err := sources.ParseRuuviStation(b, s.hub.Now())
	s.ingest(w, r, rs, err)
}
