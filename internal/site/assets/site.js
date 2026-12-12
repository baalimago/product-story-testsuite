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
  c: {fmt: money, axis: v => '$' + num(v), note: 'What the harness reported for the release, in dollars at list price.'},
  t: {fmt: tok, axis: tok, note: 'Tokens through the meter for the release, fix rounds included.'},
  m: {fmt: v => num(v) + ' min', axis: v => num(v) + ' min', phase: 'agent', note: 'Agent phase, clock time: minutes from handing the agent the release until it says done, fix rounds included. Mostly waiting on the model.'},
  ca: {fmt: v => num(v) + ' min', axis: v => num(v) + ' min', phase: 'agent', note: 'Agent phase, CPU time: processor minutes in the agent\'s container, i.e. the harness plus every build, test and curl the agent ran itself while working.'},
  b: {fmt: v => num(v) + ' s', axis: v => num(v) + ' s', phase: 'build', note: 'Build phase, clock time: seconds the graded build took after the agent finished, every fix round counted. This is the wait before the hidden tests can start.'},
  cb: {fmt: v => num(v) + ' s', axis: v => num(v) + ' s', phase: 'build', note: 'Build phase, CPU time: processor seconds the graded build used, every fix round counted. Above its clock time when the compiler works on several cores.'},
  cs: {fmt: v => num(v) + ' min', axis: v => num(v) + ' min', phase: 'test', note: 'Test phase, CPU time: processor minutes the service and its database used under the hidden tests and the load test.'},
  loc: {fmt: v => Math.round(v).toLocaleString('en') + ' lines', axis: tok, note: 'Source lines that are not blank or only a comment, the agent\'s own tests included.'},
  ch: {fmt: v => Math.round(v).toLocaleString('en') + ' lines', axis: tok, note: 'Lines added plus removed since the release before.'},
  mem: {fmt: v => num(v) + ' MiB', axis: v => num(v)},
  p99: {fmt: v => num(v) + ' ms', axis: v => num(v)},
};
const runs = (D.runs || []).map(r => {
  let sum = 0;
  r.cum = r.cells.map(c => c.s === 'none' ? null : (sum += c.t));
  let mins = 0;
  r.cumM = r.cells.map(c => c.s === 'none' ? null : (mins += c.m || 0));
  return r;
});
const tracks = D.tracks || [];
const S = {track: tracks.length ? tracks[0].key : '', model: '', hv: '', lang: '', metric: 'cum', order: 'cost', group: 'lang', x: 'rel', log: true};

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
  const models = uniq(ss.map(s => s.e.model)), dashed = !S.group && models.length > 1;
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
  const vers = t.versions, byTime = S.x === 'time';
  const avg = (e, f) => vers.map((_, i) => { const xs = e.done.map(r => r[f][i]).filter(v => v !== null && v !== undefined); return xs.length ? mean(xs) : null; });
  const ss = es.filter(e => e.done.length).map(e => ({e, ys: avg(e, 'cum'), ms: avg(e, 'cumM')}))
    .map(s => ({...s, xs: byTime ? s.ms : s.ys.map((_, i) => i)})).filter(s => s.ys.some(v => v !== null));
  if (!ss.length) { box.innerHTML = '<p class="empty">No complete runs match these filters.</p>'; $('cost-title').textContent = 'Cost in tokens'; $('cost-sub').textContent = ''; $('cost-warn').textContent = ''; $('cost-keys').innerHTML = ''; return; }
  ss.forEach(s => { s.li = s.ys.map((v, i) => v === null ? -1 : i).filter(i => i >= 0).pop(); s.end = s.ys[s.li]; s.mins = s.ms[s.li]; });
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
  $('cost-sub').textContent = (byTime ? 'Each dot is a release, at the agent minutes and tokens spent so far. Lower is cheaper, further left is faster.' :
    'Tokens through the meter so far, every fix round counted: input, output and cache. A steep step is a release that hurt.') +
    (ss.length > 1 && worst !== best && !mix ? ` The dearest, ${name(worst)}, spends ${num(worst.end / best.end)}× as much.` : '');
  const narrow = W < 640;
  const labW = narrow ? 0 : Math.min(300, Math.max(...ss.map(s => name(s).length)) * 7.2 + 64);
  const m = {l: narrow ? 44 : 56, r: narrow ? 16 : labW + 36, t: 12, b: byTime ? 40 : 28};
  const ytop = niceMax(Math.max(...ss.map(s => s.end))), lg = S.log;
  const ylo = lg ? Math.pow(10, Math.floor(Math.log10(Math.min(...ss.flatMap(s => s.ys).filter(v => v > 0))))) : 0;
  const tmax = Math.max(...ss.map(s => s.mins || 0)) || 1, xstep = niceMax(tmax / 4);
  const xtop = byTime ? Math.ceil(tmax / xstep) * xstep : Math.max(1, vers.length - 1);
  const x = v => m.l + v / xtop * (W - m.l - m.r);
  const y = lg ? v => H - m.b - Math.log10(Math.max(v, ylo) / ylo) / Math.log10(ytop / ylo) * (H - m.t - m.b) :
    v => H - m.b - v / ytop * (H - m.t - m.b);
  const svg = el('svg', {viewBox: `0 0 ${W} ${H}`});
  const yticks = [];
  if (lg) { for (let p = ylo; p <= ytop * 1.001; p *= 10) [1, 2, 5].forEach(k => { if (p * k <= ytop * 1.001) yticks.push(p * k); }); }
  else for (let k = 0; k <= 4; k++) yticks.push(ytop * k / 4);
  yticks.forEach((v, k) => {
    el('line', {x1: m.l, x2: W - m.r, y1: y(v), y2: y(v), stroke: k ? 'var(--rule2)' : 'var(--rule)'}, svg);
    el('text', {x: m.l - 8, y: y(v) + 4, 'text-anchor': 'end'}, svg).textContent = tok(v);
  });
  el('text', {x: m.l + 4, y: m.t - 2}, svg).textContent = '↑ tokens so far' + (lg ? ', log scale' : '');
  const majors = new Set(t.majors);
  if (byTime) {
    for (let v = 0, k = 0; v <= xtop + 1e-9; v += xstep, k++) {
      if (k) el('line', {x1: x(v), x2: x(v), y1: m.t, y2: H - m.b, stroke: 'var(--rule2)'}, svg);
      el('text', {x: x(v), y: H - m.b + 18, 'text-anchor': 'middle'}, svg).textContent = num(v);
    }
    el('text', {x: W - m.r, y: H - 4, 'text-anchor': 'end'}, svg).textContent = 'agent minutes so far →';
  } else {
    vers.forEach((v, i) => { if (majors.has(i) && i > 0) el('line', {x1: x(i), x2: x(i), y1: m.t, y2: H - m.b, stroke: 'var(--rule)', 'stroke-dasharray': '3 3'}, svg); });
    xLabels(svg, vers, majors, x, H - m.b + 18, narrow);
  }
  const models = uniq(ss.map(s => s.e.model));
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
      el('path', {d: `M${x(o.s.xs[o.s.li]) + 6} ${y(o.s.end)}H${W - m.r + 6}C${W - m.r + 18} ${y(o.s.end)} ${W - m.r + 14} ${o.yy} ${W - m.r + 30} ${o.yy}`, fill: 'none', stroke: `var(--s${o.s.e.sw})`, 'stroke-width': 1.5, opacity: byTime ? .35 : .6}, o.s.g);
    });
  }
  const cross = el('line', {y1: m.t, y2: H - m.b, stroke: 'var(--ink)', opacity: 0}, svg);
  keys('cost-keys', ss, name, s => s.end, narrow);
  box.appendChild(svg);
  const focus = s => { svg.classList.toggle('focus', !!s); ss.forEach(o => o.g.classList.toggle('on', o === s)); };
  const row = (s, v, on) => `<div class="row${on ? ' on' : ''}"><span><span class="sw s${s.e.sw}"></span>${esc(name(s))}</span><span>${tok(v)}</span></div>`;
  const move = ev => {
    const r = svg.getBoundingClientRect(), px = ev.clientX - r.left, py = ev.clientY - r.top;
    if (byTime) {
      // the nearest dot
      let hit = null, dd = Infinity;
      ss.forEach(s => s.ys.forEach((v, i) => {
        if (v === null || s.xs[i] === null) return;
        const d2 = (x(s.xs[i]) - px) ** 2 + (y(v) - py) ** 2;
        if (d2 < dd) { dd = d2; hit = {s, i}; }
      }));
      if (!hit || dd > 60 * 60) { focus(null); hideTip(box); return; }
      const {s, i} = hit;
      focus(s);
      tipAt(box, `<b>${esc(vers[i])}</b><div class="row thin"><span>${esc(name(s))}</span></div><div class="row"><span>Tokens so far</span><span>${tok(s.ys[i])}</span></div><div class="row"><span>Agent time so far</span><span>${num(s.xs[i])} min</span></div>`, x(s.xs[i]), y(s.ys[i]));
      return;
    }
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
function series(e, metric) {
  return (tracks.find(t => t.key === S.track) || {versions: []}).versions.map((_, i) => {
    const xs = e.done.map(r => metric === 'cum' ? r.cum[i] : metric === 'p99' ? r.cells[i].p99 : r.cells[i].s === 'none' ? null : metric === 'cb' ? r.cells[i].cb * 60 : r.cells[i][metric])
      .filter(v => v !== null && v !== undefined && !(ZERO_IS_MISSING.has(metric) && v === 0));
    return xs.length ? mean(xs) : null;
  });
}
function drawLines(es) {
  const box = $('lines'), t = tracks.find(t => t.key === S.track);
  const W = box.clientWidth, H = box.clientHeight;
  box.innerHTML = '';
  if (!W || !t) return;
  const vers = t.versions, M = METRICS[S.metric];
  $('lines-keys').innerHTML = '';
  $('lines-note').textContent = (M.note || '') + (M.phase ? ' Clock time is how long it took on the wall; CPU time is the processor work done in it, which is above the clock time when several cores work at once and far below it while a process waits.' : '');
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
    ['Tokens', r => r.tokens, tok], ['Spend', r => r.cost, money], ['Agent clock min', r => r.hours * 60, num], ['Agent CPU min', r => r.cpu.agent, num], ['Build clock min', r => r.bm, num], ['Build CPU min', r => r.cpu.build, num], ['Tests CPU min', r => r.cpu.svc, num],
    ['Fix rounds', r => r.fix, num], ['Clean first try', r => r.first, v => num(v) + '/' + V],
    ['Tool calls', code('tools'), int], ['Test runs', code('testruns'), num], ['curl', code('curl'), num], ['Builds', code('builds'), num],
    ['Crashes', r => r.crashes, num],
    ['Compute', r => r.cpu.usd, v => '$' + v.toFixed(3)],
  ];
  const codes = [
    ['Code lines', code('lines'), int], ['Lines changed', code('churn'), int], ['Tests written', code('tests'), int],
    ['Tests, share of code', code('testshare'), pct], ['Dependencies', code('deps'), num], ['Files touched per release', code('touched'), num],
    ['Rewrites', code('rewrites'), num], ['First release\'s code left', code('survival'), pct], ['Regressions', code('regressions'), num],
  ];
  const table = (cols, id) => {
    $(id).innerHTML = !live.length ? '' : `<thead><tr><th></th>${cols.map(c => `<th class="n">${esc(c[0])}</th>`).join('')}</tr></thead><tbody>` +
      live.map(e => `<tr>${who(e)}${cols.map(c => stat(e, c[1], c[2])).join('')}</tr>`).join('') + '</tbody>';
  };
  table(work, 'work'); table(codes, 'code');
  $('code-note').textContent = live.some(e => e.done.some(r => r.code)) ?
    'Clock time is how long a phase took on the wall; CPU time is the processor work done in it. Agent: the agent working, its own builds and tests included. Build: the graded build after it says done. Tests: the service and database under the hidden tests and load. Clean first try: releases that passed the tests and the speed gate with no fix round. Test runs, curl and builds count the agent\'s own shell commands. Rewrites: releases that kept under 40% of the code before. Regressions: tests that passed at the end of one release and failed on the next one\'s first try.' :
    'These runs were added without their workspace, so the code was not measured.';
}

