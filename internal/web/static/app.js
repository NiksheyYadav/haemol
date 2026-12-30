// Biomarkly web app. No build step. All text from the server is added with textContent (never innerHTML).
const $app = document.getElementById('app');
const $nav = document.getElementById('nav');
let cfg = {};
let signedIn = false;
let pdfjs = null;
let pendingScroll = null;

function h(tag, attrs, ...kids) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === false || v == null) continue;
    if (k === 'class') e.className = v;
    else if (k.startsWith('on')) e.addEventListener(k.slice(2), v);
    else if (k === 'value') e.value = v;
    else e.setAttribute(k, v === true ? '' : v);
  }
  for (const kid of kids.flat(Infinity)) {
    if (kid == null || kid === false) continue;
    e.append(kid.nodeType ? kid : document.createTextNode(String(kid)));
  }
  return e;
}

// setKids replaces the children of el. Null and false are skipped and nested lists are flattened.
function setKids(el, ...kids) {
  el.replaceChildren(...kids.flat(Infinity).filter(k => k != null && k !== false).map(k => (k.nodeType ? k : document.createTextNode(String(k)))));
}

// press() makes a clickable row work with the keyboard too (Enter or Space), not only the mouse.
function press(fn) {
  return { tabindex: '0', onclick: fn, onkeydown: (e) => { if (e.target === e.currentTarget && (e.key === 'Enter' || e.key === ' ')) { e.preventDefault(); fn(e); } } };
}

// svg builds a small stroke icon from path strings (static, never from server text).
const NS = 'http://www.w3.org/2000/svg';
function svgEl(tag, attrs) { const e = document.createElementNS(NS, tag); for (const [k, v] of Object.entries(attrs || {})) e.setAttribute(k, v); return e; }
const ICONS = {
  upload: ['M12 16V4', 'M7 9l5-5 5 5', 'M4 16v3a1 1 0 001 1h14a1 1 0 001-1v-3'],
  doc: ['M7 3h7l5 5v12a1 1 0 01-1 1H7a1 1 0 01-1-1V4a1 1 0 011-1z', 'M14 3v5h5', 'M9 13h6', 'M9 17h6'],
  eye: ['M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12z', 'M12 15a3 3 0 100-6 3 3 0 000 6z'],
  check: ['M5 12.5l4.5 4.5L19 7.5'],
  lock: ['M6 11V8a6 6 0 1112 0v3', 'M5 11h14v9H5z'],
  clock: ['M12 21a9 9 0 100-18 9 9 0 000 18z', 'M12 7v5l3 2'],
  ban: ['M12 21a9 9 0 100-18 9 9 0 000 18z', 'M5.6 5.6l12.8 12.8'],
  person: ['M12 12a4 4 0 100-8 4 4 0 000 8z', 'M4 21a8 8 0 0116 0'],
  clip: ['M9 4h6v3H9z', 'M7 5H5v16h14V5h-2', 'M9 12h6', 'M9 16h4'],
  target: ['M12 21a9 9 0 100-18 9 9 0 000 18z', 'M12 16a4 4 0 100-8 4 4 0 000 8z', 'M12 12h.01'],
  ruler: ['M3 8h18v8H3z', 'M7 8v4', 'M11 8v3', 'M15 8v4', 'M19 8v3'],
  cpu: ['M7 7h10v10H7z', 'M9 3v4', 'M15 3v4', 'M9 17v4', 'M15 17v4', 'M3 9h4', 'M3 15h4', 'M17 9h4', 'M17 15h4'],
};
function icon(name) {
  const s = svgEl('svg', { viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', 'stroke-width': '1.8', 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': 'true' });
  (ICONS[name] || []).forEach(d => s.append(svgEl('path', { d })));
  return s;
}
function ico(name) { return h('span', { class: 'ico' }, icon(name)); }

async function api(method, path, body, isForm) {
  const opt = { method, headers: { 'X-Biomarkly': '1' }, credentials: 'same-origin' };
  if (body && !isForm) { opt.headers['Content-Type'] = 'application/json'; opt.body = JSON.stringify(body); }
  if (isForm) opt.body = body;
  const r = await fetch(path, opt);
  let data = null;
  const ct = r.headers.get('content-type') || '';
  if (ct.includes('json')) data = await r.json().catch(() => null);
  if (!r.ok) {
    if (r.status === 401 && signedIn) { signedIn = false; renderNav(); location.hash = '#/'; }
    const e = new Error((data && data.error) || 'Something went wrong. Please try again.');
    e.status = r.status;
    throw e;
  }
  return data;
}

function msg(kind, text) { return h('div', { class: 'msg ' + kind, role: kind === 'err' ? 'alert' : 'status' }, text); }
function prefersReducedMotion() { return !!(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches); }

// ---------------- nav and sign-in dialog

function goSection(id) {
  const onHome = !location.hash || location.hash === '#/';
  if (onHome) { const el = document.getElementById(id); if (el) el.scrollIntoView({ behavior: prefersReducedMotion() ? 'auto' : 'smooth', block: 'start' }); return; }
  pendingScroll = id; location.hash = '#/';
}

function renderNav() {
  $nav.replaceChildren();
  if (signedIn) {
    $nav.append(h('a', { href: '#/reports' }, 'My reports'),
      h('a', { href: '#/accuracy', class: 'hide-xs' }, 'Accuracy'),
      h('span', { class: 'sep hide-xs' }),
      h('button', { class: 'ghost sm', onclick: async () => { await api('POST', '/api/logout').catch(() => {}); signedIn = false; renderNav(); location.hash = '#/'; route(); } }, 'Sign out'));
    return;
  }
  const link = (id, label) => h('a', { href: '#/', class: 'hide-sm', onclick: (e) => { e.preventDefault(); goSection(id); } }, label);
  $nav.append(link('demo', 'How it checks'), link('views', 'Two views'), link('compare', 'Compare'), h('a', { href: '#/accuracy', class: 'hide-sm' }, 'Accuracy'), link('faq', 'FAQ'),
    h('span', { class: 'sep hide-sm' }),
    h('button', { class: 'ghost sm', onclick: () => openAuth('login') }, 'Sign in'),
    cfg.signups_open === false ? null : h('button', { class: 'sm', onclick: () => openAuth('signup') }, 'Create account'));
}

let authDlg = null;
function openAuth(mode) {
  if (!authDlg) authDlg = buildAuth();
  authDlg.setMode(cfg.signups_open === false ? 'login' : mode);
  if (!authDlg.dlg.open) authDlg.dlg.showModal();
  authDlg.focus();
}

