// SPDX-License-Identifier: AGPL-3.0-or-later
// "Cooling": the wizard that times a pot through the Food Code's two
// stages (135→70 °F in 2 h, →41 °F within 6 h) and nudges the shift.

import { h, clear, icon, state, on, api, refresh, toast, dialog, confirmDialog, keypad, staff, staffPicker, errorText } from './lib.js';
import { t, fmtTemp, fmtClock, fmtDur, fmtDate, fmtAgo, LIMITS, actionLabel } from './i18n.js';
import { coolingChart } from './chart.js';

export function coolingView(root) {
  const head = h('div.view-head', h('h2', t('cooling.title')),
    h('button.btn.primary.big', { type: 'button', onclick: startWizard }, icon('plus'), t('cooling.start')));
  const active = h('section.batches');
  const recent = h('section.panel');
  clear(root, head, active, h('h3.sub', t('cooling.recent')), recent);
  const details = new Map();

  const renderActive = async () => {
    const bs = state.cooling.active;
    if (!bs.length) { clear(active, h('div.empty', icon('cooling'), h('p', t('cooling.none')))); return; }
    const cards = await Promise.all(bs.map(async (b) => {
      let pts = details.get(b.id + ':' + (b.last_temp_at || ''));
      if (!pts) {
        try { pts = (await api('GET', 'cooling/' + b.id)).points; } catch { pts = []; }
        details.set(b.id + ':' + (b.last_temp_at || ''), pts);
      }
      return batchCard(b, pts);
    }));
    clear(active, cards);
  };
  const renderRecent = () => {
    const rs = state.cooling.recent;
    clear(recent, rs.length ? h('ul.batch-list', rs.map((b) => h('li.batch-row.' + b.status,
      h('span.pill.status-' + b.status, icon(b.status === 'passed' ? 'ok' : 'alarm'), t('status.' + b.status)),
      h('strong', b.item),
      h('span.muted', fmtDate(b.started_at) + ' ' + fmtClock(b.started_at)),
      b.status === 'passed' && b.ended_at ? h('span', t('cooling.passed', { target: fmtTemp(LIMITS.cold, { digits: 0 }), dur: fmtDur(new Date(b.ended_at) - new Date(b.started_at)) })) : null,
      b.status === 'failed' && !b.action ? resolveButtons(b) : b.action ? h('span.muted', actionLabel(b.action)) : null))) : h('p.muted', t('detail.none')));
  };

  renderActive(); renderRecent();
  refresh('cooling');
  const offs = [on('cooling', () => { renderActive(); renderRecent(); })];
  const tick = setInterval(renderActive, 30000);
  return () => { offs.forEach((f) => f()); clearInterval(tick); };
}

function batchCard(b, pts) {
  const now = Date.now();
  const stages = b.stages.map((s) => {
    const deadline = new Date(s.deadline).getTime();
    const met = s.met_at;
    const missed = !met && (b.status === 'failed' && b.fail_stage === s.n);
    const left = deadline - now;
    const total = s.within_s * 1000;
    const pct = Math.min(100, Math.max(0, ((now - new Date(b.started_at)) / total) * 100));
    return h('div.stage' + (met ? '.met' : missed ? '.missed' : left < 30 * 60000 ? '.soon' : ''),
      h('div.stage-top',
        h('strong', t('cooling.stage', { n: b.stages.length === 1 ? 1 : s.n })),
        h('span', t('cooling.reach', { target: fmtTemp(s.target_c, { digits: 0 }), time: fmtClock(s.deadline) })),
        h('span.stage-state', met ? [icon('ok'), t('cooling.met', { time: fmtClock(met) })] : missed ? [icon('alarm'), t('cooling.missed')] : t('cooling.left', { dur: fmtDur(left) }))),
      h('div.bar', { role: 'progressbar', 'aria-valuemin': '0', 'aria-valuemax': '100', 'aria-valuenow': String(Math.round(met ? 100 : pct)) },
        h('span', { style: { width: (met ? 100 : pct) + '%' } })));
  });
  return h('article.batch-card',
    h('header.batch-head',
      h('div', h('h3', b.item), h('span.muted', t('profile.' + b.profile) + ' · ' + t('cooling.started', { time: fmtClock(b.started_at), temp: fmtTemp(b.start_temp_c), who: b.staff || '—' }))),
      h('div.batch-temp', h('span.temp', fmtTemp(b.last_temp_c)), b.last_temp_at ? h('span.muted', fmtAgo(b.last_temp_at)) : null)),
    stages,
    coolingChart(b, pts),
    h('div.row',
      h('button.btn.primary.big', { type: 'button', onclick: () => logTemp(b) }, icon('thermo'), t('cooling.log')),
      h('button.btn.ghost', {
        type: 'button',
        onclick: async () => {
          if (!(await confirmDialog(t('cooling.confirmStop', { item: b.item }), t('cooling.stop')))) return;
          resolve(b, 'discard');
        },
      }, t('cooling.stop'))));
}