// compute: CPU minutes per run, split by container, and what they mean at
// scale: cores busy with many agents developing at once, and building the
// code in CI
const R = D.rates || {cloud: {}, ci: {}};
function drawCompute(es) {
  const box = $('cpu'), live = es.filter(e => e.done.length);
  if (!live.length) { box.innerHTML = '<p class="empty">No complete runs match these filters.</p>'; $('cpu-title').textContent = 'Compute per run'; $('cpu-sub').textContent = ''; $('cpu-warn').textContent = ''; $('cpu-note').textContent = ''; return; }
  const m = (e, f) => mean(e.done.map(f));
  const A = R.agents || 100, N = (R.ci.builds || 0).toLocaleString('en');
  const rows = live.map(e => ({e, agent: m(e, r => r.cpu.agent), build: m(e, r => r.cpu.build), svc: m(e, r => r.cpu.svc),
    usd: m(e, r => r.cpu.usd), ci: m(e, r => r.cpu.ci), pb: m(e, r => r.cpu.pb), cores: m(e, r => r.cpu.cores), wait: m(e, r => r.bm), tokens: e.cost}));
  rows.forEach(x => { x.total = x.agent + x.build + x.svc; x.fleet = x.cores * A; x.hour = x.fleet * R.cloud.vcpu_hour; });
  rows.sort((a, b) => b.fleet - a.fleet);
  const max = Math.max(...rows.map(x => x.total)) || 1;
  const top = rows[0], low = rows[rows.length - 1];
  const share = x => x.tokens ? 100 * x.usd / x.tokens : null;
  const shares = rows.map(share).filter(v => v !== null);
  const lo = Math.min(...shares), hi = Math.max(...shares);
  // a ranking is only named when the rows ran the same setups
  const mix = mixNote(live);
  $('cpu-warn').textContent = mix;
  $('cpu-title').textContent = mix ? `Cores for ${A} agents, ${({lang: 'by language', model: 'by model', harness: 'by harness'})[S.group]}` :
    rows.length > 1 && low.fleet > 0 ?
    `${A} ${shortLabel(top.e, es)} agents keep ${Math.round(top.fleet)} cores busy; ${shortLabel(low.e, es)} needs ${Math.round(low.fleet)}` :
    `${A} agents keep ${Math.round(top.fleet)} cores busy`;
  $('cpu-sub').textContent = `What developing costs in machines. A run's CPU, mostly compiling, spread over its wall time, times ${A} agents working at once. ` +
    `In dollars it is ${!shares.length ? '–' : lo.toFixed(2) === hi.toFixed(2) ? hi.toFixed(2) + '%' : lo.toFixed(2) + '–' + hi.toFixed(2) + '%'} of the token spend; the cost is cores, and time waiting on the compiler.`;
  const usd = v => v < 0.01 ? '<$0.01' : '$' + v.toFixed(2);
  box.innerHTML = rows.map(x => `<div class="rk" role="listitem">
      <span class="n"></span>
      <span class="who"><span class="sw s${x.e.sw}"></span>${esc(title(x.e))}<small>${esc(detail(x.e))}</small></span>
      <span class="val"><b>${Math.round(x.fleet)} cores</b> for ${A} agents (${usd(x.hour)}/h) · ${num(x.wait)} min waiting on builds · ${num(x.total)} CPU-min a run · ${N} CI builds ${usd(x.ci)}</span>
      <span class="track2 plain" title="${esc(`CPU-minutes per run: builds ${num(x.build)}, agent ${num(x.agent)}, service ${num(x.svc)}; ${usd(x.usd)} at cloud price (${share(x) !== null ? share(x).toFixed(2) + '% of tokens' : '–'}); a graded build is ${num(x.pb)} CPU-seconds`)}">${[['build', x.build], ['agent', x.agent], ['svc', x.svc]].map(([k, v]) => `<span class="fill part ${k} s${x.e.sw}" style="width:${100 * v / max}%"></span>`).join('')}</span>
    </div>`).join('');
  $('cpu-note').innerHTML = `Bars: CPU minutes per run, measured from each container's cgroup. Cores: the agent's container and the graded builds, CPU time over the run's wall time. Waiting: wall time of the graded builds, every round. ` +
    `Priced at ${esc(R.cloud.name)}, $${R.cloud.vcpu_hour} per vCPU-hour and $${R.cloud.gb_hour} per GB-hour (<a href="${esc(R.cloud.source)}">source</a>, ${esc(R.as_of)}). ` +
    `CI builds: the mean graded build's CPU time on a ${esc(R.ci.name)} at $${R.ci.per_minute} a minute (<a href="${esc(R.ci.source)}">source</a>), all ${R.ci.cores} cores busy, so the least it would cost. ` +
    `Graded builds keep the dependency and compile caches between releases, like CI with a cache. The agent's container counts the harness too, so its own builds can't be told apart from it.`;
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

// A process that ran used some CPU and memory: zero means not measured.
const ZERO_IS_MISSING = new Set(['mem', 'ca', 'cb', 'cs']);
// Tabs with nothing to draw for the runs in view are hidden.
function syncTabs(es) {
  const live = es.filter(e => e.done.length);
  document.querySelectorAll('.tabs [data-metric]').forEach(b => {
    const m = b.dataset.metric;
    b.hidden = m !== 'cum' && !live.some(e => series(e, m).some(v => v !== null));
  });
  const cur = document.querySelector(`.tabs [data-metric="${S.metric}"]`);
  if (!cur || cur.hidden) {
    S.metric = 'cum';
    document.querySelectorAll('.tabs [data-metric]').forEach(o => o.setAttribute('aria-selected', o.dataset.metric === 'cum' ? 'true' : 'false'));
  }
}
// one chart, many measures: the running token cost has its own view
function showTab() {
  syncTabs(entriesOf(view()));
  const cum = S.metric === 'cum';
  $('cost-view').hidden = !cum; $('cost-opts').hidden = !cum; $('lines-view').hidden = cum;
  const es = entriesOf(view());
  if (cum) drawCost(es);
  else {
    const b = document.querySelector(`[data-metric="${S.metric}"]`);
    $('cost-title').textContent = (b ? b.textContent : '') + ', release by release';
    drawLines(es);
  }
}
function render() {
  const rs = view(), es = entriesOf(rs);
  const t = tracks.find(t => t.key === S.track), V = t ? t.versions.length : 0;
  $('f-count').textContent = `${rs.length} run${rs.length === 1 ? '' : 's'}`;
  showTab(); drawRuns(es); drawCompute(es); drawWork(es, V); drawTable(es, V);
}
syncFilters();
[['f-track', 'track'], ['f-model', 'model'], ['f-hv', 'hv'], ['f-lang', 'lang'], ['f-group', 'group']].forEach(([id, k]) => {
  $(id).addEventListener('change', ev => { S[k] = ev.target.value; syncFilters(); render(); });
});
document.querySelectorAll('.seg').forEach(seg => seg.addEventListener('click', ev => {
  const b = ev.target.closest('button');
  if (!b) return;
  seg.querySelectorAll('button').forEach(o => o.setAttribute('aria-selected', o === b ? 'true' : 'false'));
  if (b.dataset.x) { S.x = b.dataset.x; drawCost(entriesOf(view())); return; }
  if (b.dataset.scale) { S.log = b.dataset.scale === 'log'; drawCost(entriesOf(view())); return; }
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
