// Biomarkly web app. No build step. All text from the server is added with textContent (never innerHTML).
const $app = document.getElementById('app');
const $nav = document.getElementById('nav');
let cfg = {};
let signedIn = false;
let pdfjs = null;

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

function renderNav() {
  $nav.replaceChildren();
  if (signedIn) {
    $nav.append(h('a', { href: '#/reports' }, 'My reports'),
      h('a', { href: '#/accuracy' }, 'Accuracy'),
      h('button', { class: 'ghost', onclick: async () => { await api('POST', '/api/logout').catch(() => {}); signedIn = false; renderNav(); location.hash = '#/'; } }, 'Sign out'));
  } else {
    $nav.append(h('a', { href: '#/accuracy' }, 'Accuracy'), h('a', { href: '#/privacy' }, 'Privacy'));
  }
}

async function boot() {
  cfg = await fetch('/api/config').then(r => r.json()).catch(() => ({}));
  try { await api('GET', '/api/me'); signedIn = true; } catch { signedIn = false; }
  renderNav();
  window.addEventListener('hashchange', route);
  route();
}

let pollTimer = null;
function route() {
  clearTimeout(pollTimer);
  const hash = location.hash || '#/';
  const m = hash.match(/^#\/r\/([0-9a-f-]{36})$/);
  if (hash === '#/accuracy') return pageAccuracy();
  if (hash === '#/privacy') return pagePrivacy();
  if (!signedIn) return pageHome();
  if (m) return pageReport(m[1]);
  return pageReports();
}

// ---------------- home / sign in

const FLAG_TEXT = { low: 'Low', high: 'High', normal: 'Normal' };
// A made-up report for the demo on the home page. No value here belongs to a real person.
const SAMPLE = [
  { name: 'Haemoglobin', val: '10.9', unit: 'g/dL', range: '12.0 - 15.5', flag: 'low',
    plain: 'Below the range your lab printed (12.0 to 15.5). Haemoglobin carries oxygen in the blood. Many things can lower it, so this is worth raising with your doctor.' },
  { name: 'Total cholesterol', val: '212', unit: 'mg/dL', range: '< 200', flag: 'high',
    plain: 'Above the range your lab printed (below 200). One result on its own says little. Your doctor can read it together with the rest of your report.' },
  { name: 'Fasting glucose', val: '92', unit: 'mg/dL', range: '70 - 99', flag: 'normal',
    plain: 'Inside the range your lab printed (70 to 99).' },
  { name: 'TSH', val: '2.4', unit: 'mIU/L', range: '0.4 - 4.0', flag: 'normal',
    plain: 'Inside the range your lab printed (0.4 to 4.0).' },
  { name: 'Ferritin', val: '18', unit: 'ng/mL', range: '15 - 150', flag: 'normal',
    plain: 'Inside the range your lab printed (15 to 150).' },
];

function prefersReducedMotion() { return !!(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches); }

// reportDemo shows a made-up report next to its values. Click a value and a box moves to where it sits on the page.
function reportDemo() {
  let sel = -1, auto = !prefersReducedMotion(), timer = null;
  const box = h('div', { class: 'lp-box' });
  const vals = SAMPLE.map(s => h('span', {}, s.val));
  const paper = h('div', { class: 'lp-paper', 'aria-hidden': 'true' },
    h('div', { class: 'lp-head' }, h('span', { class: 'lp-lab' }, 'Riverside Diagnostics'), h('span', {}, 'Sample report')),
    h('p', { class: 'lp-meta' }, 'Patient: Sample Patient'),
    h('p', { class: 'lp-meta' }, 'Collected: 12 March 2026'),
    h('table', {},
      h('thead', {}, h('tr', {}, ['Test', 'Result', 'Unit', 'Reference range'].map(t => h('th', {}, t)))),
      h('tbody', {}, SAMPLE.map((s, i) => h('tr', {}, h('td', {}, s.name), h('td', { class: 'num' }, vals[i]), h('td', {}, s.unit), h('td', {}, s.range))))),
    h('p', { class: 'lp-meta' }, 'Page 1 of 1'),
    box);

  function place() {
    if (sel < 0 || !paper.isConnected) return;
    const p = paper.getBoundingClientRect(), v = vals[sel].getBoundingClientRect();
    if (!p.width || !v.width) return;
    const first = !box.classList.contains('on');
    if (first) box.style.transition = 'none'; // the first box appears in place instead of sliding in from the corner
    box.style.left = (v.left - p.left - 6) + 'px';
    box.style.top = (v.top - p.top - 3) + 'px';
    box.style.width = (v.width + 12) + 'px';
    box.style.height = (v.height + 6) + 'px';
    if (first) { void box.offsetWidth; box.style.transition = ''; }
    box.classList.add('on');
  }
  function stop() { auto = false; clearTimeout(timer); }
  function select(i, byUser) {
    if (byUser) stop();
    sel = i;
    plainItems.forEach((b, j) => b.setAttribute('aria-pressed', String(j === i)));
    docRows.forEach((r, j) => r.classList.toggle('sel', j === i));
    place();
  }

  const plainItems = SAMPLE.map((s, i) => h('button', { type: 'button', class: 'lp-item', 'aria-pressed': 'false', onclick: () => select(i, true) },
    h('span', { class: 'lp-itemhead' }, h('strong', {}, s.name), h('span', { class: 'lp-val' }, s.val + ' ' + s.unit), h('span', { class: 'chip ' + s.flag }, FLAG_TEXT[s.flag])),
    h('span', { class: 'lp-plain' }, s.plain)));
  const docRows = SAMPLE.map((s, i) => h('tr', { class: 'clickable', ...press(() => select(i, true)) },
    h('td', {}, s.name), h('td', { class: 'num' }, s.val), h('td', {}, s.unit), h('td', {}, s.range), h('td', {}, h('span', { class: 'chip ' + s.flag }, FLAG_TEXT[s.flag])), h('td', {}, 'p. 1')));
  const plainList = h('div', { id: 'lp-plain', role: 'tabpanel' }, plainItems);
  const docTable = h('div', { class: 'lp-doc', id: 'lp-doc', role: 'tabpanel', hidden: true },
    h('table', {}, h('thead', {}, h('tr', {}, ['Test', 'Value', 'Unit', 'Lab range', 'Flag', 'Page'].map(t => h('th', {}, t)))), h('tbody', {}, docRows)));
  const tabs = [['plain', 'In plain words'], ['doc', 'Doctor table']].map(([k, label]) => h('button', { type: 'button', role: 'tab', 'aria-selected': k === 'plain' ? 'true' : 'false', 'aria-controls': 'lp-' + k, onclick: () => setView(k) }, label));
  function setView(k) {
    stop();
    tabs.forEach((t, j) => t.setAttribute('aria-selected', String((j === 0) === (k === 'plain'))));
    plainList.hidden = k !== 'plain';
    docTable.hidden = k === 'plain';
  }

  const wrap = h('section', { class: 'lp-demo', 'aria-label': 'Example of a checked report' },
    h('figure', { class: 'lp-fig' }, paper, h('figcaption', {}, 'A made-up sample report. Nothing on it is real.')),
    h('div', {}, h('div', { class: 'lp-tabs', role: 'tablist' }, tabs), plainList, docTable,
      h('p', { class: 'lp-note' }, 'Click a result and the box moves to where it was read. Both views use the same confirmed values. The wording is an example.')));
  wrap.addEventListener('pointerdown', stop);
  wrap.addEventListener('focusin', stop);
  if (window.ResizeObserver) new ResizeObserver(place).observe(paper);
  if (document.fonts && document.fonts.ready) document.fonts.ready.then(place);

  if (auto) {
    const order = [0, 1, 2, 0];
    let n = 0;
    const step = () => { if (!auto || !paper.isConnected) return; select(order[n], false); n++; if (n < order.length) timer = setTimeout(step, 2600); };
    timer = setTimeout(step, 800);
  } else {
    select(0, false);
  }
  return wrap;
}

function proofRow(claim, ...detail) { return h('div', { class: 'lp-proof' }, h('h3', {}, claim), h('div', {}, detail)); }

function pageHome() {
  const email = h('input', { type: 'email', id: 'em', autocomplete: 'email', required: true });
  const pw = h('input', { type: 'password', id: 'pw', autocomplete: 'new-password', required: true, minlength: 10 });
  const agree = h('input', { type: 'checkbox', id: 'ag' });
  const out = h('div');
  const closed = cfg.signups_open === false;
  let mode = 'signup';
  const title = h('h3', {}, 'Create your account');
  const submit = h('button', { type: 'submit' }, 'Create account');
  const agreeRow = h('div', { class: 'lp-agree' }, agree, h('label', { for: 'ag' }, 'I am 18 or older and I agree to the ', h('a', { href: '#/privacy' }, 'privacy notice and terms'), '.'));
  const toggle = h('button', { type: 'button', class: 'ghost', onclick: () => setMode(mode === 'signup' ? 'login' : 'signup') }, 'I already have an account');
  function setMode(m) {
    mode = m;
    title.textContent = mode === 'signup' ? 'Create your account' : 'Sign in';
    submit.textContent = mode === 'signup' ? 'Create account' : 'Sign in';
    toggle.textContent = mode === 'signup' ? 'I already have an account' : 'Create a new account';
    agreeRow.style.display = mode === 'signup' ? '' : 'none';
    pw.autocomplete = mode === 'signup' ? 'new-password' : 'current-password';
  }
  const form = h('form', { onsubmit: async (ev) => {
    ev.preventDefault(); out.replaceChildren(); submit.disabled = true;
    try {
      await api('POST', mode === 'signup' ? '/api/signup' : '/api/login', { email: email.value.trim(), password: pw.value, agree: agree.checked });
      signedIn = true; renderNav(); location.hash = '#/reports'; route();
    } catch (e) { out.append(msg('err', e.message)); }
    submit.disabled = false;
  } }, title, h('label', { for: 'em' }, 'Email'), email, h('label', { for: 'pw' }, 'Password (at least 10 characters)'), pw, agreeRow, h('div', { class: 'row lp-actions' }, submit, toggle), out);
  const formBox = h('div', { class: 'lp-form' }, form);
  const goForm = (m) => {
    setMode(m);
    formBox.scrollIntoView({ behavior: prefersReducedMotion() ? 'auto' : 'smooth', block: 'center' });
    email.focus({ preventScroll: true });
  };

  const acc = h('p', { class: 'small' }, h('a', { href: '#/accuracy' }, 'See the test reports'));
  fetch('/accuracy.json').then(r => r.json()).then(sb => {
    if (!sb || !sb.total) return;
    setKids(acc, sb.total.all_right + ' of ' + sb.total.expected + ' values were read fully right on our invented test reports. Real reports will do worse, and photos and scans are not in the test yet. ', h('a', { href: '#/accuracy' }, 'See every test report'));
  }).catch(() => {});

  setKids($app,
    h('section', { class: 'lp-hero' },
      h('h1', {}, 'A blood report you can check.'),
      h('p', {}, 'Biomarkly reads your lab report, then shows where every number came from on the page. Check each one yourself before anything is explained.'),
      h('div', { class: 'lp-cta' },
        closed ? null : h('button', { type: 'button', onclick: () => goForm('signup') }, 'Create account'),
        h('button', { type: 'button', class: closed ? '' : 'ghost', onclick: () => goForm('login') }, 'Sign in')),
      h('p', { class: 'lp-fine' }, 'Not a medical device. No disease prediction.')),
    reportDemo(),
    h('section', { class: 'lp-proofs' },
      h('h2', {}, 'What you can check'),
      h('div', { class: 'lp-proofs-list' },
        proofRow('Every value is tied to its place on the page.', h('p', {}, 'Click a number and a box lights up where it was read. If the box is in the wrong place, the number is probably wrong. Fix it before you go on.')),
        proofRow('The range comes from your lab.', h('p', {}, 'Biomarkly copies the range printed beside each result. If your report prints none, it says so and does not guess.')),
        proofRow('The accuracy test is public.', h('p', {}, 'The test reports are invented, with the right answers written down, so anyone can run the test again.'), acc),
        proofRow('You confirm before anything is explained.', h('p', {}, 'Readings can be wrong. Nothing is explained until you have checked every value and confirmed it.')))),
    h('section', { class: 'lp-try' },
      h('div', {},
        h('h2', {}, 'Try it on your own report'),
        h('ol', { class: 'lp-steps' },
          h('li', {}, cfg.ocr ? 'Upload your report as a PDF, photo or scan.' : 'Upload your report as a PDF.'),
          h('li', {}, 'Check each value against its highlight and fix any that are wrong.'),
          h('li', {}, 'Confirm. Then read the plain-words view or the doctor table.')),
        h('p', { class: 'small' }, 'Reports are deleted after ' + (cfg.retention_days || 7) + ' days unless you choose to keep them. Not medical advice.')),
      h('div', {}, closed ? msg('warn', 'New sign-ups are paused for now. You can still sign in if you have an account.') : null, formBox)));
  if (closed) setMode('login');
}

// ---------------- reports list and upload

async function pageReports() {
  setKids($app, h('p', {}, 'Loading...'));
  let list = [];
  try { list = await api('GET', '/api/reports'); } catch (e) { setKids($app, msg('err', e.message)); return; }
  const out = h('div');
  const file = h('input', { type: 'file', accept: 'application/pdf,image/png,image/jpeg', id: 'f' });
  const btn = h('button', { type: 'button', onclick: async () => {
    out.replaceChildren();
    if (!file.files[0]) { out.append(msg('err', 'Please choose a file first.')); return; }
    const fd = new FormData(); fd.append('file', file.files[0]);
    btn.disabled = true; out.append(msg('info', 'Uploading...'));
    try { const r = await api('POST', '/api/reports', fd, true); location.hash = '#/r/' + r.id; }
    catch (e) { setKids(out, msg('err', e.message)); btn.disabled = false; }
  } }, 'Upload and read');
  const rows = list.map(r => h('tr', { class: 'clickable', ...press(() => { location.hash = '#/r/' + r.id; }) },
    h('td', {}, r.file_name || 'report'), h('td', {}, statusText(r.status)), h('td', {}, new Date(r.created_at).toLocaleString()), h('td', {}, r.keep ? 'kept' : 'auto-deletes in ' + daysLeft(r) + ' d')));
  setKids($app, h('h1', {}, 'My reports'),
    cfg.uploads_open === false ? msg('warn', 'Uploads are paused for now.') : null,
    h('div', { class: 'card' }, h('div', { class: 'drop' }, h('p', {}, 'Choose a blood report (PDF, PNG or JPG, up to ' + cfg.max_file_mb + ' MB, up to ' + cfg.max_pages + ' pages).'), file, h('p', {}, btn), h('p', { class: 'small' }, 'Photos and scans need OCR' + (cfg.ocr ? '.' : ', which is not switched on in this server yet. PDFs with their own text work now.'))), out),
    list.length ? h('div', { class: 'card' }, h('table', {}, h('thead', {}, h('tr', {}, h('th', {}, 'File'), h('th', {}, 'Status'), h('th', {}, 'Uploaded'), h('th', {}, 'Retention'))), h('tbody', {}, rows))) : h('p', { class: 'small' }, 'No reports yet.'),
    h('div', { class: 'card' }, h('h3', {}, 'Delete everything'), h('p', { class: 'small' }, 'Deletes your account, every report, file and value. This cannot be undone.'),
      h('button', { class: 'danger', onclick: async () => { if (!confirm('Delete your account and all reports?')) return; await api('DELETE', '/api/me').catch(() => {}); signedIn = false; renderNav(); location.hash = '#/'; route(); } }, 'Delete my account and data')));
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
  const prev = h('button', { class: 'ghost', type: 'button', onclick: () => { if (page > 1) { page--; draw(); } } }, 'Previous page');
  const next = h('button', { class: 'ghost', type: 'button', onclick: () => { if (page < report.pages) { page++; draw(); } } }, 'Next page');
  const root = h('div', { class: 'viewer' }, h('div', { class: 'row' }, prev, next, label), wrap);
  async function draw() {
    label.textContent = 'Page ' + page + ' of ' + report.pages;
    wrap.replaceChildren(h('span', { class: 'small' }, 'Loading page...'));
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
    setKids($app, h('h1', {}, rep.file_name || 'Report'), h('p', {}, h('span', { class: 'spinner' }), 'Reading your report. This usually takes a few seconds.'));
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
  const confirmBtn = h('button', { type: 'button' }, 'Confirm all values');
  const counter = h('p', { class: 'small' });
  function refresh() {
    const n = needCount();
    counter.textContent = n ? n + ' value(s) still need your check (orange).' : 'All values checked. You can confirm.';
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
        h('div', { class: 'obs-head' }, h('strong', {}, ob.matched ? ob.display_name : ob.raw_name), h('span', {}, h('span', { class: 'chip ' + ob.flag }, ({ normal: 'in range', high: 'above range', low: 'below range', unknown: 'not checked' })[ob.flag]), ' ', h('span', { class: 'chip src' }, ob.source))),
        h('div', {}, h('span', { class: 'stat' }, (ob.comparator || '') + ob.value + ' ' + ob.unit), h('span', { class: 'small' }, '   lab range: ' + fmtRange(ob))),
        ob.raw_name !== ob.display_name && ob.matched ? h('div', { class: 'small' }, 'Printed as: ' + ob.raw_name) : null,
        !ob.matched ? msg('warn', 'Biomarkly does not know this test name. It will be shown but not explained. You can fix the name or delete the row.') : null,
        (ob.checks || []).filter(c => !c.ok).map(c => msg('warn', 'Check failed: ' + c.name + ' (' + c.detail + '). This may be a misread.')),
        (ob.notes || []).map(n => h('div', { class: 'small' }, n)),
        h('div', { class: 'row mt' },
          h('button', { type: 'button', class: need ? '' : 'ghost', onclick: (ev) => { ev.stopPropagation(); reviewed.add(o.id); el.className = 'obs done'; refresh(); } }, 'Looks right'),
          h('button', { type: 'button', class: 'ghost', onclick: (ev) => { ev.stopPropagation(); edit(); } }, 'Fix'),
          h('button', { type: 'button', class: 'ghost', onclick: async (ev) => { ev.stopPropagation(); await api('DELETE', '/api/reports/' + rep.id + '/observations/' + o.id).catch(() => {}); obs.splice(obs.indexOf(o), 1); el.remove(); refresh(); } }, 'Remove')));
    }
    function edit() {
      const n = h('input', { value: ob.raw_name }), v = h('input', { value: ob.printed_value }), u = h('input', { value: ob.printed_unit }), r = h('input', { value: ob.range_raw });
      const err = h('div');
      setKids(body, h('div', { class: 'edit-fields' }, h('div', {}, h('label', {}, 'Test name'), n), h('div', {}, h('label', {}, 'Value'), v), h('div', {}, h('label', {}, 'Unit'), u), h('div', {}, h('label', {}, "Lab's range"), r)),
        err, h('div', { class: 'row mt' },
          h('button', { type: 'button', onclick: async (ev) => { ev.stopPropagation(); try { const res = await api('PATCH', '/api/reports/' + rep.id + '/observations/' + o.id, { name: n.value, value: v.value, unit: u.value, range: r.value }); Object.assign(o, { obs: res.obs, state: 'edited', needs_review: false }); Object.assign(ob, res.obs); reviewed.add(o.id); el.className = 'obs done'; view(); refresh(); } catch (e) { err.replaceChildren(msg('err', e.message)); } } }, 'Save'),
          h('button', { type: 'button', class: 'ghost', onclick: (ev) => { ev.stopPropagation(); view(); } }, 'Cancel')));
    }
    const pick = () => { document.querySelectorAll('.obs.sel').forEach(x => x.classList.remove('sel')); el.classList.add('sel'); viewer.show(ob.box); };
    el.setAttribute('tabindex', '0');
    el.addEventListener('click', pick);
    el.addEventListener('keydown', (e) => { if (e.target === el && (e.key === 'Enter' || e.key === ' ')) { e.preventDefault(); pick(); } });
    view(); el.append(body); return el;
  }
  obs.forEach(o => list.append(card(o)));
  // add a value by hand
  const an = h('input', { placeholder: 'Test name, e.g. Hemoglobin' }), av = h('input', { placeholder: 'Value, e.g. 13.4' }), au = h('input', { placeholder: 'Unit' }), ar = h('input', { placeholder: 'Range printed, e.g. 13 - 17' }), aerr = h('div');
  const add = h('div', { class: 'card' }, h('h3', {}, 'Add a value by hand'), h('div', { class: 'edit-fields' }, an, av, au, ar), aerr,
    h('p', {}, h('button', { type: 'button', class: 'ghost', onclick: async () => { aerr.replaceChildren(); try { const res = await api('POST', '/api/reports/' + rep.id + '/observations', { name: an.value, value: av.value, unit: au.value, range: ar.value }); const o = { id: res.id, state: 'edited', obs: res.obs, needs_review: false }; obs.push(o); list.append(card(o)); an.value = av.value = au.value = ar.value = ''; refresh(); } catch (e) { aerr.replaceChildren(msg('err', e.message)); } } }, 'Add')));
  setKids($app, h('h1', {}, 'Check your values'),
    h('p', {}, 'Please compare each value with your report. Click a value to see where it was read from. Orange values need a check. Nothing is explained until you confirm.'),
    rep.status_detail ? msg('warn', rep.status_detail) : null,
    h('div', { class: 'review' }, viewer, h('div', {}, counter, list, obs.length ? null : msg('warn', 'No values were found. You can add values by hand below.'), add, out, h('div', { class: 'row' }, confirmBtn, h('button', { class: 'ghost', onclick: () => delReport(rep.id) }, 'Delete this report')))));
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
  setKids($app, h('h1', {}, 'Your results'),
    h('p', { class: 'small' }, 'Made only from the ' + res.medical.counts.Total + ' values you confirmed (set ' + res.medical.confirmed_set + ').'),
    h('div', { class: 'tabs' }, tp, tm),
    grid,
    h('div', { class: 'card' }, h('div', { class: 'row' },
      h('a', { class: 'btn ghost', href: '/api/reports/' + rep.id + '/export.csv' }, 'Download CSV'),
      h('a', { class: 'btn ghost', href: '/api/reports/' + rep.id + '/export.fhir.json' }, 'Download FHIR'),
      h('button', { class: 'ghost', onclick: () => { api('POST', '/api/reports/' + rep.id + '/keep', { keep: !rep.keep }).then(() => pageReport(rep.id)); } }, rep.keep ? 'Stop keeping (auto-delete)' : 'Keep this report beyond ' + (cfg.retention_days || 7) + ' days'),
      h('button', { class: 'danger', onclick: () => delReport(rep.id) }, 'Delete this report'))));
}

