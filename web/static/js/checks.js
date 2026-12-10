// SPDX-License-Identifier: AGPL-3.0-or-later
// "Checks": pick what you probed, tap the temperature, save. The hub stamps
// the time, so entries can't be backdated.

import { h, clear, icon, state, on, api, refresh, toast, keypad, staff, staffPicker, limitText, judge, errorText } from './lib.js';
import { t, fmtTemp, fmtClock, LIMITS, actionLabel } from './i18n.js';

const KIND_LIMITS = {
  hot_hold: [LIMITS.hot, null],
  cold_hold: [null, LIMITS.cold],
  reheat: [LIMITS.reheat, null],
  receiving: [null, LIMITS.cold],
  other: [null, null],
};
const ACTIONS = {
  hot_hold: ['reheat', 'discard', 'time_control'],
  cold_hold: ['moved', 'thermostat', 'ice_bath', 'discard', 'service'],
  reheat: ['reheat', 'discard'],
  receiving: ['rejected', 'discard'],
  other: ['reheat', 'moved', 'discard'],
};
const UNIT_KIND = { hot_holding: 'hot_hold', cooler: 'cold_hold', freezer: 'cold_hold' };

export function checksView(root, params = []) {
  let target = null; // {unit} or {kind}
  if (params[0] === 'unit') {
    const u = state.units.find((x) => String(x.id) === params[1]);
    if (u) target = { unit: u };
  }
  const form = h('section.panel.check-form');
  const list = h('section.panel.check-list');
  clear(root, h('div.two-col', form, list));

  const renderPicker = () => {
    const manual = state.units.filter((u) => !u.sensor_id || u.check_every_s);
    const sensed = state.units.filter((u) => u.sensor_id && !u.check_every_s);
    clear(form,
      h('h2', t('checks.what')),
      manual.length ? [h('h3.sub', t('checks.units')), h('div.tiles', manual.map(unitTile))] : null,
      h('h3.sub', t('checks.food')),
      h('div.tiles', Object.keys(KIND_LIMITS).map((k) => h('button.tile', { type: 'button', onclick: () => { target = { kind: k }; renderForm(); } },
        h('strong', t('check.' + k)), h('span.muted', limitText(...KIND_LIMITS[k]))))),
      sensed.length ? [h('h3.sub', t('kind.cooler')), h('div.tiles.small', sensed.map(unitTile))] : null);
  };
  const unitTile = (u) => h('button.tile' + (u.state === 'due' ? '.due' : ''), { type: 'button', onclick: () => { target = { unit: u }; renderForm(); } },
    h('strong', u.name), h('span.muted', limitText(u.min_c, u.max_c)), u.state === 'due' ? h('span.pill.state-due', icon('due'), t('state.due')) : null);

  const renderForm = () => {
    const u = target.unit;
    const kind = u ? (UNIT_KIND[u.kind] || 'other') : target.kind;
    const [minC, maxC] = u ? [u.min_c, u.max_c] : KIND_LIMITS[kind];
    let action = '';
    let ok = null;
    const item = h('input.input.big', { placeholder: t('checks.itemPh'), maxlength: 80, value: u ? u.name : '', 'aria-label': t('checks.item'), autocomplete: 'off' });
    const actionBox = h('div.field.action-box', { hidden: true });
    const otherAction = h('input.input', { placeholder: '…', maxlength: 200, oninput: () => { action = otherAction.value.trim(); renderActions(); } });
    const renderActions = () => clear(actionBox,
      h('span.label', t('checks.action')),
      h('div.chips', ACTIONS[kind].map((k) => h('button.chip' + (k === action ? '.on' : ''), { type: 'button', onclick: () => { action = k; otherAction.value = ''; renderActions(); } }, t('action.' + k)))),
      otherAction);
    renderActions();
    const kp = keypad({
      limits: (c) => {
        if (minC == null && maxC == null) return { ok: true, text: t('checks.noLimit') };
        const pass = judge(c, minC, maxC);
        return { ok: pass, text: pass ? t('checks.ok') + ' · ' + t('checks.needs', { limit: limitText(minC, maxC) }) : t('checks.fail', { limit: limitText(minC, maxC) }) };
      },
      onChange: (c) => {
        ok = c == null ? null : judge(c, minC, maxC);
        actionBox.hidden = ok !== false;
      },
    });
    const err = h('p.form-error', { role: 'alert' });
    const save = h('button.btn.primary.huge', { type: 'button' }, icon('ok'), t('checks.save'));
    save.onclick = async () => {
      err.textContent = '';
      const c = kp.valueC();
      if (c == null) { err.textContent = t('checks.needTemp'); return; }
      if (!u && !item.value.trim()) { err.textContent = t('checks.needItem'); item.focus(); return; }
      if (!staff()) { err.textContent = t('checks.needStaff'); return; }
      if (ok === false && !action) { err.textContent = t('checks.actionRequired'); return; }
      save.disabled = true;
      try {
        const res = await api('POST', 'checks', { unit_id: u ? u.id : null, kind: u ? '' : kind, item: item.value.trim(), temp_c: c, staff: staff(), action: ok === false ? action : '' });
        toast(t('checks.saved', { item: res.item, temp: fmtTemp(res.temp_c) }), res.ok ? 'ok' : 'warning');
        target = null;
        if (location.hash.startsWith('#/checks/')) history.replaceState(null, '', '#/checks');
        renderPicker();
        refresh('checks', 'units');
      } catch (e) {
        err.textContent = errorText(e);
        save.disabled = false;
      }
    };
    clear(form,
      h('div.form-head',
        h('button.icon-btn', { type: 'button', 'aria-label': t('cancel'), onclick: () => { target = null; renderPicker(); } }, icon('back')),
        h('div', h('h2', u ? u.name : t('check.' + kind)), h('span.muted', t('checks.needs', { limit: limitText(minC, maxC) })))),
      u ? null : h('label.field', h('span.label', t('checks.item')), item),
      kp.el,
      actionBox,
      h('div.field', h('span.label', t('checks.who')), staffPicker()),
      err,
      save);
    setTimeout(() => (u ? kp.el : item).focus(), 50);
  };

  const renderList = () => {
    const cs = state.checks;
    clear(list, h('h2', t('checks.today')),
      cs.length ? h('ul.check-items', cs.map((c) => h('li.check-item' + (c.ok ? '' : '.bad'),
        h('span.ci-temp', icon(c.ok ? 'ok' : 'alarm'), fmtTemp(c.temp_c)),
        h('span.ci-main', h('strong', c.item), h('span.muted', t('check.' + c.kind) + (c.action ? ' · ' + actionLabel(c.action) : ''))),
        h('span.ci-meta', fmtClock(c.ts), h('br'), c.staff || '—'))))
        : h('p.muted', t('checks.none')));
  };

  if (target) renderForm(); else renderPicker();
  renderList();
  refresh('checks');
  const offs = [on('checks', renderList), on('units', () => { if (!target) renderPicker(); })];
  return () => offs.forEach((f) => f());
}
