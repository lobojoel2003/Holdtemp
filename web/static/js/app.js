// SPDX-License-Identifier: AGPL-3.0-or-later
// Holdtemp app shell: loads state, keeps it live over server-sent events,
// routes between views and shows reminders and alarms.

import { h, clear, icon, state, on, emit, api, refresh, toast, staff, staffPicker, dialog, setOnline, errorText } from './lib.js';
import { t, prefs, setKitchen, LANGS } from './i18n.js';
import { nowView } from './now.js';
import { checksView } from './checks.js';
import { coolingView } from './cooling.js';
import { logsView } from './logs.js';
import { settingsView } from './settings.js';

const VIEWS = { '': nowView, checks: checksView, cooling: coolingView, logs: logsView, settings: settingsView };
const NAV = [['', 'now', 'nav.now'], ['checks', 'checks', 'nav.checks'], ['cooling', 'cooling', 'nav.cooling'], ['logs', 'logs', 'nav.logs'], ['settings', 'settings', 'nav.settings']];

const app = document.getElementById('app');
let unmount = () => {};
let main;

function applyTheme() {
  const th = prefs.theme();
  if (th === 'auto') delete document.documentElement.dataset.theme;
  else document.documentElement.dataset.theme = th;
  document.documentElement.lang = prefs.lang() === 'zh' ? 'zh-CN' : prefs.lang();
}

async function boot() {
  applyTheme();
  try {
    await refresh('status');
  } catch { /* handled below */ }
  if (!state.status) {
    clear(app, h('div.center-msg', icon('offline'), h('p', t('error.offline')), h('button.btn', { type: 'button', onclick: () => location.reload() }, '↻')));
    setTimeout(boot, 5000);
    return;
  }
  setKitchen(state.status.timezone, state.status.kitchen);
  applyTheme();
  if (state.status.role === 'none') { pinScreen('staff'); return; }
  shell();
  await refresh('units', 'alerts', 'cooling', 'sensors', 'checks');
  route();
  connect();
}

// ---------- PIN ----------

function pinScreen(kind) {
  let pin = '';
  const dots = h('div.pin-dots');
  const err = h('p.form-error', { role: 'alert' });
  const render = () => clear(dots, Array.from({ length: Math.max(4, pin.length) }, (_, i) => h('span' + (i < pin.length ? '.on' : ''))));
  const submit = async () => {
    try {
      await api('POST', 'login', { pin });
      location.reload();
    } catch (e) {
      err.textContent = e.status === 401 ? t('pin.wrong') : e.status === 429 ? t('pin.locked') : errorText(e);
      pin = ''; render();
    }
  };
  const press = (k) => {
    if (k === '⌫') pin = pin.slice(0, -1);
    else if (k === '✓') { submit(); return; } else if (pin.length < 12) pin += k;
    err.textContent = '';
    render();
  };
  const keys = ['1', '2', '3', '4', '5', '6', '7', '8', '9', '⌫', '0', '✓'];
  const body = h('div.pin-box',
    h('img.logo-big', { src: 'icons/icon.svg', alt: '' }),
    h('h1', t(kind === 'admin' ? 'pin.adminTitle' : 'pin.title')),
    dots, err,
    h('div.kp-keys.pin-keys', keys.map((k) => h('button.kp-key' + (k === '✓' ? '.go' : ''), { type: 'button', 'aria-label': k === '✓' ? t('pin.go') : k, onclick: () => press(k) }, k))),
    h('div.seg.lang-switch', LANGS.map(([c, n]) => h('button.seg-btn' + (c === prefs.lang() ? '.on' : ''), { type: 'button', onclick: () => { prefs.set('lang', c); pinScreen(kind); } }, n))));
  document.onkeydown = (e) => {
    if (/^[0-9]$/.test(e.key)) press(e.key);
    else if (e.key === 'Backspace') press('⌫');
    else if (e.key === 'Enter') press('✓');
  };
  render();
  if (kind === 'admin') {
    const dlg = dialog(t('pin.adminTitle'), body);
    dlg.el.addEventListener('close', () => { document.onkeydown = null; });
  } else {
    clear(app, h('main.pin-screen', body));
  }
}

// ---------- shell ----------

const ui = {};

// buildShell draws the top bar, tabs and view container. It runs again when
// the language or unit changes.
function buildShell() {
  ui.live = h('span.live-dot' + (state.online ? '' : '.off'), { title: t('live') });
  ui.shift = h('button.shift-btn', { type: 'button', onclick: pickShift });
  renderShift();
  const short = { en: 'EN', es: 'ES', zh: '中文' };
  const langSwitch = h('div.seg.lang-switch.compact', { role: 'group', 'aria-label': t('settings.language') }, LANGS.map(([c, n]) => h('button.seg-btn' + (c === prefs.lang() ? '.on' : ''), {
    type: 'button', 'aria-pressed': String(c === prefs.lang()), 'aria-label': n, title: n, lang: c, onclick: () => { prefs.set('lang', c); emit('prefs'); },
  }, short[c])));
  ui.banner = h('div.offline-banner', { hidden: state.online, role: 'status' }, icon('offline'), t('offline'));
  const nav = h('nav.tabs', { 'aria-label': 'Holdtemp' }, NAV.map(([path, ic, key]) => h('a.tab', { href: '#/' + path, dataset: { path } }, icon(ic), h('span', t(key)))));
  main = h('main.view', { id: 'view', tabindex: '-1' });
  ui.kitchen = h('span.kitchen-name', (state.settings && state.settings.name) || '');
  clear(app,
    h('header.topbar',
      h('a.brand', { href: '#/' }, h('img', { src: 'icons/icon.svg', alt: '', width: 32, height: 32 }), h('span.brand-text', h('strong', 'Holdtemp'), ui.kitchen)),
      ui.live, h('div.spacer'), langSwitch, ui.shift),
    ui.banner, nav, main);
}