function patient(p, viewer) {
  return h('div', {}, h('div', { class: 'card' }, h('p', {}, p.summary)),
    (p.urgent || []).map(u => h('div', { class: 'urgent', role: 'alert' }, u)),
    p.panels.map(pan => h('div', {}, h('h2', {}, pan.title), pan.items.map(it => h('div', { class: 'item', role: 'button', ...press(() => viewer.show(it.box)) },
      h('div', { class: 'obs-head' }, h('strong', {}, it.name), h('span', { class: 'chip ' + it.status }, it.status_label)),
      h('div', {}, h('span', { class: 'stat' }, it.value), h('span', { class: 'small' }, it.range ? '   range: ' + it.range : '')),
      it.range_note ? h('div', { class: 'small' }, it.range_note) : null,
      h('div', { class: 'small' }, it.what), it.note ? h('p', {}, it.note) : null,
      it.box && it.box.x1 > it.box.x0 ? h('div', { class: 'small' }, 'Click to see it on your report.') : null)))),
    h('div', { class: 'card' }, h('h3', {}, 'Questions you can ask your doctor'), h('ul', {}, p.Questions ? p.Questions.map(q => h('li', {}, q)) : (p.questions || []).map(q => h('li', {}, q)))),
    h('p', { class: 'small' }, p.disclaimer));
}

