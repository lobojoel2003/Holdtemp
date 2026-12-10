// SPDX-License-Identifier: AGPL-3.0-or-later
// "Now": every unit at a glance, open alarms and food that is cooling.

import { h, clear, icon, state, on, api, refresh, toast, dialog, staff, staffPicker, limitText, errorText } from './lib.js';
import { t, fmtTemp, fmtClock, fmtAgo, fmtDur, fmtDateTime, alertTitle, actionLabel } from './i18n.js';
import { sparkline, detailChart } from './chart.js';
import { editUnit } from './settings.js';

const STATE_ICON = { ok: 'ok', pending: 'pending', alarm: 'alarm', offline: 'offline', due: 'due', manual: 'manual', waiting: 'waiting' };

export function statusPill(st) {
  return h('span.pill.state-' + st, icon(STATE_ICON[st] || 'ok'), h('span', t('state.' + st)));
}

const series = new Map(); // unit id → {at, points}

async function loadSpark(u) {
  const c = series.get(u.id);
  if (c && Date.now() - c.at < 5 * 60000) return c.points;
  const res = await api('GET', `units/${u.id}/series?hours=24&points=96`);
  series.set(u.id, { at: Date.now(), points: res.points });
  return res.points;
}

export function unitName(id) {
  const u = state.units.find((x) => x.id === id);
  return u ? u.name : '';
}

export function nowView(root) {
  const alertsBox = h('section.alert-list', { 'aria-label': t('state.alarm') });
  const coolBox = h('section.cool-strip');
  const grid = h('section.units-grid');
  clear(root, alertsBox, coolBox, grid);

  const renderAlerts = () => {
    clear(alertsBox, state.alerts.map(alertRow));
  };
  const renderCooling = () => {
    clear(coolBox, state.cooling.active.map((b) => {
      const next = b.deadline ? t('cooling.reach', { target: fmtTemp(b.target_c, { digits: 0 }), time: fmtClock(b.deadline) }) + ' · ' + t('cooling.left', { dur: fmtDur(new Date(b.deadline) - Date.now()) }) : '';
      return h('a.cool-pill', { href: '#/cooling' }, icon('cooling'),
        h('strong', b.item), h('span.temp-sm', fmtTemp(b.last_temp_c)), h('span.muted', next));
    }));
  };
  const renderUnits = () => {
    if (!state.units.length) {
      clear(grid, h('div.empty', icon('thermo'), h('p', t('unit.none'))));
      return;
    }
    clear(grid, state.units.map(unitCard));
  };

  renderAlerts(); renderCooling(); renderUnits();
  const offs = [
    on('units', renderUnits), on('alerts', renderAlerts), on('cooling', renderCooling),
    on('reading', (ev) => {
      const u = state.units.find((x) => x.id === ev.unit_id);
      if (!u) return;
      u.temp_c = ev.temp_c; u.last_seen = ev.ts; u.humidity = ev.humidity ?? u.humidity;
      if (ev.state && ev.state !== u.state) { u.state = ev.state; refresh('units'); }
      const card = grid.querySelector(`[data-unit="${u.id}"]`);
      if (card) {
        card.querySelector('.temp').textContent = fmtTemp(u.temp_c);
        const up = card.querySelector('.updated');
        if (up) up.textContent = t('unit.updated', { ago: fmtAgo(u.last_seen) });
      }
    }),
  ];
  const tick = setInterval(() => {
    for (const el of grid.querySelectorAll('.updated[data-ts]')) el.textContent = t('unit.updated', { ago: fmtAgo(el.dataset.ts) });
    renderCooling();
  }, 15000);
  return () => { offs.forEach((f) => f()); clearInterval(tick); };
}

