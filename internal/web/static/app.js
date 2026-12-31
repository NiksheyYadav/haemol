// Biomarkly web app. No build step. All text from the server is added with textContent (never innerHTML).
import { still, clamp, ease, blood, setLevel, pour, drip, knock, stirRack, spill, flow, wave, field, glider, writeOn, slideBlood, scrub, onEnter, anim, put, collapse } from '/motion.js';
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
const prefersReducedMotion = still;

// ---------------- small drawing helpers

const NS = 'http://www.w3.org/2000/svg';
function svgEl(tag, attrs) { const e = document.createElementNS(NS, tag); for (const [k, v] of Object.entries(attrs || {})) e.setAttribute(k, v); return e; }
// ring is a red pen circle drawn round a number. Red pen and yellow marker always mean "this is where it was read".
function ring() {
  const s = svgEl('svg', { class: 'ring', viewBox: '0 0 130 76', preserveAspectRatio: 'none', 'aria-hidden': 'true' });
  s.append(svgEl('path', { d: 'M20 40C8 12 74 2 106 14s24 48-20 52S10 58 26 22', pathLength: '1' }));
  return s;
}
function readMark(text) { return h('span', { class: 'read' }, text, ring()); }
function fmtN(n) { return String(Math.round(n * 1000) / 1000); }

// Tubes: the lab's range is always the band from 40% to 70% of the tube, so one glance across a rack shows what is outside it.
function level(v, lo, hi) {
  let p;
  if (lo != null && hi != null && hi > lo) p = 40 + 30 * (v - lo) / (hi - lo);
  else if (hi > 0) p = 70 * v / hi;
  else if (lo > 0) p = 40 * v / lo;
  else return null;
  return Math.max(5, Math.min(95, p));
}
function glass(cap, lv, real) { return [h('span', { class: 'cap', style: 'background-color:' + cap }), h('span', { class: 'glass' }, lv === 'slide' ? slideBlood() : blood(lv, real))]; }
function tube(t) {
  return h('button', { type: 'button', class: 'tube', 'aria-pressed': 'false', onclick: t.onclick, 'aria-label': t.label },
    t.spill || null, glass(t.cap, t.level, t.real), h('span', { class: 'tag' }, h('span', { class: 'nm' }, t.name), h('b', {}, t.val), t.unit ? h('i', {}, t.unit) : null));
}
const CAP = { 'Blood count': '#8d6fd6', 'White cell types': '#8d6fd6', 'Blood sugar': '#7d8693' };
const capFor = (panel) => CAP[panel] || '#f2ae1c';

// scaleBar: blue is below the range, yellow is inside, coral is above. Each number sits on the edge it belongs to.
// It uses the exact numbers from the server and draws nothing if there is no usable range.
function scaleBar(v, lo, hi, rangeText) {
  if (lo == null && hi == null || !isFinite(v)) return null;
  let min, max;
  if (lo != null && hi != null) { const sp = hi - lo; if (sp <= 0) return null; min = lo - sp * 0.7; max = hi + sp * 0.7; if (lo >= 0 && min < 0) min = 0; }
  else if (hi != null) { if (hi <= 0) return null; min = 0; max = hi * 1.6; }
  else { if (lo <= 0) return null; min = lo * 0.3; max = lo * 2; }
  const pct = (x) => (x - min) / (max - min) * 100;
  const zl = lo != null ? pct(lo) : 0, zh = hi != null ? pct(hi) : 100;
  const edge = (x, n) => h('span', { class: 'sc-e', style: 'left:' + x + '%' }, fmtN(n));
  return h('div', { class: 'sc', role: 'img', 'aria-label': fmtN(v) + ' on a scale. Range: ' + rangeText },
    h('div', { class: 'sc-t' }, h('i', { class: 'b', style: 'width:' + zl + '%' }), h('i', { class: 'n' }), h('i', { class: 'a', style: 'width:' + (100 - zh) + '%' })),
    lo != null ? edge(zl, lo) : null, hi != null ? edge(zh, hi) : null,
    h('span', { class: 'sc-p', style: 'left:' + Math.max(1, Math.min(99, pct(v))) + '%' }));
}

// ---------------- nav and sign-in dialog

function goSection(id) {
  const onHome = !location.hash || location.hash === '#/';
  if (onHome) { const el = document.getElementById(id); if (el) el.scrollIntoView({ behavior: prefersReducedMotion() ? 'auto' : 'smooth', block: 'start' }); return; }
  pendingScroll = id; location.hash = '#/';
}

