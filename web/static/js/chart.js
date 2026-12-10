// SPDX-License-Identifier: AGPL-3.0-or-later
// Temperature charts drawn as SVG: a sparkline for unit cards, a detail
// chart (min–max band and average with a crosshair tooltip) and the cooling
// curve. One series each, so no legend; limits are labelled directly.

import { svg, h, clear } from './lib.js';
import { fmtTemp, fmtClock, fmtDate, fmtDateTime, fromC, prefs, t, localTicks } from './i18n.js';

const tsOf = (p) => new Date(p.t).getTime();

function extent(values, pad) {
  let lo = Infinity, hi = -Infinity;
  for (const v of values) if (Number.isFinite(v)) { lo = Math.min(lo, v); hi = Math.max(hi, v); }
  if (!Number.isFinite(lo)) { lo = 0; hi = 10; }
  if (hi - lo < pad * 2) { const mid = (hi + lo) / 2; lo = mid - pad; hi = mid + pad; }
  const span = hi - lo;
  return [lo - span * 0.08, hi + span * 0.08];
}

// Nice ticks in the display unit, returned in °C.
function ticks(loC, hiC, count) {
  const u = prefs.unit();
  const lo = fromC(loC, u), hi = fromC(hiC, u);
  const raw = (hi - lo) / count;
  const mag = 10 ** Math.floor(Math.log10(raw));
  const step = [1, 2, 2.5, 5, 10].map((m) => m * mag).find((s) => s >= raw) || raw;
  const out = [];
  for (let v = Math.ceil(lo / step) * step; v <= hi + 1e-9; v += step) out.push(u === 'F' ? (v - 32) * 5 / 9 : v);
  return out;
}

function limitBands(lo, hi, minC, maxC) {
  const bands = [];
  if (maxC != null && maxC < hi) bands.push([Math.max(maxC, lo), hi, maxC]);
  if (minC != null && minC > lo) bands.push([lo, Math.min(minC, hi), minC]);
  return bands;
}

// ---------- sparkline ----------

export function sparkline(points, { minC, maxC, width = 280, height = 56 } = {}) {
  const el = svg('svg', { class: 'spark', viewBox: `0 0 ${width} ${height}`, preserveAspectRatio: 'none', role: 'img', 'aria-hidden': 'true' });
  if (!points || points.length < 2) return el;
  const xs = points.map(tsOf);
  const vals = points.map((p) => p.avg);
  const limits = [minC, maxC].filter((v) => v != null);
  const [lo, hi] = extent([...vals, ...points.map((p) => p.max), ...points.map((p) => p.min), ...limits.filter((l) => Math.abs(l - vals[vals.length - 1]) < 8)], 0.6);
  const x = (v) => ((v - xs[0]) / (xs[xs.length - 1] - xs[0] || 1)) * width;
  const y = (v) => height - 2 - ((v - lo) / (hi - lo)) * (height - 4);
  for (const [a, b] of limitBands(lo, hi, minC, maxC)) {
    el.append(svg('rect', { class: 'spark-zone', x: 0, width, y: y(b), height: Math.max(0, y(a) - y(b)) }));
  }
  for (const l of limits) if (l > lo && l < hi) el.append(svg('line', { class: 'spark-limit', x1: 0, x2: width, y1: y(l), y2: y(l) }));
  const d = points.map((p, i) => (i ? 'L' : 'M') + x(xs[i]).toFixed(1) + ' ' + y(p.avg).toFixed(1)).join('');
  el.append(svg('path', { class: 'spark-line', d, 'vector-effect': 'non-scaling-stroke' }));
  return el;
}

// ---------- detail chart ----------