function buildAuth() {
  const email = h('input', { type: 'email', id: 'em', autocomplete: 'email', required: true });
  const pw = h('input', { type: 'password', id: 'pw', autocomplete: 'new-password', required: true, minlength: 10 });
  const agree = h('input', { type: 'checkbox', id: 'ag' });
  const out = h('div');
  let mode = 'signup';
  const title = h('h2', {}, 'Create your account');
  const lead = h('p', { class: 'small' });
  const submit = h('button', { type: 'submit' }, 'Create account');
  const agreeRow = h('div', { class: 'agree' }, agree, h('label', { for: 'ag' }, 'I am 18 or older and I agree to the ', h('a', { href: '#/privacy', onclick: () => dlg.close() }, 'privacy notice and terms'), '.'));
  const toggle = h('button', { type: 'button', class: 'ghost', onclick: () => setMode(mode === 'signup' ? 'login' : 'signup') }, '');
  const closed = h('div');
  function setMode(m) {
    if (cfg.signups_open === false) m = 'login';
    mode = m;
    title.textContent = mode === 'signup' ? 'Create your account' : 'Welcome back';
    lead.textContent = mode === 'signup' ? 'Email and password only. Your reports are deleted after ' + (cfg.retention_days || 7) + ' days unless you keep them.' : 'Sign in to see your reports.';
    submit.textContent = mode === 'signup' ? 'Create account' : 'Sign in';
    toggle.textContent = mode === 'signup' ? 'I already have an account' : 'Create a new account';
    toggle.style.display = cfg.signups_open === false ? 'none' : '';
    agreeRow.style.display = mode === 'signup' ? '' : 'none';
    pw.autocomplete = mode === 'signup' ? 'new-password' : 'current-password';
    setKids(closed, cfg.signups_open === false ? msg('warn', 'New sign-ups are paused for now. You can still sign in if you have an account.') : null);
    out.replaceChildren();
  }
  const form = h('form', { onsubmit: async (ev) => {
    ev.preventDefault(); out.replaceChildren(); submit.disabled = true;
    try {
      await api('POST', mode === 'signup' ? '/api/signup' : '/api/login', { email: email.value.trim(), password: pw.value, agree: agree.checked });
      signedIn = true; dlg.close(); pw.value = ''; renderNav(); location.hash = '#/reports'; route();
    } catch (e) { out.append(msg('err', e.message)); }
    submit.disabled = false;
  } }, title, lead, closed, h('label', { for: 'em' }, 'Email'), email, h('label', { for: 'pw' }, 'Password (at least 10 characters)'), pw, agreeRow,
    h('div', { class: 'row', style: 'margin-top:20px' }, submit, toggle), out);
  const dlg = h('dialog', { class: 'auth', 'aria-label': 'Account' }, h('button', { type: 'button', class: 'ghost x', onclick: () => dlg.close() }, 'Close'), form);
  dlg.addEventListener('click', (e) => { if (e.target === dlg) dlg.close(); });
  document.body.append(dlg);
  return { dlg, setMode, focus: () => email.focus() };
}

async function boot() {
  cfg = await fetch('/api/config').then(r => r.json()).catch(() => ({}));
  try { await api('GET', '/api/me'); signedIn = true; } catch { signedIn = false; }
  renderNav();
  window.addEventListener('hashchange', route);
  route();
}