function resolveButtons(b) {
  const out = h('span.row');
  out.append(h('span.muted', b.fail_stage === 1 ? t('cooling.failed1', { reheat: fmtTemp(LIMITS.reheat, { digits: 0 }) }) : t('cooling.failed2')));
  if (b.fail_stage === 1) out.append(h('button.btn.small', { type: 'button', onclick: () => resolve(b, 'reheat_restart') }, t('cooling.reheat')));
  out.append(h('button.btn.small.danger', { type: 'button', onclick: () => resolve(b, 'discard') }, t('cooling.discard')));
  return out;
}

async function resolve(b, action) {
  if (!staff()) { toast(t('checks.needStaff'), 'error'); location.hash = '#/'; return; }
  try {
    const res = await api('POST', `cooling/${b.id}/resolve`, { action, staff: staff() });
    if (res.restarted) toast(t('cooling.restarted'), 'ok');
    refresh('cooling', 'alerts');
  } catch (e) { toast(errorText(e), 'error'); }
}

function logTemp(b) {
  const target = b.target_c ?? LIMITS.cold;
  const kp = keypad({ limits: (c) => ({ ok: c <= target, text: t('cooling.reach', { target: fmtTemp(target, { digits: 0 }), time: fmtClock(b.deadline) }) }) });
  const err = h('p.form-error');
  const dlg = dialog(b.item + ' · ' + t('cooling.log'), [
    kp.el,
    h('div.field', h('span.label', t('checks.who')), staffPicker()),
    err,
    h('button.btn.primary.huge', {
      type: 'button',
      onclick: async () => {
        const c = kp.valueC();
        if (c == null) { err.textContent = t('checks.needTemp'); return; }
        if (!staff()) { err.textContent = t('checks.needStaff'); return; }
        try {
          await api('POST', `cooling/${b.id}/temps`, { temp_c: c, staff: staff() });
          dlg.close();
          toast(t('cooling.logged', { temp: fmtTemp(c) }), 'ok');
          refresh('cooling');
        } catch (e) { err.textContent = errorText(e); }
      },
    }, icon('ok'), t('save')),
  ]);
  setTimeout(() => kp.el.focus(), 50);
}

function startWizard() {
  let profile = 'cooked';
  const item = h('input.input.big', { placeholder: t('cooling.itemPh'), maxlength: 80, 'aria-label': t('cooling.item'), list: 'cool-items' });
  const recentItems = [...new Set(state.cooling.recent.concat(state.cooling.active).map((b) => b.item))].slice(0, 12);
  const datalist = h('datalist#cool-items', recentItems.map((n) => h('option', { value: n })));
  const quick = h('div.chips', recentItems.slice(0, 6).map((n) => h('button.chip', { type: 'button', onclick: () => { item.value = n; } }, n)));
  const profiles = h('div.choice');
  const hints = { hot: fmtTemp(LIMITS.hot, { digits: 0 }), mid: fmtTemp(LIMITS.stage1, { digits: 0 }), cold: fmtTemp(LIMITS.cold, { digits: 0 }) };
  const renderProfiles = () => clear(profiles, ['cooked', 'ambient'].map((p) => h('button.choice-btn' + (p === profile ? '.on' : ''), {
    type: 'button', 'aria-pressed': String(p === profile), onclick: () => { profile = p; renderProfiles(); },
  }, h('strong', t('profile.' + p)), h('span.muted', t('profile.' + p + 'Hint', hints)))));
  renderProfiles();
  const probes = state.sensors.filter((s) => !s.unit_id && !s.ignored && Date.now() - new Date(s.last_seen) < 10 * 60000);
  const probe = h('select.input', h('option', { value: '' }, t('cooling.noProbe')),
    probes.map((s) => h('option', { value: s.id }, (s.label || s.model || s.id) + ' · ' + fmtTemp(s.last_temp_c))));
  const kp = keypad();
  const err = h('p.form-error');
  const dlg = dialog(t('cooling.start'), [
    h('label.field', h('span.label', t('cooling.item')), item, datalist, recentItems.length ? quick : null),
    h('div.field', h('span.label', t('cooling.profile')), profiles),
    probes.length ? h('label.field', h('span.label', t('cooling.probe')), probe) : null,
    h('div.field', h('span.label', t('cooling.startTemp')), kp.el),
    h('div.field', h('span.label', t('checks.who')), staffPicker()),
    err,
    h('button.btn.primary.huge', {
      type: 'button',
      onclick: async () => {
        const c = kp.valueC();
        if (!item.value.trim()) { err.textContent = t('cooling.needItem'); item.focus(); return; }
        if (c == null && !probe.value) { err.textContent = t('checks.needTemp'); return; }
        const first = profile === 'cooked' ? LIMITS.stage1 : LIMITS.cold;
        if (c != null && c <= first) { err.textContent = t('cooling.tooCold', { target: fmtTemp(first, { digits: 0 }) }); return; }
        if (!staff()) { err.textContent = t('checks.needStaff'); return; }
        try {
          await api('POST', 'cooling', { item: item.value.trim(), profile, temp_c: c, sensor_id: probe.value, staff: staff() });
          dlg.close();
          refresh('cooling');
        } catch (e) { err.textContent = errorText(e); }
      },
    }, icon('pending'), t('cooling.go')),
  ], { wide: true });
  setTimeout(() => item.focus(), 50);
}