export function detailChart(points, { minC, maxC, height = 260, rangeLabel = '' } = {}) {
  const wrap = h('div.chart', { tabindex: '0', role: 'img', 'aria-label': t('chart.title', { range: rangeLabel }) });
  const tip = h('div.tip', { hidden: true });
  const draw = () => {
    const width = Math.max(280, wrap.clientWidth || 640);
    const m = { l: 48, r: 14, t: 12, b: 26 };
    const W = width - m.l - m.r, H = height - m.t - m.b;
    const s = svg('svg', { viewBox: `0 0 ${width} ${height}`, width, height });
    if (!points.length) { clear(wrap, s, tip); return; }
    const xs = points.map(tsOf);
    const x0 = xs[0], x1 = xs[xs.length - 1] || x0 + 1;
    const limits = [minC, maxC].filter((v) => v != null);
    const [lo, hi] = extent([...points.map((p) => p.min), ...points.map((p) => p.max), ...limits], 0.8);
    const x = (v) => m.l + ((v - x0) / (x1 - x0 || 1)) * W;
    const y = (v) => m.t + H - ((v - lo) / (hi - lo)) * H;
    for (const tk of ticks(lo, hi, 5)) {
      s.append(svg('line', { class: 'grid', x1: m.l, x2: m.l + W, y1: y(tk), y2: y(tk) }),
        svg('text', { class: 'axis-label', x: m.l - 6, y: y(tk) + 4, 'text-anchor': 'end' }, fmtTemp(tk, { digits: 0, suffix: false })));
    }
    const span = x1 - x0;
    const step = span > 3 * 86400000 ? 86400000 : span > 12 * 3600000 ? 4 * 3600000 : 3600000;
    for (const tk of localTicks(x0, x1, step)) {
      s.append(svg('text', { class: 'axis-label', x: x(tk), y: height - 6, 'text-anchor': 'middle' },
        step >= 86400000 ? fmtDate(tk) : fmtClock(tk)));
    }
    s.append(svg('line', { class: 'axis', x1: m.l, x2: m.l + W, y1: m.t + H, y2: m.t + H }));
    for (const [a, b] of limitBands(lo, hi, minC, maxC)) {
      s.append(svg('rect', { class: 'zone', x: m.l, width: W, y: y(b), height: Math.max(0, y(a) - y(b)) }));
    }
    for (const l of limits) {
      s.append(svg('line', { class: 'limit', x1: m.l, x2: m.l + W, y1: y(l), y2: y(l) }),
        svg('text', { class: 'limit-label', x: m.l + W - 4, y: y(l) - 5, 'text-anchor': 'end' }, t('chart.limit', { temp: fmtTemp(l) })));
    }
    const band = points.map((p, i) => (i ? 'L' : 'M') + x(xs[i]) + ' ' + y(p.max)).join('') +
      points.slice().reverse().map((p, i) => 'L' + x(xs[xs.length - 1 - i]) + ' ' + y(p.min)).join('') + 'Z';
    s.append(svg('path', { class: 'band', d: band }));
    s.append(svg('path', { class: 'line', d: points.map((p, i) => (i ? 'L' : 'M') + x(xs[i]).toFixed(1) + ' ' + y(p.avg).toFixed(1)).join('') }));
    const cross = svg('line', { class: 'crosshair', y1: m.t, y2: m.t + H, visibility: 'hidden' });
    const dot = svg('circle', { class: 'cross-dot', r: 4.5, visibility: 'hidden' });
    s.append(cross, dot);
    clear(wrap, s, tip);

    let idx = -1;
    const show = (i) => {
      idx = Math.max(0, Math.min(points.length - 1, i));
      const p = points[idx], px = x(xs[idx]);
      cross.setAttribute('x1', px); cross.setAttribute('x2', px); cross.setAttribute('visibility', 'visible');
      dot.setAttribute('cx', px); dot.setAttribute('cy', y(p.avg)); dot.setAttribute('visibility', 'visible');
      clear(tip,
        h('strong', fmtTemp(p.avg)),
        h('span.muted', ' ' + t('chart.avg')),
        h('div.muted', t('chart.low') + ' ' + fmtTemp(p.min) + ' · ' + t('chart.high') + ' ' + fmtTemp(p.max)),
        h('div.muted', fmtDateTime(xs[idx])));
      tip.hidden = false;
      const left = Math.min(Math.max(px + 12, 0), width - 170);
      tip.style.left = left + 'px';
      tip.style.top = Math.max(0, y(p.avg) - 70) + 'px';
    };
    const hide = () => { cross.setAttribute('visibility', 'hidden'); dot.setAttribute('visibility', 'hidden'); tip.hidden = true; };
    s.addEventListener('pointermove', (e) => {
      const r = s.getBoundingClientRect();
      const tx = x0 + ((e.clientX - r.left) * (width / r.width) - m.l) / W * (x1 - x0);
      let best = 0;
      for (let i = 1; i < xs.length; i++) if (Math.abs(xs[i] - tx) < Math.abs(xs[best] - tx)) best = i;
      show(best);
    });
    s.addEventListener('pointerleave', hide);
    wrap.onkeydown = (e) => {
      if (e.key === 'ArrowLeft') show(idx < 0 ? points.length - 1 : idx - 1);
      else if (e.key === 'ArrowRight') show(idx + 1);
      else if (e.key === 'Escape') hide();
      else return;
      e.preventDefault();
    };
    wrap.onblur = hide;
  };
  requestAnimationFrame(draw);
  const ro = new ResizeObserver(() => draw());
  ro.observe(wrap);
  return wrap;
}

