// SPDX-License-Identifier: AGPL-3.0-or-later
// "Settings": this device's language/unit/theme, the kitchen, units,
// sensors, notification channels and version info.

import { h, clear, icon, state, on, api, refresh, toast, dialog, confirmDialog, limitText, errorText, emit } from './lib.js';
import { t, prefs, LANGS, fmtTemp, fmtAgo, fromC, toC, LIMITS } from './i18n.js';

const isAdmin = () => state.status && state.status.role === 'admin';

export function settingsView(root) {
  const render = () => {
    clear(root,
      deviceSection(),
      kitchenSection(),
      unitsSection(),
      sensorsSection(),
      channelsSection(),
      aboutSection());
  };
  render();
  refresh('sensors');
  const offs = ['units', 'sensors', 'status'].map((k) => on(k, render));
  return () => offs.forEach((f) => f());
}

function segmented(options, current, onPick) {
  return h('div.seg', options.map(([v, label]) => h('button.seg-btn' + (v === current ? '.on' : ''), {
    type: 'button', 'aria-pressed': String(v === current), onclick: () => onPick(v),
  }, label)));
}

function deviceSection() {
  const notifState = !('Notification' in window) ? 'unsupported' : Notification.permission;
  return h('section.panel',
    h('h2', t('settings.device')),
    h('div.field', h('span.label', t('settings.language')), segmented(LANGS, prefs.lang(), (v) => { prefs.set('lang', v); emit('prefs'); })),
    h('div.field', h('span.label', t('settings.unit')), segmented([['F', '°F'], ['C', '°C']], prefs.unit(), (v) => { prefs.set('unit', v); emit('prefs'); })),
    h('div.field', h('span.label', t('settings.theme')), segmented([['auto', t('theme.auto')], ['light', t('theme.light')], ['dark', t('theme.dark')]], prefs.theme(), (v) => { prefs.set('theme', v); emit('prefs'); })),
    h('div.field', h('span.label', t('settings.notify')),
      notifState === 'granted' ? h('p.muted', icon('ok'), ' ', t('settings.notifyGranted'))
        : notifState === 'denied' ? h('p.muted', t('settings.notifyDenied'))
          : notifState === 'unsupported' ? null
            : h('button.btn', { type: 'button', onclick: async () => { await Notification.requestPermission(); emit('prefs'); } }, icon('bell'), t('settings.notifyOn'))),
    h('div.field', h('span.label', t('settings.sound')), segmented([['on', t('settings.on')], ['off', t('settings.off')]], prefs.sound() ? 'on' : 'off', (v) => { prefs.set('sound', v); emit('prefs'); })));
}

function kitchenSection() {
  const s = state.settings || { name: '', hours: '', staff: [], language: 'en', temp_unit: 'F' };
  const admin = isAdmin();
  const name = h('input.input', { value: s.name, maxlength: 80, disabled: !admin });
  const hours = h('input.input', { value: s.hours, placeholder: '06:00-23:00', maxlength: 11, disabled: !admin });
  const staffIn = h('input.input', { value: s.staff.join(', '), disabled: !admin });
  const lang = h('select.input', { disabled: !admin }, LANGS.map(([c, n]) => h('option', { value: c, selected: c === s.language }, n)));
  const unit = h('select.input', { disabled: !admin }, [['F', '°F'], ['C', '°C']].map(([c, n]) => h('option', { value: c, selected: c === s.temp_unit }, n)));
  const err = h('p.form-error');
  return h('section.panel',
    h('h2', t('settings.kitchen')),
    admin ? null : h('p.muted', icon('lock'), ' ', t('settings.adminOnly')),
    h('div.form-grid',
      h('label.field', h('span.label', t('settings.name')), name),
      h('label.field', h('span.label', t('settings.hours')), hours, h('small.muted', t('settings.hoursHint'))),
      h('label.field.span2', h('span.label', t('settings.staff')), staffIn, h('small.muted', t('settings.staffHint'))),
      h('label.field', h('span.label', t('settings.defaultLang')), lang),
      h('label.field', h('span.label', t('settings.defaultUnit')), unit)),
    err,
    admin ? h('button.btn.primary', {
      type: 'button',
      onclick: async () => {
        err.textContent = '';
        try {
          await api('PUT', 'settings', { name: name.value, hours: hours.value, staff: staffIn.value.split(/[,，、]/).map((x) => x.trim()).filter(Boolean), language: lang.value, temp_unit: unit.value });
          toast(t('settings.saved'), 'ok');
          refresh('status');
        } catch (e) { err.textContent = errorText(e); }
      },
    }, t('save')) : null);
}