function unitCard(u) {
  const hasSensor = !!u.sensor_id;
  const card = h('article.unit-card.state-' + u.state, {
    dataset: { unit: u.id }, tabindex: '0', role: 'button', 'aria-label': u.name,
    onclick: (e) => { if (!e.target.closest('button')) unitDetail(u); },
    onkeydown: (e) => { if ((e.key === 'Enter' || e.key === ' ') && e.target === card) { e.preventDefault(); unitDetail(u); } },
  });
  const head = h('header.unit-head', h('div', h('h3', u.name), h('span.kind', t('kind.' + u.kind))), statusPill(u.state));
  const tempLine = h('div.temp-line',
    h('span.temp', hasSensor ? fmtTemp(u.temp_c) : (u.last_check ? fmtTemp(u.last_check.temp_c) : '—')),
    h('span.limit', t('unit.limit') + ' ' + limitText(u.min_c, u.max_c)));
  const body = [];
  if (hasSensor) {
    const holder = h('div.spark-holder');
    loadSpark(u).then((pts) => clear(holder, sparkline(pts, { minC: u.min_c, maxC: u.max_c }))).catch(() => {});
    body.push(holder);
    if (u.state === 'pending' && u.pending_since) {
      body.push(h('p.note.warn', t('unit.pendingFor', { dur: fmtDur(Date.now() - new Date(u.pending_since)), delay: fmtDur(u.alert_delay_s * 1000) })));
    }
  } else {
    body.push(h('p.note', u.last_check
      ? t('unit.lastCheck', { temp: fmtTemp(u.last_check.temp_c), who: u.last_check.staff || '—', time: fmtDateTime(u.last_check.ts) })
      : t('unit.noCheck')));
    if (u.check_due_at) {
      const due = new Date(u.check_due_at) <= new Date();
      body.push(h('p.note' + (due ? '.warn' : ''), due ? t('unit.dueSince', { time: fmtClock(u.check_due_at) }) : t('unit.nextDue', { time: fmtClock(u.check_due_at) })));
    }
  }
  const meta = h('footer.unit-meta');
  if (hasSensor && u.last_seen) meta.append(h('span.updated', { dataset: { ts: u.last_seen } }, t('unit.updated', { ago: fmtAgo(u.last_seen) })));
  if (hasSensor && u.humidity != null) meta.append(h('span', t('unit.humidity', { n: Math.round(u.humidity) })));
  if (u.low_battery) meta.append(h('span.batt-low', icon('battery'), t('unit.lowBattery')));
  if (!hasSensor || u.check_every_s) {
    meta.append(h('button.btn.small', { type: 'button', onclick: () => { location.hash = '#/checks/unit/' + u.id; } }, icon('checks'), t('unit.logCheck')));
  }
  card.append(head, tempLine, ...body, meta);
  return card;
}

function alertRow(a) {
  const subject = a.unit_id ? unitName(a.unit_id) : a.detail;
  const sev = a.severity === 'critical' ? 'critical' : a.severity === 'warning' ? 'warning' : 'info';
  return h('div.alert-row.' + sev, { role: sev === 'critical' ? 'alert' : null },
    icon(a.kind === 'battery' ? 'battery' : a.kind === 'offline' ? 'offline' : 'alarm'),
    h('div.alert-text',
      h('strong', alertTitle(a, subject, a.detail)),
      h('span', ' · ' + t('alert.since', { time: fmtClock(a.started_at) }) + (a.peak_c != null && a.kind !== 'battery' ? ' · ' + t('alert.peak', { temp: fmtTemp(a.peak_c) }) : '')),
      a.acked_by ? h('span.muted', ' · ' + t('alert.acked', { who: a.acked_by })) : null),
    a.acked_by || a.kind === 'battery' ? null : h('button.btn.small.on-' + sev, { type: 'button', onclick: () => ackDialog(a, subject) }, t('alert.ack')));
}

const ACK_ACTIONS = { high: ['moved', 'thermostat', 'service', 'discard', 'none'], low: ['reheat', 'thermostat', 'discard', 'none'], offline: ['none', 'service'], cooling: ['reheat_restart', 'discard'] };

export function ackDialog(a, subject) {
  let action = '';
  const note = h('textarea.input', { rows: 2, maxlength: 500, placeholder: t('alert.note') });
  const chips = h('div.chips');
  const renderChips = () => clear(chips, (ACK_ACTIONS[a.kind] || ACK_ACTIONS.high).map((k) =>
    h('button.chip' + (k === action ? '.on' : ''), { type: 'button', onclick: () => { action = k; renderChips(); } }, t('action.' + k))));
  renderChips();
  const err = h('p.form-error');
  const dlg = dialog(alertTitle(a, subject, a.detail), [
    h('label.field', h('span', t('checks.who')), staffPicker()),
    h('label.field', h('span', t('alert.ackTitle')), chips),
    h('label.field', note),
    err,
    h('div.row.end', h('button.btn.primary.big', {
      type: 'button',
      onclick: async () => {
        if (!staff()) { err.textContent = t('checks.needStaff'); return; }
        try {
          await api('POST', `alerts/${a.id}/ack`, { staff: staff(), action, note: note.value });
          dlg.close();
          refresh('alerts', 'units');
        } catch (e) { err.textContent = errorText(e); }
      },
    }, t('save'))),
  ]);
}

