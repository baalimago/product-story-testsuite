{
const D = JSON.parse(document.getElementById('psts-data').textContent);
const NS = 'http://www.w3.org/2000/svg';
const esc = s => String(s).replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const num = v => v >= 100 ? Math.round(v).toLocaleString('en') : (Math.round(v * 10) / 10).toString();
const tok = v => v >= 1e6 ? num(v / 1e6) + 'M' : v >= 1e3 ? num(v / 1e3) + 'k' : num(v);
const money = v => v >= 100 ? '$' + Math.round(v) : '$' + v.toFixed(2);
const METRICS = {
  cum: {fmt: money, axis: v => '$' + num(v), note: 'Dollars spent so far, as the harness reported them. The steeper the line, the more a release cost.'},
  cost: {fmt: money, axis: v => '$' + num(v), note: 'Dollars spent on each release, fix rounds included.'},
  tokens: {fmt: tok, axis: tok, note: 'Tokens per release: input, output and cache, as counted by the metering proxy. Most are cache reads.'},
  minutes: {fmt: v => num(v) + ' min', axis: v => num(v) + 'm', note: 'Minutes the agent worked on each release, fix rounds included.'},
  fix: {fmt: v => num(v), axis: v => num(v), note: 'Fix rounds needed. ' + 'At the most, a release gets the rounds in the setup below; failing after the last one fails the release.'},
  mem: {fmt: v => num(v) + ' MiB', axis: v => num(v), note: 'Peak memory of the running service during tests and load, in MiB.'},
  p99: {fmt: v => num(v) + ' ms', axis: v => num(v), note: 'p99 latency of the mixed load scenario, in ms, where it ran. Above the speed gate’s timeout the release fails.'},
};
const vers = D.versions, langs = D.langs || [], runs = D.runs || [];

function niceMax(v) {
  if (!(v > 0)) return 1;
  const p = Math.pow(10, Math.floor(Math.log10(v))), m = v / p;
  return (m <= 1 ? 1 : m <= 2 ? 2 : m <= 2.5 ? 2.5 : m <= 5 ? 5 : 10) * p;
}
function means(metric) {
  return langs.map(l => {
    const rs = runs.filter(r => r.lang === l.key && r.complete);
    const vals = vers.map((_, i) => {
      const xs = rs.map(r => r.metrics[metric][i]).filter(x => x !== null && x !== undefined);
      return xs.length ? xs.reduce((a, b) => a + b, 0) / xs.length : null;
    });
    return {l, vals};
  });
}
function el(tag, attrs, parent) {
  const e = document.createElementNS(NS, tag);
  for (const k in attrs) e.setAttribute(k, attrs[k]);
  if (parent) parent.appendChild(e);
  return e;
}
function path(vals, x, y) {
  let d = '', pen = false;
  vals.forEach((v, i) => {
    if (v === null || v === undefined) { pen = false; return; }
    d += (pen ? 'L' : 'M') + x(i).toFixed(1) + ' ' + y(v).toFixed(1);
    pen = true;
  });
  return d;
}

function draw(box, metric) {
  const M = METRICS[metric];
  const W = box.clientWidth, H = box.clientHeight;
  if (!W || !H) return;
  box.innerHTML = '';
  const narrow = W < 560;
  const m = {l: narrow ? 44 : 56, r: narrow ? 74 : 104, t: 14, b: 30};
  const all = runs.flatMap(r => r.metrics[metric]).filter(v => v !== null);
  const top = niceMax(Math.max(0, ...all));
  const x = i => m.l + (vers.length < 2 ? 0 : i * (W - m.l - m.r) / (vers.length - 1));
  const y = v => H - m.b - v / top * (H - m.t - m.b);
  const svg = el('svg', {viewBox: `0 0 ${W} ${H}`, width: W, height: H});
  // grid and y axis
  for (let k = 0; k <= 4; k++) {
    const v = top * k / 4, yy = y(v);
    el('line', {x1: m.l, x2: W - m.r, y1: yy, y2: yy, stroke: 'var(--rule2)', 'stroke-width': k ? 1 : 1.5, ...(k ? {} : {stroke: 'var(--rule)'})}, svg);
    el('text', {x: m.l - 8, y: yy + 4, 'text-anchor': 'end'}, svg).textContent = M.axis(v);
  }
  // majors and x labels
  const majors = new Set(D.majors || []);
  vers.forEach((v, i) => {
    if (majors.has(i) && i > 0) el('line', {x1: x(i), x2: x(i), y1: m.t, y2: H - m.b, stroke: 'var(--rule)', 'stroke-dasharray': '3 3'}, svg);
    const show = !narrow || majors.has(i) || i === vers.length - 1;
    if (show) {
      const t = el('text', {x: x(i), y: H - m.b + 18, 'text-anchor': 'middle'}, svg);
      t.textContent = v;
      if (majors.has(i)) t.setAttribute('class', 'lab');
    }
  });
  // single runs, thin
  runs.forEach(r => {
    el('path', {d: path(r.metrics[metric], x, y), fill: 'none', stroke: `var(--s${Math.min(r.slot, 4)})`, 'stroke-width': 1.25, opacity: r.complete ? .4 : .3, 'stroke-dasharray': r.complete ? '' : '4 3'}, svg);
  });
  // language means, thick, labelled at the end
  const ms = means(metric);
  const ends = [];
  ms.forEach(({l, vals}) => {
    const c = `var(--s${Math.min(l.slot, 4)})`;
    el('path', {d: path(vals, x, y), fill: 'none', stroke: c, 'stroke-width': 2.5, 'stroke-linejoin': 'round'}, svg);
    vals.forEach((v, i) => { if (v !== null) el('circle', {cx: x(i), cy: y(v), r: 3.5, fill: c, stroke: 'var(--bg)', 'stroke-width': 1.5}, svg); });
    let last = -1;
    vals.forEach((v, i) => { if (v !== null) last = i; });
    if (last >= 0) ends.push({l, yy: y(vals[last]), xx: x(last), c});
  });
  ends.sort((a, b) => a.yy - b.yy);
  for (let i = 1; i < ends.length; i++) if (ends[i].yy - ends[i - 1].yy < 16) ends[i].yy = ends[i - 1].yy + 16;
  ends.forEach(e => {
    const t = el('text', {x: W - m.r + 10, y: e.yy + 4, class: 'lab'}, svg);
    t.textContent = e.l.name;
  });
  // hover
  const cross = el('line', {y1: m.t, y2: H - m.b, stroke: 'var(--ink)', 'stroke-width': 1, opacity: 0}, svg);
  const hit = el('rect', {x: m.l - 10, y: 0, width: W - m.l - m.r + 20, height: H, fill: 'transparent'}, svg);
  box.appendChild(svg);
  const tip = document.createElement('div');
  tip.className = 'tip'; tip.hidden = true; box.appendChild(tip);
  const move = ev => {
    const r = svg.getBoundingClientRect();
    const px = ev.clientX - r.left;
    const i = Math.max(0, Math.min(vers.length - 1, Math.round((px - m.l) / ((W - m.l - m.r) / Math.max(1, vers.length - 1)))));
    cross.setAttribute('x1', x(i)); cross.setAttribute('x2', x(i)); cross.setAttribute('opacity', .35);
    const rows = ms.filter(o => o.vals[i] !== null).sort((a, b) => b.vals[i] - a.vals[i])
      .map(o => `<div class="row"><span><span class="sw s${Math.min(o.l.slot, 4)}"></span>${esc(o.l.name)}</span><span>${M.fmt(o.vals[i])}</span></div>`).join('');
    const singles = runs.filter(r => r.metrics[metric][i] !== null)
      .map(r => `<div class="row thin"><span>${esc(r.label)}${r.complete ? '' : ' (stopped)'}</span><span>${M.fmt(r.metrics[metric][i])}</span></div>`).join('');
    tip.innerHTML = `<b>${esc(vers[i])}</b>${rows || '<div class="row thin"><span>no data</span></div>'}${singles}`;
    tip.hidden = false;
    const tw = tip.offsetWidth, left = x(i) + 14 + tw > W ? x(i) - 14 - tw : x(i) + 14;
    tip.style.left = Math.max(0, left) + 'px';
    tip.style.top = m.t + 'px';
  };
  hit.addEventListener('pointermove', move);
  hit.addEventListener('pointerdown', move);
  hit.addEventListener('pointerleave', () => { tip.hidden = true; cross.setAttribute('opacity', 0); });
}

const charts = [];
document.querySelectorAll('[data-chart]').forEach(box => {
  const c = {box, metric: box.dataset.chart === 'switch' ? 'cum' : box.dataset.chart};
  charts.push(c);
  const ro = new ResizeObserver(() => draw(c.box, c.metric));
  ro.observe(box);
});
const note = document.getElementById('metric-note');
const setNote = k => { if (note) note.textContent = METRICS[k].note; };
setNote('cum');
document.querySelectorAll('.seg').forEach(seg => {
  const target = charts.find(c => c.box.id === seg.dataset.for);
  const pick = b => {
    seg.querySelectorAll('button').forEach(o => o.setAttribute('aria-selected', o === b ? 'true' : 'false'));
    if (target) { target.metric = b.dataset.metric; draw(target.box, target.metric); }
    setNote(b.dataset.metric);
    try { localStorage.setItem('psts-metric', b.dataset.metric); } catch (e) {}
  };
  seg.addEventListener('click', e => { const b = e.target.closest('button'); if (b) pick(b); });
  let saved = null;
  try { saved = localStorage.getItem('psts-metric'); } catch (e) {}
  const b = saved && seg.querySelector(`[data-metric="${saved}"]`);
  if (b) pick(b);
});
}