function unitsSection() {
  return h('section.panel',
    h('div.view-head', h('h2', t('settings.units')),
      isAdmin() ? h('button.btn', { type: 'button', onclick: () => editUnit(null) }, icon('plus'), t('settings.addUnit')) : null),
    h('ul.settings-list', state.units.map((u) => h('li',
      h('div', h('strong', u.name), h('span.muted', t('kind.' + u.kind) + ' · ' + limitText(u.min_c, u.max_c) + (u.sensor_id ? ' · ' + u.sensor_id : ''))),
      isAdmin() ? h('button.btn.small', { type: 'button', onclick: () => editUnit(u) }, icon('edit'), t('edit')) : null))));
}

const DELAYS = [0, 5, 10, 15, 20, 30, 45, 60, 90, 120];
const CHECKS = [0, 30, 60, 120, 180, 240];

export function editUnit(u) {
  const isNew = !u;
  u = u || { name: '', kind: 'cooler', sensor_id: '', min_c: null, max_c: LIMITS.cold, alert_delay_s: 1800, check_every_s: 0 };
  const unit = prefs.unit();
  const name = h('input.input', { value: u.name, maxlength: 60, required: true });
  const kind = h('select.input', ['cooler', 'freezer', 'hot_holding', 'ambient', 'other'].map((k) => h('option', { value: k, selected: k === u.kind }, t('kind.' + k))));
  const sensors = state.sensors.filter((s) => !s.ignored && (!s.unit_id || s.unit_id === u.id));
  const sensor = h('select.input', h('option', { value: '' }, t('unitEdit.noSensor')),
    sensors.map((s) => h('option', { value: s.id, selected: s.id === u.sensor_id }, `${s.label || s.model || ''} · ${s.id} · ${fmtTemp(s.last_temp_c)} · ${fmtAgo(s.last_seen)}`)),
    u.sensor_id && !sensors.some((s) => s.id === u.sensor_id) ? h('option', { value: u.sensor_id, selected: true }, u.sensor_id) : null);
  const num = (c) => h('input.input', { type: 'number', step: '0.1', inputmode: 'decimal', value: c == null ? '' : Math.round(fromC(c, unit) * 10) / 10, placeholder: t('unitEdit.none') });
  const minIn = num(u.min_c), maxIn = num(u.max_c);
  const delay = h('select.input', DELAYS.map((m) => h('option', { value: m * 60, selected: m * 60 === u.alert_delay_s }, m ? t('min', { n: m }) : '0')));
  const every = h('select.input', CHECKS.map((m) => h('option', { value: m * 60, selected: m * 60 === u.check_every_s }, m === 0 ? t('off') : m < 60 ? t('min', { n: m }) : t('hours', { n: m / 60 }))));
  kind.onchange = () => { // sensible defaults per kind
    const k = kind.value;
    const d = { cooler: [null, LIMITS.cold, 1800, 0], freezer: [null, toC(0, 'F'), 2700, 0], hot_holding: [LIMITS.hot, null, 900, 7200], ambient: [null, null, 1800, 0], other: [null, null, 1800, 0] }[k];
    minIn.value = d[0] == null ? '' : Math.round(fromC(d[0], unit) * 10) / 10;
    maxIn.value = d[1] == null ? '' : Math.round(fromC(d[1], unit) * 10) / 10;
    delay.value = d[2]; every.value = d[3];
  };
  const err = h('p.form-error');
  const read = (el) => (el.value === '' ? null : toC(parseFloat(el.value), unit));
  const dlg = dialog(isNew ? t('unitEdit.new') : t('unitEdit.edit'), [
    h('div.form-grid',
      h('label.field', h('span.label', t('unitEdit.name')), name),
      h('label.field', h('span.label', t('unitEdit.kind')), kind),
      h('label.field.span2', h('span.label', t('unitEdit.sensor')), sensor),
      h('label.field', h('span.label', t('unitEdit.min') + ' (°' + unit + ')'), minIn),
      h('label.field', h('span.label', t('unitEdit.max') + ' (°' + unit + ')'), maxIn),
      h('small.muted.span2', t('unitEdit.limitsHint', { cold: fmtTemp(LIMITS.cold, { digits: 0 }), hot: fmtTemp(LIMITS.hot, { digits: 0 }) })),
      h('label.field', h('span.label', t('unitEdit.delay')), delay),
      h('label.field', h('span.label', t('unitEdit.checkEvery')), every)),
    err,
    h('div.row.between',
      isNew ? h('span') : h('button.btn.danger.ghost', {
        type: 'button',
        onclick: async () => {
          if (!(await confirmDialog(t('unitEdit.confirmArchive', { name: u.name }), t('unitEdit.archive')))) return;
          try { await api('DELETE', 'units/' + u.id); dlg.close(); refresh('units', 'sensors'); } catch (e) { err.textContent = errorText(e); }
        },
      }, t('unitEdit.archive')),
      h('button.btn.primary.big', {
        type: 'button',
        onclick: async () => {
          const body = { name: name.value, kind: kind.value, sensor_id: sensor.value, min_c: read(minIn), max_c: read(maxIn), alert_delay_s: +delay.value, check_every_s: +every.value };
          if (!isNew) body.slug = u.slug;
          try {
            await api(isNew ? 'POST' : 'PUT', isNew ? 'units' : 'units/' + u.id, body);
            dlg.close();
            refresh('units', 'sensors');
          } catch (e) { err.textContent = errorText(e); }
        },
      }, t('save'))),
  ], { wide: true });
}