function renderNav() {
  if (signedIn) {
    setKids($nav, h('a', { href: '#/reports' }, 'My reports'), h('a', { href: '#/tests' }, 'Test guide'), h('a', { href: '#/accuracy', class: 'wide' }, 'Accuracy'),
      h('button', { onclick: async () => { await api('POST', '/api/logout').catch(() => {}); signedIn = false; renderNav(); location.hash = '#/'; route(); } }, 'Sign out'));
    return;
  }
  const link = (id, label) => h('a', { href: '#/', class: 'wide', onclick: (e) => { e.preventDefault(); goSection(id); } }, label);
  setKids($nav, link('flow', 'How it works'), link('range', 'The range'), h('a', { href: '#/tests' }, 'Test guide'), h('a', { href: '#/accuracy', class: 'wide' }, 'Accuracy'), h('button', { onclick: () => openAuth('login') }, 'Sign in'));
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
  window.scrollTo({ top: 0, behavior: 'instant' });
  const hash = location.hash || '#/';
  const m = hash.match(/^#\/r\/([0-9a-f-]{36})$/);
  if (hash === '#/accuracy') return pageAccuracy();
  if (hash === '#/tests') return pageTests();
  if (hash === '#/privacy') return pagePrivacy();
  if (!signedIn) { pageHome(); if (pendingScroll) { const id = pendingScroll; pendingScroll = null; requestAnimationFrame(() => goSection(id)); } return; }
  if (m) return pageReport(m[1]);
  return pageReports();
}

// ---------------- landing

// A made-up report. No value here belongs to a real person.
const SAMPLE = [
  { name: 'Haemoglobin', val: '10.9', unit: 'g/dL', range: '12.0 - 15.5', lo: 12, hi: 15.5, cap: '#8d6fd6',
    me: 'Below your lab\u2019s range. Haemoglobin carries oxygen around the body. Ask your doctor what could lower it.',
    doc: 'LOINC 718-7. Flag: low, 1.1 below the lower limit.' },
  { name: 'Cholesterol', val: '212', unit: 'mg/dL', range: '< 200', lo: null, hi: 200, cap: '#f2ae1c',
    me: 'A little above your lab\u2019s range. One result says little by itself. Ask your doctor to read it with the rest.',
    doc: 'LOINC 2093-3. Flag: high, 12 above the upper limit.' },
  { name: 'Glucose', val: '92', unit: 'mg/dL', range: '70 - 99', lo: 70, hi: 99, cap: '#7d8693',
    me: 'Inside your lab\u2019s range. This is the sugar in your blood after fasting.', doc: 'LOINC 1558-6. Flag: normal. Fasting sample.' },
  { name: 'TSH', val: '2.4', unit: 'mIU/L', range: '0.4 - 4.0', lo: 0.4, hi: 4, cap: '#f2ae1c',
    me: 'Inside your lab\u2019s range. TSH is the signal that tells your thyroid how hard to work.', doc: 'LOINC 3016-3. Flag: normal.' },
  { name: 'Ferritin', val: '18', unit: 'ng/mL', range: '15 - 150', lo: 15, hi: 150, cap: '#f2ae1c',
    me: 'Inside your lab\u2019s range, near the lower end. Ferritin shows how much iron you have stored.', doc: 'LOINC 2276-4. Flag: normal.' },
];
const MISREAD = '109'; // the demo reads haemoglobin without its decimal point, on purpose

function heroDemo(title) {
  let sel = 0, fixed = false;
  const strip = h('div', { class: 'printed wrap', 'aria-live': 'polite' });
  const run = spill();
  const full = (i) => i ? level(parseFloat(SAMPLE[i].val), SAMPLE[i].lo, SAMPLE[i].hi) : 100;
  const tubes = SAMPLE.map((s, i) => tube({ ...s, val: i ? s.val : MISREAD, spill: i ? null : run, level: 0, label: s.name + ', see its printed line', onclick: () => { sel = i; drip(tubes[i]); draw(); } }));
  function fix() {
    if (fixed) return;
    fixed = true; draw();
    title.textContent = 'You spotted it. Now check yours.';
    anim(title, [{ opacity: 0, transform: 'translateY(.18em)' }, { opacity: 1, transform: 'none' }], { duration: 420, easing: 'cubic-bezier(.2,.8,.2,1)' });
    // the lost decimal point falls into the number, and only then does the blood drain to its true level
    setKids(tubes[0].querySelector('b'), '10', h('span', { class: 'dot' }, '.'), '9');
    const t0 = tubes[0], land = () => { setLevel(t0, level(10.9, 12, 15.5)); knock(t0, 520); flow(run, false); setTimeout(() => t0.classList.remove('over'), still() ? 0 : 480); };
    if (still()) land(); else setTimeout(land, 430);
    t0.focus({ preventScroll: true });
  }
  function draw() {
    const s = SAMPLE[sel], wrong = sel === 0 && !fixed;
    tubes.forEach((t, i) => t.setAttribute('aria-pressed', String(i === sel)));
    setKids(strip,
      h('p', { class: 'say' }, wrong ? 'We read ' + MISREAD + '. Your report says ' + s.val + '.' : sel === 0 ? 'Fixed. A lost decimal point, caught because you could see the line.' : 'We read ' + s.val + '. Your report says ' + s.val + '. This one is right.'),
      h('div', { class: 'pline' }, h('span', {}, s.name), h('span', {}, readMark(s.val)), h('span', {}, s.unit), h('span', {}, s.range)),
      wrong ? h('button', { type: 'button', onclick: fix }, 'Correct it to ' + s.val) : null);
  }
  draw();
  const rack = h('div', { class: 'rack', role: 'group', 'aria-label': 'Five made-up results' }, h('div', { class: 'band' }), h('div', { class: 'band-name' }, 'Your lab\u2019s own range'), tubes);
  stirRack(rack);
  tubes.forEach((t, i) => { if (i) pour(t, full(i), 60 + i * 150, 0.75); });
  pour(tubes[0], 100, 420, 1.25, () => { if (fixed) return; tubes[0].classList.add('over'); flow(run, true); knock(tubes[0], -420); });
  return [h('div', { class: 'rack-scroll', tabindex: '-1' }, rack), h('p', { class: 'band-cap' }, 'The pale band is your lab\u2019s own range.'), strip];
}

// The path of one report: numbers lift off the page into their tubes, you tick them, then the notes appear. Scrolling moves it both ways.
function flowDemo() {
  const steps = ['It finds every number on your page.', 'You check each one against its line.', 'Then it explains what you confirmed.'];
  const heads = steps.map((t) => h('h2', {}, t));
  const tick = () => { const s = svgEl('svg', { class: 'tick', viewBox: '0 0 30 26', 'aria-hidden': 'true' }); s.append(svgEl('path', { d: 'M3 14l8 8L27 3', pathLength: '1' })); return s; };
  const lines = SAMPLE.map(s => { const val = h('span', { class: 'v' }, s.val), mark = h('i', { class: 'hl' }), tk = tick(); return { val, mark, tk, el: h('div', { class: 'pl' }, mark, h('span', {}, s.name), val, h('span', { class: 'g' }, s.range), tk) }; });
  const note = h('p', { class: 'pen' }, 'Haemoglobin is below your lab\u2019s range. Ask your doctor what could lower it.');
  const paper = h('div', { class: 'paper' }, h('div', { class: 'pt' }, h('b', {}, 'Sample lab report'), h('span', {}, 'Made up')), lines.map(l => l.el), note);
  const tubes = SAMPLE.map((s) => { const v = parseFloat(s.val), lv = level(v, s.lo, s.hi), st = s.lo != null && v < s.lo ? ['low', 'Below'] : v > s.hi ? ['high', 'Above'] : ['normal', 'Inside'];
    const chip = h('span', { class: 'chip ' + st[0] }, st[1]), num = h('b', {}, s.val);
    return { lv, chip, num, was: -1, el: h('div', { class: 'tube' }, glass(s.cap, 'slide'), h('span', { class: 'tag' }, h('span', { class: 'nm' }, s.name), num, chip)) }; });
  const fly = SAMPLE.map(s => h('span', { class: 'fly', 'aria-hidden': 'true' }, s.val));
  const rack = h('div', { class: 'rack small' }, h('div', { class: 'band' }), tubes.map(t => t.el));
  const pin = h('div', { class: 'pin wrap' }, h('div', { class: 'steps' }, heads), paper, rack, fly);
  const sec = h('section', { class: 'flow', id: 'flow' }, pin);
  sec.prepend(wave('#b3122f', sec));
  stirRack(rack);
  const pos = (el) => { let x = 0, y = 0, e = el; while (e && e !== pin) { x += e.offsetLeft; y += e.offsetTop; e = e.offsetParent; } return [x + el.offsetWidth / 2, y + el.offsetHeight / 2]; };
  let step = -1;
  function show(p, e) {
    const seg = (a, b) => clamp((p - a) / (b - a));
    const q = ease(clamp(e * 1.15 - 0.15));
    put(paper, 'transform', 'translateY(' + ((1 - q) * 90).toFixed(1) + 'px) rotate(' + (-9 + q * 7.5 + seg(0, 0.06) * 1.5).toFixed(2) + 'deg)');
    const n = p < 0.57 ? 0 : p < 0.8 ? 1 : 2;
    if (n !== step) { step = n; heads.forEach((x, i) => { x.classList.toggle('on', i === n); x.classList.toggle('past', i < n); }); note.classList.toggle('on', n === 2); }
    SAMPLE.forEach((_, i) => {
      const a = 0.05 + i * 0.085, l = lines[i], t = tubes[i], f = fly[i];
      put(l.mark, 'transform', 'skewX(-8deg) scaleX(' + ease(seg(a, a + 0.05)).toFixed(3) + ')');
      const k = seg(a + 0.04, a + 0.125), fill = seg(a + 0.115, a + 0.165);
      if (k > 0 && k < 1) {
        const A = pos(l.val), top = pos(t.el.querySelector('.cap')), u = ease(k), cy = Math.min(A[1], top[1]) - 70;
        const x = A[0] + (top[0] - A[0]) * u, y = (1 - u) * (1 - u) * A[1] + 2 * u * (1 - u) * cy + u * u * (top[1] + 6);
        f.style.transform = 'translate(' + x + 'px,' + y + 'px) translate(-50%,-50%) scale(' + (1 + Math.sin(Math.PI * k) * 0.55) + ')'; put(f, 'opacity', k > 0.88 ? (1 - k) / 0.12 : 1);
      } else put(f, 'opacity', 0);
      t.el.classList.toggle('open', k > 0.25 && fill < 1);
      if (fill > 0 && t.was <= 0) drip(t.el);
      if (fill !== t.was) { t.was = fill; setLevel(t.el, t.lv * fill); put(t.num, 'opacity', fill > 0.5 ? 1 : 0); }
      put(l.tk, '--d', (1 - seg(0.61 + i * 0.03, 0.65 + i * 0.03)).toFixed(3));
      put(t.chip, 'transform', 'scale(' + ease(seg(0.83 + i * 0.015, 0.87 + i * 0.015)).toFixed(3) + ')');
    });
  }
  if (still()) { sec.classList.add('flat'); show(1, 1); heads.forEach(x => x.classList.add('on')); } else scrub(sec, show);
  return sec;
}

function reportDemo() {
  let sel = 0, view = 'me';
  const table = h('div', { class: 'big' }), marker = h('div', { class: 'marker', 'aria-hidden': 'true' });
  const rows = SAMPLE.map((s, i) => { const res = h('span', { class: 'res' }, s.val); const el = h('div', { class: 'big-r', role: 'button', ...press(() => { if (sel !== i) { sel = i; draw(); } }) }, h('span', {}, s.name), res, h('span', { class: 'u' }, s.unit), h('span', { class: 'g' }, s.range)); el.res = res; return el; });
  const notes = SAMPLE.map(() => { const text = h('div', { class: 'note' }); const el = h('div', { class: 'fold', 'aria-live': 'polite' }, h('div', {}, text)); el.text = text; return el; });
  const btn = (v, label) => h('button', { type: 'button', onclick: () => { if (view !== v) { view = v; draw(); } } }, label);
  const bMe = btn('me', 'Notes for me'), bDoc = btn('doc', 'Details for my doctor');
  setKids(table, marker, h('div', { class: 'big-r head' }, ['Test', 'Result', 'Unit', 'Your lab\u2019s range'].map(t => h('span', {}, t))), rows.map((r, i) => [r, notes[i]]));
  const glide = glider(marker);
  function draw(wait) {
    rows.forEach((r, i) => { const on = i === sel; r.classList.toggle('on', on); r.setAttribute('aria-pressed', String(on)); r.querySelectorAll('.ring').forEach(x => x.remove()); notes[i].classList.toggle('open', on); notes[i].inert = !on; });
    rows[sel].res.append(ring());
    const p = view === 'me' ? h('p', { class: 'pen' }, SAMPLE[sel].me) : h('p', { class: 'typed' }, SAMPLE[sel].doc + ' Range printed on the report. Page 1, read from the PDF text.');
    setKids(notes[sel].text, p); if (view === 'me') writeOn(p, wait || 180);
    bMe.setAttribute('aria-pressed', String(view === 'me')); bDoc.setAttribute('aria-pressed', String(view === 'doc'));
    glide(rows[sel]);
  }
  draw(); onEnter(rows[0], () => { if (sel === 0) draw(350); }, '0px');
  return h('section', { class: 'sheet', id: 'report' },
    h('div', { class: 'sheet-top wrap' }, h('h2', {}, 'Your blood report, with the working shown.'),
      h('div', {}, h('p', {}, 'Pick any row. The marker shows where the number was read. The note says what it means, in plain words for you or in detail for your doctor.'), h('div', { class: 'switch' }, bMe, bDoc))),
    table);
}

function rangeDemo() {
  const X = (v) => (v - 8) / 12 * 100;
  let a = 12, b = 15.5;
  const word = h('span', { 'aria-live': 'polite' }), now = h('div', { class: 'now' }, word, h('b', {}, '10.9'));
  const ruler = h('div', { class: 'ruler', 'aria-hidden': 'true' });
  for (let q = 32; q <= 80; q++) { const v = q / 4, whole = q % 4 === 0; ruler.append(h('i', { style: 'left:' + X(v) + '%;height:' + (whole ? 34 : q % 2 ? 13 : 21) + 'px' })); if (whole && v > 8 && v < 20) ruler.append(h('b', { style: 'left:' + X(v) + '%' }, String(v))); }
  const knob = (label, get, put) => {
    const k = h('div', { class: 'knob', role: 'slider', tabindex: '0', 'aria-label': label, 'aria-valuemin': '8.5', 'aria-valuemax': '19',
      onkeydown: (e) => { const d = { ArrowLeft: -0.1, ArrowDown: -0.1, ArrowRight: 0.1, ArrowUp: 0.1, PageDown: -1, PageUp: 1 }[e.key]; if (d) { e.preventDefault(); put(get() + d); } } });
    k.addEventListener('pointerdown', (e) => { k.setPointerCapture(e.pointerId); k.classList.add('held'); });
    k.addEventListener('pointermove', (e) => { if (!k.classList.contains('held')) return; const r = tide.getBoundingClientRect(); put(8 + (e.clientX - r.left) / r.width * 12); });
    for (const n of ['pointerup', 'pointercancel']) k.addEventListener(n, () => k.classList.remove('held'));
    return k;
  };
  const round = (v) => Math.round(v * 10) / 10;
  const kLo = knob('Lower limit of the range', () => a, (v) => set(round(clamp(v, 8.5, b - 1)), b)), kHi = knob('Upper limit of the range', () => b, (v) => set(a, round(clamp(v, a + 1, 19))));
  const tide = field(X(a), X(b), (lo, hi) => { kLo.style.left = lo + '%'; kHi.style.left = hi + '%'; });
  const labs = [['Lab A prints 12.0 - 15.5', 12, 15.5], ['Lab B prints 10.5 - 14.5', 10.5, 14.5]];
  const btns = labs.map((l) => h('button', { type: 'button', onclick: () => set(l[1], l[2]) }, l[0]));
  function set(lo, hi) {
    a = lo; b = hi; tide._m.set(X(a), X(b));
    [[kLo, a], [kHi, b]].forEach(([k, v]) => { k.textContent = v.toFixed(1); k.setAttribute('aria-valuenow', v.toFixed(1)); });
    const w = 10.9 < a ? 'Below this range' : 10.9 > b ? 'Above this range' : 'Inside this range';
    if (word.textContent !== w) { word.textContent = w; anim(word, [{ transform: 'translateY(.5em)', opacity: 0 }, { transform: 'none', opacity: 1 }], { duration: 300, easing: 'cubic-bezier(.2,.8,.2,1)' }); }
    now.classList.toggle('in', 10.9 >= a);
    btns.forEach((x, j) => x.setAttribute('aria-pressed', String(labs[j][1] === a && labs[j][2] === b)));
  }
  set(a, b);
  const sec = h('section', { class: 'range', id: 'range' },
    h('div', { class: 'field' }, tide, now, ruler, kLo, kHi),
    h('h2', {}, '10.9 is only low if your lab says it is.'),
    h('div', { class: 'labs' }, h('p', {}, 'Labs print different ranges. Biomarkly uses the one on your report. Switch labs, or drag the two limits.'), h('div', { class: 'row' }, btns)));
  let px = 0, pt = 0;
  sec.addEventListener('pointermove', (e) => { const t = performance.now(), r = tide.getBoundingClientRect(); if (!still() && t > pt && t - pt < 90) tide._m.push(e.clientX - r.left, e.clientY - r.top, (e.clientX - px) / (t - pt) * 1000); px = e.clientX; pt = t; }, { passive: true });
  return sec;
}

function tally(sb) {
  return h('div', { class: 'tally' }, (sb.reports || []).map(r => h('div', {}, h('span', {}, String(r.id).replace(/^synth-[A-Z]-/, '').replace(/-/g, ' ')),
    h('div', { class: 'vials', role: 'img', 'aria-label': r.score.all_right + ' of ' + r.score.expected + ' right' }, Array.from({ length: r.score.expected }, (_, i) => h('i', { class: i < r.score.all_right ? '' : 'miss', style: '--n:' + i }))))));
}

function fillVials(t) { if (still()) return; t.classList.add('wait'); onEnter(t, () => t.classList.add('go'), '0px 0px -12% 0px'); }

function pageHome() {
  const closed = cfg.signups_open === false, days = cfg.retention_days || 7;
  const title = h('h1', {}, 'We read one of these wrong. Spot\u00A0it.');
  const start = () => h('button', { type: 'button', onclick: () => openAuth('signup') }, closed ? 'Sign in' : 'Check my report');
  const testHead = h('h2', {}, 'The test is public. So are the misses.');
  const testBox = h('div');
  fetch('/accuracy.json').then(r => r.json()).then(sb => { if (!sb || !sb.total) return; testHead.textContent = sb.total.all_right + ' of ' + sb.total.expected + ' right, on reports we made up.'; const t = tally(sb); setKids(testBox, t); fillVials(t); }).catch(() => {});
  const qa = [
    ['Is this medical advice?', 'No. Biomarkly is not a medical device. It explains each number in general terms. Your doctor knows the rest of you.'],
    ['Will it tell me what disease I have?', 'No. It does not diagnose and it does not predict. It compares each value with the range your lab printed.'],
    ['What can I upload?', (cfg.ocr ? 'A PDF, a photo or a scan' : 'A PDF that has its own text') + ', up to ' + (cfg.max_file_mb || 20) + ' MB and ' + (cfg.max_pages || 60) + ' pages.' + (cfg.ocr ? ' Photos and scans are harder to read, so check those values with extra care.' : ' Photos and scans are not switched on yet.')],
    ['What if it reads a number wrong?', 'You fix it, remove it, or add one by hand. Nothing is explained until you confirm the values.'],
    ['Who can see my report?', 'Only your account. There are no ads and no trackers. Files are stored and read on Microsoft Azure.'],
    ['How long do you keep it?', days + ' days, then the file and its values are deleted. You can keep a report longer, or delete it sooner.'],
  ];
  const slip = h('div', { class: 'slip' }, h('span', {}, 'Haemoglobin'), h('span', {}, readMark('10.9')), h('span', {}, 'g/dL'), h('span', {}, '12.0 - 15.5'));
  if (!still()) { slip.classList.add('feed'); onEnter(slip, () => slip.classList.add('go')); }
  setKids($app,
    h('section', { class: 'hero' },
      h('div', { class: 'hero-top wrap' }, title, h('div', {}, h('p', {}, 'Upload a blood report and Biomarkly shows the printed line behind every number, so you can catch a mistake before anything is explained.'), start(), closed ? h('p', { class: 'small', style: 'margin:10px 0 0' }, 'New sign-ups are paused for now.') : null)),
      heroDemo(title)),
    flowDemo(), reportDemo(), rangeDemo(),
    h('section', { class: 'versus wrap' },
      h('h2', {}, 'A chatbot gives you an answer. Biomarkly gives you the line it came from.'),
      h('div', { class: 'vs' },
        h('div', {}, h('h3', {}, 'A chatbot might say'), h('blockquote', {}, '\u201CYour haemoglobin is 10.9 g/dL, which is slightly low.\u201D'), h('p', {}, 'It may well be right. To be sure, you have to find the number on the page yourself.')),
        h('div', {}, h('h3', {}, 'Biomarkly says the same, and shows you this'), slip,
          h('p', {}, 'Every value carries its line, its page and the range your lab printed.'), h('p', { class: 'small' }, 'Some chatbots can quote a source if you ask. Here it comes with every value.')))),
    h('section', { class: 'test wrap' }, h('div', { class: 'test-grid' },
      h('div', {}, testHead, h('p', { style: 'margin-top:20px' }, 'Each small tube is one value on a made-up test report. Real reports are messier, so expect more mistakes on yours. Photos and scans are not in the test yet.'),
        h('p', {}, 'The old Biomarkly got 2 of 14 values right on one real report. That is why this one shows its working.'), h('a', { class: 'btn ghost', href: '#/accuracy' }, 'See the full test')),
      testBox)),
    h('section', { class: 'plain wrap' }, h('h2', {}, 'Before you upload'), h('dl', {}, qa.map(([q, a]) => h('div', {}, h('dt', {}, q), h('dd', {}, a))))),
    h('section', { class: 'last wrap' }, h('h2', {}, 'Bring your own report.'), h('p', {}, 'Have it next to you. You will compare each number with the page, fix what is wrong, and then read what it means.'), start()));
}

// ---------------- page frame for the app screens

function screen(title, sub, side, ...body) {
  setKids($app, h('div', { class: 'hd' }, h('div', { class: 'row' }, h('div', {}, h('h1', {}, title), sub ? h('p', {}, sub) : null), side || null)), h('div', { class: 'body' }, body));
}
const backLink = () => h('a', { class: 'btn ghost sm', href: '#/reports' }, 'All reports');

// ---------------- reports list and upload

async function pageReports() {
  screen('My reports', null, null, h('p', {}, h('span', { class: 'spinner' }), 'Loading your reports'));
  let list = [];
  try { list = await api('GET', '/api/reports'); } catch (e) { screen('My reports', null, null, msg('err', e.message)); return; }
  const out = h('div', { 'aria-live': 'polite' });
  let chosen = null;
  const file = h('input', { type: 'file', accept: 'application/pdf,image/png,image/jpeg', id: 'f', 'aria-label': 'Blood report file' });
  const mini = h('span', { class: 'tube', 'aria-hidden': 'true' }, glass('#8d6fd6', 0));
  const text = h('div');
  const pickBtn = h('button', { type: 'button', class: 'ghost', onclick: (e) => { e.stopPropagation(); file.click(); } }, 'Choose a file');
  const go = h('button', { type: 'button', hidden: true, onclick: async (e) => {
    e.stopPropagation(); out.replaceChildren();
    const fd = new FormData(); fd.append('file', chosen);
    go.disabled = true; out.append(msg('info', 'Uploading ' + chosen.name));
    const shake = setInterval(() => { if (mini.isConnected && go.disabled) knock(mini, Math.random() > 0.5 ? 420 : -420); else clearInterval(shake); }, 700);
    try { const r = await api('POST', '/api/reports', fd, true); location.hash = '#/r/' + r.id; }
    catch (err) { setKids(out, msg('err', err.message)); go.disabled = false; }
  } }, 'Upload and read');
  function choose(f) {
    chosen = f || null; out.replaceChildren();
    if (!chosen) setLevel(mini, 0); else pour(mini, 62, 0, 0.8);
    go.hidden = !chosen; pickBtn.textContent = chosen ? 'Change file' : 'Choose a file';
    setKids(text, chosen
      ? [h('p', { class: 'file' }, chosen.name), h('p', { class: 'small' }, chosen.size < 1048576 ? Math.max(1, Math.round(chosen.size / 1024)) + ' KB' : (chosen.size / 1048576).toFixed(1) + ' MB')]
      : [h('h2', {}, 'Drop a blood report here'), h('p', { class: 'small' }, (cfg.ocr ? 'PDF, PNG or JPG' : 'PDF with its own text. Photos and scans are not switched on yet') + '. Up to ' + cfg.max_file_mb + ' MB and ' + cfg.max_pages + ' pages.')]);
  }
  choose(null);
  file.addEventListener('change', () => { if (file.files[0]) choose(file.files[0]); });
  const drop = h('div', { class: 'drop', onclick: (e) => { if (e.target !== file) file.click(); },
    ondragover: (e) => { e.preventDefault(); if (!drop.classList.contains('over')) knock(mini, 500); drop.classList.add('over'); }, ondragleave: () => drop.classList.remove('over'),
    ondrop: (e) => { e.preventDefault(); drop.classList.remove('over'); const f = e.dataTransfer && e.dataTransfer.files[0]; if (f) choose(f); } },
    mini, text, h('div', { class: 'row go' }, go, pickBtn), file);
  const review = list.filter(r => r.status === 'review').length;
  const soon = list.filter(r => !r.keep).map(daysLeft).sort((a, b) => a - b)[0];
  const sub = !list.length ? 'Upload a report, check each value, then read what it means.'
    : list.length + (list.length === 1 ? ' report. ' : ' reports. ') + (review ? review + (review === 1 ? ' is' : ' are') + ' waiting for your check. ' : '') + (soon != null ? 'The next one is deleted in ' + plural(soon, 'day') + '.' : '');
  const rows = list.map(r => h('div', { role: 'link', ...press(() => { location.hash = '#/r/' + r.id; }) },
    h('b', {}, r.file_name || 'report'), h('span', { class: 'chip st-' + r.status }, statusText(r.status)), h('span', { class: 'small' }, 'Uploaded ' + new Date(r.created_at).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' })), h('span', { class: 'small' }, r.keep ? 'Kept until you delete it' : 'Deleted in ' + plural(daysLeft(r), 'day'))));
  screen('My reports', sub, null,
    list.length ? h('div', { class: 'files' }, rows) : h('p', {}, 'No reports yet. Your first one will appear here.'),
    h('details', { class: 'away' }, h('summary', {}, 'Delete my account'), h('p', { style: 'margin-top:12px' }, 'This deletes your account, every report, every file and every value. It cannot be undone.'),
      h('button', { class: 'danger', onclick: async () => { if (!confirm('Delete your account and all reports?')) return; await api('DELETE', '/api/me').catch(() => {}); signedIn = false; renderNav(); location.hash = '#/'; route(); } }, 'Delete my account and data')));
  $app.querySelector('.hd').append(cfg.uploads_open === false ? msg('warn', 'Uploads are paused for now.') : drop, out);
}
function plural(n, w) { return n + ' ' + w + (n === 1 ? '' : 's'); }
function daysLeft(r) { const d = (cfg.retention_days || 7) - Math.floor((Date.now() - new Date(r.created_at)) / 864e5); return Math.max(d, 0); }
function statusText(s) { return ({ reading: 'Reading', review: 'Needs your check', confirmed: 'Confirmed', failed: 'Could not read' })[s] || s; }

// ---------------- viewer (page image with the marker and pen ring)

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
  const root = h('div', { class: 'viewer' }, h('div', { class: 'row', style: 'margin-bottom:10px' }, prev, next, label), wrap);
  async function draw() {
    label.textContent = 'Page ' + page + ' of ' + report.pages;
    wrap.replaceChildren(h('p', { style: 'padding:24px;margin:0' }, 'Loading the page'));
    try {
      if (report.mime === 'application/pdf') {
        if (!doc) { const lib = await loadPdfjs(); doc = await lib.getDocument({ url: '/api/reports/' + report.id + '/file', withCredentials: true }).promise; }
        const p = await doc.getPage(page);
        const vp = p.getViewport({ scale: 1.8 });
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
    let mk = wrap.querySelector('.box'), rg = wrap.querySelector('.boxring');
    if (!box || box.page !== page || !(box.x1 > box.x0) || !wrap.querySelector('canvas,img')) { if (mk) { mk.remove(); rg.remove(); } return; }
    const at = (px, py) => `left:${(box.x0 - px) * 100}%;top:${(box.y0 - py) * 100}%;width:${(box.x1 - box.x0 + 2 * px) * 100}%;height:${(box.y1 - box.y0 + 2 * py) * 100}%`;
    if (!mk) { mk = h('div', { class: 'box' }); rg = h('div', { class: 'boxring' }); wrap.append(mk, rg); }
    mk.style.cssText = at(0.004, 0.003); rg.style.cssText = at(0.014, 0.0055); // on the same page the marker travels to the new line
    const to = {};
    if (root.scrollHeight > root.clientHeight + 4) to.top = Math.max(0, wrap.offsetTop + box.y0 * wrap.offsetHeight - root.clientHeight / 2);
    if (root.scrollWidth > root.clientWidth + 4) to.left = Math.max(0, box.x0 * wrap.offsetWidth - 16);
    if (to.top != null || to.left != null) root.scrollTo({ ...to, behavior: still() ? 'auto' : 'smooth' });
  }
  root.show = (b) => { box = b; if (b && b.page && b.page !== page) { page = b.page; draw(); } else drawBox(); };
  if (report.pages <= 1) prev.style.display = next.style.display = 'none';
  draw();
  return root;
}

// ---------------- one report

async function pageReport(id) {
  let data;
  try { data = await api('GET', '/api/reports/' + id); } catch (e) { screen('Report', null, backLink(), msg('err', e.status === 404 ? 'This report was not found.' : e.message)); return; }
  const rep = data.report;
  if (rep.status === 'reading') {
    if (!$app.querySelector('.reading')) screen('Reading your report', rep.file_name, backLink(), readingArt());
    pollTimer = setTimeout(() => pageReport(id), 2000); return;
  }
  if (rep.status === 'failed') {
    screen('We could not read this one', rep.file_name, backLink(), msg('err', rep.status_detail || 'This report could not be read.'),
      h('div', { class: 'row' }, h('button', { onclick: async () => { await api('POST', '/api/reports/' + id + '/retry').catch(() => {}); pageReport(id); } }, 'Try again'), h('button', { class: 'danger', onclick: () => delReport(id) }, 'Delete this report')));
    return;
  }
  if (rep.status === 'review') return reviewScreen(rep, data.observations || []);
  return resultsScreen(rep);
}

// A page being read. It loops because we do not know how long is left, so it shows no percentage.
function readingArt() {
  const t = h('span', { class: 'tube', 'aria-hidden': 'true' }, glass('#8d6fd6', 45));
  const beat = () => { if (!t.isConnected) return; drip(t); knock(t, Math.random() > 0.5 ? 300 : -300); setTimeout(beat, 1100); };
  if (!still()) setTimeout(beat, 300);
  return h('div', { class: 'reading' }, h('div', { class: 'sheetlet', 'aria-hidden': 'true' }, [62, 78, 54, 70, 60, 74].map((w, i) => h('i', { style: '--n:' + i + ';width:' + w + '%' }))), t,
    h('p', { role: 'status' }, 'Finding the numbers on your page. This usually takes a few seconds.'));
}

async function delReport(id) { if (!confirm('Delete this report and its file?')) return; await api('DELETE', '/api/reports/' + id).catch(() => {}); location.hash = '#/reports'; }

function fmtRange(o) { return o.range_text ? o.range_text + (o.range_source === 'fallback' ? ' (general range, not from your lab)' : '') : 'none printed'; }
const OUT = ['low', 'high', 'differs'];
const CHIP = { normal: 'Inside range', high: 'Above range', low: 'Below range', differs: 'Different', unknown: 'No range' };

function reviewScreen(rep, obs) {
  const viewer = makeViewer(rep);
  const reviewed = new Set();
  const list = h('div', { class: 'vals' });
  const out = h('div');
  const doubtful = () => obs.filter(o => o.needs_review && !reviewed.has(o.id)).length;
  const had = doubtful();
  const confirmBtn = h('button', { type: 'button' }, 'I compared them. Confirm the values');
  const state = h('div', { class: 'state', role: 'status' });
  function refresh() {
    const n = doubtful();
    state.textContent = !obs.length ? 'No values were found. Add them by hand below.'
      : n ? plural(n, 'value') + (n === 1 ? ' looks' : ' look') + ' doubtful. Check ' + (n === 1 ? 'it' : 'those') + ' first, then compare the rest.'
      : had ? 'You checked every doubtful value. Compare the rest with your report, then confirm.'
      : 'Nothing looked doubtful to us. Still compare each value with your report, then confirm.';
    confirmBtn.disabled = obs.length === 0 || n > 0;
  }
  confirmBtn.addEventListener('click', async () => {
    out.replaceChildren(); confirmBtn.disabled = true;
    try { await api('POST', '/api/reports/' + rep.id + '/confirm', { reviewed: [...reviewed] }); window.scrollTo(0, 0); pageReport(rep.id); }
    catch (e) { out.append(msg('err', e.message)); confirmBtn.disabled = false; }
  });
  function card(o) {
    const ob = o.obs;
    const need = o.needs_review && !reviewed.has(o.id);
    const el = h('div', { class: 'obs ' + (need ? 'need' : (o.needs_review ? 'done' : '')), tabindex: '0' });
    const body = h('div');
    const tick = () => { reviewed.add(o.id); el.classList.remove('need'); el.classList.add('done'); refresh(); };
    function view() {
      const isNeed = o.needs_review && !reviewed.has(o.id);
      setKids(body,
        h('div', { class: 'line1' }, h('strong', {}, ob.matched ? ob.display_name : ob.raw_name), h('span', { class: 'chip ' + ob.flag }, CHIP[ob.flag] || ob.flag)),
        h('div', { class: 'stat' }, ob.text || (ob.comparator || '') + ob.value, h('small', {}, ob.unit)),
        ob.text ? null : scaleBar(ob.value, ob.range_low, ob.range_high, ob.range_text),
        h('p', { class: 'small', style: 'margin:0 0 8px' }, 'Range: ' + fmtRange(ob) + '. ' + (ob.source === 'user' ? 'Entered by you.' : 'Printed as \u201C' + ob.raw_name + '\u201D.')),
        !o.known ? msg('warn', 'This test is not in our guide yet. It will be shown but not explained. You can fix the name or remove the row.') : null,
        (ob.checks || []).filter(c => !c.ok).map(c => msg('warn', 'This may be a misread: ' + c.name + ' (' + c.detail + ').')),
        o.known ? (ob.notes || []).map(n => h('p', { class: 'small' }, n)) : null,
        h('div', { class: 'row' },
          h('button', { type: 'button', class: isNeed ? 'sm' : 'ghost sm', onclick: (ev) => { ev.stopPropagation(); tick(); view(); } }, el.classList.contains('done') ? 'Checked' : 'Looks right'),
          h('button', { type: 'button', class: 'ghost sm', onclick: (ev) => { ev.stopPropagation(); edit(); } }, 'Fix'),
          h('button', { type: 'button', class: 'ghost sm', onclick: async (ev) => { ev.stopPropagation(); try { await api('DELETE', '/api/reports/' + rep.id + '/observations/' + o.id); obs.splice(obs.indexOf(o), 1); refresh(); collapse(el); } catch (e) { setKids(out, msg('err', e.message)); } } }, 'Remove')));
    }
    function edit() {
      const f = (label, val) => { const i = h('input', { value: val }); return [i, h('label', {}, label, i)]; };
      const [n, nl] = f('Test name', ob.raw_name), [v, vl] = f('Value', ob.printed_value), [u, ul] = f('Unit', ob.printed_unit), [r, rl] = f('Lab\u2019s range', ob.range_raw);
      const err = h('div');
      setKids(body, h('div', { class: 'edit-fields' }, nl, vl, ul, rl), err, h('div', { class: 'row', style: 'margin-top:12px' },
        h('button', { type: 'button', class: 'sm', onclick: async (ev) => { ev.stopPropagation(); try { const res = await api('PATCH', '/api/reports/' + rep.id + '/observations/' + o.id, { name: n.value, value: v.value, unit: u.value, range: r.value }); for (const k of Object.keys(ob)) delete ob[k]; Object.assign(ob, res.obs); Object.assign(o, { state: 'edited', needs_review: false, known: res.known }); tick(); view(); } catch (e) { setKids(err, msg('err', e.message)); } } }, 'Save'),
        h('button', { type: 'button', class: 'ghost sm', onclick: (ev) => { ev.stopPropagation(); view(); } }, 'Cancel')));
    }
    const pick = () => { document.querySelectorAll('.obs.sel').forEach(x => x.classList.remove('sel')); el.classList.add('sel'); viewer.show(ob.box); };
    el.addEventListener('click', pick);
    el.addEventListener('keydown', (e) => { if (e.target === el && (e.key === 'Enter' || e.key === ' ')) { e.preventDefault(); pick(); } });
    view(); el.append(body); return el;
  }
  obs.forEach(o => list.append(card(o)));
  const mk = (ph, label) => h('input', { placeholder: ph, 'aria-label': label });
  const an = mk('Test name', 'Test name'), av = mk('Value', 'Value'), au = mk('Unit', 'Unit'), ar = mk('Range, e.g. 13 - 17', 'Range printed'), aerr = h('div');
  const add = h('div', { style: 'margin:34px 0' }, h('h3', {}, 'Did we miss one? Add it by hand'), h('div', { class: 'edit-fields', style: 'margin:12px 0' }, an, av, au, ar), aerr,
    h('button', { type: 'button', class: 'ghost sm', onclick: async () => { aerr.replaceChildren(); try { const res = await api('POST', '/api/reports/' + rep.id + '/observations', { name: an.value, value: av.value, unit: au.value, range: ar.value }); const o = { id: res.id, state: 'edited', obs: res.obs, needs_review: false, known: res.known }; obs.push(o); list.append(card(o)); an.value = av.value = au.value = ar.value = ''; refresh(); } catch (e) { setKids(aerr, msg('err', e.message)); } } }, 'Add this value'));
  screen('Check your values', 'Pick a value and we mark where we read it on your page. Nothing is explained until you confirm.', backLink(),
    rep.status_detail ? msg('warn', rep.status_detail) : null,
    h('div', { class: 'review' }, viewer, h('div', {}, state, list, add, out, h('div', { class: 'row' }, confirmBtn, h('button', { class: 'danger', onclick: () => delReport(rep.id) }, 'Delete this report')))));
  refresh();
  const first = list.querySelector('.obs.need') || list.querySelector('.obs');
  if (first) first.click();
}

// ---------------- results

async function resultsScreen(rep) {
  let res;
  try { res = await api('GET', '/api/reports/' + rep.id + '/results'); } catch (e) { screen('Your results', null, backLink(), msg('err', e.message)); return; }
  const viewer = makeViewer(rep);
  const body = h('div');
  const grid = h('div', { class: 'review flip' }, body, viewer);
  const items = []; // every patient item with its drawn element
  const tubes = [];
  let view = 'patient';
  function pick(i, scroll) {
    items.forEach((x, j) => { if (x.el) x.el.classList.toggle('sel', i === j); });
    tubes.forEach(t => t.el.setAttribute('aria-pressed', String(t.i === i)));
    viewer.show(items[i].it.box);
    if (scroll && items[i].el && items[i].el.isConnected) items[i].el.scrollIntoView({ behavior: prefersReducedMotion() ? 'auto' : 'smooth', block: 'center' });
  }
  res.patient.panels.forEach(pan => pan.items.forEach(it => {
    const i = items.length, lv = it.num == null ? null : level(it.num, it.low, it.high);
    items.push({ it });
    if (lv != null) tubes.push({ i, lv, el: tube({ name: it.name, val: (String(it.value).match(/^[<>]/) || [''])[0] + fmtN(it.num), level: 0, real: true, cap: capFor(pan.title), label: it.name + ' ' + it.value + ', ' + it.status_label, onclick: () => { if (view !== 'patient') set('patient'); pick(i, true); drip(tubes.find(t => t.i === i).el); } }) });
  }));
  const tp = h('button', { type: 'button', onclick: () => set('patient') }, 'For me');
  const tm = h('button', { type: 'button', onclick: () => set('medical') }, 'For my doctor');
  function set(v) {
    view = v; tp.setAttribute('aria-pressed', String(v === 'patient')); tm.setAttribute('aria-pressed', String(v === 'medical'));
    grid.classList.toggle('flat', v === 'medical');
    setKids(body, v === 'patient' ? patient(res.patient, items, pick) : medical(res.medical, (b) => { viewer.show(b); viewer.scrollIntoView({ behavior: prefersReducedMotion() ? 'auto' : 'smooth', block: 'nearest' }); }));
    anim(body, [{ opacity: 0, transform: 'translateX(' + (v === 'patient' ? -22 : 22) + 'px)' }, { opacity: 1, transform: 'none' }], { duration: 260, easing: 'ease-out' });
  }
  const c = res.medical.counts, outside = c.High + c.Low;
  set('patient');
  const sub = c.Total + ' values you confirmed. ' + (outside ? outside + ' outside the range, ' : 'None outside the range, ') + (c.Differs ? c.Differs + ' different from what the lab expects, ' : '') + c.Normal + ' as expected' + (c.Unchecked ? ', ' + c.Unchecked + ' without a usable range' : '') + '.';
  screen('Your results', sub, backLink(),
    (res.patient.urgent || []).map(u => h('div', { class: 'urgent', role: 'alert' }, u)),
    h('div', { class: 'row', style: 'margin-bottom:22px' }, h('div', { class: 'switch' }, tp, tm)), grid,
    h('div', { class: 'row', style: 'margin-top:44px;border-top:3px solid var(--ink);padding-top:22px' },
      h('a', { class: 'btn ghost', href: '/api/reports/' + rep.id + '/export.csv' }, 'Download CSV'), h('a', { class: 'btn ghost', href: '/api/reports/' + rep.id + '/export.fhir.json' }, 'Download FHIR'),
      h('button', { class: 'ghost', onclick: () => { api('POST', '/api/reports/' + rep.id + '/keep', { keep: !rep.keep }).then(() => pageReport(rep.id)); } }, rep.keep ? 'Stop keeping this report' : 'Keep longer than ' + (cfg.retention_days || 7) + ' days'),
      h('button', { class: 'danger', onclick: () => delReport(rep.id) }, 'Delete this report')));
  if (tubes.length) $app.querySelector('.hd').after(h('div', { class: 'rack-scroll', style: 'background:var(--lav)' }, h('div', { class: 'rack small', role: 'group', 'aria-label': 'Your values against the range' }, h('div', { class: 'band' }), h('div', { class: 'band-name' }, 'The range for each test'), tubes.map(t => t.el))));
  tubes.forEach((t, n) => pour(t.el, t.lv, 120 + Math.min(n, 14) * 70, 0.7));
  const firstOut = items.findIndex(x => OUT.includes(x.it.status));
  if (items.length) pick(Math.max(0, firstOut), false);
}

function patient(p, items, pick) {
  let i = 0;
  return h('div', {}, h('p', {}, p.summary), standsOut(items, pick),
    p.panels.map(pan => h('div', {}, h('h2', { class: 'group' }, pan.title), h('div', { class: 'vals' }, pan.items.map(it => {
      const n = i++;
      const el = h('div', { class: 'item', role: 'button', ...press(() => pick(n, false)) },
        h('div', { class: 'line1' }, h('strong', {}, it.name), h('span', { class: 'chip ' + it.status }, it.status_label)),
        h('div', { class: 'stat' }, it.value),
        scaleBar(it.num, it.low, it.high, it.range),
        it.range ? h('p', { class: 'small', style: 'margin:0 0 8px' }, (it.num == null ? 'Expected: ' : 'Range: ') + it.range + '. ' + (it.range_note || '')) : null,
        h('p', { style: 'margin:0 0 6px' }, it.what),
        it.reasons ? h('div', { class: 'why' }, it.soon ? fact('When not to wait', it.soon, 'soon') : null, it.urgent ? fact('Do this first', it.do, 'soon') : null,
          fact('Common reasons', it.reasons), it.urgent ? null : fact('What you can do', it.do)) : null,
        it.about ? aboutFold(it.about, it.name) : null);
      items[n].el = el; return el;
    })))),
    h('h2', { class: 'group' }, 'Ask your doctor'), h('ul', {}, (p.questions || []).map(q => h('li', {}, q))),
    h('p', { class: 'small' }, p.disclaimer));
}

// The short list at the top: everything outside the range, before the long list.
function standsOut(items, pick) {
  const out = items.map((x, n) => ({ it: x.it, n })).filter(x => OUT.includes(x.it.status));
  if (!out.length) return null;
  return h('section', { class: 'stand', 'aria-label': 'What stands out' }, h('h2', { class: 'group' }, 'What stands out'),
    [['low', 'Below the range'], ['high', 'Above the range'], ['differs', 'Different from what the lab expects']].map(([s, title]) => {
      const list = out.filter(x => x.it.status === s);
      return list.length ? h('div', {}, h('h3', {}, title), h('div', { class: 'picks' }, list.map(x => h('button', { type: 'button', class: 'pickb ' + s, onclick: () => pick(x.n, true) }, h('b', {}, x.it.name), h('span', {}, x.it.value))))) : null;
    }), h('p', { class: 'small', style: 'margin:12px 0 0' }, 'Pick one to see common reasons and what you can do.'));
}

const fact = (title, text, cls) => (text ? h('div', { class: 'fact ' + (cls || '') }, h('b', {}, title), h('p', {}, text)) : null);

// aboutFacts is the full guide entry for one test.
function aboutFacts(e) {
  const found = ['Urine', 'Infections', 'Blood group and inherited'].includes(e.group); // mostly yes or no results
  const up = found ? 'positive or high' : 'high', down = found ? 'negative or low' : 'low';
  return h('div', { class: 'about' }, fact('Why it is done', e.why),
    h('div', { class: 'two' },
      h('div', {}, fact('What can make it ' + up, e.high), fact('If it is ' + up, e.do_high)),
      h('div', {}, fact('What can make it ' + down, e.low), fact('If it is ' + down, e.do_low))),
    fact('When not to wait', e.soon, 'soon'), fact('Good to know in India', e.india, 'india'),
    h('p', { class: 'small', style: 'margin:0' }, 'General information, not a diagnosis. Read more: ', (e.sources || []).map((s, i) => [i ? ', ' : '', h('a', { href: s.url, target: '_blank', rel: 'noopener noreferrer' }, s.title)]), '.'));
}

// aboutFold is the "About this test" button and the panel that opens under it.
function aboutFold(e, name) {
  const inner = h('div'), box = h('div', { class: 'fold' }, inner);
  box.inert = true;
  const btn = h('button', { type: 'button', class: 'aboutb', 'aria-expanded': 'false', 'aria-label': 'About this test: ' + name, onclick: (ev) => {
    ev.stopPropagation();
    if (!inner.firstChild) { inner.append(aboutFacts(e)); void box.offsetHeight; } // drawn on first use
    const open = box.classList.toggle('open');
    box.inert = !open; btn.setAttribute('aria-expanded', String(open));
  } }, h('span', { class: 'ico', 'aria-hidden': 'true' }, 'i'), 'About this test');
  box.addEventListener('click', (ev) => ev.stopPropagation());
  return [btn, box];
}

function medical(m, show) {
  return h('div', {}, m.panels.map(pan => h('div', {}, h('h2', { class: 'group' }, pan.title), h('div', { class: 'scroll-x' }, h('table', { class: 'med' },
    h('thead', {}, h('tr', {}, ['Test', 'Value', 'Range used', 'Range source', 'Flag', 'Lab flag', 'Page', 'Read by', 'Checks'].map(t => h('th', {}, t)))),
    h('tbody', {}, pan.rows.map(r => h('tr', { class: 'clickable', ...press(() => show(r.box)) },
      h('td', {}, r.name, r.loinc ? h('div', { class: 'small' }, 'LOINC ' + r.loinc) : null), h('td', {}, h('b', {}, r.value)), h('td', {}, r.range_used || ''), h('td', {}, r.range_source === 'lab' ? 'printed on report' : (r.range_source === 'fallback' ? 'general, not from lab' : 'none')),
      h('td', {}, h('span', { class: 'chip ' + r.flag }, r.flag), r.distance ? h('div', { class: 'small' }, r.distance) : null), h('td', {}, r.lab_flag || ''), h('td', {}, r.page || ''),
      h('td', {}, r.source + (r.edited_by_user ? ' (you)' : ''), h('div', { class: 'small' }, Math.round(r.confidence * 100) + '%')),
      h('td', {}, (r.checks || []).map(c => h('div', { class: 'small' }, (c.ok ? 'ok: ' : 'FAILED: ') + c.name)), (r.notes || []).map(n => h('div', { class: 'small' }, n)))))))))),
    h('p', { class: 'small', style: 'margin-top:18px' }, 'Confirmed set ' + m.confirmed_set + '. ' + m.disclaimer));
}

// ---------------- test guide

let guide = null;
async function pageTests() {
  if (!guide) {
    screen('Test guide', 'Loading.', null);
    try { guide = await api('GET', '/api/tests'); } catch (e) { screen('Test guide', null, null, msg('err', e.message)); return; }
    if (location.hash !== '#/tests') return;
  }
  const plain = (s) => s.toLowerCase().replace(/[^a-z0-9]+/g, ' ').trim();
  const rows = guide.map(e => ({ e, key: ' ' + plain([e.name, e.group, ...(e.aliases || [])].join(' ')), el: h('div', { class: 'item still' }, h('div', { class: 'line1' }, h('strong', {}, e.name)), h('p', { style: 'margin:4px 0 6px' }, e.what), aboutFold(e, e.name)) }));
  const groups = [...new Set(guide.map(e => e.group))].map(g => ({ rows: rows.filter(r => r.e.group === g), el: null, g }));
  groups.forEach(g => { g.el = h('section', {}, h('h2', { class: 'group' }, g.g), h('div', { class: 'vals' }, g.rows.map(r => r.el))); });
  const state = h('p', { class: 'small', role: 'status', style: 'margin:10px 0 0' });
  const find = h('input', { type: 'search', id: 'find-test', placeholder: 'For example: SGPT, TLC, vitamin D, pus cells', autocomplete: 'off', oninput: filter });
  function filter() {
    const q = plain(find.value); let n = 0;
    rows.forEach(r => { r.on = !q || r.key.includes(' ' + q); r.el.hidden = !r.on; if (r.on) n++; });
    groups.forEach(g => { g.el.hidden = !g.rows.some(r => r.on); });
    state.textContent = n ? plural(n, 'test') + (q ? (n === 1 ? ' matches.' : ' match.') : ' in the guide.') : 'No test with that name. Try the short name printed on your report.';
  }
  filter();
  screen('Test guide', 'What each test on an Indian lab report is, what moves it, and what you can do. General information, not a diagnosis.', null,
    h('label', { for: 'find-test', class: 'find' }, 'Find a test', find), state, groups.map(g => g.el));
}

// ---------------- accuracy and privacy

async function pageAccuracy() {
  let sb = null;
  try { sb = await fetch('/accuracy.json').then(r => r.json()); } catch { /* none */ }
  if (!sb || !sb.total) { screen('Accuracy test', 'No scoreboard has been generated yet.', null); return; }
  const t = sb.total, vials = tally(sb); fillVials(vials);
  screen(t.all_right + ' of ' + t.expected + ' values right', 'On reports we made up, with the right answers written down. Anyone can run the test again.', null,
    msg('warn', sb.note),
    h('p', { style: 'max-width:46em' }, 'Right means the test name, value, unit, range and flag all match, and the mark is on the right page. Rows read that are not on the report: ' + t.extra_rows + '. Generated ' + sb.generated + '.'),
    h('div', { style: 'margin:34px 0' }, vials),
    h('div', { class: 'scroll-x' }, h('table', {}, h('thead', {}, h('tr', {}, ['Report', 'Path', 'Expected', 'Found', 'Fully right', 'Extra'].map(x => h('th', {}, x)))),
      h('tbody', {}, sb.reports.map(r => h('tr', {}, h('td', {}, r.id), h('td', {}, r.path), h('td', {}, r.score.expected), h('td', {}, r.score.found), h('td', {}, r.score.all_right), h('td', {}, r.score.extra_rows)))))),
    h('div', { class: 'prose' }, h('h2', { class: 'group' }, 'What this does not show'), h('p', {}, 'Phone photos, scans, reports in other languages and word results such as \u201CNegative\u201D are not in this test yet. Real reports will do worse than this set.'),
      h('h2', { class: 'group' }, 'The old version'), Object.entries(sb.baseline || {}).map(([k, v]) => h('p', {}, k + ': ' + v))));
}

function pagePrivacy() {
  const days = cfg.retention_days || 7, sec = (t, p) => [h('h3', {}, t), h('p', {}, p)];
  screen('Privacy and terms', 'A plain summary written for an early test. It has not been reviewed by a lawyer.', null, h('div', { class: 'prose' },
    sec('What Biomarkly is', 'A tool that reads the numbers on a blood report and explains them in general terms. It is not a medical device, gives no diagnosis, and does not predict disease. Always talk to a doctor about your results. If you feel unwell, do not wait for this tool.'),
    sec('What we keep', 'Your email, a password hash, the file you upload, and the values read from it. Nothing else. We use no advertising or analytics trackers. Our logs do not contain your values.'),
    sec('Who can see it', 'Only your account. No person at Biomarkly reads your reports; there is no admin viewer. Files are processed on Microsoft Azure. If you upload a photo or scan, the file is sent to Azure Document Intelligence to read the text, inside the same Azure account.'),
    sec('How long', 'Reports and files are deleted automatically after ' + days + ' days unless you choose to keep one. You can delete a report, or your whole account, at any time. Deletion removes the file and all values.'),
    sec('Limits', 'This is an early version. Readings can be wrong, which is why you confirm the values before anything is explained. Daily limits apply to keep the service available for everyone.'),
    sec('Adults only', 'You must be 18 or older. Please do not upload reports of other people without their permission.')));
}

boot();