let pollTimer = null;
let cleanup = null; // set by a page that runs timers or observers, called when the page changes
function route() {
  clearTimeout(pollTimer);
  if (cleanup) { cleanup(); cleanup = null; }
  window.scrollTo(0, 0);
  const hash = location.hash || '#/';
  const m = hash.match(/^#\/r\/([0-9a-f-]{36})$/);
  if (hash === '#/accuracy') return pageAccuracy();
  if (hash === '#/privacy') return pagePrivacy();
  if (!signedIn) { pageHome(); if (pendingScroll) { const id = pendingScroll; pendingScroll = null; requestAnimationFrame(() => goSection(id)); } return; }
  if (m) return pageReport(m[1]);
  return pageReports();
}

// ---------------- range bar: where a value sits inside the lab's own range

function num(s) { const m = String(s == null ? '' : s).replace(',', '.').match(/-?\d+(?:\.\d+)?/); return m ? parseFloat(m[0]) : NaN; }
function parseRange(s) {
  const t = String(s || '').replace(/,/g, '.');
  let m = t.match(/(-?\d+(?:\.\d+)?)\s*(?:-|\u2013|\u2014|to)\s*(-?\d+(?:\.\d+)?)/);
  if (m) { const a = parseFloat(m[1]), b = parseFloat(m[2]); if (b > a) return { lo: a, hi: b }; }
  m = t.match(/^\s*(?:<|\u2264|<=|up to|below)\s*(\d+(?:\.\d+)?)/i);
  if (m) return { lo: null, hi: parseFloat(m[1]) };
  m = t.match(/^\s*(?:>|\u2265|>=|above)\s*(\d+(?:\.\d+)?)/i);
  if (m) return { lo: parseFloat(m[1]), hi: null };
  return null;
}
function fmtN(n) { return Math.abs(n) >= 100 ? String(Math.round(n)) : String(Math.round(n * 100) / 100); }
// rangeBar returns null when the range or the value cannot be read, so nothing misleading is drawn.
function rangeBar(valueText, rangeText, flag) {
  const v = num(valueText), r = parseRange(rangeText);
  if (!r || !isFinite(v)) return null;
  let min, max;
  if (r.lo != null && r.hi != null) { const sp = r.hi - r.lo; min = r.lo - sp * 0.8; max = r.hi + sp * 0.8; if (r.lo >= 0 && min < 0) min = 0; }
  else if (r.hi != null) { min = 0; max = r.hi * 1.7; }
  else { min = r.lo * 0.2; max = r.lo * 2; }
  const pad = (max - min) * 0.06;
  min = Math.min(min, v - pad); max = Math.max(max, v + pad);
  const pct = (x) => Math.max(0, Math.min(100, ((x - min) / (max - min)) * 100));
  const zl = r.lo != null ? pct(r.lo) : 0, zr = r.hi != null ? pct(r.hi) : 100;
  const bar = h('div', { class: 'rb', role: 'img', 'aria-label': 'Value ' + fmtN(v) + ' on a bar. The lab range is ' + rangeText + '.' },
    h('div', { class: 'rb-track' }, h('div', { class: 'rb-zone', style: 'left:' + zl + '%;width:' + (zr - zl) + '%' }), h('div', { class: 'rb-mark ' + (flag || 'normal'), style: 'left:' + pct(v) + '%' })),
    h('div', { class: 'rb-labels' }, h('span', {}, r.lo != null ? fmtN(r.lo) : ''), h('span', {}, r.hi != null ? fmtN(r.hi) : '')));
  return bar;
}

// ---------------- landing

const FLAG_TEXT = { low: 'Low', high: 'High', normal: 'Normal', unknown: 'Not checked' };
// A made-up report for the demo. No value here belongs to a real person.
const SAMPLE = [
  { name: 'Haemoglobin', loinc: '718-7', val: '10.9', unit: 'g/dL', range: '12.0 - 15.5', flag: 'low',
    plain: 'Below the range your lab printed. Haemoglobin carries oxygen in the blood. Many things can lower it, so this is worth raising with your doctor.' },
  { name: 'Total cholesterol', loinc: '2093-3', val: '212', unit: 'mg/dL', range: '< 200', flag: 'high',
    plain: 'Above the range your lab printed. One result on its own says little. Your doctor can read it together with the rest of your report.' },
  { name: 'Fasting glucose', loinc: '1558-6', val: '92', unit: 'mg/dL', range: '70 - 99', flag: 'normal',
    plain: 'Inside the range your lab printed.' },
  { name: 'TSH', loinc: '3016-3', val: '2.4', unit: 'mIU/L', range: '0.4 - 4.0', flag: 'normal',
    plain: 'Inside the range your lab printed.' },
  { name: 'Ferritin', loinc: '2276-4', val: '18', unit: 'ng/mL', range: '15 - 150', flag: 'normal',
    plain: 'Inside the range your lab printed, near the lower end.' },
];
const FILLERS = [['Haematocrit', '36.1', '%', '36 - 46'], ['Platelets', '262', '10\u00B3/\u00B5L', '150 - 410']];

function offsetIn(el, root) { let x = 0, y = 0, e = el; while (e && e !== root) { x += e.offsetLeft; y += e.offsetTop; e = e.offsetParent; } return { x, y, w: el.offsetWidth, h: el.offsetHeight }; }

// heroStage is the signature moment: a scan line crosses a made-up lab report, a yellow box lands on a value,
// a line connects it to its result card, and the card shows the lab's range. Click a name to jump to it.
function heroStage() {
  let sel = -1, auto = !prefersReducedMotion(), timer = null, lineT = null, visible = true;
  const vals = SAMPLE.map(s => h('span', {}, s.val));
  const box = h('div', { class: 'hl-box' });
  const rowFor = (cells, cls) => h('tr', { class: cls }, cells.map((c, i) => h('td', { class: i === 1 ? 'num' : '' }, c)));
  const paper = h('div', { class: 'paper', 'aria-hidden': 'true' },
    h('div', { class: 'paper-head' },
      h('div', { class: 'paper-lab' }, 'Riverside Diagnostics', h('small', {}, 'Sample report. Every value is invented.')),
      h('div', { class: 'paper-meta' }, 'Sample Patient', h('br'), 'Collected 12 Mar 2026')),
    h('table', {},
      h('thead', {}, h('tr', {}, ['Test', 'Result', 'Unit', 'Reference range'].map(t => h('th', {}, t)))),
      h('tbody', {},
        rowFor([SAMPLE[0].name, vals[0], SAMPLE[0].unit, SAMPLE[0].range]),
        rowFor([FILLERS[0][0], FILLERS[0][1], FILLERS[0][2], FILLERS[0][3]], 'fade'),
        rowFor([SAMPLE[1].name, vals[1], SAMPLE[1].unit, SAMPLE[1].range]),
        rowFor([SAMPLE[2].name, vals[2], SAMPLE[2].unit, SAMPLE[2].range]),
        rowFor([FILLERS[1][0], FILLERS[1][1], FILLERS[1][2], FILLERS[1][3]], 'fade'),
        rowFor([SAMPLE[3].name, vals[3], SAMPLE[3].unit, SAMPLE[3].range]),
        rowFor([SAMPLE[4].name, vals[4], SAMPLE[4].unit, SAMPLE[4].range]))),
    h('div', { class: 'paper-foot' }, h('span', {}, 'Page 1 of 1'), h('span', {}, 'Ranges as printed by the lab')),
    box, h('div', { class: 'scan' }));

  const card = h('div', { class: 'rcard', role: 'group', 'aria-label': 'Result for the selected value' });
  const path = svgEl('path', { d: '' }), dotA = svgEl('circle', { r: '4.5', cx: '-20', cy: '-20' }), dotB = svgEl('circle', { r: '4.5', cx: '-20', cy: '-20' });
  const conn = svgEl('svg', { class: 'conn', 'aria-hidden': 'true' });
  conn.append(path, dotA, dotB);
  const inner = h('div', { class: 'stage-inner' }, paper, card, conn);
  const pickers = SAMPLE.map((s, i) => h('button', { type: 'button', 'aria-pressed': 'false', onclick: () => select(i, true) }, s.name));
  const stage = h('section', { class: 'stage', id: 'demo', 'aria-label': 'Example of a checked report' }, inner,
    h('div', { class: 'picker', role: 'group', 'aria-label': 'Choose a value to check' }, pickers),
    h('p', { class: 'stage-cap' }, 'A made-up report. Pick a value, and see where it was read and how it sits in the lab\u2019s range.'));

  function fill(i) {
    const s = SAMPLE[i];
    setKids(card,
      h('div', { class: 'rc-top' }, h('span', { class: 'rc-name' }, s.name), h('span', { class: 'chip ' + s.flag }, FLAG_TEXT[s.flag])),
      h('div', { class: 'rc-val' }, s.val, h('small', {}, s.unit)),
      rangeBar(s.val, s.range, s.flag),
      h('div', { class: 'rc-src' }, h('span', {}, 'Lab range, printed on the report: ', h('b', {}, s.range + ' ' + s.unit)), h('span', {}, 'Read from page 1, ', h('b', {}, 'native text'))),
      h('p', { class: 'rc-plain' }, s.plain));
    card.classList.remove('swap'); void card.offsetWidth; if (!prefersReducedMotion()) card.classList.add('swap');
  }
  function place(first) {
    if (sel < 0 || !paper.isConnected) return;
    const p = offsetIn(vals[sel], paper);
    if (!p.w) return;
    if (first) box.style.transition = 'none';
    box.style.left = (p.x - 7) + 'px'; box.style.top = (p.y - 4) + 'px'; box.style.width = (p.w + 14) + 'px'; box.style.height = (p.h + 8) + 'px';
    if (first) { void box.offsetWidth; box.style.transition = ''; }
    box.classList.add('on');
  }
  function drawLine() {
    if (sel < 0 || !inner.isConnected || getComputedStyle(conn).display === 'none') return;
    const sr = inner.getBoundingClientRect(), b = box.getBoundingClientRect(), c = card.getBoundingClientRect();
    if (!b.width || !c.width) return;
    const x1 = b.right - sr.left, y1 = b.top + b.height / 2 - sr.top, x2 = c.left - sr.left + 2;
    const y2 = Math.min(Math.max(y1, c.top - sr.top + 40), c.bottom - sr.top - 40), dx = (x2 - x1) * 0.55;
    path.setAttribute('d', 'M' + x1 + ' ' + y1 + ' C' + (x1 + dx) + ' ' + y1 + ' ' + (x2 - dx) + ' ' + y2 + ' ' + x2 + ' ' + y2);
    dotA.setAttribute('cx', x1); dotA.setAttribute('cy', y1); dotB.setAttribute('cx', x2); dotB.setAttribute('cy', y2);
    const len = path.getTotalLength();
    path.style.transition = 'none'; path.style.strokeDasharray = len; path.style.strokeDashoffset = prefersReducedMotion() ? 0 : len;
    void path.getBoundingClientRect();
    if (!prefersReducedMotion()) { path.style.transition = 'stroke-dashoffset .5s ease'; path.style.strokeDashoffset = 0; }
    conn.style.opacity = 1; dotA.style.opacity = dotB.style.opacity = 1;
  }
  function hideLine() { conn.style.opacity = 0; dotA.style.opacity = dotB.style.opacity = 0; }
  function select(i, byUser) {
    if (byUser) { auto = false; clearTimeout(timer); }
    const first = sel < 0;
    sel = i;
    pickers.forEach((b, j) => b.setAttribute('aria-pressed', String(j === i)));
    fill(i); place(first); hideLine();
    clearTimeout(lineT); lineT = setTimeout(drawLine, first || prefersReducedMotion() ? 60 : 520);
  }
  function loop() {
    clearTimeout(timer);
    if (!auto || !visible) return;
    timer = setTimeout(() => { select((sel + 1) % SAMPLE.length, false); loop(); }, 3600);
  }
  stage.addEventListener('focusin', () => { auto = false; clearTimeout(timer); });
  // everything below needs the element to be on the page
  requestAnimationFrame(() => {
    select(0, false);
    if (document.fonts && document.fonts.ready) document.fonts.ready.then(() => { place(true); drawLine(); });
    if (window.ResizeObserver) { const ro = new ResizeObserver(() => { place(); clearTimeout(lineT); lineT = setTimeout(drawLine, 120); }); ro.observe(inner); stage._ro = ro; }
    if (window.IntersectionObserver) {
      const io = new IntersectionObserver((es) => { visible = es[0].isIntersecting; stage.classList.toggle('paused', !visible); if (visible) loop(); else clearTimeout(timer); }, { threshold: 0.2 });
      io.observe(stage); stage._io = io;
    }
    loop();
  });
  stage._stop = () => { clearTimeout(timer); clearTimeout(lineT); if (stage._ro) stage._ro.disconnect(); if (stage._io) stage._io.disconnect(); };
  return stage;
}

function accSummary(sb) {
  if (!sb || !sb.total) return h('div', { class: 'panel' }, h('p', { class: 'small' }, 'No scoreboard has been generated yet.'));
  const t = sb.total;
  const bars = (sb.reports || []).map(r => h('div', { class: 'acc-bar' }, h('span', {}, String(r.id).replace(/^synth-/, '')), h('span', { class: 't' }, h('i', { style: 'width:' + (r.score.expected ? Math.round(100 * r.score.all_right / r.score.expected) : 0) + '%' })), h('span', { class: 'n' }, r.score.all_right + '/' + r.score.expected)));
  return h('div', { class: 'acc' },
    h('div', { class: 'panel' }, h('div', { class: 'acc-big' }, t.all_right + ' of ' + t.expected, h('small', {}, 'values read fully right on our invented test reports: right test, value, unit, range, flag and a box on the right page.')),
      h('div', { class: 'caveat' }, 'Real reports will do worse. Photos and scans are not in this test yet, and we publish the misses, not only the wins.'),
      h('p', { style: 'margin-top:16px' }, h('a', { href: '#/accuracy' }, 'See every test report'))),
    h('div', { class: 'panel' }, h('div', { class: 'panel-tag' }, ico('target'), 'Score for each test report', h('span', {}, t.extra_rows + ' extra rows')), h('div', { class: 'acc-bars' }, bars)));
}

function pageHome() {
  const closed = cfg.signups_open === false;
  const acc = h('div', {}, h('p', { class: 'small' }, 'Loading the public test results...'));
  fetch('/accuracy.json').then(r => r.json()).then(sb => setKids(acc, accSummary(sb))).catch(() => setKids(acc, accSummary(null)));
  let total = null;
  const proof = h('div', { class: 'proofline' });
  fetch('/accuracy.json').then(r => r.json()).then(sb => { if (!sb || !sb.total) return; total = sb.total; setKids(proof,
    h('div', {}, h('strong', {}, total.all_right + '/' + total.expected), 'values read right on the public test'),
    h('div', {}, h('strong', {}, (cfg.retention_days || 7) + ' days'), 'then your report is deleted'),
    h('div', {}, h('strong', {}, '0'), 'disease predictions')); }).catch(() => {});

  const stage = heroStage();
  cleanup = () => stage._stop && stage._stop();

  const pvItems = SAMPLE.slice(0, 3).map(s => h('div', { class: 'pv-item' },
    h('div', { class: 'top' }, h('strong', {}, s.name), h('span', { class: 'v' }, s.val + ' ' + s.unit), h('span', { class: 'chip ' + s.flag }, FLAG_TEXT[s.flag])),
    rangeBar(s.val, s.range, s.flag), h('p', {}, s.plain)));
  const dtRows = SAMPLE.map(s => h('tr', {}, h('td', {}, s.name, h('span', { class: 'l' }, 'LOINC ' + s.loinc)), h('td', { class: 'num' }, s.val), h('td', {}, s.range + ' ' + s.unit), h('td', {}, 'printed on report'), h('td', {}, h('span', { class: 'chip ' + s.flag }, FLAG_TEXT[s.flag])), h('td', {}, 'p. 1')));

  const cmp = [
    ['Where did this number come from?', 'Often a summary, with no pointer to the line on your report.', 'A yellow box shows exactly where it was read.'],
    ['Which range is it judged against?', 'May use a general range from memory, not your lab\u2019s.', 'Your lab\u2019s own range, copied from the report. If none is printed, it says so.'],
    ['Who checks the reading?', 'You compare by eye, if you think to.', 'You confirm every value before anything is explained.'],
    ['How accurate is it, in numbers?', 'Rarely published for lab reports.', 'A public test set, scored value by value, misses included.'],
    ['What happens to your report?', 'Depends on the service and your settings.', 'Deleted after ' + (cfg.retention_days || 7) + ' days unless you keep it. No trackers.'],
    ['Does it guess at diseases?', 'Can, if you ask it to.', 'No. It explains each value in general terms and stops there.'],
  ];
  const faq = [
    ['Is this medical advice?', 'No. Biomarkly is not a medical device. It reads the numbers on your report and explains them in general terms. Your doctor reads your results in the context of you.'],
    ['Does it diagnose or predict disease?', 'No. There are no prediction models in Biomarkly. Each value is compared with the range your lab printed, and explained in plain words.'],
    ['What can I upload?', cfg.ocr ? 'PDF reports, and photos or scans (PNG or JPG). PDFs with their own text are read directly. Photos and scans are read by Azure Document Intelligence.' : 'PDF reports that have their own text. Photos and scans need OCR, which is not switched on in this server yet.'],
    ['What if a value is read wrongly?', 'That is why you check. Each value shows where it was read. Fix it, remove it or add one by hand. Nothing is explained until you confirm.'],
    ['Who can see my report?', 'Only your account. There is no admin viewer. Files are processed on Microsoft Azure inside the same account, and deleted after ' + (cfg.retention_days || 7) + ' days unless you keep them.'],
    ['Why not just ask a chatbot?', 'You can, and for open questions it can be great. Biomarkly is narrower on purpose: it is built so you can check the reading, not just trust it.'],
    ['What does it cost?', 'This early test has no payment step.'],
  ];

  setKids($app,
    h('section', { class: 'hero' },
      h('div', {},
        h('span', { class: 'pill' }, h('i'), 'Early test. Not a medical device. No disease prediction.'),
        h('h1', {}, 'A blood report you can ', h('em', {}, 'check.')),
        h('p', { class: 'hero-sub' }, 'Biomarkly reads your lab report, then shows where every number came from on the page, next to your lab\u2019s own range. You check each one before anything is explained.'),
        h('div', { class: 'cta' }, closed ? null : h('button', { class: 'lg', onclick: () => openAuth('signup') }, 'Create account'), h('button', { class: 'lg ghost', onclick: () => (closed ? openAuth('login') : goSection('demo')) }, closed ? 'Sign in' : 'See how it checks')),
        closed ? msg('warn', 'New sign-ups are paused for now. You can still sign in if you have an account.') : null,
        proof),
      stage),
    h('section', { class: 'section', id: 'how' },
      h('div', { class: 'section-head' }, h('span', { class: 'eyebrow' }, 'How it works'), h('h2', {}, 'Four steps, and you hold the key to the third.'), h('p', {}, 'Nothing is explained until you have looked at every reading yourself.')),
      h('div', { class: 'steps' },
        h('div', { class: 'step' }, ico('upload'), h('span', { class: 'no' }, 'STEP 1'), h('h3', {}, 'Upload'), h('p', {}, cfg.ocr ? 'A PDF, or a photo or scan of your report. PDFs with their own text are read straight from the file.' : 'A PDF of your report. Text inside the PDF is read straight from the file.')),
        h('div', { class: 'step' }, ico('cpu'), h('span', { class: 'no' }, 'STEP 2'), h('h3', {}, 'We read it'), h('p', {}, 'Test names, units and ranges are matched by code with a fixed list, not guessed. Every reading keeps its place on the page.')),
        h('div', { class: 'step gate' }, ico('eye'), h('span', { class: 'no' }, 'STEP 3'), h('h3', {}, 'You check'), h('p', {}, 'Each value lights up where it was read. Fix it, remove it or add one by hand, then confirm.')),
        h('div', { class: 'step' }, ico('doc'), h('span', { class: 'no' }, 'STEP 4'), h('h3', {}, 'Then it explains'), h('p', {}, 'Plain words for you and a table for your doctor, made only from the values you confirmed.')))),
    h('section', { class: 'section', id: 'views' },
      h('div', { class: 'section-head' }, h('span', { class: 'eyebrow' }, 'Two views, one set of values'), h('h2', {}, 'One for you. One for your doctor.'), h('p', {}, 'Both are built from the same confirmed values, so they never disagree.')),
      h('div', { class: 'split' },
        h('div', { class: 'panel' }, h('div', { class: 'panel-tag' }, ico('person'), 'For me, in plain words', h('span', {}, 'Patient view')), h('div', { class: 'pv' }, pvItems)),
        h('div', { class: 'panel' }, h('div', { class: 'panel-tag' }, ico('clip'), 'For my doctor, in detail', h('span', {}, 'Medical view')),
          h('div', { class: 'scroll-x' }, h('table', { class: 'dt' }, h('thead', {}, h('tr', {}, ['Test', 'Value', 'Range used', 'Range source', 'Flag', 'Page'].map(t => h('th', {}, t)))), h('tbody', {}, dtRows))),
          h('p', { class: 'small', style: 'margin-top:14px' }, 'Includes LOINC codes, the source of each range, and the page. The results page also shows what read each value, and offers CSV and FHIR downloads.')))),
    h('section', { class: 'section', id: 'compare' },
      h('div', { class: 'section-head' }, h('span', { class: 'eyebrow' }, 'Why not just ask a chatbot?'), h('h2', {}, 'Because a report is something you should be able to check.'), h('p', {}, 'General chatbots are good at conversation. A lab report needs an audit trail.')),
      h('div', { class: 'compare', role: 'table', 'aria-label': 'A general chatbot compared with Biomarkly' },
        h('div', { class: 'cmp-row cmp-head', role: 'row' }, h('div', { role: 'columnheader' }, ''), h('div', { role: 'columnheader' }, 'A general chatbot'), h('div', { class: 'us', role: 'columnheader' }, 'Biomarkly')),
        cmp.map(([q, a, b]) => h('div', { class: 'cmp-row', role: 'row' }, h('div', { class: 'q', role: 'rowheader' }, q), h('div', { class: 'them part', role: 'cell' }, a), h('div', { class: 'us yes', role: 'cell' }, b)))),
      h('p', { class: 'honest' }, 'We are not saying chatbots are bad. We are saying you should be able to see where a number came from. Biomarkly is narrower on purpose, and says what it does not cover.')),
    h('section', { class: 'section', id: 'accuracy' },
      h('div', { class: 'section-head' }, h('span', { class: 'eyebrow' }, 'Accuracy, in public'), h('h2', {}, 'The test is public, so you can run it again.'), h('p', {}, 'The test reports are invented, with the right answers written down. We published the old app\u2019s score too, and it was not good.')),
      acc),
    h('section', { class: 'section', id: 'privacy' },
      h('div', { class: 'section-head' }, h('span', { class: 'eyebrow' }, 'Privacy'), h('h2', {}, 'Your report is yours.')),
      h('div', { class: 'tiles' },
        h('div', { class: 'tile' }, ico('clock'), h('h3', { style: 'margin-top:14px' }, 'Deleted in ' + (cfg.retention_days || 7) + ' days'), h('p', {}, 'Reports and files are deleted automatically unless you choose to keep one. Delete a report or your whole account at any time.')),
        h('div', { class: 'tile' }, ico('lock'), h('h3', { style: 'margin-top:14px' }, 'Only your account'), h('p', {}, 'Every report is tied to its owner. No person at Biomarkly reads your reports, and there is no admin viewer.')),
        h('div', { class: 'tile' }, ico('ban'), h('h3', { style: 'margin-top:14px' }, 'No trackers, no predictions'), h('p', {}, 'No advertising or analytics scripts. No model that guesses at diseases.'))),
      h('p', { class: 'small', style: 'margin-top:16px' }, h('a', { href: '#/privacy' }, 'Read the full privacy notice and terms'))),
    h('section', { class: 'section', id: 'faq' },
      h('div', { class: 'section-head' }, h('span', { class: 'eyebrow' }, 'Questions'), h('h2', {}, 'Before you upload.')),
      h('div', { class: 'faq' }, faq.map(([q, a], i) => h('details', { open: i === 0 }, h('summary', {}, q), h('p', {}, a))))),
    h('section', { class: 'final' },
      h('h2', {}, 'Check your next blood report.'),
      h('p', {}, 'It takes a minute to upload, and a few more to look at each value. Not medical advice.'),
      h('div', { class: 'cta' }, closed ? null : h('button', { class: 'lg', onclick: () => openAuth('signup') }, 'Create account'), h('button', { class: 'lg ghost', onclick: () => openAuth('login') }, 'Sign in'))));
}

// ---------------- reports dashboard and upload

function ext(name) { const m = String(name || '').match(/\.([a-z0-9]{2,4})$/i); return m ? m[1].toUpperCase() : 'FILE'; }

async function pageReports() {
  setKids($app, h('p', { class: 'small' }, h('span', { class: 'spinner' }), 'Loading your reports...'));
  let list = [];
  try { list = await api('GET', '/api/reports'); } catch (e) { setKids($app, msg('err', e.message)); return; }
  const out = h('div');
  let chosen = null;
  const file = h('input', { type: 'file', accept: 'application/pdf,image/png,image/jpeg', id: 'f', 'aria-label': 'Choose a blood report file' });
  const pickedBox = h('div');
  const btn = h('button', { type: 'button', class: 'lg', onclick: async (e) => {
    e.stopPropagation(); out.replaceChildren();
    if (!chosen) { out.append(msg('err', 'Please choose a file first.')); return; }
    const fd = new FormData(); fd.append('file', chosen);
    btn.disabled = true; out.append(msg('info', 'Uploading...'));
    try { const r = await api('POST', '/api/reports', fd, true); location.hash = '#/r/' + r.id; }
    catch (err) { setKids(out, msg('err', err.message)); btn.disabled = false; }
  } }, 'Upload and read');
  btn.style.display = 'none';
  function choose(f) {
    chosen = f || null;
    out.replaceChildren();
    if (!chosen) { setKids(pickedBox, null); btn.style.display = 'none'; return; }
    setKids(pickedBox, h('span', { class: 'picked' }, icon('doc').cloneNode(true), chosen.name + ' (' + (chosen.size < 1048576 ? Math.max(1, Math.round(chosen.size / 1024)) + ' KB' : (chosen.size / 1048576).toFixed(1) + ' MB') + ')'));
    pickedBox.firstChild.firstChild.style.cssText = 'width:18px;height:18px';
    btn.style.display = '';
  }
  file.addEventListener('change', () => choose(file.files[0]));
  const open = () => file.click();
  const drop = h('div', { class: 'drop', role: 'button', tabindex: '0', 'aria-label': 'Choose a blood report to upload',
    onclick: open, onkeydown: (e) => { if (e.target === drop && (e.key === 'Enter' || e.key === ' ')) { e.preventDefault(); open(); } },
    ondragover: (e) => { e.preventDefault(); drop.classList.add('over'); },
    ondragleave: () => drop.classList.remove('over'),
    ondrop: (e) => { e.preventDefault(); drop.classList.remove('over'); const f = e.dataTransfer && e.dataTransfer.files && e.dataTransfer.files[0]; if (f) choose(f); } },
    ico('upload'), h('h3', {}, 'Drop your blood report here'),
    h('p', { class: 'small', style: 'margin:0' }, 'or click to choose a file. PDF, PNG or JPG, up to ' + cfg.max_file_mb + ' MB and ' + cfg.max_pages + ' pages.'),
    h('p', { class: 'small', style: 'margin:10px 0 0' }, cfg.ocr ? 'PDFs with their own text are read directly. Photos and scans are read with OCR.' : 'PDFs with their own text work now. Photos and scans need OCR, which is not switched on yet.'),
    pickedBox, h('div', { style: 'margin-top:16px' }, btn), file);

  const counts = { review: 0, confirmed: 0 };
  list.forEach(r => { if (counts[r.status] != null) counts[r.status]++; });
  const soon = list.filter(r => !r.keep).map(daysLeft).sort((a, b) => a - b)[0];
  const tile = (n, label, cls) => h('div', { class: 'stat-tile ' + (cls || '') }, h('b', {}, n), h('span', {}, label));
  const rows = list.map(r => {
    const left = daysLeft(r), total = cfg.retention_days || 7;
    return h('div', { class: 'rcard-row', role: 'button', ...press(() => { location.hash = '#/r/' + r.id; }) },
      h('div', { class: 'fi', 'aria-hidden': 'true' }, ext(r.file_name)),
      h('div', {}, h('div', { class: 'nm' }, r.file_name || 'report'), h('div', { class: 'meta' }, 'Uploaded ' + new Date(r.created_at).toLocaleString() + (r.keep ? ' \u00B7 kept' : ' \u00B7 deletes in ' + left + ' d')),
        r.keep ? null : h('div', { class: 'life', 'aria-hidden': 'true' }, h('i', { style: 'width:' + Math.round(100 * (1 - left / total)) + '%' }))),
      h('span', { class: 'chip st-' + r.status }, statusText(r.status)));
  });
  const emptyArt = (() => { const s = svgEl('svg', { viewBox: '0 0 120 120', fill: 'none', 'aria-hidden': 'true' });
    s.append(svgEl('rect', { x: '28', y: '14', width: '58', height: '78', rx: '8', fill: '#f6faf8', transform: 'rotate(-6 57 53)' }), svgEl('path', { d: 'M40 36h30M40 48h22M40 60h26', stroke: '#0e8f64', 'stroke-width': '4', 'stroke-linecap': 'round', transform: 'rotate(-6 57 53)' }),
      svgEl('rect', { x: '48', y: '44', width: '24', height: '10', rx: '3', fill: 'rgba(255,212,59,.55)', stroke: '#ffd43b', 'stroke-width': '2', transform: 'rotate(-6 57 53)' }),
      svgEl('circle', { cx: '86', cy: '82', r: '16', stroke: '#35e6a9', 'stroke-width': '5' }), svgEl('path', { d: 'M98 94l12 12', stroke: '#35e6a9', 'stroke-width': '5', 'stroke-linecap': 'round' })); return s; })();

  setKids($app,
    h('div', { class: 'page-head' }, h('div', {}, h('span', { class: 'eyebrow' }, 'Your workspace'), h('h1', {}, 'My reports'), h('p', {}, 'Upload a report, check each value, then read the results.'))),
    cfg.uploads_open === false ? msg('warn', 'Uploads are paused for now.') : null,
    h('div', { class: 'stats' }, tile(String(list.length), 'Reports'), tile(String(counts.review), 'Need your check', counts.review ? 'warn' : ''), tile(String(counts.confirmed), 'Confirmed', 'ok'), tile(soon == null ? '-' : soon + ' d', 'Until next auto-delete')),
    drop, out,
    h('h2', { style: 'font-size:1.5rem;margin:40px 0 4px' }, 'Your reports'),
    list.length ? h('div', { class: 'rlist' }, rows) : h('div', { class: 'empty' }, emptyArt, h('h3', {}, 'No reports yet'), h('p', { style: 'margin:0' }, 'Upload your first blood report above. You will see each value next to where it was read.')),
    h('details', { class: 'danger-zone' }, h('summary', {}, 'Delete my account and data'),
      h('div', { style: 'margin-top:12px' }, h('p', { class: 'small' }, 'Deletes your account, every report, file and value. This cannot be undone.'),
        h('button', { class: 'danger', onclick: async () => { if (!confirm('Delete your account and all reports?')) return; await api('DELETE', '/api/me').catch(() => {}); signedIn = false; renderNav(); location.hash = '#/'; route(); } }, 'Delete my account and data'))));
}
function daysLeft(r) { const d = (cfg.retention_days || 7) - Math.floor((Date.now() - new Date(r.created_at)) / 864e5); return Math.max(d, 0); }
function statusText(s) { return ({ reading: 'Reading...', review: 'Needs your check', confirmed: 'Confirmed', failed: 'Failed' })[s] || s; }

// ---------------- viewer (page image with a highlight box)

async function loadPdfjs() {
  if (pdfjs) return pdfjs;
  pdfjs = await import('/vendor/pdfjs/pdf.min.mjs');
  pdfjs.GlobalWorkerOptions.workerSrc = '/vendor/pdfjs/pdf.worker.min.mjs';
  return pdfjs;
}

function makeViewer(report) {
  const wrap = h('div', { class: 'pagewrap' });
  const label = h('span', { class: 'small' });
  let page = 1, doc = null, box = null;
  const prev = h('button', { class: 'ghost sm', type: 'button', onclick: () => { if (page > 1) { page--; draw(); } } }, 'Previous page');
  const next = h('button', { class: 'ghost sm', type: 'button', onclick: () => { if (page < report.pages) { page++; draw(); } } }, 'Next page');
  const root = h('div', { class: 'viewer' }, h('div', { class: 'row', style: 'margin-bottom:12px' }, prev, next, label), wrap);
  async function draw() {
    label.textContent = 'Page ' + page + ' of ' + report.pages;
    wrap.replaceChildren(h('span', { class: 'small', style: 'padding:24px;display:block;color:#445' }, 'Loading page...'));
    try {
      if (report.mime === 'application/pdf') {
        if (!doc) { const lib = await loadPdfjs(); doc = await lib.getDocument({ url: '/api/reports/' + report.id + '/file', withCredentials: true }).promise; }
        const p = await doc.getPage(page);
        const vp = p.getViewport({ scale: 1.4 });
        const c = document.createElement('canvas'); c.width = vp.width; c.height = vp.height;
        await p.render({ canvasContext: c.getContext('2d'), viewport: vp }).promise;
        wrap.replaceChildren(c);
      } else {
        const img = h('img', { alt: 'Your uploaded report', src: '/api/reports/' + report.id + '/file' });
        await new Promise(res => { img.onload = res; img.onerror = res; });
        wrap.replaceChildren(img);
      }
    } catch { wrap.replaceChildren(msg('err', 'The page could not be shown.')); return; }
    drawBox();
  }
  function drawBox() {
    wrap.querySelectorAll('.box').forEach(b => b.remove());
    if (box && box.page === page && box.x1 > box.x0) {
      const pad = 0.004;
      wrap.append(h('div', { class: 'box', style: `left:${(box.x0 - pad) * 100}%;top:${(box.y0 - pad) * 100}%;width:${(box.x1 - box.x0 + 2 * pad) * 100}%;height:${(box.y1 - box.y0 + 2 * pad) * 100}%` }));
    }
  }
  root.show = (b) => { box = b; if (b && b.page && b.page !== page) { page = b.page; draw(); } else drawBox(); };
  if (report.pages <= 1) { prev.style.display = next.style.display = 'none'; }
  draw();
  return root;
}

// ---------------- one report

async function pageReport(id) {
  let data;
  try { data = await api('GET', '/api/reports/' + id); } catch (e) { setKids($app, msg('err', e.status === 404 ? 'This report was not found.' : e.message), h('a', { href: '#/reports' }, 'Back to my reports')); return; }
  const rep = data.report;
  if (rep.status === 'reading') {
    setKids($app, h('h1', {}, rep.file_name || 'Report'), h('div', { class: 'card' }, h('span', { class: 'spinner' }), 'Reading your report. This usually takes a few seconds.'));
    pollTimer = setTimeout(() => pageReport(id), 2000); return;
  }
  if (rep.status === 'failed') {
    setKids($app, h('h1', {}, rep.file_name || 'Report'), msg('err', rep.status_detail || 'This report could not be read.'),
      h('div', { class: 'row' }, h('button', { onclick: async () => { await api('POST', '/api/reports/' + id + '/retry').catch(() => {}); pageReport(id); } }, 'Try again'), h('button', { class: 'ghost', onclick: () => delReport(id) }, 'Delete')));
    return;
  }
  if (rep.status === 'review') return reviewScreen(rep, data.observations);
  return resultsScreen(rep);
}

async function delReport(id) { if (!confirm('Delete this report and its file?')) return; await api('DELETE', '/api/reports/' + id).catch(() => {}); location.hash = '#/reports'; }

function fmtRange(o) { return o.range_text ? o.range_text + (o.range_source === 'fallback' ? ' (general range, not from your lab)' : '') : 'no range'; }

function reviewScreen(rep, obs) {
  const viewer = makeViewer(rep);
  const reviewed = new Set();
  const list = h('div');
  const out = h('div');
  const needCount = () => obs.filter(o => o.needs_review && !reviewed.has(o.id)).length;
  const confirmBtn = h('button', { type: 'button', class: 'lg' }, 'Confirm all values');
  const counter = h('p', { class: 'small', style: 'margin:0' });
  const barFill = h('i');
  function refresh() {
    const n = needCount();
    counter.textContent = n ? n + ' value(s) still need your check (orange).' : 'All values checked. You can confirm.';
    const done = obs.length ? obs.length - n : 0;
    barFill.style.width = (obs.length ? Math.round(100 * done / obs.length) : 0) + '%';
    confirmBtn.disabled = obs.length === 0 || n > 0;
  }
  confirmBtn.addEventListener('click', async () => {
    out.replaceChildren(); confirmBtn.disabled = true;
    try { await api('POST', '/api/reports/' + rep.id + '/confirm', { reviewed: [...reviewed] }); pageReport(rep.id); }
    catch (e) { out.append(msg('err', e.message)); confirmBtn.disabled = false; }
  });
  function card(o) {
    const ob = o.obs;
    const need = o.needs_review && !reviewed.has(o.id);
    const el = h('div', { class: 'obs ' + (need ? 'need' : (o.needs_review ? 'done' : '')) });
    const body = h('div');
    function view() {
      setKids(body,
        h('div', { class: 'obs-head' }, h('strong', {}, ob.matched ? ob.display_name : ob.raw_name), h('span', { class: 'row', style: 'gap:6px' }, h('span', { class: 'chip ' + ob.flag }, ({ normal: 'in range', high: 'above range', low: 'below range', unknown: 'not checked' })[ob.flag]), h('span', { class: 'chip src' }, ob.source))),
        h('div', { style: 'margin-top:6px' }, h('span', { class: 'stat' }, (ob.comparator || '') + ob.value + ' ' + ob.unit), h('span', { class: 'small' }, '   lab range: ' + fmtRange(ob))),
        rangeBar((ob.comparator || '') + ob.value, ob.range_text, ob.flag),
        ob.raw_name !== ob.display_name && ob.matched ? h('div', { class: 'small' }, 'Printed as: ' + ob.raw_name) : null,
        !ob.matched ? msg('warn', 'Biomarkly does not know this test name. It will be shown but not explained. You can fix the name or delete the row.') : null,
        (ob.checks || []).filter(c => !c.ok).map(c => msg('warn', 'Check failed: ' + c.name + ' (' + c.detail + '). This may be a misread.')),
        (ob.notes || []).map(n => h('div', { class: 'small' }, n)),
        h('div', { class: 'row mt' },
          h('button', { type: 'button', class: need ? 'sm' : 'ghost sm', onclick: (ev) => { ev.stopPropagation(); reviewed.add(o.id); el.className = 'obs done'; refresh(); } }, 'Looks right'),
          h('button', { type: 'button', class: 'ghost sm', onclick: (ev) => { ev.stopPropagation(); edit(); } }, 'Fix'),
          h('button', { type: 'button', class: 'ghost sm', onclick: async (ev) => { ev.stopPropagation(); await api('DELETE', '/api/reports/' + rep.id + '/observations/' + o.id).catch(() => {}); obs.splice(obs.indexOf(o), 1); el.remove(); refresh(); } }, 'Remove')));
    }
    function edit() {
      const n = h('input', { value: ob.raw_name }), v = h('input', { value: ob.printed_value }), u = h('input', { value: ob.printed_unit }), r = h('input', { value: ob.range_raw });
      const err = h('div');
      setKids(body, h('div', { class: 'edit-fields' }, h('div', {}, h('label', {}, 'Test name'), n), h('div', {}, h('label', {}, 'Value'), v), h('div', {}, h('label', {}, 'Unit'), u), h('div', {}, h('label', {}, "Lab's range"), r)),
        err, h('div', { class: 'row mt' },
          h('button', { type: 'button', class: 'sm', onclick: async (ev) => { ev.stopPropagation(); try { const res = await api('PATCH', '/api/reports/' + rep.id + '/observations/' + o.id, { name: n.value, value: v.value, unit: u.value, range: r.value }); Object.assign(o, { obs: res.obs, state: 'edited', needs_review: false }); Object.assign(ob, res.obs); reviewed.add(o.id); el.className = 'obs done'; view(); refresh(); } catch (e) { err.replaceChildren(msg('err', e.message)); } } }, 'Save'),
          h('button', { type: 'button', class: 'ghost sm', onclick: (ev) => { ev.stopPropagation(); view(); } }, 'Cancel')));
    }
    const pick = () => { document.querySelectorAll('.obs.sel').forEach(x => x.classList.remove('sel')); el.classList.add('sel'); viewer.show(ob.box); };
    el.setAttribute('tabindex', '0');
    el.addEventListener('click', pick);
    el.addEventListener('keydown', (e) => { if (e.target === el && (e.key === 'Enter' || e.key === ' ')) { e.preventDefault(); pick(); } });
    view(); el.append(body); return el;
  }
  obs.forEach(o => list.append(card(o)));
  // add a value by hand
  const an = h('input', { placeholder: 'Test name, e.g. Hemoglobin', 'aria-label': 'Test name' }), av = h('input', { placeholder: 'Value, e.g. 13.4', 'aria-label': 'Value' }), au = h('input', { placeholder: 'Unit', 'aria-label': 'Unit' }), ar = h('input', { placeholder: 'Range printed, e.g. 13 - 17', 'aria-label': 'Range printed' }), aerr = h('div');
  const add = h('div', { class: 'card' }, h('h3', {}, 'Add a value by hand'), h('div', { class: 'edit-fields' }, an, av, au, ar), aerr,
    h('p', { style: 'margin:12px 0 0' }, h('button', { type: 'button', class: 'ghost sm', onclick: async () => { aerr.replaceChildren(); try { const res = await api('POST', '/api/reports/' + rep.id + '/observations', { name: an.value, value: av.value, unit: au.value, range: ar.value }); const o = { id: res.id, state: 'edited', obs: res.obs, needs_review: false }; obs.push(o); list.append(card(o)); an.value = av.value = au.value = ar.value = ''; refresh(); } catch (e) { aerr.replaceChildren(msg('err', e.message)); } } }, 'Add')));
  setKids($app,
    h('div', { class: 'page-head' }, h('div', {}, h('span', { class: 'eyebrow' }, 'Step 3 of 4'), h('h1', {}, 'Check your values'), h('p', {}, 'Compare each value with your report. Click a value to see where it was read. Orange values need a check. Nothing is explained until you confirm.')), h('a', { class: 'btn ghost sm', href: '#/reports' }, 'All reports')),
    rep.status_detail ? msg('warn', rep.status_detail) : null,
    h('div', { class: 'review' }, viewer, h('div', {}, h('div', { class: 'card', style: 'margin-top:0' }, counter, h('div', { class: 'progress', role: 'progressbar', 'aria-label': 'Values checked' }, barFill)), list, obs.length ? null : msg('warn', 'No values were found. You can add values by hand below.'), add, out, h('div', { class: 'row', style: 'margin-top:16px' }, confirmBtn, h('button', { class: 'ghost', onclick: () => delReport(rep.id) }, 'Delete this report')))));
  refresh();
}

// ---------------- results

async function resultsScreen(rep) {
  let res;
  try { res = await api('GET', '/api/reports/' + rep.id + '/results'); } catch (e) { setKids($app, msg('err', e.message)); return; }
  const viewer = makeViewer(rep);
  const body = h('div');
  const grid = h('div', { class: 'review' }, h('div', {}, body), viewer);
  let tab = 'patient';
  const tp = h('button', { class: 'on', onclick: () => set('patient') }, 'For me (plain words)');
  const tm = h('button', { onclick: () => set('medical') }, 'For my doctor (details)');
  function set(t) { tab = t; tp.className = t === 'patient' ? 'on' : ''; tm.className = t === 'medical' ? 'on' : ''; grid.style.gridTemplateColumns = t === 'medical' ? '1fr' : ''; viewer.style.position = t === 'medical' ? 'static' : ''; draw(); }
  function draw() { setKids(body, tab === 'patient' ? patient(res.patient, viewer) : medical(res.medical, viewer)); }
  draw();
  const c = res.medical.counts;
  setKids($app,
    h('div', { class: 'page-head' }, h('div', {}, h('span', { class: 'eyebrow' }, 'Step 4 of 4'), h('h1', {}, 'Your results'), h('p', {}, 'Made only from the ' + c.Total + ' values you confirmed (set ' + res.medical.confirmed_set + ').')), h('a', { class: 'btn ghost sm', href: '#/reports' }, 'All reports')),
    h('div', { class: 'summary' }, h('div', {}, h('b', {}, String(c.Total)), h('span', {}, 'Values')), h('div', { class: 'n' }, h('b', {}, String(c.Normal)), h('span', {}, 'In range')), h('div', { class: 'h' }, h('b', {}, String(c.High)), h('span', {}, 'Above range')), h('div', { class: 'l' }, h('b', {}, String(c.Low)), h('span', {}, 'Below range'))),
    h('div', { class: 'tabs' }, tp, tm),
    grid,
    h('div', { class: 'card' }, h('div', { class: 'row' },
      h('a', { class: 'btn ghost', href: '/api/reports/' + rep.id + '/export.csv' }, 'Download CSV'),
      h('a', { class: 'btn ghost', href: '/api/reports/' + rep.id + '/export.fhir.json' }, 'Download FHIR'),
      h('button', { class: 'ghost', onclick: () => { api('POST', '/api/reports/' + rep.id + '/keep', { keep: !rep.keep }).then(() => pageReport(rep.id)); } }, rep.keep ? 'Stop keeping (auto-delete)' : 'Keep this report beyond ' + (cfg.retention_days || 7) + ' days'),
      h('button', { class: 'danger', onclick: () => delReport(rep.id) }, 'Delete this report'))));
}

function patient(p, viewer) {
  return h('div', {}, h('div', { class: 'card', style: 'margin-top:0' }, h('p', { style: 'margin:0' }, p.summary)),
    (p.urgent || []).map(u => h('div', { class: 'urgent', role: 'alert' }, u)),
    p.panels.map(pan => h('div', {}, h('h2', { style: 'font-size:1.4rem;margin:28px 0 4px' }, pan.title), pan.items.map(it => h('div', { class: 'item', role: 'button', ...press(() => viewer.show(it.box)) },
      h('div', { class: 'obs-head' }, h('strong', {}, it.name), h('span', { class: 'chip ' + it.status }, it.status_label)),
      h('div', { style: 'margin-top:6px' }, h('span', { class: 'stat' }, it.value), h('span', { class: 'small' }, it.range ? '   range: ' + it.range : '')),
      rangeBar(it.value, it.range, it.status),
      it.range_note ? h('div', { class: 'small' }, it.range_note) : null,
      h('div', { class: 'small', style: 'margin-top:8px' }, it.what), it.note ? h('p', { style: 'margin:6px 0 0' }, it.note) : null,
      it.box && it.box.x1 > it.box.x0 ? h('div', { class: 'small', style: 'color:var(--hl-edge);margin-top:6px' }, 'Click to see it on your report.') : null)))),
    h('div', { class: 'card' }, h('h3', {}, 'Questions you can ask your doctor'), h('ul', {}, p.Questions ? p.Questions.map(q => h('li', {}, q)) : (p.questions || []).map(q => h('li', {}, q)))),
    h('p', { class: 'small' }, p.disclaimer));
}

function medical(m, viewer) {
  return h('div', {}, h('div', { class: 'card', style: 'margin-top:0' }, h('p', { style: 'margin:0' }, m.counts.Total + ' values: ' + m.counts.Normal + ' in range, ' + m.counts.High + ' high, ' + m.counts.Low + ' low, ' + m.counts.Unchecked + ' not checked.')),
    m.panels.map(pan => h('div', {}, h('h3', { style: 'margin-top:24px' }, pan.title), h('div', { class: 'scroll-x card', style: 'padding:8px 12px' }, h('table', {}, h('thead', {}, h('tr', {}, ['Test', 'Value', 'Range used', 'Range source', 'Flag', 'Lab flag', 'Page', 'Read by', 'Checks'].map(t => h('th', {}, t)))),
      h('tbody', {}, pan.rows.map(r => h('tr', { class: 'clickable', ...press(() => viewer.show(r.box)) },
        h('td', {}, r.name, r.loinc ? h('div', { class: 'small' }, 'LOINC ' + r.loinc) : null), h('td', {}, r.value), h('td', {}, r.range_used || ''), h('td', {}, r.range_source === 'lab' ? 'printed on report' : (r.range_source === 'fallback' ? 'general (not from lab)' : 'none')),
        h('td', {}, h('span', { class: 'chip ' + r.flag }, r.flag), r.distance ? h('div', { class: 'small' }, r.distance) : null), h('td', {}, r.lab_flag || ''), h('td', {}, r.page || ''),
        h('td', {}, r.source + (r.edited_by_user ? ' (you)' : ''), h('div', { class: 'small' }, Math.round(r.confidence * 100) + '%')),
        h('td', {}, (r.checks || []).map(c => h('div', { class: 'small' }, (c.ok ? 'ok: ' : 'FAILED: ') + c.name)), (r.notes || []).map(n => h('div', { class: 'small' }, n)))))))))),
    h('p', { class: 'small' }, m.disclaimer));
}

// ---------------- accuracy and privacy

async function pageAccuracy() {
  let sb = null;
  try { sb = await fetch('/accuracy.json').then(r => r.json()); } catch { /* none */ }
  if (!sb || !sb.total) { setKids($app, h('h1', {}, 'Accuracy test'), h('p', {}, 'No scoreboard has been generated yet.')); return; }
  const t = sb.total;
  setKids($app,
    h('div', { class: 'page-head' }, h('div', {}, h('span', { class: 'eyebrow' }, 'Accuracy, in public'), h('h1', {}, 'Accuracy test'), h('p', {}, 'The test set is public: synthetic reports (invented values, no real person) with the right answers written down. Anyone can re-run the test.'))),
    msg('warn', sb.note),
    accSummary(sb),
    h('div', { class: 'card' }, h('p', { class: 'small', style: 'margin:0' }, 'Fully right means: right test, value, unit, range, flag and a box on the right page. Extra rows (read but not on the report): ' + t.extra_rows + '. Generated ' + sb.generated + '.')),
    h('div', { class: 'card scroll-x' }, h('table', { class: 'score' }, h('thead', {}, h('tr', {}, ['Report', 'Path', 'Expected', 'Found', 'Fully right', 'Extra'].map(x => h('th', {}, x)))),
      h('tbody', {}, sb.reports.map(r => h('tr', {}, h('td', {}, r.id), h('td', {}, r.path), h('td', {}, r.score.expected), h('td', {}, r.score.found), h('td', {}, r.score.all_right), h('td', {}, r.score.extra_rows)))))),
    h('div', { class: 'card' }, h('h3', {}, 'Earlier version (not a like-for-like comparison)'), Object.entries(sb.baseline || {}).map(([k, v]) => h('p', {}, k + ': ' + v)),
      h('p', { class: 'small' }, 'Not covered yet: phone photos and scans (OCR path), reports in other languages, text results such as "Negative". Real reports will do worse than this synthetic set until the set grows. We publish the misses, not only the wins.')));
}

function pagePrivacy() {
  const sec = (t, p) => [h('h3', { style: 'margin-top:22px' }, t), h('p', {}, p)];
  setKids($app,
    h('div', { class: 'page-head' }, h('div', {}, h('span', { class: 'eyebrow' }, 'Trust'), h('h1', {}, 'Privacy notice and terms'))),
    h('div', { class: 'card', style: 'max-width:50rem' },
      sec('What Biomarkly is', 'A tool that reads the numbers on a blood report and explains them in general terms. It is not a medical device, gives no diagnosis, and does not predict disease. Always talk to a doctor about your results. If you feel unwell, do not wait for this tool.'),
      sec('What we keep', 'Your email, a password hash, the file you upload, and the values read from it. Nothing else. We use no advertising or analytics trackers. Our logs do not contain your values.'),
      sec('Who can see it', 'Only your account. No person at Biomarkly reads your reports; there is no admin viewer. Files are processed on Microsoft Azure. If you upload a photo or scan, the file is sent to Azure Document Intelligence to read the text, inside the same Azure account.'),
      sec('How long', 'Reports and files are deleted automatically after ' + (cfg.retention_days || 7) + ' days unless you choose to keep one. You can delete a report, or your whole account, at any time. Deletion removes the file and all values.'),
      sec('Limits', 'This is an early version. Readings can be wrong, which is why you confirm every value before anything is explained. Daily limits apply to keep the service available for everyone.'),
      sec('Adults only', 'You must be 18 or older. Please do not upload reports of other people without their permission.'),
      h('p', { class: 'small', style: 'margin-top:22px' }, 'This notice is a plain summary written for an early test. It has not been reviewed by a lawyer.')));
}

boot();