// ---------- unit detail ----------

export function unitDetail(u) {
  let hours = 24, table = false, pts = [];
  const chartBox = h('div.chart-box');
  const toggles = h('div.seg');
  const renderToggles = () => clear(toggles,
    [[24, 'detail.24h'], [168, 'detail.7d']].map(([n, k]) => h('button.seg-btn' + (hours === n ? '.on' : ''), { type: 'button', onclick: () => { hours = n; load(); } }, t(k))),
    h('button.seg-btn' + (table ? '.on' : ''), { type: 'button', onclick: () => { table = !table; renderToggles(); draw(); } }, t(table ? 'detail.chart' : 'detail.table')));
  const draw = () => {
    if (!u.sensor_id) { clear(chartBox); return; }
    if (table) {
      clear(chartBox, h('div.table-wrap', h('table.data',
        h('thead', h('tr', h('th', t('chart.time')), h('th.n', t('chart.avg')), h('th.n', t('chart.low')), h('th.n', t('chart.high')))),
        h('tbody', pts.slice().reverse().map((p) => h('tr', h('td', fmtDateTime(p.t)), h('td.n', fmtTemp(p.avg)), h('td.n', fmtTemp(p.min)), h('td.n', fmtTemp(p.max))))))));
    } else {
      clear(chartBox, detailChart(pts, { minC: u.min_c, maxC: u.max_c, rangeLabel: t(hours === 24 ? 'detail.24h' : 'detail.7d') }));
    }
  };
  const load = async () => {
    renderToggles();
    if (!u.sensor_id) return;
    chartBox.classList.add('loading');
    try { pts = (await api('GET', `units/${u.id}/series?hours=${hours}&points=144`)).points; } catch (e) { toast(errorText(e), 'error'); }
    chartBox.classList.remove('loading');
    draw();
  };
  const history = h('div.detail-history');
  Promise.all([api('GET', 'alerts?days=7'), api('GET', 'checks?days=7')]).then(([alerts, checks]) => {
    const as = alerts.filter((a) => a.unit_id === u.id);
    const cs = checks.filter((c) => c.unit_id === u.id).slice(0, 12);
    clear(history,
      h('h3', t('detail.alerts')),
      as.length ? h('ul.plain', as.map((a) => h('li', h('strong', alertTitle(a, u.name)), ' · ', fmtDateTime(a.started_at),
        a.resolved_at ? ' – ' + fmtClock(a.resolved_at) : ' · ' + t('logs.ongoing'), a.action ? ' · ' + actionLabel(a.action) : '', a.note ? ' · ' + a.note : '', a.acked_by ? ' · ' + a.acked_by : ''))) : h('p.muted', t('detail.none')),
      h('h3', t('detail.checks')),
      cs.length ? h('ul.plain', cs.map((c) => h('li', h('span.' + (c.ok ? 'ok-text' : 'bad-text'), fmtTemp(c.temp_c)), ' · ', fmtDateTime(c.ts), ' · ', c.staff || '—', c.action ? ' · ' + actionLabel(c.action) : ''))) : h('p.muted', t('detail.none')));
  }).catch(() => {});
  const admin = state.status && state.status.role === 'admin';
  const dlg = dialog(u.name, [
    h('div.detail-head', statusPill(u.state), h('span.temp', u.sensor_id ? fmtTemp(u.temp_c) : ''), h('span.muted', t('unit.limit') + ' ' + limitText(u.min_c, u.max_c)),
      u.sensor_model ? h('span.muted', u.sensor_model + ' · ' + u.sensor_id) : null),
    u.sensor_id ? toggles : null,
    chartBox,
    h('div.row', h('button.btn', { type: 'button', onclick: () => { dlg.close(); location.hash = '#/checks/unit/' + u.id; } }, icon('checks'), t('unit.logCheck')),
      admin ? h('button.btn', { type: 'button', onclick: () => { dlg.close(); editUnit(u); } }, icon('edit'), t('edit')) : null),
    history,
  ], { wide: true });
  load();
}
