// psts draws the page from its data D (site.json), inlined or fetched.
function psts(D) {
const NS = 'http://www.w3.org/2000/svg';
const $ = id => document.getElementById(id);
const esc = s => String(s).replace(/[&<>"']/g, c => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'}[c]));
const num = v => v >= 100 ? Math.round(v).toLocaleString('en') : (Math.round(v * 10) / 10).toString();
const tok = v => v >= 1e6 ? num(v / 1e6) + 'M' : v >= 1e3 ? num(v / 1e3) + 'k' : num(v);
const money = v => v >= 100 ? '$' + Math.round(v) : '$' + v.toFixed(2);
const mins = h => num(h * 60) + ' min';
const mean = xs => xs.length ? xs.reduce((a, b) => a + b, 0) / xs.length : null;
const langs = Object.fromEntries((D.langs || []).map(l => [l.key, l]));
const slot = k => Math.min((langs[k] || {slot: 4}).slot, 4);
const langName = k => (langs[k] || {name: k}).name;
const modelName = m => {
  if (!m) return 'model unknown';
  const x = /^claude-([a-z]+)-(\d+)(?:-(\d+))?$/.exec(m);
  if (x) return x[1][0].toUpperCase() + x[1].slice(1) + ' ' + x[2] + (x[3] ? '.' + x[3] : '');
  const g = /^gpt-([\d.]+)(?:-([a-z]+))?$/.exec(m);
  return g ? 'GPT-' + g[1] + (g[2] ? ' ' + g[2][0].toUpperCase() + g[2].slice(1) : '') : m;
};
const harnessName = h => h === 'claude-code' ? 'Claude Code' : h;
const runDate = r => new Date(r.started).toLocaleString('en-GB', {day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit', timeZone: 'UTC'});
const GLYPH = {first: '✓', slow: '⏱', failed: '✕', none: ''};
const STATUS = {first: 'passed on the first try', fixed: 'passed after fix rounds', slow: 'tests pass, too slow under load', failed: 'tests still failing', none: 'not reached'};
const pct = v => num(v) + '%';
const METRICS = {
  cum: {fmt: tok, axis: tok, note: 'Tokens through the meter so far, every release and fix round: input, output and cache tokens.'},
  c: {fmt: money, axis: v => '$' + num(v), note: 'Dollars per release at list price, fix rounds included.'},
  t: {fmt: tok, axis: tok, note: 'Tokens through the meter for the release, fix rounds included.'},
  m: {fmt: v => num(v) + ' min', axis: v => num(v) + ' min', phase: 'agent', note: 'Minutes the agent worked on each release, fix rounds included. Mostly waiting on the model.'},
  ca: {fmt: v => num(v) + ' min', axis: v => num(v) + ' min', phase: 'agent', note: 'Agent phase, CPU time: processor minutes in the agent\'s container, i.e. the harness plus every build, test and curl the agent ran itself while working.'},
  b: {fmt: v => num(v) + ' s', axis: v => num(v) + ' s', phase: 'build', note: 'Seconds the graded build took after the agent finished, fix rounds included: the wait before the tests can run.'},
  cb: {fmt: v => num(v) + ' s', axis: v => num(v) + ' s', phase: 'build', note: 'Processor seconds that graded build used. Above its build time when the compiler works on several cores.'},
  cs: {fmt: v => num(v) + ' min', axis: v => num(v) + ' min', phase: 'test', note: 'Test phase, CPU time: processor minutes the service and its database used under the hidden tests and the load test.'},
  cl: {fmt: v => num(v) + ' s', axis: v => num(v) + ' s', note: 'Processor seconds the service and its database used during the load test, which sends the same requests at the same rate in every run. Lower is a leaner service.'},
  loc: {fmt: v => Math.round(v).toLocaleString('en') + ' lines', axis: tok, note: 'Source lines that are not blank or only a comment, the agent\'s own tests included.'},
  ch: {fmt: v => Math.round(v).toLocaleString('en') + ' lines', axis: tok, note: 'Lines added plus removed since the release before.'},
  mem: {fmt: v => num(v) + ' MiB', axis: v => num(v)},
  p99: {fmt: v => num(v) + ' ms', axis: v => num(v) + ' ms', note: 'Slowest 1% of responses under the load test, in milliseconds.'},
};
const runs = (D.runs || []).map(r => {
  let sum = 0;
  r.cum = r.cells.map(c => c.s === 'none' ? null : (sum += c.t));
  return r;
});
const tracks = D.tracks || [];
const S = {track: tracks.length ? tracks[0].key : '', model: '', hv: '', lang: '', metric: 'cum', order: 'cost', group: 'lang'};

// filters
function fill(sel, opts, value) {
  sel.innerHTML = opts.map(([v, l]) => `<option value="${esc(v)}"${v === value ? ' selected' : ''}>${esc(l)}</option>`).join('');
}
function uniq(xs) { return [...new Set(xs)]; }
function syncFilters() {
  const inTrack = runs.filter(r => r.track === S.track);
  fill($('f-track'), tracks.map(t => [t.key, `${t.versions[0]} → ${t.versions[t.versions.length - 1]} · ${t.label}`]), S.track);
  $('f-track').closest('label').hidden = tracks.length < 2; // one story: nothing to pick
  const models = uniq(inTrack.map(r => r.model)).sort();
  const hvs = uniq(inTrack.map(r => r.harness + ' ' + r.hv)).sort();
  const ls = (D.langs || []).filter(l => inTrack.some(r => r.lang === l.key));
  if (!models.includes(S.model)) S.model = '';
  if (!hvs.includes(S.hv)) S.hv = '';
  if (!ls.some(l => l.key === S.lang)) S.lang = '';
  fill($('f-model'), [['', `All models (${models.length})`], ...models.map(m => [m, modelName(m)])], S.model);
  fill($('f-hv'), [['', `All versions (${hvs.length})`], ...hvs.map(h => [h, harnessName(h.split(' ')[0]) + ' ' + h.split(' ')[1]])], S.hv);
  fill($('f-lang'), [['', `All languages (${ls.length})`], ...ls.map(l => [l.key, l.name])], S.lang);
}
function view() {
  return runs.filter(r => r.track === S.track && (!S.model || r.model === S.model) &&
    (!S.hv || r.harness + ' ' + r.hv === S.hv) && (!S.lang || r.lang === S.lang));
}
function entriesOf(rs) {
  const by = new Map();
  rs.forEach(r => {
    const k = S.group ? 'by|' + S.group + '|' + (S.group === 'harness' ? r.harness + ' ' + r.hv : r[S.group]) : [r.lang, r.model, r.harness, r.hv].join('|');
    if (!by.has(k)) by.set(k, {key: k, runs: []});
    by.get(k).runs.push(r);
  });
  [...by.keys()].sort().forEach((k, i) => {
    const e = by.get(k), same = f => uniq(e.runs.map(r => r[f])).length === 1 ? e.runs[0][f] : '';
    Object.assign(e, {lang: same('lang'), model: same('model'), harness: same('harness'), hv: same('hv')});
    e.sw = e.lang ? slot(e.lang) : i % 5;
  });
  const es = [...by.values()].map(e => {
    const done = e.runs.filter(r => r.complete);
    e.done = done;
    e.passed = mean(done.map(r => r.passed));
    e.streak = mean(done.map(r => r.streak));
    e.cost = mean(done.map(r => r.cost));
    e.tokens = mean(done.map(r => r.tokens));
    e.hours = mean(done.map(r => r.hours));
    e.fix = mean(done.map(r => r.fix));
    e.per = e.passed ? e.cost / e.passed : null;
    return e;
  });
  es.sort((a, b) => (a.passed === null) - (b.passed === null) || (b.passed - a.passed) || (S.order === 'time' ? a.hours - b.hours : a.tokens - b.tokens));
  return es;
}
const modelOf = e => e.model ? modelName(e.model) : uniq(e.runs.map(r => r.model)).length + ' models';
const harnessOf = e => e.hv ? harnessName(e.harness) + ' ' + e.hv : uniq(e.runs.map(r => r.harness + ' ' + r.hv)).length + ' harnesses';
const langOf = e => e.lang ? langName(e.lang) : uniq(e.runs.map(r => r.lang)).length + ' languages';
function title(e) { return S.group === 'model' ? modelOf(e) : S.group === 'harness' ? harnessOf(e) : langOf(e); }
function detail(e) { return [S.group === 'model' ? langOf(e) : modelOf(e), S.group === 'harness' ? langOf(e) : harnessOf(e)].join(' · '); }
function shortLabel(e, es) {
  if (S.group) return title(e);
  const parts = [langName(e.lang)];
  if (uniq(es.map(x => x.model)).length > 1) parts.push(modelName(e.model));
  // the harness by name; its version only where one harness ran in several
  const hs = uniq(es.map(x => x.harness)), many = uniq(es.filter(x => x.harness === e.harness).map(x => x.hv)).length > 1;
  if (hs.length > 1 || many) parts.push(harnessName(e.harness) + (many ? ' ' + e.hv : ''));
  return parts.join(' · ');
}

// svg helpers
function el(tag, attrs, parent) {
  const e = document.createElementNS(NS, tag);
  for (const k in attrs) e.setAttribute(k, attrs[k]);
  if (parent) parent.appendChild(e);
  return e;
}
function niceMax(v) {
  if (!(v > 0)) return 1;
  const p = Math.pow(10, Math.floor(Math.log10(v))), m = v / p;
  return (m <= 1 ? 1 : m <= 2 ? 2 : m <= 2.5 ? 2.5 : m <= 5 ? 5 : 10) * p;
}
// The y axis, linear or log, over the values drawn: y maps a value to a
// pixel row, ticks are the gridline values. Log starts at the power of
// ten under the smallest value above zero.
function yAxis(vals, lg, H, m) {
  const vs = vals.filter(v => v !== null && v !== undefined), hi = Math.max(0, ...vs);
  const span = H - m.t - m.b;
  if (lg) {
    const pos = vs.filter(v => v > 0), lo = pos.length ? Math.pow(10, Math.floor(Math.log10(Math.min(...pos)))) : 1;
    const top = Math.max(niceMax(hi), lo * 10), ticks = [];
    for (let p = lo; p <= top * 1.001; p *= 10) [1, 2, 5].forEach(k => { if (p * k <= top * 1.001) ticks.push(p * k); });
    return {y: v => H - m.b - Math.log10(Math.max(v, lo) / lo) / Math.log10(top / lo) * span, ticks};
  }
  // a change can be negative: then the axis reaches below zero too
  const low = Math.min(0, ...vs), nt = niceTop(hi - low), bot = low < 0 ? -Math.ceil(-low / nt.step - 1e-9) * nt.step : 0;
  const top = Math.max(nt.step, Math.ceil(hi / nt.step - 1e-9) * nt.step), ticks = [];
  for (let v = bot; v <= top + 1e-9; v += nt.step) ticks.push(Math.abs(v) < 1e-9 ? 0 : v);
  return {y: v => H - m.b - (v - bot) / (top - bot) * span, ticks};
}
function markScale(lg) { document.querySelectorAll('#cost-scale button').forEach(b => b.setAttribute('aria-selected', String((b.dataset.scale === 'log') === lg))); }
// a linear axis top just above the data, on a round step
function niceTop(v) { const st = niceMax(v / 4); return {top: Math.ceil(v / st - 1e-9) * st || 1, step: st}; }
function tipAt(box, html, x, y) {
  let tip = box.querySelector('.tip');
  if (!tip) { tip = document.createElement('div'); tip.className = 'tip'; box.appendChild(tip); }
  tip.innerHTML = html; tip.hidden = false;
  const W = box.clientWidth, tw = tip.offsetWidth;
  tip.style.left = Math.max(0, x + 14 + tw > W ? x - 14 - tw : x + 14) + 'px';
  tip.style.top = Math.max(0, y - 10) + 'px';
}
function hideTip(box) { const t = box.querySelector('.tip'); if (t) t.hidden = true; }

// x labels: majors and the last on a narrow chart, never closer than 44px
function xLabels(svg, vers, majors, x, yy, narrow) {
  let prev = -1e9;
  const want = i => !narrow || majors.has(i) || i === vers.length - 1;
  vers.forEach((v, i) => {
    if (!want(i)) return;
    // the last release wins a tie with the one before it
    if (x(i) - prev < 44) { if (i !== vers.length - 1) return; const last = svg.querySelector('text.xl:last-of-type'); if (last) last.remove(); }
    const tx = el('text', {x: x(i), y: yy, 'text-anchor': 'middle', class: 'xl' + (majors.has(i) ? ' lab' : '')}, svg);
    tx.textContent = v; prev = x(i);
  });
}
// the key under a chart: names when the chart is too narrow to label
// line ends, and which dash is which model when dashes are in use
function keys(id, ss, name, val, narrow) {
  const models = uniq(ss.map(s => s.e.model)).sort(), dashed = !S.group && models.length > 1;
  const line = (c, d) => `<svg viewBox="0 0 26 8" aria-hidden="true"><line x1="1" x2="25" y1="4" y2="4" stroke="${c}" stroke-width="2.5" stroke-dasharray="${d}"/></svg>`;
  let h = narrow ? [...ss].sort((a, b) => val(b) - val(a)).map(s => `<li><span class="sw s${s.e.sw}"></span><b>${esc(name(s))}</b>${esc(tok(val(s)))}</li>`).join('') : '';
  if (dashed) h += models.map((m, k) => `<li>${line('var(--muted)', ['', '6 4', '2 3', '10 3 2 3'][k % 4])}${esc(modelName(m))}</li>`).join('');
  $(id).innerHTML = h;
}

// Grouped rows are only comparable when each covers the same setups:
// say which rows lack some, since a missing dear model flatters a row.
function mixNote(es) {
  if (!S.group || es.length < 2) return '';
  const other = S.group === 'lang' ? r => modelName(r.model) + ' · ' + harnessName(r.harness) : S.group === 'model' ? r => langName(r.lang) + ' · ' + harnessName(r.harness) : r => langName(r.lang) + ' · ' + modelName(r.model);
  const sets = es.map(e => new Set(e.runs.map(other))), all = uniq(sets.flatMap(x => [...x]));
  const short = es.map((e, i) => ({e, miss: all.filter(k => !sets[i].has(k))})).filter(o => o.miss.length);
  if (!short.length) return '';
  return ' Not like for like, so no winner is named: ' + short.map(o => `${title(o.e)} has no runs on ${o.miss.join(', ')}`).join('; ') + '.';
}

// the lead chart: tokens spent so far, by release or by agent time
function drawCost(es) {
  const box = $('cost'), t = tracks.find(t => t.key === S.track);
  const W = box.clientWidth, H = box.clientHeight;
  box.innerHTML = '';
  if (!W || !t) return;
  const vers = t.versions;
  const avg = (e, f) => vers.map((_, i) => { const xs = e.done.map(r => r[f][i]).filter(v => v !== null && v !== undefined); return xs.length ? mean(xs) : null; });
  const ss = es.filter(e => e.done.length).map(e => ({e, ys: avg(e, 'cum')}))
    .map(s => ({...s, xs: s.ys.map((_, i) => i)})).filter(s => s.ys.some(v => v !== null));
  if (!ss.length) { box.innerHTML = '<p class="empty">No complete runs match these filters.</p>'; $('cost-title').textContent = 'Cost in tokens'; $('cost-sub').textContent = ''; $('cost-warn').textContent = ''; $('cost-keys').innerHTML = ''; return; }
  ss.forEach(s => { s.li = s.ys.map((v, i) => v === null ? -1 : i).filter(i => i >= 0).pop(); s.end = s.ys[s.li]; });
  // the fewest tokens over the whole story, among those that got as far as anyone
  const far = Math.max(...ss.map(s => s.li));
  const best = ss.filter(s => s.li === far).sort((a, b) => a.end - b.end)[0];
  const worst = ss.filter(s => s.li === far).sort((a, b) => b.end - a.end)[0];
  const name = s => S.group ? title(s.e) : shortLabel(s.e, es);
  const mix = mixNote(ss.map(s => s.e));
  $('cost-warn').textContent = mix;
  // a winner is only named when the rows ran the same setups
  $('cost-title').textContent = mix ? `Cost in tokens, ${({lang: 'by language', model: 'by model', harness: 'by harness'})[S.group]}` :
    ss.length > 1 ? `${name(best)} spends the fewest tokens: ${tok(best.end)}` : `${name(best)}: ${tok(best.end)} tokens`;
  $('cost-sub').textContent = 'Tokens spent so far, fix rounds included: input, output and cache.' +
    (ss.length > 1 && worst !== best && !mix ? ` The dearest, ${name(worst)}, spends ${num(worst.end / best.end)}× as much.` : '');
  const narrow = W < 640;
  const labW = narrow ? 0 : Math.min(300, Math.max(...ss.map(s => name(s).length)) * 7.2 + 64);
  const m = {l: narrow ? 44 : 56, r: narrow ? 16 : labW + 36, t: 12, b: 28};
  // log only when the rows are too far apart to read on a linear axis
  // log by default only when the rows are far apart; the switch overrides
  const lg = S.scale ? S.scale === 'log' : Math.max(...ss.map(s => s.end)) / Math.min(...ss.map(s => s.end)) > 5;
  markScale(lg);
  const xtop = Math.max(1, vers.length - 1);
  const x = v => m.l + v / xtop * (W - m.l - m.r);
  const ax = yAxis(ss.flatMap(s => s.ys), lg, H, m), y = ax.y;
  const svg = el('svg', {viewBox: `0 0 ${W} ${H}`});
  ax.ticks.forEach((v, k) => {
    el('line', {x1: m.l, x2: W - m.r, y1: y(v), y2: y(v), stroke: k ? 'var(--rule2)' : 'var(--rule)'}, svg);
    el('text', {x: m.l - 8, y: y(v) + 4, 'text-anchor': 'end'}, svg).textContent = tok(v);
  });
  el('text', {x: m.l + 4, y: m.t - 2}, svg).textContent = '↑ tokens so far' + (lg ? ', log scale' : '');
  const majors = new Set(t.majors);
  vers.forEach((v, i) => { if (majors.has(i) && i > 0) el('line', {x1: x(i), x2: x(i), y1: m.t, y2: H - m.b, stroke: 'var(--rule)', 'stroke-dasharray': '3 3'}, svg); });
  xLabels(svg, vers, majors, x, H - m.b + 18, narrow);
  const models = uniq(ss.map(s => s.e.model)).sort();
  // the cheapest is drawn last, so it sits on top
  ss.sort((a, b) => b.end - a.end).forEach(s => {
    const g = el('g', {class: 'ser'}, svg);
    s.g = g;
    const c = `var(--s${s.e.sw})`, dash = S.group ? '' : ['', '6 4', '2 3', '10 3 2 3'][models.indexOf(s.e.model) % 4];
    let d = '', pen = false;
    s.ys.forEach((v, i) => {
      if (v === null || s.xs[i] === null) { pen = false; return; }
      d += (pen ? 'L' : 'M') + x(s.xs[i]).toFixed(1) + ' ' + y(v).toFixed(1); pen = true;
    });
    el('path', {d, fill: 'none', stroke: c, 'stroke-width': 2.5, 'stroke-dasharray': dash, 'stroke-linejoin': 'round'}, g);
    s.ys.forEach((v, i) => { if (v !== null && s.xs[i] !== null) el('circle', {cx: x(s.xs[i]), cy: y(v), r: 3.5, fill: c, stroke: 'var(--bg)', 'stroke-width': 1.5}, g); });
  });
  // labels at the line ends, kept apart and inside the chart
  if (!narrow) {
    const ends = ss.map(s => ({s, yy: y(s.end)})).sort((a, b) => a.yy - b.yy), gap = 17;
    for (let i = 1; i < ends.length; i++) ends[i].yy = Math.max(ends[i].yy, ends[i - 1].yy + gap);
    const over = ends.length ? ends[ends.length - 1].yy - (H - m.b) : 0;
    if (over > 0) ends.forEach(o => { o.yy -= over; });
    for (let i = ends.length - 2; i >= 0; i--) ends[i].yy = Math.min(ends[i].yy, ends[i + 1].yy - gap);
    ends.forEach(o => {
      const tx = el('text', {x: W - m.r + 34, y: o.yy + 4, class: 'lab'}, o.s.g);
      tx.textContent = name(o.s);
      el('text', {x: W - 2, y: o.yy + 4, 'text-anchor': 'end'}, o.s.g).textContent = tok(o.s.end);
      el('path', {d: `M${x(o.s.xs[o.s.li]) + 6} ${y(o.s.end)}H${W - m.r + 6}C${W - m.r + 18} ${y(o.s.end)} ${W - m.r + 14} ${o.yy} ${W - m.r + 30} ${o.yy}`, fill: 'none', stroke: `var(--s${o.s.e.sw})`, 'stroke-width': 1.5, opacity: .6}, o.s.g);
    });
  }
  const cross = el('line', {y1: m.t, y2: H - m.b, stroke: 'var(--ink)', opacity: 0}, svg);
  keys('cost-keys', ss, name, s => s.end, narrow);
  box.appendChild(svg);
  const focus = s => { svg.classList.toggle('focus', !!s); ss.forEach(o => o.g.classList.toggle('on', o === s)); };
  const row = (s, v, on) => `<div class="row${on ? ' on' : ''}"><span><span class="sw s${s.e.sw}"></span>${esc(name(s))}</span><span>${tok(v)}</span></div>`;
  const move = ev => {
    const r = svg.getBoundingClientRect(), px = ev.clientX - r.left, py = ev.clientY - r.top;
    const i = Math.max(0, Math.min(vers.length - 1, Math.round((px - m.l) / ((W - m.l - m.r) / Math.max(1, vers.length - 1)))));
    if (px > W - m.r + 20) {
      // over the labels: the nearest label's line
      const lab = [...svg.querySelectorAll('.ser')].map((g, k) => ({k, t: g.querySelector('text.lab')})).filter(o => o.t);
      let near = null, dd = Infinity;
      lab.forEach(o => { const d = Math.abs(+o.t.getAttribute('y') - 4 - py); if (d < dd) { dd = d; near = ss[o.k]; } });
      focus(dd < 12 ? near : null); hideTip(box); cross.setAttribute('opacity', 0);
      return;
    }
    cross.setAttribute('x1', x(i)); cross.setAttribute('x2', x(i)); cross.setAttribute('opacity', .3);
    const at = ss.filter(s => s.ys[i] !== null);
    let near = null, dd = Infinity;
    at.forEach(s => { const d = Math.abs(y(s.ys[i]) - py); if (d < dd) { dd = d; near = s; } });
    focus(dd < 24 ? near : null);
    const rows = at.sort((a, b) => b.ys[i] - a.ys[i]).map(s => row(s, s.ys[i], s === near && dd < 24)).join('');
    tipAt(box, `<b>${esc(vers[i])}</b>${rows || '<div class="row thin"><span>no data</span></div>'}`, x(i), m.t);
  };
  svg.addEventListener('pointermove', move); svg.addEventListener('pointerdown', move);
  svg.addEventListener('pointerleave', () => { hideTip(box); focus(null); cross.setAttribute('opacity', 0); });
}

// through the story
// Each measure is recorded either per release (tokens, spend, times) or as
// a level (code lines, p99). Totals sum the per-release ones; per release
// takes the difference of a level. p99 has no total.
const LEVEL = new Set(['loc', 'p99']);
function modeOf(m) { return m === 'p99' ? null : S.mode || (m === 'cum' || m === 'loc' ? 'total' : 'delta'); }
function rawOf(r, i, metric) {
  const c = r.cells[i];
  if (metric !== 'p99' && c.s === 'none') return null;
  const v = metric === 'cum' ? c.t : metric === 'cb' ? c.cb * 60 : c[metric];
  return v === undefined || (ZERO_IS_MISSING.has(metric) && v === 0) ? null : v;
}
function series(e, metric, mode) {
  const n = (tracks.find(t => t.key === S.track) || {versions: []}).versions.length;
  const native = LEVEL.has(metric) ? 'total' : 'delta';
  const per = e.done.map(r => {
    const raw = Array.from({length: n}, (_, i) => rawOf(r, i, metric));
    if (!mode || mode === native) return raw;
    if (native === 'delta') { let sum = 0; return raw.map(v => v === null ? null : (sum += v)); }
    let prev = 0; return raw.map(v => { if (v === null) return null; const d = v - prev; prev = v; return d; });
  });
  return Array.from({length: n}, (_, i) => { const xs = per.map(a => a[i]).filter(v => v !== null); return xs.length ? mean(xs) : null; });
}
function drawLines(es) {
  const box = $('lines'), t = tracks.find(t => t.key === S.track);
  const W = box.clientWidth, H = box.clientHeight;
  box.innerHTML = '';
  if (!W || !t) return;
  const vers = t.versions, M = METRICS[S.metric === 'cum' ? 't' : S.metric], mode = modeOf(S.metric);
  $('lines-keys').innerHTML = '';
  $('lines-note').textContent = (M.note || '') + (mode && mode !== (LEVEL.has(S.metric) ? 'total' : 'delta') ? (mode === 'total' ? ' Shown as a running total.' : ' Shown as the change from the release before.') : '');
  const ss = es.filter(e => e.done.length).map(e => ({e, vals: series(e, S.metric, mode)})).filter(s => s.vals.some(v => v !== null));
  if (!ss.length && es.some(e => e.done.length)) { box.innerHTML = '<p class="empty">Not recorded for these runs: they were added without their workspace.</p>'; return; }
  if (!ss.length) { box.innerHTML = '<p class="empty">No complete runs match these filters.</p>'; return; }
  const narrow = W < 560;
  const models = uniq(ss.map(s => s.e.model)).sort();
  const m = {l: narrow ? 44 : 56, r: narrow ? 84 : 140, t: 12, b: 28};
  const lg = S.scale === 'log';
  markScale(lg);
  const x = i => m.l + i * (W - m.l - m.r) / Math.max(1, vers.length - 1);
  const ax = yAxis(ss.flatMap(s => s.vals), lg, H, m), y = ax.y;
  const svg = el('svg', {viewBox: `0 0 ${W} ${H}`});
  ax.ticks.forEach((v, k) => {
    el('line', {x1: m.l, x2: W - m.r, y1: y(v), y2: y(v), stroke: k ? 'var(--rule2)' : 'var(--rule)'}, svg);
    el('text', {x: m.l - 8, y: y(v) + 4, 'text-anchor': 'end'}, svg).textContent = M.axis(v);
  });
  if (lg) el('text', {x: m.l + 4, y: m.t - 2}, svg).textContent = 'log scale';
  const majors = new Set(t.majors);
  vers.forEach((v, i) => { if (majors.has(i) && i > 0) el('line', {x1: x(i), x2: x(i), y1: m.t, y2: H - m.b, stroke: 'var(--rule)', 'stroke-dasharray': '3 3'}, svg); });
  xLabels(svg, vers, majors, x, H - m.b + 18, narrow);
  const ends = [];
  ss.forEach(({e, vals}) => {
    const c = `var(--s${e.sw})`, dash = S.group ? '' : ['', '6 4', '2 3', '10 3 2 3'][models.indexOf(e.model) % 4];
    let d = '', pen = false, last = -1;
    vals.forEach((v, i) => {
      if (v === null) { pen = false; return; }
      d += (pen ? 'L' : 'M') + x(i).toFixed(1) + ' ' + y(v).toFixed(1); pen = true; last = i;
    });
    el('path', {d, fill: 'none', stroke: c, 'stroke-width': 2.5, 'stroke-dasharray': dash, 'stroke-linejoin': 'round'}, svg);
    vals.forEach((v, i) => { if (v !== null) el('circle', {cx: x(i), cy: y(v), r: 3.5, fill: c, stroke: 'var(--bg)', 'stroke-width': 1.5}, svg); });
    if (last >= 0) ends.push({e, yy: y(vals[last])});
  });
  ends.sort((a, b) => a.yy - b.yy);
  for (let i = 1; i < ends.length; i++) if (ends[i].yy - ends[i - 1].yy < 16) ends[i].yy = ends[i - 1].yy + 16;
  ends.forEach(o => { el('text', {x: W - m.r + 10, y: o.yy + 4, class: 'lab'}, svg).textContent = shortLabel(o.e, es); });
  const cross = el('line', {y1: m.t, y2: H - m.b, stroke: 'var(--ink)', opacity: 0}, svg);
  keys('lines-keys', ss, s => shortLabel(s.e, es), () => 0, false);
  const hit = el('rect', {x: m.l - 10, y: 0, width: W - m.l - m.r + 20, height: H, fill: 'transparent'}, svg);
  box.appendChild(svg);
  const move = ev => {
    const px = ev.clientX - svg.getBoundingClientRect().left;
    const i = Math.max(0, Math.min(vers.length - 1, Math.round((px - m.l) / ((W - m.l - m.r) / Math.max(1, vers.length - 1)))));
    cross.setAttribute('x1', x(i)); cross.setAttribute('x2', x(i)); cross.setAttribute('opacity', .3);
    const rows = ss.filter(s => s.vals[i] !== null).sort((a, b) => b.vals[i] - a.vals[i])
      .map(s => `<div class="row"><span><span class="sw s${s.e.sw}"></span>${esc(shortLabel(s.e, es))}</span><span>${M.fmt(s.vals[i])}</span></div>`).join('');
    tipAt(box, `<b>${esc(vers[i])}</b>${rows || '<div class="row thin"><span>no data</span></div>'}`, x(i), m.t);
  };
  hit.addEventListener('pointermove', move); hit.addEventListener('pointerdown', move);
  hit.addEventListener('pointerleave', () => { hideTip(box); cross.setAttribute('opacity', 0); });
}

// every run
function drawRuns(es) {
  const box = $('runs'), sel = $('f-run'), t = tracks.find(t => t.key === S.track);
  const rs = es.flatMap(e => e.runs.map(r => ({e, r})));
  if (!t || !rs.length) { box.innerHTML = ''; sel.innerHTML = ''; $('run-sum').textContent = ''; return; }
  if (!rs.some(x => x.r.name === S.run)) S.run = rs[0].r.name;
  fill(sel, rs.map(({r}) => [r.name, `${langName(r.lang)} · ${modelName(r.model)} · ${harnessName(r.harness)} · ${runDate(r)}`]), S.run);
  const r = rs.find(x => x.r.name === S.run).r;
  $('run-sum').textContent = `${r.passed} of ${t.versions.length} releases passed · ${tok(r.tokens)} tokens · ${money(r.cost)} · ${mins(r.hours)} agent time · ${r.fix} fix round${r.fix === 1 ? '' : 's'}${r.complete ? '' : ' · stopped early'}`;
  box.style.setProperty('--n', t.versions.length);
  const majors = new Set(t.majors);
  box.innerHTML = `<div class="bh" role="row"><span class="bl" role="columnheader"></span>${t.versions.map((v, i) => `<span class="bv${majors.has(i) ? ' maj' : ''}" role="columnheader">${esc(v)}</span>`).join('')}</div>` +
    `<div class="br" role="row"><span class="bl" role="rowheader">Result</span>` +
    r.cells.map((c, i) => `<span class="c ${c.s}" role="cell" title="${esc(t.versions[i] + ': ' + STATUS[c.s] + (c.s === 'fixed' ? ' (' + c.f + ')' : '') + (c.w ? ': ' + c.w : '') + (c.s !== 'none' ? ' · ' + tok(c.t) + ' tokens · ' + money(c.c) : ''))}">${c.s === 'fixed' ? c.f : GLYPH[c.s]}</span>`).join('') + '</div>' +
    `<div class="br" role="row"><span class="bl" role="rowheader">Tokens</span>` +
    r.cells.map(c => `<span class="v" role="cell">${c.s === 'none' ? '' : esc(tok(c.t))}</span>`).join('') + '</div>';
}

// the work and the code
function stat(e, get, fmt) {
  const xs = e.done.map(get).filter(v => v !== null && v !== undefined);
  if (!xs.length) return '<td class="n">–</td>';
  const range = xs.length > 1 ? ` title="${esc(fmt(Math.min(...xs)) + ' to ' + fmt(Math.max(...xs)) + ' over ' + xs.length + ' runs')}"` : '';
  return `<td class="n"${range}>${esc(fmt(mean(xs)))}</td>`;
}
function drawWork(es, V) {
  const who = e => `<td><span class="sw s${e.sw}"></span>${esc(shortLabel(e, es))}</td>`;
  const int = v => Math.round(v).toLocaleString('en');
  const code = k => r => r.code ? r.code[k] : null;
  const live = es.filter(e => e.done.length);
  const cols = [
    ['Tokens', r => r.tokens, tok], ['Spend', r => r.cost, money], ['Agent time', r => r.hours * 60, v => num(v) + ' min'],
    ['Build time', r => r.bm, v => num(v) + ' min'], ['Fix rounds', r => r.fix, num], ['Clean first try', r => r.first, v => num(v) + '/' + V],
    ['Code lines', code('lines'), int], ['Regressions', code('regressions'), num],
  ];
  // a column header sorts by it; again flips the order
  const avgOf = (e, get) => mean(e.done.map(get).filter(v => v !== null && v !== undefined));
  const rows = S.sort ? [...live].sort((a, b) => {
    const k = cols[S.sort.col][1], va = avgOf(a, k), vb = avgOf(b, k);
    return (va === null) - (vb === null) || (va - vb) * S.sort.dir;
  }) : live;
  const arrow = i => S.sort && S.sort.col === i ? (S.sort.dir > 0 ? ' ↑' : ' ↓') : '';
  const aria = i => S.sort && S.sort.col === i ? ` aria-sort="${S.sort.dir > 0 ? 'ascending' : 'descending'}"` : '';
  $('work').innerHTML = !live.length ? '' : `<thead><tr><th></th>${cols.map((c, i) => `<th class="n"${aria(i)}><button type="button" class="sort" data-col="${i}">${esc(c[0])}${arrow(i)}</button></th>`).join('')}</tr></thead><tbody>` +
    rows.map(e => `<tr>${who(e)}${cols.map(c => stat(e, c[1], c[2])).join('')}</tr>`).join('') + '</tbody>';
  $('code-note').textContent = live.some(e => e.done.some(r => r.code)) ?
    'Clean first try: releases that passed with no fix round. Regressions: tests that passed at the end of one release and failed on the next one\'s first try.' : '';
}



// A process that ran used some CPU and memory: zero means not measured.
const ZERO_IS_MISSING = new Set(['mem', 'ca', 'cb', 'cs', 'cl']);
// Tabs with nothing to draw for the runs in view are hidden.
function syncTabs(es) {
  const live = es.filter(e => e.done.length);
  document.querySelectorAll('.tabs [data-metric]').forEach(b => {
    const m = b.dataset.metric;
    b.hidden = m !== 'cum' && !live.some(e => series(e, m, null).some(v => v !== null));
  });
  // narrow screens get the same choice as a menu
  fill($('f-metric'), [...document.querySelectorAll('.tabs [data-metric]')].filter(b => !b.hidden).map(b => [b.dataset.metric, b.textContent]), S.metric);
  const cur = document.querySelector(`.tabs [data-metric="${S.metric}"]`);
  if (!cur || cur.hidden) {
    S.metric = 'cum';
    $('f-metric').value = 'cum';
  }
  document.querySelectorAll('.tabs [data-metric]').forEach(o => o.setAttribute('aria-selected', o.dataset.metric === S.metric ? 'true' : 'false'));
}
// one chart, many measures: the running token cost has its own view
function showTab() {
  syncTabs(entriesOf(view()));
  const mode = modeOf(S.metric), cum = S.metric === 'cum' && mode === 'total';
  $('cost-view').hidden = !cum; $('lines-view').hidden = cum; $('cost-mode').hidden = !mode;
  document.querySelectorAll('#cost-mode button').forEach(b => b.setAttribute('aria-selected', String(b.dataset.mode === mode)));
  const es = entriesOf(view());
  if (cum) drawCost(es);
  else {
    const b = document.querySelector(`[data-metric="${S.metric}"]`);
    $('cost-title').textContent = (b ? b.textContent : '') + (mode === 'total' ? ', running total' : mode === 'delta' ? ', per release' : ', release by release');
    drawLines(es);
  }
}
function render() {
  const rs = view(), es = entriesOf(rs);
  const t = tracks.find(t => t.key === S.track), V = t ? t.versions.length : 0;
  $('f-count').textContent = `${rs.length} run${rs.length === 1 ? '' : 's'}`;
  showTab(); drawRuns(es); drawWork(es, V);
}
syncFilters();
$('work').addEventListener('click', ev => {
  const b = ev.target.closest('button.sort');
  if (!b) return;
  const col = +b.dataset.col;
  S.sort = S.sort && S.sort.col === col ? {col, dir: -S.sort.dir} : {col, dir: 1};
  const es = entriesOf(view()), t = tracks.find(t => t.key === S.track);
  drawWork(es, t ? t.versions.length : 0);
});
$('f-metric').addEventListener('change', ev => { S.metric = ev.target.value; showTab(); });
[['f-run', 'run'], ['f-track', 'track'], ['f-model', 'model'], ['f-hv', 'hv'], ['f-lang', 'lang'], ['f-group', 'group']].forEach(([id, k]) => {
  $(id).addEventListener('change', ev => { S[k] = ev.target.value; syncFilters(); render(); });
});
document.querySelectorAll('.seg').forEach(seg => seg.addEventListener('click', ev => {
  const b = ev.target.closest('button');
  if (!b) return;
  seg.querySelectorAll('button').forEach(o => o.setAttribute('aria-selected', o === b ? 'true' : 'false'));
  if (b.dataset.scale) { S.scale = b.dataset.scale; showTab(); return; }
  if (b.dataset.mode) { S.mode = b.dataset.mode; showTab(); return; }
  S.metric = b.dataset.metric;
  showTab();
}));
render();
let pending = 0;
const ro = new ResizeObserver(() => { cancelAnimationFrame(pending); pending = requestAnimationFrame(showTab); });
ro.observe($('cost')); ro.observe($('lines'));
// Release cards are fixed so the track's sideways scroll never clips them.
for (const li of document.querySelectorAll('.track li')) {
  const pop = li.querySelector('.pop'); if (!pop) continue;
  const place = () => {
    const r = li.getBoundingClientRect(), w = Math.min(420, innerWidth * 0.86);
    const left = Math.max(8, Math.min(r.left + r.width / 2 - w / 2, innerWidth - w - 8));
    Object.assign(pop.style, { position: 'fixed', left: left + 'px', right: 'auto', top: (r.bottom + 6) + 'px', transform: 'none', maxHeight: Math.max(160, innerHeight - r.bottom - 20) + 'px' });
  };
  li.addEventListener('mouseenter', place); li.addEventListener('focusin', place);
}
addEventListener('scroll', () => { const a = document.activeElement; if (a && a.closest && a.closest('.track')) a.blur(); }, { passive: true });
}