function medical(m, viewer) {
  return h('div', {}, h('div', { class: 'card' }, h('p', {}, m.counts.Total + ' values: ' + m.counts.Normal + ' in range, ' + m.counts.High + ' high, ' + m.counts.Low + ' low, ' + m.counts.Unchecked + ' not checked.')),
    m.panels.map(pan => h('div', {}, h('h3', {}, pan.title), h('div', { class: 'scroll-x' }, h('table', {}, h('thead', {}, h('tr', {}, ['Test', 'Value', 'Range used', 'Range source', 'Flag', 'Lab flag', 'Page', 'Read by', 'Checks'].map(t => h('th', {}, t)))),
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
  const pc = (a, b) => b ? a + ' of ' + b : '-';
  setKids($app, h('h1', {}, 'Accuracy test'),
    h('p', {}, 'The test set is public: synthetic reports (invented values, no real person) with the right answers written down. Anyone can re-run the test.'),
    msg('warn', sb.note),
    h('div', { class: 'card' }, h('p', { class: 'stat' }, pc(t.all_right, t.expected) + ' values fully right'), h('p', { class: 'small' }, 'Fully right means: right test, value, unit, range, flag and a box on the right page. Extra rows (read but not on the report): ' + t.extra_rows + '. Generated ' + sb.generated + '.')),
    h('div', { class: 'card' }, h('table', { class: 'score' }, h('thead', {}, h('tr', {}, ['Report', 'Path', 'Expected', 'Found', 'Fully right', 'Extra'].map(x => h('th', {}, x)))),
      h('tbody', {}, sb.reports.map(r => h('tr', {}, h('td', {}, r.id), h('td', {}, r.path), h('td', {}, r.score.expected), h('td', {}, r.score.found), h('td', {}, r.score.all_right), h('td', {}, r.score.extra_rows)))))),
    h('div', { class: 'card' }, h('h3', {}, 'Earlier version (not a like-for-like comparison)'), Object.entries(sb.baseline || {}).map(([k, v]) => h('p', {}, k + ': ' + v)),
      h('p', { class: 'small' }, 'Not covered yet: phone photos and scans (OCR path), reports in other languages, text results such as "Negative". Real reports will do worse than this synthetic set until the set grows. We publish the misses, not only the wins.')));
}

function pagePrivacy() {
  setKids($app, h('h1', {}, 'Privacy notice and terms'),
    h('div', { class: 'card' },
      h('h3', {}, 'What Biomarkly is'), h('p', {}, 'A tool that reads the numbers on a blood report and explains them in general terms. It is not a medical device, gives no diagnosis, and does not predict disease. Always talk to a doctor about your results. If you feel unwell, do not wait for this tool.'),
      h('h3', {}, 'What we keep'), h('p', {}, 'Your email, a password hash, the file you upload, and the values read from it. Nothing else. We use no advertising or analytics trackers. Our logs do not contain your values.'),
      h('h3', {}, 'Who can see it'), h('p', {}, 'Only your account. No person at Biomarkly reads your reports; there is no admin viewer. Files are processed on Microsoft Azure. If you upload a photo or scan, the file is sent to Azure Document Intelligence to read the text, inside the same Azure account.'),
      h('h3', {}, 'How long'), h('p', {}, 'Reports and files are deleted automatically after ' + (cfg.retention_days || 7) + ' days unless you choose to keep one. You can delete a report, or your whole account, at any time. Deletion removes the file and all values.'),
      h('h3', {}, 'Limits'), h('p', {}, 'This is an early version. Readings can be wrong, which is why you confirm every value before anything is explained. Daily limits apply to keep the service available for everyone.'),
      h('h3', {}, 'Adults only'), h('p', {}, 'You must be 18 or older. Please do not upload reports of other people without their permission.'),
      h('p', { class: 'small' }, 'This notice is a plain summary written for an early test. It has not been reviewed by a lawyer.')));
}

boot();