function sensorsSection() {
  const ss = state.sensors;
  return h('section.panel',
    h('h2', t('settings.sensors')),
    ss.length ? h('ul.settings-list', ss.map((s) => h('li' + (s.ignored ? '.ignored' : ''),
      h('div', h('strong', s.label || s.model || s.id),
        h('span.muted', [s.model, s.id, fmtTemp(s.last_temp_c), t('sensor.seen', { ago: fmtAgo(s.last_seen) }), s.battery_mv ? (s.battery_mv / 1000).toFixed(2) + ' V' : s.battery_pct ? s.battery_pct + '%' : '', s.unit_name || t('sensor.unassigned')].filter(Boolean).join(' · '))),
      isAdmin() ? h('button.btn.small', { type: 'button', onclick: () => editSensor(s) }, icon('edit'), t('edit')) : null)))
      : h('p.muted', t('sensor.none')));
}

function editSensor(s) {
  const unit = prefs.unit();
  const label = h('input.input', { value: s.label, maxlength: 60 });
  const offset = h('input.input', { type: 'number', step: '0.1', inputmode: 'decimal', value: Math.round((unit === 'F' ? s.offset_c * 9 / 5 : s.offset_c) * 10) / 10 });
  const ignored = h('input', { type: 'checkbox', checked: s.ignored });
  const err = h('p.form-error');
  const dlg = dialog(t('sensor.edit') + ' · ' + s.id, [
    h('label.field', h('span.label', t('sensor.label')), label),
    h('label.field', h('span.label', t('sensor.offset') + ' (°' + unit + ')'), offset, h('small.muted', t('sensor.offsetHint', { ice: fmtTemp(LIMITS.ice, { digits: 0 }) }))),
    h('label.check', ignored, t('sensor.ignore')),
    err,
    h('div.row.end', h('button.btn.primary.big', {
      type: 'button',
      onclick: async () => {
        const o = parseFloat(offset.value) || 0;
        try {
          await api('PUT', 'sensors/' + encodeURIComponent(s.id), { label: label.value, offset_c: unit === 'F' ? o * 5 / 9 : o, ignored: ignored.checked });
          dlg.close();
          refresh('sensors', 'units');
        } catch (e) { err.textContent = errorText(e); }
      },
    }, t('save'))),
  ]);
}

function channelsSection() {
  const ch = (state.status && state.status.channels) || [];
  return h('section.panel',
    h('h2', t('settings.channels')),
    ch.length ? h('ul.settings-list', ch.map((c) => h('li',
      h('div', h('strong', c.name), h('span.muted', [c.type, c.language, c.events.join(', ')].join(' · '))),
      isAdmin() ? h('button.btn.small', {
        type: 'button',
        onclick: async () => {
          try { await api('POST', 'notify/test', { channel: c.name }); toast(t('settings.testSent'), 'ok'); } catch (e) { toast(errorText(e), 'error'); }
        },
      }, icon('bell'), t('settings.test')) : null)))
      : h('p.muted', t('settings.noChannels')));
}

function aboutSection() {
  const st = state.status || {};
  const ble = st.ble || {};
  const row = (k, v) => h('div.kv', h('span.muted', k), h('span', v));
  const auth = st.auth || {};
  return h('section.panel',
    h('h2', t('settings.about')),
    row(t('settings.version'), `${st.version || '?'} (build ${st.build || '0'}${st.commit ? ', ' + st.commit : ''})`),
    row(t('settings.database'), st.database || '—'),
    row(t('settings.timezone'), st.timezone || '—'),
    row(t('settings.ble'), ble.enabled ? t('ble.' + (ble.state || 'off')) + (ble.error ? ' — ' + ble.error : '') : t('ble.off')),
    row(t('settings.mqtt'), st.mqtt && st.mqtt.enabled ? st.mqtt.broker : t('settings.off')),
    h('div.row',
      auth.admin_pin && !isAdmin() ? h('button.btn', { type: 'button', onclick: () => emit('pin', 'admin') }, icon('lock'), t('settings.adminLogin')) : null,
      auth.staff_pin || auth.admin_pin ? h('button.btn.ghost', {
        type: 'button', onclick: async () => { await api('POST', 'logout', {}); location.reload(); },
      }, icon('lock'), t('settings.lock')) : null),
    h('p.muted.small', 'Holdtemp · AGPL-3.0 · ', h('a', { href: 'https://github.com/lobojoel2003/Holdtemp', target: '_blank', rel: 'noopener' }, 'github.com/lobojoel2003/Holdtemp')));
}
