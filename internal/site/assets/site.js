{
const D = JSON.parse(document.getElementById('psts-data').textContent);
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
  return x ? x[1][0].toUpperCase() + x[1].slice(1) + ' ' + x[2] + (x[3] ? '.' + x[3] : '') : m;
};
const harnessName = h => h === 'claude-code' ? 'Claude Code' : h;
const runDate = r => new Date(r.started).toLocaleString('en-GB', {day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit', timeZone: 'UTC'});
const GLYPH = {first: '✓', slow: '⏱', failed: '✕', none: ''};
const STATUS = {first: 'passed on the first try', fixed: 'passed after fix rounds', slow: 'tests pass, too slow under load', failed: 'tests still failing', none: 'not reached'};
const pct = v => num(v) + '%';
const METRICS = {
  cum: {fmt: tok, axis: tok, note: 'Tokens through the meter so far, every release and fix round: input, output and cache tokens.'},
  c: {fmt: money, axis: v => '$' + num(v), note: 'What the harness reported for the release, in dollars at list price.'},
  t: {fmt: tok, axis: tok, note: 'Tokens through the meter for the release, fix rounds included.'},
  m: {fmt: v => num(v) + ' min', axis: v => num(v), note: 'Wall time the agent worked on the release.'},
  b: {fmt: v => num(v) + ' s', axis: v => num(v) + ' s', note: 'Seconds the release took to build in a fresh container, every round counted: compile time, not agent time. The table below has the minutes per run.'},
  loc: {fmt: v => Math.round(v).toLocaleString('en') + ' lines', axis: tok, note: 'Source lines that are not blank or only a comment, the agent\'s own tests included.'},
  ch: {fmt: v => Math.round(v).toLocaleString('en') + ' lines', axis: tok, note: 'Lines added plus removed since the release before.'},
  sim: {fmt: pct, axis: pct, note: 'How alike the runs of one language are at each release: mean over all pairs. Needs two runs.'},
  mem: {fmt: v => num(v) + ' MiB', axis: v => num(v)},
  p99: {fmt: v => num(v) + ' ms', axis: v => num(v)},
};
const runs = (D.runs || []).map(r => {
  let sum = 0;
  r.cum = r.cells.map(c => c.s === 'none' ? null : (sum += c.t));
  return r;
});
const tracks = D.tracks || [];
const S = {track: tracks.length ? tracks[0].key : '', model: '', hv: '', lang: '', metric: 'cum', order: 'cost', group: ''};

// filters
function fill(sel, opts, value) {
  sel.innerHTML = opts.map(([v, l]) => `<option value="${esc(v)}"${v === value ? ' selected' : ''}>${esc(l)}</option>`).join('');
}
function uniq(xs) { return [...new Set(xs)]; }
function syncFilters() {
  const inTrack = runs.filter(r => r.track === S.track);
  fill($('f-track'), tracks.map(t => [t.key, `${t.versions[0]} → ${t.versions[t.versions.length - 1]} · ${t.label}`]), S.track);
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
  es.sort((a, b) => (a.passed === null) - (b.passed === null) || (b.passed - a.passed) || (S.order === 'time' ? a.hours - b.hours : a.cost - b.cost));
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
  if (uniq(es.map(x => x.hv)).length > 1) parts.push(e.hv);
  return parts.join(' · ');
}

// leaderboard
function drawRank(es, V) {
  const box = $('board-rank');
  if (!es.length) { box.innerHTML = '<p class="empty">No runs match these filters.</p>'; $('lead-title').textContent = 'Leaderboard'; return; }
  const top = es[0];
  // When every entry passes every release the bars would all be full:
  // they show what a run costs instead, a mark per run.
  const level = es.every(e => e.passed === null || e.passed === V);
  const byTime = S.order === 'time', val = x => byTime ? x.hours : x.cost, fmt = byTime ? mins : money;
  const cmax = Math.max(...es.flatMap(e => e.done.map(val)), 0) || 1;
  $('lead-sub').textContent = level ? `Every run passed all ${V} releases, so the order is by ${byTime ? 'agent time' : 'cost'}. Bars are the mean ${byTime ? 'agent time' : 'spend'} of a run, with a mark per run.` :
    `Releases passed, mean of complete runs. Ties go to the ${byTime ? 'faster' : 'cheaper'}.`;
  $('lead-title').textContent = top.passed === null ? 'Leaderboard' : level && es.length > 1 ?
    `${S.group ? title(top) : langOf(top) + ' on ' + modelOf(top)} is ${byTime ? 'fastest' : 'cheapest'}: ${fmt(val(top))} a run` :
    `${S.group ? title(top) : langOf(top) + ' on ' + modelOf(top)} leads: ${num(top.passed)} of ${V} releases` + (top.done.length === 1 ? ' (1 run)' : '');
  let rank = 0;
  box.innerHTML = es.map(e => {
    const ok = e.passed !== null;
    if (ok) rank++;
    const at = r => level ? 100 * val(r) / cmax : 100 * r.passed / V;
    const ticks = e.done.map(r => `<span class="tick" style="left:calc(${at(r)}% - 1px)"></span>`).join('');
    const more = ok && level && e !== top && val(top) ? ` · +${Math.round(100 * (val(e) / val(top) - 1))}%` : '';
    return `<div class="rk" role="listitem">
      <span class="n">${ok ? rank : '–'}</span>
      <span class="who"><span class="sw s${e.sw}"></span>${esc(title(e))}<small>${esc(detail(e))}</small></span>
      <span class="val">${ok ? (level ? `<b>${fmt(val(e))}</b>${more} · ${byTime ? money(e.cost) : mins(e.hours)} · ${tok(e.tokens)} tokens · ${num(e.passed)}/${V}` : `<b>${num(e.passed)}</b>/${V} · ${money(e.cost)} · ${mins(e.hours)}`) + ` · ${e.done.length} run${e.done.length === 1 ? '' : 's'}` : 'stopped early'}</span>
      <span class="track2${level ? ' plain' : ''}" style="--n:${V}"><span class="fill s${e.sw}" style="width:${ok ? (level ? 100 * val(e) / cmax : 100 * e.passed / V) : 0}%"></span>${level ? '' : '<span class="ticks"></span>'}${e.done.length > 1 || level ? ticks : ''}</span>
    </div>`;
  }).join('');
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
function tipAt(box, html, x, y) {
  let tip = box.querySelector('.tip');
  if (!tip) { tip = document.createElement('div'); tip.className = 'tip'; box.appendChild(tip); }
  tip.innerHTML = html; tip.hidden = false;
  const W = box.clientWidth, tw = tip.offsetWidth;
  tip.style.left = Math.max(0, x + 14 + tw > W ? x - 14 - tw : x + 14) + 'px';
  tip.style.top = Math.max(0, y - 10) + 'px';
}
function hideTip(box) { const t = box.querySelector('.tip'); if (t) t.hidden = true; }

// cost against the second measure: fix rounds when every run passed every
// release (then distance says nothing), releases passed otherwise
function drawScatter(rs, es, V) {
  const box = $('scatter');
  const W = box.clientWidth, H = box.clientHeight;
  box.innerHTML = '';
  if (!W || !rs.length) return;
  const level = rs.every(r => r.passed === V);
  $('scatter-title').textContent = level ? 'Cost against fix rounds' : 'Cost against distance';
  $('scatter-sub').textContent = level ? 'One dot per run. Left is cheaper, down needed fewer second tries.' : 'One dot per run. Up and left is better.';
  const m = {l: 40, r: 16, t: 16, b: 42};
  const costs = rs.map(r => r.cost), lo = Math.min(...costs), hi = Math.max(...costs);
  // The axis covers the runs, not zero to the dearest: the differences are the point.
  const stepX = niceMax((hi - lo || hi || 1) / 4);
  const x0 = level ? Math.max(0, Math.floor(lo / stepX - 0.3) * stepX) : 0;
  const x1 = level ? Math.ceil(hi / stepX + 0.3) * stepX : niceMax(hi * 1.05);
  const yval = r => level ? r.fix : r.passed;
  const ytop = level ? Math.max(4, Math.max(...rs.map(r => r.fix)) + 1) : V;
  const x = v => m.l + (v - x0) / (x1 - x0) * (W - m.l - m.r), y = v => H - m.b - v / ytop * (H - m.t - m.b);
  const svg = el('svg', {viewBox: `0 0 ${W} ${H}`});
  const nx = level ? Math.round((x1 - x0) / stepX) : 4;
  for (let k = 0; k <= nx; k++) {
    const v = x0 + (x1 - x0) * k / nx;
    el('line', {x1: x(v), x2: x(v), y1: m.t, y2: H - m.b, stroke: 'var(--rule2)'}, svg);
    el('text', {x: x(v), y: H - m.b + 17, 'text-anchor': 'middle'}, svg).textContent = '$' + num(v);
  }
  const step = level ? (ytop > 8 ? 2 : 1) : V > 10 ? 5 : 2;
  for (let v = 0; v <= ytop; v += step) {
    el('line', {x1: m.l, x2: W - m.r, y1: y(v), y2: y(v), stroke: v ? 'var(--rule2)' : 'var(--rule)'}, svg);
    el('text', {x: m.l - 8, y: y(v) + 4, 'text-anchor': 'end'}, svg).textContent = v;
  }
  el('text', {x: W - m.r, y: H - 6, 'text-anchor': 'end'}, svg).textContent = 'spend per run →';
  if (level) el('text', {x: m.l + 4, y: m.t - 4}, svg).textContent = '↑ fix rounds in the run';
  else {
    el('line', {x1: m.l, x2: W - m.r, y1: y(V), y2: y(V), stroke: 'var(--rule)', 'stroke-dasharray': '3 3'}, svg);
    el('text', {x: m.l + 4, y: y(V) - 6}, svg).textContent = 'all ' + V + ' releases';
  }
  // runs with the same numbers sit side by side, not on top of each other
  const seen = {};
  rs.forEach(r => {
    const c = `var(--s${slot(r.lang)})`;
    const k = Math.round(x(r.cost) / 10) + '|' + yval(r), n = seen[k] = (seen[k] || 0) + 1;
    const cx = x(r.cost), cy = y(yval(r)) - (n - 1) * 5;
    const d = el('circle', {cx, cy, r: 7, fill: r.complete ? c : 'var(--bg)', stroke: r.complete ? 'var(--bg)' : c, 'stroke-width': 2, tabindex: 0}, svg);
    const show = () => tipAt(box, `<b>${esc(langName(r.lang))}</b><div class="row thin"><span>${esc(modelName(r.model))} · ${esc(harnessName(r.harness))} ${esc(r.hv)}</span></div><div class="row"><span>Releases passed</span><span>${r.passed}/${V}</span></div><div class="row"><span>Fix rounds</span><span>${r.fix}</span></div><div class="row"><span>Spend</span><span>${money(r.cost)}</span></div><div class="row"><span>Tokens</span><span>${tok(r.tokens)}</span></div><div class="row thin"><span>${esc(runDate(r))} UTC${r.complete ? '' : ' · stopped'}</span></div>`, cx, cy);
    d.addEventListener('pointerenter', show); d.addEventListener('focus', show);
    d.addEventListener('pointerleave', () => hideTip(box)); d.addEventListener('blur', () => hideTip(box));
  });
  // a legend, since dots of one language spread out
  const langsIn = uniq(rs.map(r => r.lang));
  let lx = m.l + 4;
  langsIn.forEach(l => {
    el('circle', {cx: lx + 5, cy: H - 8, r: 5, fill: `var(--s${slot(l)})`}, svg);
    const tx = el('text', {x: lx + 14, y: H - 4}, svg);
    tx.textContent = langName(l);
    lx += 26 + langName(l).length * 7;
  });
  box.appendChild(svg);
}

// through the story
function series(e, metric) {
  if (metric === 'sim') {
    const s = (D.sims || {})[S.track + '|' + e.key];
    return (tracks.find(t => t.key === S.track) || {versions: []}).versions.map((_, i) => s && s.mean[i] !== null && s.mean[i] !== undefined ? s.mean[i] : null);
  }
  return (tracks.find(t => t.key === S.track) || {versions: []}).versions.map((_, i) => {
    const xs = e.done.map(r => metric === 'cum' ? r.cum[i] : metric === 'p99' ? r.cells[i].p99 : r.cells[i].s === 'none' ? null : r.cells[i][metric])
      .filter(v => v !== null && v !== undefined && !(metric === 'mem' && v === 0));
    return xs.length ? mean(xs) : null;
  });
}
function drawLines(es) {
  const box = $('lines'), t = tracks.find(t => t.key === S.track);
  const W = box.clientWidth, H = box.clientHeight;
  box.innerHTML = '';
  if (!W || !t) return;
  const vers = t.versions, M = METRICS[S.metric];
  $('lines-note').textContent = M.note || '';
  const ss = es.filter(e => e.done.length).map(e => ({e, vals: series(e, S.metric)})).filter(s => s.vals.some(v => v !== null));
  if (!ss.length && es.some(e => e.done.length)) { box.innerHTML = '<p class="empty">Not recorded for these runs: they were added without their workspace.</p>'; return; }
  if (!ss.length) { box.innerHTML = '<p class="empty">No complete runs match these filters.</p>'; return; }
  const narrow = W < 560;
  const models = uniq(ss.map(s => s.e.model));
  const m = {l: narrow ? 44 : 56, r: narrow ? 84 : 140, t: 12, b: 28};
  const top = niceMax(Math.max(0, ...ss.flatMap(s => s.vals).filter(v => v !== null)));
  const x = i => m.l + i * (W - m.l - m.r) / Math.max(1, vers.length - 1);
  const y = v => H - m.b - v / top * (H - m.t - m.b);
  const svg = el('svg', {viewBox: `0 0 ${W} ${H}`});
  for (let k = 0; k <= 4; k++) {
    const v = top * k / 4;
    el('line', {x1: m.l, x2: W - m.r, y1: y(v), y2: y(v), stroke: k ? 'var(--rule2)' : 'var(--rule)'}, svg);
    el('text', {x: m.l - 8, y: y(v) + 4, 'text-anchor': 'end'}, svg).textContent = M.axis(v);
  }
  const majors = new Set(t.majors);
  vers.forEach((v, i) => {
    if (majors.has(i) && i > 0) el('line', {x1: x(i), x2: x(i), y1: m.t, y2: H - m.b, stroke: 'var(--rule)', 'stroke-dasharray': '3 3'}, svg);
    const lastClose = i === vers.length - 1 && majors.has(i - 1) && x(i) - x(i - 1) < 44;
    if ((!narrow || majors.has(i) || i === vers.length - 1) && !(narrow && lastClose)) {
      const tx = el('text', {x: x(i), y: H - m.b + 18, 'text-anchor': 'middle'}, svg);
      tx.textContent = v;
      if (majors.has(i)) tx.setAttribute('class', 'lab');
    }
  });
  const ends = [];
  ss.forEach(({e, vals}) => {
    const c = `var(--s${e.sw})`, dash = ['', '6 4', '2 3', '10 3 2 3'][models.indexOf(e.model) % 4];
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
  const box = $('runs'), t = tracks.find(t => t.key === S.track);
  if (!t || !es.length) { box.innerHTML = ''; return; }
  box.style.setProperty('--n', t.versions.length);
  const majors = new Set(t.majors);
  let h = `<div class="bh" role="row"><span class="bl" role="columnheader">Run (UTC)</span>${t.versions.map((v, i) => `<span class="bv${majors.has(i) ? ' maj' : ''}" role="columnheader">${esc(v)}</span>`).join('')}</div>`;
  es.forEach(e => {
    h += `<div class="bg" role="row"><span class="bl" role="rowheader"><span class="sw s${e.sw}"></span>${esc(title(e))}<small>${esc(detail(e))}</small></span></div>`;
    e.runs.forEach(r => {
      h += `<div class="br${r.complete ? '' : ' partial'}" role="row"><span class="bl" role="rowheader">${esc(runDate(r))}${r.complete ? '' : ' <em>stopped</em>'}</span>` +
        r.cells.map((c, i) => `<span class="c ${c.s}" role="cell" title="${esc(t.versions[i] + ': ' + STATUS[c.s] + (c.s === 'fixed' ? ' (' + c.f + ')' : '') + (c.w ? ': ' + c.w : '') + (c.s !== 'none' ? ' · ' + money(c.c) : ''))}">${c.s === 'fixed' ? c.f : GLYPH[c.s]}</span>`).join('') + '</div>';
    });
  });
  box.innerHTML = h;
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
  const work = [
    ['Tokens', r => r.tokens, tok], ['Spend', r => r.cost, money], ['Agent min', r => r.hours * 60, num], ['Build min', r => r.bm, num],
    ['Fix rounds', r => r.fix, num], ['Clean first try', r => r.first, v => num(v) + '/' + V],
    ['Tool calls', code('tools'), int], ['Test runs', code('testruns'), num], ['curl', code('curl'), num], ['Builds', code('builds'), num],
    ['Crashes', r => r.crashes, num],
  ];
  const codes = [
    ['Code lines', code('lines'), int], ['Lines changed', code('churn'), int], ['Tests written', code('tests'), int],
    ['Tests, share of code', code('testshare'), pct], ['Dependencies', code('deps'), num], ['Files touched per release', code('touched'), num],
    ['Rewrites', code('rewrites'), num], ['First release\'s code left', code('survival'), pct], ['Regressions', code('regressions'), num],
    ['Similarity', null, pct],
  ];
  const table = (cols, id) => {
    $(id).innerHTML = !live.length ? '' : `<thead><tr><th></th>${cols.map(c => `<th class="n">${esc(c[0])}</th>`).join('')}</tr></thead><tbody>` +
      live.map(e => `<tr>${who(e)}${cols.map(c => {
        if (c[1]) return stat(e, c[1], c[2]);
        const s = (D.sims || {})[S.track + '|' + e.key], last = s ? s.mean.filter(v => v !== null && v !== undefined).pop() : undefined;
        return `<td class="n">${last === undefined ? '–' : pct(last)}</td>`;
      }).join('')}</tr>`).join('') + '</tbody>';
  };
  table(work, 'work'); table(codes, 'code');
  $('code-note').textContent = live.some(e => e.done.some(r => r.code)) ?
    'Clean first try: releases that passed the tests and the speed gate with no fix round. Test runs, curl and builds count the agent\'s own shell commands. Rewrites: releases that kept under 40% of the code before. Regressions: tests that passed at the end of one release and failed on the next one\'s first try.' :
    'These runs were added without their workspace, so the code was not measured.';
}

// how alike
function drawSims(es) {
  const live = es.map(e => ({e, s: (D.sims || {})[S.track + '|' + e.key]})).filter(x => x.s && x.s.matrix);
  if (!live.length) { $('sims').innerHTML = '<p class="empty">Needs two runs of the same language, model and harness, added with their workspace.</p>'; return; }
  const byName = Object.fromEntries(runs.map(r => [r.name, r]));
  $('sims').innerHTML = live.map(({e, s}) => {
    const labs = s.runs.map((n, i) => 'Run ' + (i + 1));
    const cell = v => v === null || v === undefined ? '<td class="n dim">·</td>' : `<td class="n" style="background:color-mix(in srgb, var(--s${e.sw}) ${Math.round(v * .7)}%, transparent)">${pct(v)}</td>`;
    const last = s.mean.filter(v => v !== null && v !== undefined).pop();
    return `<figure class="sim"><figcaption><span class="sw s${e.sw}"></span><b>${esc(shortLabel(e, es))}</b> ${pct(last)} on average at ${esc(s.at)}</figcaption>
      <table class="data"><thead><tr><th></th>${labs.map(l => `<th class="n">${l}</th>`).join('')}</tr></thead><tbody>` +
      s.matrix.map((row, i) => `<tr><td title="${esc(byName[s.runs[i]] ? runDate(byName[s.runs[i]]) + ' UTC' : s.runs[i])}">${labs[i]}</td>${row.map(cell).join('')}</tr>`).join('') + '</tbody></table></figure>';
  }).join('');
}

// table view
function drawTable(es, V) {
  let rank = 0;
  $('table').innerHTML = `<thead><tr><th class="n">#</th><th>Language</th><th>Model</th><th>Harness</th><th class="n">Runs</th><th class="n">Passed</th><th class="n">In a row</th><th class="n">Spend</th><th class="n">Per release</th><th class="n">Tokens</th><th class="n">Agent h</th></tr></thead><tbody>` +
    es.map(e => {
      const ok = e.passed !== null;
      if (ok) rank++;
      const f = (v, g) => v === null ? '–' : g(v);
      return `<tr><td class="n">${ok ? rank : '–'}</td><td><span class="sw s${e.sw}"></span>${esc(langOf(e))}</td><td>${esc(modelOf(e))}</td><td>${esc(harnessOf(e))}</td><td class="n">${e.done.length}${e.runs.length > e.done.length ? ' +' + (e.runs.length - e.done.length) : ''}</td><td class="n">${f(e.passed, v => num(v) + '/' + V)}</td><td class="n">${f(e.streak, num)}</td><td class="n">${f(e.cost, money)}</td><td class="n">${f(e.per, money)}</td><td class="n">${f(e.tokens, tok)}</td><td class="n">${f(e.hours, num)}</td></tr>`;
    }).join('') + '</tbody>';
}

function render() {
  const rs = view(), es = entriesOf(rs);
  const t = tracks.find(t => t.key === S.track), V = t ? t.versions.length : 0;
  $('f-count').textContent = `${rs.length} run${rs.length === 1 ? '' : 's'}`;
  drawRank(es, V); drawScatter(rs, es, V); drawLines(es); drawRuns(es); drawWork(es, V); drawSims(es); drawTable(es, V);
}
syncFilters();
[['f-track', 'track'], ['f-model', 'model'], ['f-hv', 'hv'], ['f-lang', 'lang'], ['f-group', 'group']].forEach(([id, k]) => {
  $(id).addEventListener('change', ev => { S[k] = ev.target.value; syncFilters(); render(); });
});
document.querySelectorAll('.seg').forEach(seg => seg.addEventListener('click', ev => {
  const b = ev.target.closest('button');
  if (!b) return;
  seg.querySelectorAll('button').forEach(o => o.setAttribute('aria-selected', o === b ? 'true' : 'false'));
  if (b.dataset.order) { S.order = b.dataset.order; render(); return; }
  S.metric = b.dataset.metric;
  drawLines(entriesOf(view()));
}));
render();
let pending = 0;
const ro = new ResizeObserver(() => { cancelAnimationFrame(pending); pending = requestAnimationFrame(() => { const rs = view(), es = entriesOf(rs), t = tracks.find(t => t.key === S.track); drawScatter(rs, es, t ? t.versions.length : 0); drawLines(es); }); });
ro.observe($('scatter')); ro.observe($('lines'));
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
