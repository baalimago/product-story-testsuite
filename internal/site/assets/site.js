{
const D = JSON.parse(document.getElementById('psts-data').textContent);
const NS = 'http://www.w3.org/2000/svg';
const $ = id => document.getElementById(id);
const esc = s => String(s).replace(/[&<>"']/g, c => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'}[c]));
const num = v => v >= 100 ? Math.round(v).toLocaleString('en') : (Math.round(v * 10) / 10).toString();
const tok = v => v >= 1e6 ? num(v / 1e6) + 'M' : v >= 1e3 ? num(v / 1e3) + 'k' : num(v);
const money = v => v >= 100 ? '$' + Math.round(v) : '$' + v.toFixed(2);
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
const METRICS = {
  cum: {fmt: money, axis: v => '$' + num(v)},
  c: {fmt: money, axis: v => '$' + num(v)},
  t: {fmt: tok, axis: tok},
  m: {fmt: v => num(v) + ' min', axis: v => num(v)},
  mem: {fmt: v => num(v) + ' MiB', axis: v => num(v)},
  p99: {fmt: v => num(v) + ' ms', axis: v => num(v)},
};
const runs = (D.runs || []).map(r => {
  let sum = 0;
  r.cum = r.cells.map(c => c.s === 'none' ? null : (sum += c.c));
  return r;
});
const tracks = D.tracks || [];
const S = {track: tracks.length ? tracks[0].key : '', model: '', hv: '', lang: '', metric: 'cum'};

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
    const k = [r.lang, r.model, r.harness, r.hv].join('|');
    if (!by.has(k)) by.set(k, {key: k, lang: r.lang, model: r.model, harness: r.harness, hv: r.hv, runs: []});
    by.get(k).runs.push(r);
  });
  const es = [...by.values()].map(e => {
    const done = e.runs.filter(r => r.complete);
    e.done = done;
    e.passed = mean(done.map(r => r.passed));
    e.streak = mean(done.map(r => r.streak));
    e.cost = mean(done.map(r => r.cost));
    e.tokens = mean(done.map(r => r.tokens));
    e.hours = mean(done.map(r => r.hours));
    e.per = e.passed ? e.cost / e.passed : null;
    return e;
  });
  es.sort((a, b) => (a.passed === null) - (b.passed === null) || (b.passed - a.passed) || (a.cost - b.cost));
  return es;
}
function detail(e) { return modelName(e.model) + ' · ' + harnessName(e.harness) + ' ' + e.hv; }
function shortLabel(e, es) {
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
  $('lead-title').textContent = top.passed === null ? 'Leaderboard' :
    `${langName(top.lang)} on ${modelName(top.model)} leads: ${num(top.passed)} of ${V} releases` + (top.done.length === 1 ? ' (1 run)' : '');
  let rank = 0;
  box.innerHTML = es.map(e => {
    const ok = e.passed !== null;
    if (ok) rank++;
    const ticks = e.done.map(r => `<span class="tick" style="left:calc(${100 * r.passed / V}% - 1px)"></span>`).join('');
    return `<div class="rk" role="listitem">
      <span class="n">${ok ? rank : '–'}</span>
      <span class="who"><span class="sw s${slot(e.lang)}"></span>${esc(langName(e.lang))}<small>${esc(detail(e))}</small></span>
      <span class="val">${ok ? `<b>${num(e.passed)}</b>/${V} · ${money(e.cost)} · ${e.done.length} run${e.done.length === 1 ? '' : 's'}` : 'stopped early'}</span>
      <span class="track2" style="--n:${V}"><span class="fill s${slot(e.lang)}" style="width:${ok ? 100 * e.passed / V : 0}%"></span><span class="ticks"></span>${e.done.length > 1 ? ticks : ''}</span>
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

// cost against distance
function drawScatter(rs, es, V) {
  const box = $('scatter');
  const W = box.clientWidth, H = box.clientHeight;
  box.innerHTML = '';
  if (!W || !rs.length) return;
  const m = {l: 40, r: 16, t: 12, b: 42};
  const xmax = niceMax(Math.max(...rs.map(r => r.cost)) * 1.05);
  const x = v => m.l + v / xmax * (W - m.l - m.r), y = v => H - m.b - v / V * (H - m.t - m.b);
  const svg = el('svg', {viewBox: `0 0 ${W} ${H}`});
  for (let k = 0; k <= 4; k++) {
    const v = xmax * k / 4;
    el('line', {x1: x(v), x2: x(v), y1: m.t, y2: H - m.b, stroke: 'var(--rule2)'}, svg);
    el('text', {x: x(v), y: H - m.b + 17, 'text-anchor': 'middle'}, svg).textContent = '$' + num(v);
  }
  const step = V > 10 ? 5 : 2;
  for (let v = 0; v <= V; v += step) {
    el('line', {x1: m.l, x2: W - m.r, y1: y(v), y2: y(v), stroke: v ? 'var(--rule2)' : 'var(--rule)'}, svg);
    el('text', {x: m.l - 8, y: y(v) + 4, 'text-anchor': 'end'}, svg).textContent = v;
  }
  el('line', {x1: m.l, x2: W - m.r, y1: y(V), y2: y(V), stroke: 'var(--rule)', 'stroke-dasharray': '3 3'}, svg);
  el('text', {x: W - m.r, y: H - 6, 'text-anchor': 'end'}, svg).textContent = 'spend per run →';
  el('text', {x: m.l + 4, y: y(V) - 6}, svg).textContent = 'all ' + V + ' releases';
  rs.forEach(r => {
    const c = `var(--s${slot(r.lang)})`;
    const d = el('circle', {cx: x(r.cost), cy: y(r.passed), r: 7, fill: r.complete ? c : 'var(--bg)', stroke: r.complete ? 'var(--bg)' : c, 'stroke-width': 2, tabindex: 0}, svg);
    const show = () => tipAt(box, `<b>${esc(langName(r.lang))}</b><div class="row thin"><span>${esc(modelName(r.model))} · ${esc(harnessName(r.harness))} ${esc(r.hv)}</span></div><div class="row"><span>Releases passed</span><span>${r.passed}/${V}</span></div><div class="row"><span>Spend</span><span>${money(r.cost)}</span></div><div class="row thin"><span>${esc(runDate(r))} UTC${r.complete ? '' : ' · stopped'}</span></div>`, x(r.cost), y(r.passed));
    d.addEventListener('pointerenter', show); d.addEventListener('focus', show);
    d.addEventListener('pointerleave', () => hideTip(box)); d.addEventListener('blur', () => hideTip(box));
  });
  // label each entry at its mean, nudged apart
  const labs = es.filter(e => e.passed !== null).slice(0, 6).map(e => ({e, x: x(e.cost), y: y(e.passed)}));
  labs.sort((a, b) => a.y - b.y);
  for (let i = 1; i < labs.length; i++) if (Math.abs(labs[i].x - labs[i - 1].x) < 90 && labs[i].y - labs[i - 1].y < 15) labs[i].y = labs[i - 1].y + 15;
  labs.forEach(l => {
    const right = l.x < W - 110;
    el('text', {x: l.x + (right ? 12 : -12), y: l.y - 9, 'text-anchor': right ? 'start' : 'end', class: 'lab'}, svg).textContent = shortLabel(l.e, es);
  });
  box.appendChild(svg);
}

// through the story
function series(e, metric) {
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
  const ss = es.filter(e => e.done.length).map(e => ({e, vals: series(e, S.metric)}));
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
    const c = `var(--s${slot(e.lang)})`, dash = ['', '6 4', '2 3', '10 3 2 3'][models.indexOf(e.model) % 4];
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
      .map(s => `<div class="row"><span><span class="sw s${slot(s.e.lang)}"></span>${esc(shortLabel(s.e, es))}</span><span>${M.fmt(s.vals[i])}</span></div>`).join('');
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
    h += `<div class="bg" role="row"><span class="bl" role="rowheader"><span class="sw s${slot(e.lang)}"></span>${esc(langName(e.lang))}<small>${esc(detail(e))}</small></span></div>`;
    e.runs.forEach(r => {
      h += `<div class="br${r.complete ? '' : ' partial'}" role="row"><span class="bl" role="rowheader">${esc(runDate(r))}${r.complete ? '' : ' <em>stopped</em>'}</span>` +
        r.cells.map((c, i) => `<span class="c ${c.s}" role="cell" title="${esc(t.versions[i] + ': ' + STATUS[c.s] + (c.s === 'fixed' ? ' (' + c.f + ')' : '') + (c.w ? ': ' + c.w : '') + (c.s !== 'none' ? ' · ' + money(c.c) : ''))}">${c.s === 'fixed' ? c.f : GLYPH[c.s]}</span>`).join('') + '</div>';
    });
  });
  box.innerHTML = h;
}

// table view
function drawTable(es, V) {
  let rank = 0;
  $('table').innerHTML = `<thead><tr><th class="n">#</th><th>Language</th><th>Model</th><th>Harness</th><th class="n">Runs</th><th class="n">Passed</th><th class="n">In a row</th><th class="n">Spend</th><th class="n">Per release</th><th class="n">Tokens</th><th class="n">Agent h</th></tr></thead><tbody>` +
    es.map(e => {
      const ok = e.passed !== null;
      if (ok) rank++;
      const f = (v, g) => v === null ? '–' : g(v);
      return `<tr><td class="n">${ok ? rank : '–'}</td><td><span class="sw s${slot(e.lang)}"></span>${esc(langName(e.lang))}</td><td>${esc(modelName(e.model))}</td><td>${esc(harnessName(e.harness))} ${esc(e.hv)}</td><td class="n">${e.done.length}${e.runs.length > e.done.length ? ' +' + (e.runs.length - e.done.length) : ''}</td><td class="n">${f(e.passed, v => num(v) + '/' + V)}</td><td class="n">${f(e.streak, num)}</td><td class="n">${f(e.cost, money)}</td><td class="n">${f(e.per, money)}</td><td class="n">${f(e.tokens, tok)}</td><td class="n">${f(e.hours, num)}</td></tr>`;
    }).join('') + '</tbody>';
}

function render() {
  const rs = view(), es = entriesOf(rs);
  const t = tracks.find(t => t.key === S.track), V = t ? t.versions.length : 0;
  $('f-count').textContent = `${rs.length} run${rs.length === 1 ? '' : 's'}`;
  drawRank(es, V); drawScatter(rs, es, V); drawLines(es); drawRuns(es); drawTable(es, V);
}
syncFilters();
[['f-track', 'track'], ['f-model', 'model'], ['f-hv', 'hv'], ['f-lang', 'lang']].forEach(([id, k]) => {
  $(id).addEventListener('change', ev => { S[k] = ev.target.value; syncFilters(); render(); });
});
document.querySelectorAll('.seg').forEach(seg => seg.addEventListener('click', ev => {
  const b = ev.target.closest('button');
  if (!b) return;
  seg.querySelectorAll('button').forEach(o => o.setAttribute('aria-selected', o === b ? 'true' : 'false'));
  S.metric = b.dataset.metric;
  drawLines(entriesOf(view()));
}));
render();
let pending = 0;
const ro = new ResizeObserver(() => { cancelAnimationFrame(pending); pending = requestAnimationFrame(() => { const rs = view(), es = entriesOf(rs), t = tracks.find(t => t.key === S.track); drawScatter(rs, es, t ? t.versions.length : 0); drawLines(es); }); });
ro.observe($('scatter')); ro.observe($('lines'));
// Header ticker: the standings of the newest story, then what the product
// owner said last in each release.
(() => {
  const box = $('ticker'); if (!box) return;
  const items = entriesOf(runs.filter(r => r.track === (tracks[0] || {}).key)).filter(e => e.passed !== null).map((e, i) =>
    `<span><b>#${i + 1}</b><i class="sw s${slot(e.lang)}"></i><b>${esc(langName(e.lang))}</b> ${esc(modelName(e.model))} <i>${num(e.passed)}/${(tracks[0] || {versions: []}).versions.length} · ${money(e.cost)}</i></span>`);
  const said = (D.releases || []).map(r => {
    const t = (r.intro || '').match(/[^.!?]+[.!?]+["”]?/g) || [];
    return t.length ? `<span><i>PO, ${esc(r.version)}:</i><q>${esc(t[t.length - 1].trim())}</q></span>` : '';
  }).filter(Boolean);
  const mix = [];
  for (let i = 0; i < Math.max(items.length, said.length); i++) { if (items[i]) mix.push(items[i]); if (said[i]) mix.push(said[i]); }
  if (!mix.length) return;
  box.innerHTML = mix.join('') + `<span aria-hidden="true" style="display:contents">${mix.join('')}</span>`;
  box.style.setProperty('--tk', Math.max(30, mix.length * 6) + 's');
})();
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