function renderShift() {
  clear(ui.shift, icon('user'), h('span.shift-label', t('shift.label')), h('strong', staff() || t('shift.none')));
}

function shell() {
  buildShell();
  on('online', (v) => { ui.banner.hidden = v; ui.live.classList.toggle('off', !v); });
  on('staff', renderShift);
  on('prefs', () => { applyTheme(); buildShell(); route(); });
  on('status', () => {
    setKitchen(state.status.timezone, state.status.kitchen);
    ui.kitchen.textContent = (state.settings && state.settings.name) || '';
  });
  on('pin', (k) => pinScreen(k));
  on('locked', () => { if (state.status.auth.staff_pin) location.reload(); });
  if (!staff() && (state.settings?.staff || []).length) setTimeout(pickShift, 400);
}

function pickShift() {
  const dlg = dialog(t('shift.pick'), [staffPicker(() => setTimeout(() => dlg.close(), 150))]);
}

function route() {
  const parts = location.hash.replace(/^#\/?/, '').split('/');
  const name = VIEWS[parts[0]] ? parts[0] : '';
  for (const a of document.querySelectorAll('.tab')) a.classList.toggle('on', a.dataset.path === name);
  unmount();
  unmount = VIEWS[name](main, parts.slice(1)) || (() => {});
  main.scrollTop = 0;
}
window.addEventListener('hashchange', () => { if (main) route(); });

// ---------- live events ----------

let es;
function connect() {
  if (es) es.close();
  es = new EventSource('api/v1/events');
  es.addEventListener('hello', () => { setOnline(true); refresh('units', 'alerts', 'cooling'); });
  es.addEventListener('reading', (e) => emit('reading', JSON.parse(e.data)));
  es.addEventListener('units', () => refresh('units'));
  es.addEventListener('alert', () => refresh('alerts', 'units'));
  es.addEventListener('check', () => refresh('checks', 'units'));
  es.addEventListener('cooling', () => refresh('cooling'));
  es.addEventListener('sensor', () => refresh('sensors'));
  es.addEventListener('settings', () => refresh('status'));
  es.addEventListener('notice', (e) => notice(JSON.parse(e.data)));
  es.onerror = () => {
    setOnline(false);
    if (es.readyState === EventSource.CLOSED) setTimeout(connect, 5000);
  };
}

let audio;
function beep(urgent) {
  if (!prefs.sound()) return;
  try {
    audio = audio || new AudioContext();
    const tones = urgent ? [880, 660, 880, 660] : [660, 880];
    tones.forEach((f, i) => {
      const o = audio.createOscillator(), g = audio.createGain();
      o.frequency.value = f;
      g.gain.setValueAtTime(0.0001, audio.currentTime + i * 0.22);
      g.gain.exponentialRampToValueAtTime(0.25, audio.currentTime + i * 0.22 + 0.02);
      g.gain.exponentialRampToValueAtTime(0.0001, audio.currentTime + i * 0.22 + 0.2);
      o.connect(g).connect(audio.destination);
      o.start(audio.currentTime + i * 0.22);
      o.stop(audio.currentTime + i * 0.22 + 0.21);
    });
  } catch { /* audio not allowed yet */ }
}

function notice(n) {
  const r = n.texts[prefs.lang() + '-' + prefs.unit()] || n.texts['en-F'];
  if (!r) return;
  const kind = n.event === 'critical' ? 'critical' : n.event === 'warning' ? 'warning' : n.event === 'recovered' ? 'ok' : 'info';
  toast(r.title + (r.body ? ' — ' + r.body : ''), kind, n.event === 'critical' ? 15000 : 8000);
  if (['critical', 'warning', 'nudge'].includes(n.event)) beep(n.event === 'critical');
  if ('Notification' in window && Notification.permission === 'granted' && document.visibilityState !== 'visible') {
    navigator.serviceWorker?.ready.then((reg) => reg.showNotification(r.title, { body: r.body, tag: 'holdtemp-' + n.event, icon: 'icons/icon-192.png', badge: 'icons/icon-192.png' }))
      .catch(() => new Notification(r.title, { body: r.body }));
  }
}

if ('serviceWorker' in navigator) {
  navigator.serviceWorker.register('sw.js').catch(() => {});
}

boot().catch((e) => { console.error(e); toast(errorText(e), 'error'); });
