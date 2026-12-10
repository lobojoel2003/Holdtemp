// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/lobojoel2003/holdtemp/internal/model"
)

// ---------- units ----------

const unitCols = `id, slug, name, kind, sensor_id, min_c, max_c, alert_delay_s, check_every_s, position, archived, created_at, updated_at`

func scanUnit(sc interface{ Scan(...any) error }) (*model.Unit, error) {
	var (
		u              model.Unit
		minC, maxC     sql.NullFloat64
		archived       int
		created, updat int64
	)
	if err := sc.Scan(&u.ID, &u.Slug, &u.Name, &u.Kind, &u.SensorID, &minC, &maxC, &u.AlertDelay, &u.CheckEvery, &u.Position, &archived, &created, &updat); err != nil {
		return nil, err
	}
	u.MinC, u.MaxC = ptrF(minC), ptrF(maxC)
	u.Archived = archived != 0
	u.CreatedAt, u.UpdatedAt = fromMS(created), fromMS(updat)
	return &u, nil
}

// ListUnits returns units ordered for display.
func (s *Store) ListUnits(ctx context.Context, includeArchived bool) ([]*model.Unit, error) {
	q := `SELECT ` + unitCols + ` FROM units`
	if !includeArchived {
		q += ` WHERE archived = 0`
	}
	rows, err := s.query(ctx, q+` ORDER BY position, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.Unit
	for rows.Next() {
		u, err := scanUnit(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// GetUnit returns one unit.
func (s *Store) GetUnit(ctx context.Context, id int64) (*model.Unit, error) {
	u, err := scanUnit(s.queryRow(ctx, `SELECT `+unitCols+` FROM units WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

// GetUnitBySlug returns one unit by slug.
func (s *Store) GetUnitBySlug(ctx context.Context, slug string) (*model.Unit, error) {
	u, err := scanUnit(s.queryRow(ctx, `SELECT `+unitCols+` FROM units WHERE slug = ?`, slug))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

// CreateUnit inserts a unit and sets its ID and timestamps.
func (s *Store) CreateUnit(ctx context.Context, u *model.Unit, now time.Time) error {
	u.CreatedAt, u.UpdatedAt = now, now
	id, err := s.insert(ctx, `INSERT INTO units (slug, name, kind, sensor_id, min_c, max_c, alert_delay_s, check_every_s, position, archived, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		u.Slug, u.Name, u.Kind, u.SensorID, nullF(u.MinC), nullF(u.MaxC), u.AlertDelay, u.CheckEvery, u.Position, b2i(u.Archived), ms(now), ms(now))
	if err != nil {
		return err
	}
	u.ID = id
	return nil
}

// UpdateUnit saves every editable field of a unit.
func (s *Store) UpdateUnit(ctx context.Context, u *model.Unit, now time.Time) error {
	u.UpdatedAt = now
	res, err := s.exec(ctx, `UPDATE units SET slug = ?, name = ?, kind = ?, sensor_id = ?, min_c = ?, max_c = ?, alert_delay_s = ?, check_every_s = ?, position = ?, archived = ?, updated_at = ? WHERE id = ?`,
		u.Slug, u.Name, u.Kind, u.SensorID, nullF(u.MinC), nullF(u.MaxC), u.AlertDelay, u.CheckEvery, u.Position, b2i(u.Archived), ms(now), u.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------- sensors ----------

const sensorCols = `id, model, label, source, first_seen, last_seen, last_temp_c, humidity, battery_mv, battery_pct, rssi, offset_c, ignored`

func scanSensor(sc interface{ Scan(...any) error }) (*model.Sensor, error) {
	var (
		x           model.Sensor
		first, last int64
		t, h        sql.NullFloat64
		ignored     int
	)
	if err := sc.Scan(&x.ID, &x.Model, &x.Label, &x.Source, &first, &last, &t, &h, &x.BatteryMV, &x.BatteryPct, &x.RSSI, &x.OffsetC, &ignored); err != nil {
		return nil, err
	}
	x.FirstSeen, x.LastSeen = fromMS(first), fromMS(last)
	x.LastTempC, x.Humidity = ptrF(t), ptrF(h)
	x.Ignored = ignored != 0
	return &x, nil
}

// ListSensors returns every sensor ever seen, most recent first.
func (s *Store) ListSensors(ctx context.Context) ([]*model.Sensor, error) {
	rows, err := s.query(ctx, `SELECT `+sensorCols+` FROM sensors ORDER BY last_seen DESC, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.Sensor
	for rows.Next() {
		x, err := scanSensor(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// GetSensor returns one sensor.
func (s *Store) GetSensor(ctx context.Context, id string) (*model.Sensor, error) {
	x, err := scanSensor(s.queryRow(ctx, `SELECT `+sensorCols+` FROM sensors WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return x, err
}

// SaveSensorSeen inserts a sensor or updates its latest values. Label,
// offset and ignored flag of an existing sensor are left alone.
func (s *Store) SaveSensorSeen(ctx context.Context, x *model.Sensor) error {
	_, err := s.exec(ctx, `INSERT INTO sensors (id, model, label, source, first_seen, last_seen, last_temp_c, humidity, battery_mv, battery_pct, rssi, offset_c, ignored)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET
  model = CASE WHEN excluded.model <> '' THEN excluded.model ELSE sensors.model END,
  source = excluded.source,
  last_seen = excluded.last_seen,
  last_temp_c = excluded.last_temp_c,
  humidity = excluded.humidity,
  battery_mv = excluded.battery_mv,
  battery_pct = excluded.battery_pct,
  rssi = excluded.rssi`,
		x.ID, x.Model, x.Label, x.Source, ms(x.FirstSeen), ms(x.LastSeen), nullF(x.LastTempC), nullF(x.Humidity), x.BatteryMV, x.BatteryPct, x.RSSI, x.OffsetC, b2i(x.Ignored))
	return err
}

// UpdateSensorSettings saves the user editable fields of a sensor.
func (s *Store) UpdateSensorSettings(ctx context.Context, id, label string, offsetC float64, ignored bool) error {
	res, err := s.exec(ctx, `UPDATE sensors SET label = ?, offset_c = ?, ignored = ? WHERE id = ?`, label, offsetC, b2i(ignored), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------- readings ----------

// InsertReading stores one reading. unitID may be nil for unassigned sensors.
func (s *Store) InsertReading(ctx context.Context, unitID *int64, r *model.Reading) error {
	_, err := s.exec(ctx, `INSERT INTO readings (unit_id, sensor_id, ts, temp_c, humidity) VALUES (?, ?, ?, ?, ?)`,
		nullI(unitID), r.SensorID, ms(r.Time), r.TempC, nullF(r.Humidity))
	return err
}

// InsertReadings stores many readings in one transaction (used by imports
// and the demo).
func (s *Store) InsertReadings(ctx context.Context, unitID *int64, rs []model.Reading) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx, s.rebind(`INSERT INTO readings (unit_id, sensor_id, ts, temp_c, humidity) VALUES (?, ?, ?, ?, ?)`))
	if err != nil {
		tx.Rollback()
		return err
	}
	defer stmt.Close()
	for i := range rs {
		if _, err := stmt.ExecContext(ctx, nullI(unitID), rs[i].SensorID, ms(rs[i].Time), rs[i].TempC, nullF(rs[i].Humidity)); err != nil {
			tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

// Series returns readings for a unit in [from, to) grouped into buckets.
func (s *Store) Series(ctx context.Context, unitID int64, from, to time.Time, bucket time.Duration) ([]model.Point, error) {
	b := bucket.Milliseconds()
	if b < 1000 {
		b = 1000
	}
	rows, err := s.query(ctx, `SELECT (ts / ?) * ? AS b, MIN(temp_c), MAX(temp_c), AVG(temp_c)
FROM readings WHERE unit_id = ? AND ts >= ? AND ts < ? GROUP BY b ORDER BY b`, b, b, unitID, ms(from), ms(to))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Point
	for rows.Next() {
		var p model.Point
		var t int64
		if err := rows.Scan(&t, &p.Min, &p.Max, &p.Avg); err != nil {
			return nil, err
		}
		p.Time = fromMS(t)
		out = append(out, p)
	}
	return out, rows.Err()
}

// Readings returns the raw readings of a unit in [from, to), oldest first.
func (s *Store) Readings(ctx context.Context, unitID int64, from, to time.Time) ([]model.Reading, error) {
	rows, err := s.query(ctx, `SELECT sensor_id, ts, temp_c, humidity FROM readings WHERE unit_id = ? AND ts >= ? AND ts < ? ORDER BY ts`, unitID, ms(from), ms(to))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Reading
	for rows.Next() {
		var (
			r  model.Reading
			t  int64
			hu sql.NullFloat64
		)
		if err := rows.Scan(&r.SensorID, &t, &r.TempC, &hu); err != nil {
			return nil, err
		}
		r.Time, r.Humidity = fromMS(t), ptrF(hu)
		out = append(out, r)
	}
	return out, rows.Err()
}

// LastReading returns a unit's newest stored reading.
func (s *Store) LastReading(ctx context.Context, unitID int64) (*model.Reading, error) {
	var (
		r  model.Reading
		t  int64
		hu sql.NullFloat64
	)
	err := s.queryRow(ctx, `SELECT sensor_id, ts, temp_c, humidity FROM readings WHERE unit_id = ? ORDER BY ts DESC LIMIT 1`, unitID).Scan(&r.SensorID, &t, &r.TempC, &hu)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	r.Time, r.Humidity = fromMS(t), ptrF(hu)
	return &r, nil
}

// PruneReadings deletes readings older than before and returns the count.
func (s *Store) PruneReadings(ctx context.Context, before time.Time) (int64, error) {
	res, err := s.exec(ctx, `DELETE FROM readings WHERE ts < ?`, ms(before))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ---------- checks ----------

const checkCols = `id, unit_id, item, kind, ts, temp_c, min_c, max_c, ok, staff, action, note`

func scanCheck(sc interface{ Scan(...any) error }) (*model.Check, error) {
	var (
		c          model.Check
		unit       sql.NullInt64
		ts         int64
		minC, maxC sql.NullFloat64
		ok         int
	)
	if err := sc.Scan(&c.ID, &unit, &c.Item, &c.Kind, &ts, &c.TempC, &minC, &maxC, &ok, &c.Staff, &c.Action, &c.Note); err != nil {
		return nil, err
	}
	c.UnitID, c.Time, c.MinC, c.MaxC, c.OK = ptrI(unit), fromMS(ts), ptrF(minC), ptrF(maxC), ok != 0
	return &c, nil
}

// InsertCheck stores a manual check.
func (s *Store) InsertCheck(ctx context.Context, c *model.Check) error {
	id, err := s.insert(ctx, `INSERT INTO checks (unit_id, item, kind, ts, temp_c, min_c, max_c, ok, staff, action, note) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		nullI(c.UnitID), c.Item, c.Kind, ms(c.Time), c.TempC, nullF(c.MinC), nullF(c.MaxC), b2i(c.OK), c.Staff, c.Action, c.Note)
	if err != nil {
		return err
	}
	c.ID = id
	return nil
}

// ListChecks returns checks in [from, to), newest first. unitID filters when set.
func (s *Store) ListChecks(ctx context.Context, from, to time.Time, unitID *int64) ([]*model.Check, error) {
	q := `SELECT ` + checkCols + ` FROM checks WHERE ts >= ? AND ts < ?`
	args := []any{ms(from), ms(to)}
	if unitID != nil {
		q += ` AND unit_id = ?`
		args = append(args, *unitID)
	}
	rows, err := s.query(ctx, q+` ORDER BY ts DESC, id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.Check
	for rows.Next() {
		c, err := scanCheck(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// LastChecks returns the newest check for every unit that has one.
func (s *Store) LastChecks(ctx context.Context) (map[int64]*model.Check, error) {
	rows, err := s.query(ctx, `SELECT `+checkCols+` FROM checks c WHERE unit_id IS NOT NULL AND ts = (SELECT MAX(ts) FROM checks c2 WHERE c2.unit_id = c.unit_id)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]*model.Check{}
	for rows.Next() {
		c, err := scanCheck(rows)
		if err != nil {
			return nil, err
		}
		if prev, ok := out[*c.UnitID]; !ok || c.ID > prev.ID {
			out[*c.UnitID] = c
		}
	}
	return out, rows.Err()
}

// ---------- cooling ----------

const batchCols = `id, item, profile, started_at, start_temp_c, sensor_id, staff, status, stage1_at, stage2_at, fail_stage, ended_at, action, note, nudged_at, warned`

func scanBatch(sc interface{ Scan(...any) error }) (*model.Batch, error) {
	var (
		b                     model.Batch
		started               int64
		st1, st2, end, nudged sql.NullInt64
	)
	if err := sc.Scan(&b.ID, &b.Item, &b.Profile, &started, &b.StartTempC, &b.SensorID, &b.Staff, &b.Status, &st1, &st2, &b.FailStage, &end, &b.Action, &b.Note, &nudged, &b.Warned); err != nil {
		return nil, err
	}
	b.StartedAt = fromMS(started)
	b.Stage1At, b.Stage2At, b.EndedAt, b.NudgedAt = ptrMS(st1), ptrMS(st2), ptrMS(end), ptrMS(nudged)
	return &b, nil
}

// InsertBatch stores a new cooling batch.
func (s *Store) InsertBatch(ctx context.Context, b *model.Batch) error {
	id, err := s.insert(ctx, `INSERT INTO cooling_batches (item, profile, started_at, start_temp_c, sensor_id, staff, status, stage1_at, stage2_at, fail_stage, ended_at, action, note, nudged_at, warned)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		b.Item, b.Profile, ms(b.StartedAt), b.StartTempC, b.SensorID, b.Staff, b.Status, nullMS(b.Stage1At), nullMS(b.Stage2At), b.FailStage, nullMS(b.EndedAt), b.Action, b.Note, nullMS(b.NudgedAt), b.Warned)
	if err != nil {
		return err
	}
	b.ID = id
	return nil
}

// UpdateBatch saves a batch's progress fields.
func (s *Store) UpdateBatch(ctx context.Context, b *model.Batch) error {
	_, err := s.exec(ctx, `UPDATE cooling_batches SET item = ?, status = ?, stage1_at = ?, stage2_at = ?, fail_stage = ?, ended_at = ?, action = ?, note = ?, nudged_at = ?, warned = ? WHERE id = ?`,
		b.Item, b.Status, nullMS(b.Stage1At), nullMS(b.Stage2At), b.FailStage, nullMS(b.EndedAt), b.Action, b.Note, nullMS(b.NudgedAt), b.Warned, b.ID)
	return err
}

// GetBatch returns one batch with its latest temperature.
func (s *Store) GetBatch(ctx context.Context, id int64) (*model.Batch, error) {
	b, err := scanBatch(s.queryRow(ctx, `SELECT `+batchCols+` FROM cooling_batches WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return b, s.fillLastTemps(ctx, []*model.Batch{b})
}

// ListBatches returns the active batches (activeOnly), or the batches that
// started in [from, to).
func (s *Store) ListBatches(ctx context.Context, activeOnly bool, from, to time.Time) ([]*model.Batch, error) {
	q := `SELECT ` + batchCols + ` FROM cooling_batches`
	var args []any
	if activeOnly {
		q += ` WHERE status = 'active'`
	} else {
		q += ` WHERE started_at >= ? AND started_at < ?`
		args = append(args, ms(from), ms(to))
	}
	rows, err := s.query(ctx, q+` ORDER BY started_at DESC, id DESC`, args...)
	if err != nil {
		return nil, err
	}
	var out []*model.Batch
	for rows.Next() {
		b, err := scanBatch(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	return out, s.fillLastTemps(ctx, out)
}

func (s *Store) fillLastTemps(ctx context.Context, bs []*model.Batch) error {
	if len(bs) == 0 {
		return nil
	}
	ids := make([]string, len(bs))
	args := make([]any, len(bs))
	byID := map[int64]*model.Batch{}
	for i, b := range bs {
		ids[i], args[i] = "?", b.ID
		byID[b.ID] = b
	}
	rows, err := s.query(ctx, `SELECT p.batch_id, p.ts, p.temp_c FROM cooling_points p
WHERE p.batch_id IN (`+strings.Join(ids, ",")+`) AND p.id = (SELECT MAX(p2.id) FROM cooling_points p2 WHERE p2.batch_id = p.batch_id)`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id, ts int64
			t      float64
		)
		if err := rows.Scan(&id, &ts, &t); err != nil {
			return err
		}
		at := fromMS(ts)
		byID[id].LastTempC, byID[id].LastTempAt = &t, &at
	}
	return rows.Err()
}

// InsertCoolingPoint logs one temperature for a batch.
func (s *Store) InsertCoolingPoint(ctx context.Context, p *model.CoolingPoint) error {
	id, err := s.insert(ctx, `INSERT INTO cooling_points (batch_id, ts, temp_c, staff, source) VALUES (?, ?, ?, ?, ?)`,
		p.BatchID, ms(p.Time), p.TempC, p.Staff, p.Source)
	if err != nil {
		return err
	}
	p.ID = id
	return nil
}

// ListCoolingPoints returns a batch's log, oldest first.
func (s *Store) ListCoolingPoints(ctx context.Context, batchID int64) ([]*model.CoolingPoint, error) {
	rows, err := s.query(ctx, `SELECT id, batch_id, ts, temp_c, staff, source FROM cooling_points WHERE batch_id = ? ORDER BY ts, id`, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.CoolingPoint
	for rows.Next() {
		var (
			p  model.CoolingPoint
			ts int64
		)
		if err := rows.Scan(&p.ID, &p.BatchID, &ts, &p.TempC, &p.Staff, &p.Source); err != nil {
			return nil, err
		}
		p.Time = fromMS(ts)
		out = append(out, &p)
	}
	return out, rows.Err()
}

// ---------- alerts ----------

const alertCols = `id, unit_id, batch_id, kind, severity, started_at, resolved_at, acked_at, acked_by, peak_c, last_notified_at, notify_count, action, detail, note`

func scanAlert(sc interface{ Scan(...any) error }) (*model.Alert, error) {
	var (
		a                       model.Alert
		unit, batch             sql.NullInt64
		started                 int64
		resolved, acked, notifd sql.NullInt64
		peak                    sql.NullFloat64
	)
	if err := sc.Scan(&a.ID, &unit, &batch, &a.Kind, &a.Severity, &started, &resolved, &acked, &a.AckedBy, &peak, &notifd, &a.NotifyCount, &a.Action, &a.Detail, &a.Note); err != nil {
		return nil, err
	}
	a.UnitID, a.BatchID = ptrI(unit), ptrI(batch)
	a.StartedAt = fromMS(started)
	a.ResolvedAt, a.AckedAt, a.LastNotifiedAt = ptrMS(resolved), ptrMS(acked), ptrMS(notifd)
	a.PeakC = ptrF(peak)
	return &a, nil
}

// InsertAlert stores a new alert.
func (s *Store) InsertAlert(ctx context.Context, a *model.Alert) error {
	id, err := s.insert(ctx, `INSERT INTO alerts (unit_id, batch_id, kind, severity, started_at, resolved_at, acked_at, acked_by, peak_c, last_notified_at, notify_count, action, detail, note)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		nullI(a.UnitID), nullI(a.BatchID), a.Kind, a.Severity, ms(a.StartedAt), nullMS(a.ResolvedAt), nullMS(a.AckedAt), a.AckedBy, nullF(a.PeakC), nullMS(a.LastNotifiedAt), a.NotifyCount, a.Action, a.Detail, a.Note)
	if err != nil {
		return err
	}
	a.ID = id
	return nil
}

// UpdateAlert saves an alert's mutable fields.
func (s *Store) UpdateAlert(ctx context.Context, a *model.Alert) error {
	_, err := s.exec(ctx, `UPDATE alerts SET resolved_at = ?, acked_at = ?, acked_by = ?, peak_c = ?, last_notified_at = ?, notify_count = ?, action = ?, detail = ?, note = ?, severity = ? WHERE id = ?`,
		nullMS(a.ResolvedAt), nullMS(a.AckedAt), a.AckedBy, nullF(a.PeakC), nullMS(a.LastNotifiedAt), a.NotifyCount, a.Action, a.Detail, a.Note, a.Severity, a.ID)
	return err
}

// GetAlert returns one alert.
func (s *Store) GetAlert(ctx context.Context, id int64) (*model.Alert, error) {
	a, err := scanAlert(s.queryRow(ctx, `SELECT `+alertCols+` FROM alerts WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return a, err
}

// OpenAlerts returns unresolved alerts, oldest first.
func (s *Store) OpenAlerts(ctx context.Context) ([]*model.Alert, error) {
	return s.listAlerts(ctx, `SELECT `+alertCols+` FROM alerts WHERE resolved_at IS NULL ORDER BY started_at, id`)
}

// ListAlerts returns alerts that overlap [from, to), newest first.
func (s *Store) ListAlerts(ctx context.Context, from, to time.Time) ([]*model.Alert, error) {
	return s.listAlerts(ctx, `SELECT `+alertCols+` FROM alerts WHERE started_at < ? AND (resolved_at IS NULL OR resolved_at >= ?) ORDER BY started_at DESC, id DESC`, ms(to), ms(from))
}

func (s *Store) listAlerts(ctx context.Context, q string, args ...any) ([]*model.Alert, error) {
	rows, err := s.query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.Alert
	for rows.Next() {
		a, err := scanAlert(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ---------- settings ----------

// Settings returns all stored settings.
func (s *Store) Settings(ctx context.Context) (map[string]string, error) {
	rows, err := s.query(ctx, `SELECT key, value FROM settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// SetSetting stores one setting.
func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.exec(ctx, `INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// SetUnitCreated changes when a unit was created (used by the demo, whose
// units should look a week old).
func (s *Store) SetUnitCreated(ctx context.Context, id int64, at time.Time) error {
	_, err := s.exec(ctx, `UPDATE units SET created_at = ? WHERE id = ?`, ms(at), id)
	return err
}
