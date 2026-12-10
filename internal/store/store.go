// SPDX-License-Identifier: AGPL-3.0-or-later

// Package store persists Holdtemp records in SQLite (default) or
// PostgreSQL. Times are stored as Unix milliseconds and temperatures in °C,
// so the same SQL runs on both.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // postgres driver "pgx"
	_ "modernc.org/sqlite"             // pure Go sqlite driver "sqlite"
)

// ErrNotFound is returned when a record does not exist.
var ErrNotFound = errors.New("not found")

// Store is a database handle.
type Store struct {
	db      *sql.DB
	dialect string // sqlite or postgres
}

// Open connects to the database and applies migrations.
func Open(ctx context.Context, driver, dsn string) (*Store, error) {
	var (
		db  *sql.DB
		err error
	)
	switch driver {
	case "sqlite":
		db, err = sql.Open("sqlite", sqliteDSN(dsn))
		if err == nil {
			if dsn == ":memory:" {
				db.SetMaxOpenConns(1) // each connection would get its own database
			} else {
				db.SetMaxOpenConns(4)
			}
		}
	case "postgres":
		db, err = sql.Open("pgx", dsn)
		if err == nil {
			db.SetMaxOpenConns(8)
		}
	default:
		return nil, fmt.Errorf("store: unknown driver %q", driver)
	}
	if err != nil {
		return nil, err
	}
	s := &Store{db: db, dialect: driver}
	pctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := db.PingContext(pctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("store: connect: %w", err)
	}
	if err := s.migrate(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("store: migrate: %w", err)
	}
	return s, nil
}

func sqliteDSN(path string) string {
	if path == ":memory:" {
		return "file::memory:?_pragma=foreign_keys(1)"
	}
	if strings.HasPrefix(path, "file:") {
		return path
	}
	return "file:" + path + "?_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)"
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// Dialect returns "sqlite" or "postgres".
func (s *Store) Dialect() string { return s.dialect }

// Ping checks the connection.
func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

// rebind turns ? placeholders into $1, $2… for PostgreSQL.
func (s *Store) rebind(q string) string {
	if s.dialect != "postgres" {
		return q
	}
	var b strings.Builder
	n := 0
	for i := 0; i < len(q); i++ {
		if q[i] == '?' {
			n++
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(n))
			continue
		}
		b.WriteByte(q[i])
	}
	return b.String()
}

func (s *Store) exec(ctx context.Context, q string, args ...any) (sql.Result, error) {
	return s.db.ExecContext(ctx, s.rebind(q), args...)
}

func (s *Store) query(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	return s.db.QueryContext(ctx, s.rebind(q), args...)
}

func (s *Store) queryRow(ctx context.Context, q string, args ...any) *sql.Row {
	return s.db.QueryRowContext(ctx, s.rebind(q), args...)
}

// insert runs an INSERT … RETURNING id.
func (s *Store) insert(ctx context.Context, q string, args ...any) (int64, error) {
	var id int64
	err := s.queryRow(ctx, q+" RETURNING id", args...).Scan(&id)
	return id, err
}

