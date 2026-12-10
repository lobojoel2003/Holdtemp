// SPDX-License-Identifier: AGPL-3.0-or-later
// "Logs": the one-button inspection report, CSV exports and alarm history.

import { h, clear, icon, state, api, errorText } from './lib.js';
import { t, prefs, LANGS, kitchenDate, fmtDateTime, fmtDur, fmtTemp, alertTitle, actionLabel } from './i18n.js';
import { unitName } from './now.js';

export function logsView(root) {
  let range = '7';
  let lang = (state.settings && state.settings.language) || prefs.lang();
  const from = h('input.input', { type: 'date', value: kitchenDate(-6), 'aria-label': t('logs.from') });
  const to = h('input.input', { type: 'date', value: kitchenDate(0), 'aria-label': t('logs.to') });
  const custom = h('div.row.custom-range', { hidden: true }, h('label', t('logs.from'), from), h('label', t('logs.to'), to));
  const presets = h('div.seg');
  const history = h('div');
  const dates = () => {
    switch (range) {
      case 'today': return [kitchenDate(0), kitchenDate(0)];
      case 'yesterday': return [kitchenDate(-1), kitchenDate(-1)];
      case '30': return [kitchenDate(-29), kitchenDate(0)];
      case 'custom': return [from.value, to.value];
      default: return [kitchenDate(-6), kitchenDate(0)];
    }
  };
  const query = () => { const [f, tt] = dates(); return `from=${f}&to=${tt}`; };
  const renderPresets = () => {
    clear(presets, ['today', 'yesterday', '7', '30', 'custom'].map((r) => h('button.seg-btn' + (r === range ? '.on' : ''), {
      type: 'button', 'aria-pressed': String(r === range), onclick: () => { range = r; renderPresets(); loadHistory(); },
    }, t('range.' + r))));
    custom.hidden = range !== 'custom';
  };
  const langSel = h('select.input', { 'aria-label': t('logs.lang'), onchange: (e) => { lang = e.target.value; } },
    LANGS.map(([code, name]) => h('option', { value: code, selected: code === lang }, name)));
  const loadHistory = async () => {
    try {
      const as = await api('GET', 'alerts?' + query());
      clear(history, as.length ? h('ul.alarm-history', as.map((a) => h('li',
        h('strong', alertTitle(a, a.unit_id ? unitName(a.unit_id) : a.detail, a.detail)),
        h('span.muted', fmtDateTime(a.started_at) + ' – ' + (a.resolved_at ? fmtDateTime(a.resolved_at) + ' (' + fmtDur(new Date(a.resolved_at) - new Date(a.started_at)) + ')' : t('logs.ongoing'))),
        a.peak_c != null && a.kind !== 'battery' ? h('span', t('alert.peak', { temp: fmtTemp(a.peak_c) })) : null,
        a.action || a.acked_by || a.note ? h('span', [actionLabel(a.action), a.note, a.acked_by].filter(Boolean).join(' · ')) : null))) : h('p.muted', t('logs.noAlerts')));
    } catch (e) { clear(history, h('p.form-error', errorText(e))); }
  };
  from.onchange = to.onchange = loadHistory;
  renderPresets();
  const openReport = () => window.open(`report?${query()}&lang=${lang}&unit=${prefs.unit()}`, '_blank', 'noopener');
  clear(root,
    h('section.panel.report-panel',
      h('div.report-icon', icon('print')),
      h('div',
        h('h2', t('logs.title')),
        h('p.muted', t('logs.hint')),
        h('div.field', h('span.label', t('logs.range')), presets, custom),
        h('label.field.inline', h('span.label', t('logs.lang')), langSel),
        h('button.btn.primary.huge', { type: 'button', onclick: openReport }, icon('print'), t('logs.print')))),
    h('section.panel',
      h('h3', t('logs.csv')),
      h('div.row.wrap', ['readings', 'checks', 'cooling', 'alerts'].map((k) => h('button.btn', {
        type: 'button', onclick: () => { location.href = `api/v1/export/${k}.csv?${query()}`; },
      }, icon('download'), t('logs.' + k))))),
    h('section.panel', h('h3', t('logs.alarmHistory')), history));
  loadHistory();
  return () => {};
}