// ---------- cooling curve ----------

export function coolingChart(batch, points, { height = 220, now = Date.now() } = {}) {
  const wrap = h('div.chart.cooling-chart', { tabindex: '0', role: 'img', 'aria-label': t('cooling.chart') });
  const tip = h('div.tip', { hidden: true });
  const draw = () => {
    const width = Math.max(280, wrap.clientWidth || 600);
    const m = { l: 44, r: 12, t: 12, b: 24 };
    const W = width - m.l - m.r, H = height - m.t - m.b;
    const start = new Date(batch.started_at).getTime();
    const end = start + Math.max(...batch.stages.map((st) => st.within_s)) * 1000;
    const xs = points.map((p) => new Date(p.ts).getTime());
    const temps = points.map((p) => p.temp_c);
    const targets = batch.stages.map((st) => st.target_c);
    const [lo, hi] = extent([...temps, ...targets, 0], 2);
    const x = (v) => m.l + ((Math.min(Math.max(v, start), end) - start) / (end - start)) * W;
    const y = (v) => m.t + H - ((v - lo) / (hi - lo)) * H;
    const s = svg('svg', { viewBox: `0 0 ${width} ${height}`, width, height });
    for (const tk of ticks(lo, hi, 4)) {
      s.append(svg('line', { class: 'grid', x1: m.l, x2: m.l + W, y1: y(tk), y2: y(tk) }),
        svg('text', { class: 'axis-label', x: m.l - 6, y: y(tk) + 4, 'text-anchor': 'end' }, fmtTemp(tk, { digits: 0, suffix: false })));
    }
    for (let hr = 0; hr <= (end - start) / 3600000; hr++) {
      s.append(svg('text', { class: 'axis-label', x: x(start + hr * 3600000), y: height - 6, 'text-anchor': 'middle' }, hr + 'h'));
    }
    s.append(svg('line', { class: 'axis', x1: m.l, x2: m.l + W, y1: m.t + H, y2: m.t + H }));
    batch.stages.forEach((st) => {
      const dx = x(start + st.within_s * 1000);
      s.append(svg('line', { class: 'deadline' + (st.met_at ? ' met' : ''), x1: dx, x2: dx, y1: m.t, y2: m.t + H }),
        svg('line', { class: 'target', x1: m.l, x2: dx, y1: y(st.target_c), y2: y(st.target_c) }),
        svg('text', { class: 'limit-label', x: dx - 4, y: y(st.target_c) - 5, 'text-anchor': 'end' }, fmtTemp(st.target_c, { digits: 0 }) + ' · ' + (st.within_s / 3600) + 'h'));
    });
    if (batch.status === 'active' && now < end) {
      s.append(svg('line', { class: 'now', x1: x(now), x2: x(now), y1: m.t, y2: m.t + H }));
    }
    if (points.length) {
      s.append(svg('path', { class: 'line', d: points.map((p, i) => (i ? 'L' : 'M') + x(xs[i]).toFixed(1) + ' ' + y(p.temp_c).toFixed(1)).join('') }));
      points.forEach((p, i) => {
        const c = svg('circle', { class: 'pt', cx: x(xs[i]), cy: y(p.temp_c), r: 4.5 });
        const hit = svg('circle', { class: 'hit', cx: x(xs[i]), cy: y(p.temp_c), r: 14 });
        const showTip = () => {
          clear(tip, h('strong', fmtTemp(p.temp_c)), h('div.muted', fmtClock(p.ts) + (p.staff ? ' · ' + p.staff : '')));
          tip.hidden = false;
          tip.style.left = Math.min(x(xs[i]) + 10, width - 150) + 'px';
          tip.style.top = Math.max(0, y(p.temp_c) - 54) + 'px';
        };
        hit.addEventListener('pointerenter', showTip);
        hit.addEventListener('pointerleave', () => { tip.hidden = true; });
        s.append(c, hit);
      });
    }
    clear(wrap, s, tip);
  };
  requestAnimationFrame(draw);
  const ro = new ResizeObserver(() => draw());
  ro.observe(wrap);
  return wrap;
}
