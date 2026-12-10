// SPDX-License-Identifier: AGPL-3.0-or-later
// Small helpers shared by every view: DOM building, API calls, app state,
// toasts, dialogs and the numeric keypad.

import { t, fmtTemp, toC, fromC, prefs } from './i18n.js';

// ---------- DOM ----------

// h('div.card#x', {onclick}, 'text', child) — strings become text nodes, so
// names typed by users can never inject markup.
export function h(sel, attrs, ...kids) {
  const m = sel.match(/^([a-z0-9-]+)?((?:[.#][\w-]+)*)$/i);
  const el = document.createElement((m && m[1]) || 'div');
  if (m && m[2]) {
    for (const part of m[2].match(/[.#][\w-]+/g)) {
      if (part[0] === '.') el.classList.add(part.slice(1));
      else el.id = part.slice(1);
    }
  }
  if (attrs && (typeof attrs !== 'object' || attrs instanceof Node || Array.isArray(attrs))) {
    kids.unshift(attrs);
    attrs = null;
  }
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v == null || v === false) continue;
    if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
    else if (k === 'class') el.className += ' ' + v;
    else if (k === 'style' && typeof v === 'object') Object.assign(el.style, v);
    else if (k === 'dataset') Object.assign(el.dataset, v);
    else if (v === true) el.setAttribute(k, '');
    else el.setAttribute(k, v);
  }
  append(el, kids);
  return el;
}

function append(el, kids) {
  for (const k of kids.flat(Infinity)) {
    if (k == null || k === false) continue;
    el.append(k instanceof Node ? k : document.createTextNode(String(k)));
  }
}

export function clear(el, ...kids) {
  el.replaceChildren();
  append(el, kids);
  return el;
}

const SVGNS = 'http://www.w3.org/2000/svg';
export function svg(tag, attrs = {}, ...kids) {
  const el = document.createElementNS(SVGNS, tag);
  for (const [k, v] of Object.entries(attrs)) if (v != null) el.setAttribute(k, v);
  for (const k of kids.flat()) if (k != null) el.append(k instanceof Node ? k : document.createTextNode(String(k)));
  return el;
}

// Inline icons (24px grid, stroke = currentColor).
const ICONS = {
  now: 'M3 12h4l3-8 4 16 3-8h4',
  checks: 'M9 11l3 3 8-8M20 12v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h9',
  cooling: 'M12 2v20M4.9 6.5l14.2 11M4.9 17.5l14.2-11M9 3.5l3 2.5 3-2.5M9 20.5l3-2.5 3 2.5',
  logs: 'M6 2h9l5 5v15H6zM14 2v6h6M9 13h8M9 17h8',
  settings: 'M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.8-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.8 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.8.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.8V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z',
  ok: 'M20 6L9 17l-5-5',
  alarm: 'M12 9v4M12 17h.01M10.3 3.9L1.8 18a2 2 0 0 0 1.7 3h17a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0z',
  pending: 'M12 6v6l4 2M12 22a10 10 0 1 1 0-20 10 10 0 0 1 0 20z',
  offline: 'M2 2l20 20M8.5 16.4a5 5 0 0 1 7 0M5 12.9a10 10 0 0 1 5.2-2.8M19 12.9a10 10 0 0 0-2.2-1.6M1.4 9a16 16 0 0 1 4.7-2.9M22.6 9A16 16 0 0 0 10.7 5M12 20h.01',
  due: 'M12 2v4M5 5l2.8 2.8M2 12h4M14 14l-2-2V8M12 22a8 8 0 1 0 0-16 8 8 0 0 0 0 16z',
  manual: 'M14 14.8V3.5a2.5 2.5 0 0 0-5 0v11.3a4.5 4.5 0 1 0 5 0z',
  waiting: 'M12 2a10 10 0 1 0 10 10M12 6v6',
  battery: 'M17 7H3a2 2 0 0 0-2 2v6a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2V9a2 2 0 0 0-2-2zM23 11v2',
  plus: 'M12 5v14M5 12h14',
  close: 'M18 6L6 18M6 6l12 12',
  back: 'M15 18l-6-6 6-6',
  print: 'M6 9V2h12v7M6 18H4a2 2 0 0 1-2-2v-5a2 2 0 0 1 2-2h16a2 2 0 0 1 2 2v5a2 2 0 0 1-2 2h-2M6 14h12v8H6z',
  download: 'M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4M7 10l5 5 5-5M12 15V3',
  user: 'M20 21v-2a4 4 0 0 0-4-4H8a4 4 0 0 0-4 4v2M12 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8z',
  lock: 'M5 11h14v10H5zM8 11V7a4 4 0 0 1 8 0v4',
  edit: 'M12 20h9M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4z',
  bell: 'M18 8a6 6 0 0 0-12 0c0 7-3 9-3 9h18s-3-2-3-9M13.7 21a2 2 0 0 1-3.4 0',
  sensor: 'M5 12.6a10 10 0 0 1 14 0M8.5 16.1a5 5 0 0 1 7 0M12 20h.01M1.4 9a16 16 0 0 1 21.2 0',
  thermo: 'M14 14.8V3.5a2.5 2.5 0 0 0-5 0v11.3a4.5 4.5 0 1 0 5 0zM11.5 9v8',
};

export function icon(name, cls = '') {
  return svg('svg', { class: 'icon ' + cls, viewBox: '0 0 24 24', 'aria-hidden': 'true', fill: 'none', stroke: 'currentColor', 'stroke-width': '2', 'stroke-linecap': 'round', 'stroke-linejoin': 'round' },
    svg('path', { d: ICONS[name] || ICONS.ok }));
}

// ---------- app state ----------

const listeners = new Map();
export const state = {
  status: null, units: [], sensors: [], alerts: [], cooling: { active: [], recent: [] }, checks: [], settings: null,
  online: true,
};

export function on(topic, fn) {
  if (!listeners.has(topic)) listeners.set(topic, new Set());
  listeners.get(topic).add(fn);
  return () => listeners.get(topic).delete(fn);
}

export function emit(topic, data) {
  for (const fn of listeners.get(topic) || []) {
    try { fn(data); } catch (e) { console.error(e); }
  }
}

// ---------- API ----------

export class APIError extends Error {
  constructor(status, msg) { super(msg); this.status = status; }
}

export async function api(method, path, body) {
  let res;
  try {
    res = await fetch('api/v1/' + path, {
      method,
      headers: body !== undefined ? { 'Content-Type': 'application/json' } : {},
      body: body !== undefined ? JSON.stringify(body) : undefined,
      credentials: 'same-origin',
    });
  } catch (e) {
    setOnline(false);
    throw new APIError(0, t('error.offline'));
  }
  setOnline(true);
  if (res.status === 204) return null;
  let data = null;
  try { data = await res.json(); } catch { /* empty */ }
  if (!res.ok) {
    if (res.status === 401) emit('locked');
    throw new APIError(res.status, (data && data.error) || t('error.generic'));
  }
  return data;
}

export function setOnline(v) {
  if (state.online === v) return;
  state.online = v;
  emit('online', v);
}

const loaders = {
  status: async () => { state.status = await api('GET', 'status'); state.settings = state.status.kitchen || null; },
  units: async () => { state.units = await api('GET', 'units'); },
  sensors: async () => { state.sensors = await api('GET', 'sensors'); },
  alerts: async () => { state.alerts = await api('GET', 'alerts?open=1'); },
  cooling: async () => { state.cooling = await api('GET', 'cooling'); },
  checks: async () => { state.checks = await api('GET', 'checks'); },
};

const pending = new Map();
// refresh reloads a slice of state, coalescing bursts of events.
export function refresh(...topics) {
  return Promise.all(topics.map((topic) => {
    if (pending.has(topic)) return pending.get(topic);
    const p = new Promise((resolve) => setTimeout(resolve, 150))
      .then(() => loaders[topic]())
      .then(() => emit(topic))
      .catch((e) => { if (e.status !== 401) console.warn(topic, e.message); })
      .finally(() => pending.delete(topic));
    pending.set(topic, p);
    return p;
  }));
}

// ---------- device preferences ----------

export function staff() { return localStorage.getItem('holdtemp.staff') || ''; }
export function setStaff(v) { localStorage.setItem('holdtemp.staff', v); emit('staff', v); }

// ---------- toasts ----------

export function toast(text, kind = 'info', ms = 4000) {
  const box = document.getElementById('toasts');
  const el = h('div.toast.' + kind, { role: kind === 'error' ? 'alert' : 'status' },
    icon(kind === 'error' || kind === 'critical' ? 'alarm' : kind === 'ok' ? 'ok' : 'bell'),
    h('span', text));
  box.append(el);
  setTimeout(() => { el.classList.add('out'); setTimeout(() => el.remove(), 300); }, ms);
}

// ---------- dialogs ----------

export function dialog(title, body, { wide = false, onClose } = {}) {
  const close = () => { d.close(); };
  const d = h('dialog.sheet' + (wide ? '.wide' : ''), { 'aria-label': title },
    h('header.sheet-head', h('h2', title), h('button.icon-btn', { type: 'button', 'aria-label': t('close'), onclick: close }, icon('close'))),
    h('div.sheet-body', body));
  d.addEventListener('close', () => { d.remove(); onClose && onClose(); });
  d.addEventListener('click', (e) => { if (e.target === d) close(); });
  document.body.append(d);
  d.showModal();
  return { el: d, close };
}

export function confirmDialog(text, okLabel, danger = true) {
  return new Promise((resolve) => {
    let answered = false;
    const dlg = dialog(text, [
      h('div.row.end',
        h('button.btn', { type: 'button', onclick: () => dlg.close() }, t('cancel')),
        h('button.btn' + (danger ? '.danger' : '.primary'), { type: 'button', onclick: () => { answered = true; dlg.close(); } }, okLabel)),
    ], { onClose: () => resolve(answered) });
  });
}

// ---------- keypad ----------

// keypad renders a big temperature display and keys. limits(c) returns
// {ok, text} for the live pass/fail line, or null.
export function keypad({ initial = '', onChange, limits } = {}) {
  let value = initial;
  const unit = prefs.unit();
  const display = h('output.kp-display', { 'aria-live': 'polite' });
  const verdict = h('div.kp-verdict');
  const render = () => {
    clear(display, h('span.kp-value', value || '—'), h('span.kp-unit', '°' + unit));
    const c = valueC();
    const v = c == null || !limits ? null : limits(c);
    verdict.className = 'kp-verdict' + (v ? (v.ok ? ' ok' : ' bad') : '');
    clear(verdict, v ? [icon(v.ok ? 'ok' : 'alarm'), h('span', v.text)] : '');
    onChange && onChange(c);
  };
  const valueC = () => {
    if (value === '' || value === '-' || value === '.') return null;
    const n = parseFloat(value);
    return Number.isFinite(n) ? toC(n, unit) : null;
  };
  const press = (k) => {
    if (k === '⌫') value = value.slice(0, -1);
    else if (k === '±') value = value.startsWith('-') ? value.slice(1) : '-' + value;
    else if (k === '.') { if (!value.includes('.')) value += value === '' || value === '-' ? '0.' : '.'; }
    else if (value.replace(/[-.]/g, '').length < 4) value += k;
    render();
  };
  const keys = ['1', '2', '3', '4', '5', '6', '7', '8', '9', '±', '0', '.', '⌫'];
  const pad = h('div.kp-keys', keys.map((k) => h('button.kp-key' + (k === '⌫' ? '.kp-wide' : ''), {
    type: 'button', onclick: () => press(k), 'aria-label': k === '⌫' ? 'Backspace' : k === '±' ? 'Plus or minus' : k,
  }, k)));
  const el = h('div.keypad', display, verdict, pad);
  el.tabIndex = 0;
  el.addEventListener('keydown', (e) => {
    if (/^[0-9]$/.test(e.key) || e.key === '.') press(e.key);
    else if (e.key === 'Backspace') press('⌫');
    else if (e.key === '-') press('±');
    else return;
    e.preventDefault();
  });
  render();
  return { el, valueC, set: (c) => { value = c == null ? '' : String(Math.round(fromC(c, unit) * 10) / 10); render(); } };
}

// Limit helpers shared by checks and the unit editor.
export function limitText(minC, maxC) {
  if (maxC != null && minC != null) return fmtTemp(minC) + ' – ' + fmtTemp(maxC);
  if (maxC != null) return '≤ ' + fmtTemp(maxC);
  if (minC != null) return '≥ ' + fmtTemp(minC);
  return '—';
}

export function judge(c, minC, maxC) {
  const eps = 1e-9;
  if (maxC != null && c > maxC + eps) return false;
  if (minC != null && c < minC - eps) return false;
  return true;
}

// Staff chip picker.
export function staffPicker(onPick) {
  const names = (state.settings && state.settings.staff) || [];
  const wrap = h('div.chips', { role: 'radiogroup', 'aria-label': t('checks.who') });
  const render = () => {
    const cur = staff();
    clear(wrap, names.map((n) => h('button.chip' + (n === cur ? '.on' : ''), {
      type: 'button', role: 'radio', 'aria-checked': String(n === cur),
      onclick: () => { setStaff(n); render(); onPick && onPick(n); },
    }, n)), names.length === 0 ? h('input.input.staff-free', {
      placeholder: t('shift.typeInitials'), value: cur, maxlength: 40,
      oninput: (e) => setStaff(e.target.value.trim()),
    }) : null);
  };
  render();
  return wrap;
}

export function errorText(e) { return (e && e.message) || t('error.generic'); }