// migrations are applied in order; {{ID}} and {{REAL}} are replaced per dialect.
var migrations = []string{
	// 1: initial schema
	`
CREATE TABLE units (
  id {{ID}},
  slug TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL,
  kind TEXT NOT NULL,
  sensor_id TEXT NOT NULL DEFAULT '',
  min_c {{REAL}},
  max_c {{REAL}},
  alert_delay_s BIGINT NOT NULL DEFAULT 1800,
  check_every_s BIGINT NOT NULL DEFAULT 0,
  position INTEGER NOT NULL DEFAULT 0,
  archived INTEGER NOT NULL DEFAULT 0,
  created_at BIGINT NOT NULL,
  updated_at BIGINT NOT NULL
);
CREATE TABLE sensors (
  id TEXT PRIMARY KEY,
  model TEXT NOT NULL DEFAULT '',
  label TEXT NOT NULL DEFAULT '',
  source TEXT NOT NULL DEFAULT '',
  first_seen BIGINT NOT NULL,
  last_seen BIGINT NOT NULL,
  last_temp_c {{REAL}},
  humidity {{REAL}},
  battery_mv INTEGER NOT NULL DEFAULT 0,
  battery_pct INTEGER NOT NULL DEFAULT 0,
  rssi INTEGER NOT NULL DEFAULT 0,
  offset_c {{REAL}} NOT NULL DEFAULT 0,
  ignored INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE readings (
  id {{ID}},
  unit_id BIGINT,
  sensor_id TEXT NOT NULL,
  ts BIGINT NOT NULL,
  temp_c {{REAL}} NOT NULL,
  humidity {{REAL}}
);
CREATE INDEX readings_unit_ts ON readings (unit_id, ts);
CREATE INDEX readings_sensor_ts ON readings (sensor_id, ts);
CREATE INDEX readings_ts ON readings (ts);
CREATE TABLE checks (
  id {{ID}},
  unit_id BIGINT,
  item TEXT NOT NULL DEFAULT '',
  kind TEXT NOT NULL,
  ts BIGINT NOT NULL,
  temp_c {{REAL}} NOT NULL,
  min_c {{REAL}},
  max_c {{REAL}},
  ok INTEGER NOT NULL,
  staff TEXT NOT NULL DEFAULT '',
  action TEXT NOT NULL DEFAULT '',
  note TEXT NOT NULL DEFAULT ''
);
CREATE INDEX checks_ts ON checks (ts);
CREATE INDEX checks_unit_ts ON checks (unit_id, ts);
CREATE TABLE cooling_batches (
  id {{ID}},
  item TEXT NOT NULL,
  profile TEXT NOT NULL,
  started_at BIGINT NOT NULL,
  start_temp_c {{REAL}} NOT NULL,
  sensor_id TEXT NOT NULL DEFAULT '',
  staff TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL,
  stage1_at BIGINT,
  stage2_at BIGINT,
  fail_stage INTEGER NOT NULL DEFAULT 0,
  ended_at BIGINT,
  action TEXT NOT NULL DEFAULT '',
  note TEXT NOT NULL DEFAULT '',
  nudged_at BIGINT,
  warned INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX cooling_batches_started ON cooling_batches (started_at);
CREATE INDEX cooling_batches_status ON cooling_batches (status);
CREATE TABLE cooling_points (
  id {{ID}},
  batch_id BIGINT NOT NULL REFERENCES cooling_batches (id) ON DELETE CASCADE,
  ts BIGINT NOT NULL,
  temp_c {{REAL}} NOT NULL,
  staff TEXT NOT NULL DEFAULT '',
  source TEXT NOT NULL DEFAULT 'manual'
);
CREATE INDEX cooling_points_batch ON cooling_points (batch_id, ts);
CREATE TABLE alerts (
  id {{ID}},
  unit_id BIGINT,
  batch_id BIGINT,
  kind TEXT NOT NULL,
  severity TEXT NOT NULL,
  started_at BIGINT NOT NULL,
  resolved_at BIGINT,
  acked_at BIGINT,
  acked_by TEXT NOT NULL DEFAULT '',
  peak_c {{REAL}},
  last_notified_at BIGINT,
  notify_count INTEGER NOT NULL DEFAULT 0,
  action TEXT NOT NULL DEFAULT '',
  detail TEXT NOT NULL DEFAULT '',
  note TEXT NOT NULL DEFAULT ''
);
CREATE INDEX alerts_started ON alerts (started_at);
CREATE INDEX alerts_open ON alerts (resolved_at);
CREATE TABLE settings (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL
);
`,
}

func (s *Store) migrate(ctx context.Context) error {
	if _, err := s.exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY, applied_at BIGINT NOT NULL)`); err != nil {
		return err
	}
	var current int
	if err := s.queryRow(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&current); err != nil {
		return err
	}
	if current > len(migrations) {
		return fmt.Errorf("database schema version %d is newer than this build supports (%d); upgrade holdtemp", current, len(migrations))
	}
	id, real := "INTEGER PRIMARY KEY AUTOINCREMENT", "REAL"
	if s.dialect == "postgres" {
		id, real = "BIGSERIAL PRIMARY KEY", "DOUBLE PRECISION"
	}
	for v := current + 1; v <= len(migrations); v++ {
		ddl := strings.NewReplacer("{{ID}}", id, "{{REAL}}", real).Replace(migrations[v-1])
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		for _, stmt := range strings.Split(ddl, ";") {
			if strings.TrimSpace(stmt) == "" {
				continue
			}
			if _, err := tx.ExecContext(ctx, stmt); err != nil {
				tx.Rollback()
				return fmt.Errorf("migration %d: %w", v, err)
			}
		}
		if _, err := tx.ExecContext(ctx, s.rebind(`INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`), v, time.Now().UnixMilli()); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// SchemaVersion returns the applied schema version.
func (s *Store) SchemaVersion(ctx context.Context) (int, error) {
	var v int
	err := s.queryRow(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&v)
	return v, err
}

// --- conversions ---

func ms(t time.Time) int64 { return t.UnixMilli() }

func fromMS(v int64) time.Time { return time.UnixMilli(v) }

func nullMS(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UnixMilli()
}

func ptrMS(v sql.NullInt64) *time.Time {
	if !v.Valid {
		return nil
	}
	t := time.UnixMilli(v.Int64)
	return &t
}

func nullF(f *float64) any {
	if f == nil {
		return nil
	}
	return *f
}

func ptrF(v sql.NullFloat64) *float64 {
	if !v.Valid {
		return nil
	}
	f := v.Float64
	return &f
}

func nullI(i *int64) any {
	if i == nil {
		return nil
	}
	return *i
}

func ptrI(v sql.NullInt64) *int64 {
	if !v.Valid {
		return nil
	}
	i := v.Int64
	return &i
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
