// Biomarkly motion. One small liquid engine, no libraries.
// Everything here is drawn by one shared animation loop that sleeps when nothing moves, when it is off screen, and when the tab is hidden.
// People who ask their device for less motion get the final state at once.
export const still = () => !!(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches);
export const clamp = (x, a = 0, b = 1) => Math.max(a, Math.min(b, x));
export const ease = (t) => t < 0.5 ? 2 * t * t : 1 - 2 * (1 - t) * (1 - t);
const BLOOD = '#b3122f', LID = '#d23a52';

// ---------------- the loop

const live = new Set();
let raf = 0, last = 0;
let scrollTill = 0, scrollBy = 0; // while the page scrolls, liquids that are only rippling hold still: drawing and scrolling together is what makes a page stutter
function frame(t) {
  raf = 0;
  const dt = clamp((t - last) / 1000, 0.001, 0.034); last = t;
  if (t < scrollTill) { for (const a of live) if (!(a.calm && a.calm()) && !a.step(dt)) live.delete(a); raf = requestAnimationFrame(frame); return; }
  if (scrollBy) { const d = scrollBy; scrollBy = 0; for (const o of onScreen) if (o.stir) { o.stir(d); live.add(o); } } // the page has stopped, so the blood sloshes on
  for (const a of live) if (!a.step(dt)) live.delete(a);
  if (live.size) raf = requestAnimationFrame(frame);
}
function wake(a) { live.add(a); if (!raf) { last = performance.now(); raf = requestAnimationFrame(frame); } }

// Everything with a canvas is told when it changes size and when it is on screen.
const onScreen = new Set();
const sizes = new ResizeObserver(es => es.forEach(e => { const o = e.target._m; if (!o) return; if (!e.target.isConnected) { sizes.unobserve(e.target); return; } o.size(); o.draw(); }));
const seen = new IntersectionObserver(es => es.forEach(e => {
  const o = e.target._m; if (!o) return;
  if (!e.target.isConnected) { seen.unobserve(e.target); onScreen.delete(o); return; }
  o.visible = e.isIntersecting;
  if (o.visible) { onScreen.add(o); if (o.shown) o.shown(); wake(o); } else onScreen.delete(o);
}), { rootMargin: '40px' });
function mount(cv, o) { cv._m = o; o.cv = cv; o.ctx = cv.getContext('2d'); cv.setAttribute('aria-hidden', 'true'); sizes.observe(cv); seen.observe(cv); }
function fit(o) {
  o.w = o.cv.clientWidth; o.h = o.cv.clientHeight;
  const r = Math.min(o.w > 500 ? 1 : 1.5, window.devicePixelRatio || 1); // the wide ones have only soft edges, so they need fewer dots
  const W = Math.round(o.w * r), H = Math.round(o.h * r);
  if (o.cv.width !== W || o.cv.height !== H) { o.cv.width = W; o.cv.height = H; }
  o.ctx.setTransform(r, 0, 0, r, 0, 0);
}

// Scrolling stirs whatever is on screen.
let lastY = window.scrollY;
const scrubs = new Set();
window.addEventListener('scroll', () => {
  const dy = window.scrollY - lastY; lastY = window.scrollY;
  for (const s of scrubs) { if (s.el.isConnected) wake(s); else scrubs.delete(s); }
  if (still() || Math.abs(dy) > 900) return;
  scrollTill = performance.now() + 90; scrollBy = Math.abs(dy) > 12 || !scrollBy ? clamp(dy, -60, 60) : scrollBy;
  if (!raf) { last = performance.now(); raf = requestAnimationFrame(frame); }
}, { passive: true });
window.addEventListener('resize', () => { for (const s of scrubs) wake(s); });

// ---------------- a liquid surface: a row of columns, each pulled level and pulled along by its neighbours

class Surface {
  constructor(n, k, c, d, max) { this.n = n; this.k = k; this.c = c; this.d = d; this.max = max; this.y = new Float32Array(n); this.v = new Float32Array(n); this.a = new Float32Array(n); }
  kick(u, speed, width = 0.16) { for (let i = 0; i < this.n; i++) { const q = (i / (this.n - 1) - u) / width; this.v[i] += speed * Math.exp(-q * q); } }
  step(dt, slope, keepMean) {
    const { n, y, v, a, k, c, max } = this, sub = Math.max(1, Math.ceil(dt * 120)), s = dt / sub, f = Math.exp(-this.d * s);
    let e = 0;
    for (let q = 0; q < sub; q++) {
      let mean = 0; e = 0;
      for (let i = 0; i < n; i++) { const eq = slope * (i / (n - 1) - 0.5); a[i] = -k * (y[i] - eq) + c * (y[i ? i - 1 : 0] + y[i < n - 1 ? i + 1 : i] - 2 * y[i]) + 16 * (v[i ? i - 1 : 0] + v[i < n - 1 ? i + 1 : i] - 2 * v[i]); }
      for (let i = 0; i < n; i++) { v[i] = (v[i] + a[i] * s) * f; y[i] = clamp(y[i] + v[i] * s, -max, max); mean += y[i]; }
      mean = keepMean ? 0 : mean / n;
      for (let i = 0; i < n; i++) { y[i] -= mean; e = Math.max(e, Math.abs(y[i] - slope * (i / (n - 1) - 0.5)), Math.abs(v[i]) * 0.06); }
    }
    return e;
  }
  flat() { this.y.fill(0); this.v.fill(0); }
  at(u) { const x = clamp(u) * (this.n - 1), i = Math.min(this.n - 2, Math.floor(x)); return this.y[i] + (this.y[i + 1] - this.y[i]) * (x - i); }
}

// ---------------- blood in one tube

// real = a value from someone's own report: the level never overshoots and the surface barely moves, so it cannot suggest a wrong value.
class Liquid {
  constructor(level, real) {
    this.real = real; this.lv = level; this.to = level; this.vl = 0; this.mode = 'rest';
    this.s = new Surface(14, 60, 900, real ? 3.4 : 1.8, real ? 2.5 : 26);
    this.ang = 0; this.va = 0; this.bits = []; this.fall = 1; this.queue = null; this.clock = 0;
    mount(document.createElement('canvas'), this); this.cv.className = 'blood';
  }
  calm() { return this.mode === 'rest' && this.fall >= 1 && Math.abs(this.to - this.lv) < 0.3; }
  get tube() { return this.cv.closest('.tube'); }
  size() { fit(this); if (!this.real) this.s.max = Math.min(26, this.w * 0.2); }
  shown() { if (this.queue) { const q = this.queue; this.queue = null; setTimeout(() => { if (this.cv.isConnected && this.mode === 'wait') this.begin(q); }, q.delay); } }
  // pour starts empty and fills from a stream once the tube is first on screen
  pour(level, delay, secs, done) {
    if (still()) { this.lv = this.to = level; this.draw(); if (done) done(); return; }
    this.lv = 0; this.to = level; this.mode = 'wait'; this.queue = { delay, secs, done };
    if (this.tube) this.tube.classList.add('open');
    if (this.visible) this.shown();
  }
  begin(q) {
    const t = this.tube; if (t) t.classList.add('open', 'pouring');
    setTimeout(() => { if (this.mode !== 'wait') return; this.mode = 'pour'; this.rate = this.to / q.secs; this.done = q.done; this.fall = 0; wake(this); }, 130);
  }
  endPour() {
    const t = this.tube, d = this.done; this.done = null; this.mode = 'rest';
    if (t) { t.classList.remove('pouring'); setTimeout(() => t.classList.remove('open'), 160); }
    if (d) d();
  }
  set(level) {
    if (still()) { this.lv = this.to = level; this.draw(); return; }
    if (this.mode !== 'rest') { this.queue = null; this.done = null; this.endPour(); }
    this.to = level; wake(this);
  }
  drop() { if (still() || !this.w) return; this.bits.push({ x: this.w / 2, y: -12, vx: 0, vy: 160, r: Math.max(2.5, this.w * 0.05), hit: true }); wake(this); }
  knock(vx) { if (still() || this.real) { this.stir(vx); return; } this.va = clamp(this.va + vx * 0.0011, -1.3, 1.3); this.s.kick(vx > 0 ? 0.9 : 0.1, -Math.min(260, Math.abs(vx) * 0.35), 0.3); wake(this); }
  stir(d) { const p = clamp(d, -60, 60); this.s.kick(d > 0 ? 0.08 : 0.92, p * (this.real ? 0.5 : 1 + this.w * 0.026), 0.35); }
  step(dt) {
    if (!this.cv.isConnected) return false;
    if (!this.visible && this.mode !== 'pour') { this.lv = this.to; this.vl = 0; this.bits.length = 0; this.s.flat(); if (this.mode === 'wait') this.lv = 0; this.draw(); return false; }
    if (this.mode === 'pour') {
      this.lv = Math.min(this.to, this.lv + this.rate * dt); this.clock += dt;
      this.s.kick(0.5 + 0.06 * Math.sin(this.clock * 31), (this.real ? 30 : 190) * dt * 22 * (0.6 + 0.4 * Math.sin(this.clock * 47)) * 0.35, 0.13);
      if (!this.real && this.bits.length < 9 && Math.random() < dt * 26) this.bits.push({ x: this.w / 2, y: this.top() - 3, vx: (Math.random() - 0.5) * 190, vy: -90 - Math.random() * 150, r: 1.5 + Math.random() * 2.2 });
      if (this.lv >= this.to) this.endPour();
    } else if (this.mode === 'rest') {
      const k = 26, d = this.real ? 10.4 : 5.2;
      this.vl += (k * (this.to - this.lv) - d * this.vl) * dt; this.lv += this.vl * dt;
      if (this.fall < 1) this.fall = Math.min(1, this.fall + dt * 4.5);
    }
    this.va += (-150 * this.ang - 5.2 * this.va) * dt; this.ang += this.va * dt;
    const e = this.s.step(dt, -Math.tan(this.ang) * this.w * 1.5);
    for (let i = this.bits.length - 1; i >= 0; i--) {
      const b = this.bits[i]; b.vy += 1500 * dt; b.x += b.vx * dt; b.y += b.vy * dt;
      if (b.x < 3 || b.x > this.w - 3) b.vx *= -0.5;
      if (b.vy > 0 && b.y > this.top() + this.s.at(b.x / this.w)) { this.s.kick(b.x / this.w, b.hit ? (this.real ? 60 : 330) : b.r * 14, 0.13); this.bits.splice(i, 1); }
    }
    this.draw();
    const busy = this.mode === 'pour' || this.fall < 1 || Math.abs(this.to - this.lv) > 0.04 || Math.abs(this.vl) > 0.1 || e > 0.12 || Math.abs(this.ang) > 0.0006 || Math.abs(this.va) > 0.004 || this.bits.length;
    if (busy) return true;
    this.lv = this.to; this.vl = this.ang = this.va = 0; this.s.flat(); this.draw(); return false;
  }
  top() { return this.h * (1 - this.lv / 100); }
  draw() {
    const { ctx, w, h } = this; if (!w || !h) return;
    ctx.clearRect(0, 0, w, h);
    const t = this.real ? null : this.tube, tilt = this.ang ? 'rotate(' + this.ang.toFixed(4) + 'rad)' : ''; if (t && this.tilt !== tilt) t.style.transform = this.tilt = tilt;
    const y0 = this.top(), e = Math.max(2.5, Math.min(7, w * 0.06)), m = 26, sw = Math.max(3, w * 0.06);
    ctx.fillStyle = BLOOD;
    if (this.mode === 'pour' || this.fall < 1) { const from = this.mode === 'pour' ? 0 : this.fall * this.fall * y0, wob = Math.sin(this.clock * 23) * 0.8; ctx.fillRect(w / 2 - sw / 2 + wob, from, sw, Math.max(0, y0 - from + 4)); }
    if (this.lv > 0.2) {
      const X = [], T = [], B = [];
      for (let i = 0; i <= m; i++) { const th = Math.PI * i / m, u = (1 - Math.cos(th)) / 2, y = y0 + this.s.at(u); X.push(u * w); T.push(y - e * Math.sin(th)); B.push(y + e * Math.sin(th)); }
      ctx.beginPath(); ctx.moveTo(0, h); for (let i = 0; i <= m; i++) ctx.lineTo(X[i], B[i]); ctx.lineTo(w, h); ctx.closePath(); ctx.fill();
      ctx.fillStyle = LID; ctx.beginPath(); ctx.moveTo(X[0], T[0]); for (let i = 1; i <= m; i++) ctx.lineTo(X[i], T[i]); for (let i = m; i >= 0; i--) ctx.lineTo(X[i], B[i]); ctx.closePath(); ctx.fill();
      ctx.fillStyle = BLOOD;
    }
    for (const b of this.bits) { ctx.beginPath(); ctx.arc(b.x, b.y, b.r, 0, 7); ctx.fill(); }
  }
}
// Slide is the same liquid for the pinned scroll scene. It is made of ready shapes that only move, never repaint,
// because repainting inside a pinned section while it scrolls makes the page stutter.
class Slide {
  constructor() {
    this.lv = this.to = 0; this.vl = 0; this.amp = 0; this.ph = Math.random() * 60; this.cv = document.createElement('span'); this.cv.className = 'blood slide';
    this.crest = document.createElement('i'); this.body = document.createElement('b'); this.cv.append(this.crest, this.body);
    this.cv._m = this; this.cv.setAttribute('aria-hidden', 'true'); sizes.observe(this.cv); seen.observe(this.cv);
  }
  size() { this.h = this.cv.clientHeight; }
  calm() { return Math.abs(this.to - this.lv) < 0.3; }
  set(level) { this.to = level; if (still()) { this.lv = level; this.draw(); } else wake(this); }
  drop() { this.amp = 1; if (!still()) wake(this); }
  knock(vx) { this.amp = Math.min(1, this.amp + Math.abs(vx) / 900); if (!still()) wake(this); }
  stir(d) { this.amp = Math.max(this.amp, Math.min(1, Math.abs(d) / 45)); }
  step(dt) {
    if (!this.cv.isConnected) return false;
    if (!this.visible) { this.lv = this.to; this.vl = this.amp = 0; this.draw(); return false; }
    this.vl += (60 * (this.to - this.lv) - 11 * this.vl) * dt; this.lv += this.vl * dt;
    this.amp = Math.max(this.amp * Math.exp(-1.9 * dt), Math.min(1, Math.abs(this.vl) / 60)); this.ph += dt * (40 + 90 * this.amp);
    const busy = Math.abs(this.to - this.lv) > 0.05 || Math.abs(this.vl) > 0.2 || this.amp > 0.03;
    if (!busy) { this.lv = this.to; this.vl = this.amp = 0; }
    this.draw(); return busy;
  }
  draw() {
    if (!this.h) return; const y = this.lv < 0.2 ? this.h + 30 : this.h * (1 - this.lv / 100);
    put(this.body, 'transform', 'translate3d(0,' + y.toFixed(1) + 'px,0)');
    put(this.crest, 'transform', 'translate3d(' + (-(this.ph % 60)).toFixed(1) + 'px,' + y.toFixed(1) + 'px,0) scaleY(' + this.amp.toFixed(2) + ')');
  }
}
export function slideBlood() { return new Slide().cv; }
export function blood(level, real) { return new Liquid(level, real).cv; }
const inTube = (el) => el.querySelector('.blood')._m;
export const setLevel = (el, lv) => inTube(el).set(lv);
export const pour = (el, lv, delay, secs, done) => inTube(el).pour(lv, delay, secs, done);
export const drip = (el) => inTube(el).drop();
export const knock = (el, vx) => inTube(el).knock(vx);

// Moving the pointer across a rack knocks the tubes it passes.
export function stirRack(rack) {
  let px = null, pt = 0;
  rack.addEventListener('pointermove', (e) => {
    const t = performance.now(), el = e.target.closest && e.target.closest('.tube');
    if (px != null && el && t - pt < 90 && t > pt) { const v = (e.clientX - px) / (t - pt) * 1000; if (Math.abs(v) > 60) knock(el, clamp(v, -900, 900) * 0.32); }
    px = e.clientX; pt = t;
  }, { passive: true });
  rack.addEventListener('pointerleave', () => { px = null; });
}

// ---------------- the spill down the outside of an overfull tube

const RUNS = [[0.04, 0.93, 1, 9], [0.2, 0.34, 1.5, 7], [0.36, 0.2, 1.2, 6], [0.63, 0.27, 1.35, 7], [0.8, 0.17, 1, 6], [0.97, 0.62, 1.15, 9]];
class Spill {
  constructor() { this.head = RUNS.map(() => 0); this.tail = RUNS.map(() => 0); this.film = 0; this.pool = 0; this.on = false; mount(document.createElement('canvas'), this); this.cv.className = 'spill'; }
  size() { fit(this); }
  flow(on) {
    this.on = on;
    if (on) this.tail.fill(0);
    if (still()) { this.head.fill(on ? 1 : 0); this.tail.fill(on ? 0 : 1); this.film = this.pool = on ? 1 : 0; this.draw(); return; }
    wake(this);
  }
  step(dt) {
    if (!this.cv.isConnected) return false;
    let busy = false;
    const go = (v, to, r) => { const n = v + (to - v) * (1 - Math.exp(-r * dt)); if (Math.abs(to - n) > 0.004) { busy = true; return n; } return to; };
    this.film = go(this.film, this.on ? 1 : 0, this.on ? 9 : 5);
    RUNS.forEach((r, i) => {
      if (this.on) { if (this.film > 0.5) this.head[i] = go(this.head[i], 1, 1.7 * r[2]); else busy = true; }
      else this.tail[i] = go(this.tail[i], 1, 3.6 * r[2]);
    });
    this.pool = go(this.pool, this.on && this.head[0] > 0.9 ? 1 : 0, this.on ? 1.6 : 3);
    if (this.on && this.head[0] <= 0.9) busy = true;
    this.draw(); return busy;
  }
  draw() {
    const { ctx, w, h } = this; if (!w || !h) return;
    ctx.clearRect(0, 0, w, h);
    const f = this.film, top = 5, base = h - 8;
    ctx.fillStyle = ctx.strokeStyle = BLOOD; ctx.lineCap = 'round';
    if (f > 0.02) { const d = 26 * f, p = 4; ctx.beginPath(); ctx.moveTo(p, top + d); ctx.bezierCurveTo(p, top - 4, w * 0.2, top + 10 - 14 * f, w / 2, top + 10 - 14 * f); ctx.bezierCurveTo(w * 0.8, top + 10 - 14 * f, w - p, top - 4, w - p, top + d); ctx.quadraticCurveTo(w / 2, top + d * 1.35, p, top + d); ctx.fill(); }
    RUNS.forEach((r, i) => {
      const x = 9 + r[0] * (w - 18), len = (base - 24) * r[1], a = 20 + len * this.tail[i], b = 20 + len * this.head[i], q = r[3] * Math.min(1, w / 90) * (1 - this.tail[i] * 0.7);
      if (b - a < 1 || this.head[i] < 0.01) return;
      ctx.lineWidth = q; ctx.beginPath(); ctx.moveTo(x, a); ctx.lineTo(x, b); ctx.stroke();
      ctx.beginPath(); ctx.ellipse(x, b, q * 0.72, q * 0.95, 0, 0, 7); ctx.fill();
      // a wet highlight, so the runs still show against the blood behind the glass
      ctx.strokeStyle = LID; ctx.lineWidth = Math.max(1.5, q * 0.28); ctx.beginPath(); ctx.moveTo(x - q * 0.16, a + 12); ctx.lineTo(x - q * 0.16, Math.max(a + 12, b)); ctx.stroke(); ctx.strokeStyle = BLOOD;
    });
    if (f > 0.5) { ctx.strokeStyle = LID; ctx.lineWidth = 3; ctx.beginPath(); ctx.moveTo(w * 0.2, top + 9); ctx.quadraticCurveTo(w * 0.42, top + 3, w * 0.66, top + 4); ctx.stroke(); }
    if (this.pool > 0.02) { ctx.beginPath(); ctx.ellipse(16, h - 6, 15 * this.pool, 5 * this.pool, 0, 0, 7); ctx.fill(); }
  }
}
export function spill() { return new Spill().cv; }
export const flow = (cv, on) => cv._m.flow(on);

// ---------------- the wave along the top of a section

class Wave {
  constructor(color) { this.color = color; this.s = new Surface(72, 9, 1900, 0.9, 30); this.ph = 0; this.go = 1; mount(document.createElement('canvas'), this); this.cv.className = 'wave'; }
  size() { fit(this); }
  calm() { return true; }
  stir(d) { this.go = 1; const p = clamp(d, -70, 70); this.s.kick(Math.random(), p * 2.4, 0.07); this.s.kick(Math.random(), -p * 1.8, 0.1); }
  step(dt) {
    if (!this.cv.isConnected || !this.visible) return false;
    this.go *= Math.exp(-dt / 3); this.ph += dt * 1.5 * this.go;
    const e = this.s.step(dt, 0); this.draw();
    return !still() && (this.go > 0.03 || e > 0.3);
  }
  draw() {
    const { ctx, w, h } = this; if (!w || !h) return;
    ctx.clearRect(0, 0, w, h); ctx.fillStyle = this.color; ctx.beginPath(); ctx.moveTo(0, h);
    const n = 90, k = Math.min(1, w / 900);
    for (let i = 0; i <= n; i++) { const u = i / n; ctx.lineTo(u * w, h * 0.52 + this.s.at(u) + 15 * Math.sin(u * 7 * k + 1 + this.ph) + 8 * Math.sin(u * 15 * k - this.ph * 1.4)); }
    ctx.lineTo(w, h); ctx.fill();
  }
}
export function wave(color, zone) {
  const o = new Wave(color); let px = 0, pt = 0;
  zone.addEventListener('pointermove', (e) => {
    const r = o.cv.getBoundingClientRect(), t = performance.now();
    if (!still() && e.clientY > r.top - 20 && e.clientY < r.bottom + 40 && t - pt < 90) { o.s.kick((e.clientX - r.left) / r.width, clamp((e.clientX - px) * 5, -110, 110), 0.03); o.go = Math.max(o.go, 0.4); wake(o); }
    px = e.clientX; pt = t;
  }, { passive: true });
  return o.cv;
}

// ---------------- the range field: two liquid edges that settle exactly on the lab's limits

class Field {
  constructor(lo, hi, moved) {
    this.moved = moved;
    this.e = [lo, hi].map(p => ({ p, to: p, v: 0, s: new Surface(26, 34, 1300, 2, 90) }));
    mount(document.createElement('canvas'), this); this.cv.className = 'tide';
  }
  size() { fit(this); }
  set(lo, hi) { [lo, hi].forEach((to, i) => { this.e[i].to = to; if (still()) this.e[i].p = to; }); if (still()) this.draw(); else wake(this); }
  calm() { return this.e.every(e => Math.abs(e.to - e.p) < 0.05); }
  stir(d) { this.e.forEach((e, i) => e.s.kick(i ? 0.25 : 0.7, clamp(d, -60, 60) * 5, 0.2)); }
  push(x, y, vx) { this.e.forEach(e => { if (Math.abs(x - e.p / 100 * this.w) < 70) e.s.kick(y / this.h, clamp(vx, -900, 900) * 0.5, 0.12); }); wake(this); }
  step(dt) {
    if (!this.cv.isConnected) return false;
    if (!this.visible) { this.e.forEach(e => { e.p = e.to; e.v = 0; e.s.flat(); }); this.draw(); return false; }
    let busy = false;
    for (const e of this.e) {
      const a = 70 * (e.to - e.p) - 12.5 * e.v; e.v += a * dt; e.p += e.v * dt;
      const n = e.s.n, pull = a / 100 * this.w * dt * 0.8;
      for (let i = 0; i < n; i++) e.s.v[i] -= pull * (Math.sin(Math.PI * i / (n - 1) * 1.5 + 0.4) * 0.75 + 0.25);
      if (e.s.step(dt, 0, true) > 0.25 || Math.abs(e.to - e.p) > 0.02 || Math.abs(e.v) > 0.05) busy = true; else { e.p = e.to; e.v = 0; e.s.flat(); }
    }
    this.draw(); return busy;
  }
  draw() {
    const { ctx, w, h } = this; if (!w || !h) return;
    ctx.clearRect(0, 0, w, h);
    this.e.forEach((e, k) => {
      const x = e.p / 100 * w, far = k ? w : 0; ctx.fillStyle = k ? '#ff6b4a' : '#3f5bf6'; ctx.beginPath(); ctx.moveTo(far, 0);
      for (let i = 0; i <= 60; i++) ctx.lineTo(x + e.s.at(i / 60), i / 60 * h);
      ctx.lineTo(far, h); ctx.fill();
    });
    this.moved(this.e[0].p, this.e[1].p);
  }
}
export function field(lo, hi, moved) { return new Field(lo, hi, moved).cv; }

// ---------------- the marker that glides from row to row, and the pen that writes

export function glider(el, padY = 6) {
  const g = { y: null, h: 0, vy: 0, vh: 0, row: null, until: 0,
    step(dt) {
      if (!el.isConnected || !g.row) return false;
      const ty = g.row.offsetTop + padY, th = g.row.offsetHeight - padY * 2 + 1;
      if (g.y == null || still()) { g.y = ty; g.h = th; g.vy = g.vh = 0; }
      const n = 3, s = dt / n;
      for (let i = 0; i < n; i++) { g.vy += (210 * (ty - g.y) - 23 * g.vy) * s; g.y += g.vy * s; g.vh += (210 * (th - g.h) - 23 * g.vh) * s; g.h += g.vh * s; }
      const lean = clamp(g.vy * 0.006, -9, 9), long = Math.min(26, Math.abs(g.vy) * 0.018);
      el.style.height = (g.h + long) + 'px'; el.style.transform = 'translateY(' + (g.y - long / 2) + 'px) rotate(-.4deg) skewX(' + (-8 - lean) + 'deg)';
      return performance.now() < g.until || Math.abs(ty - g.y) > 0.2 || Math.abs(g.vy) > 1;
    } };
  new ResizeObserver(() => wake(g)).observe(el.parentElement || el);
  return (row) => { g.row = row; g.until = performance.now() + 700; if (still()) g.step(0.016); else wake(g); };
}
export function writeOn(el, wait = 0) {
  if (still()) return;
  const words = el.textContent.split(' '); let t = wait;
  el.replaceChildren(...words.flatMap((w, i) => { const s = document.createElement('span'); s.className = 'w'; s.textContent = w; const d = 40 + w.length * 15; s.style.animationDuration = d + 'ms'; s.style.animationDelay = t + 'ms'; t += d * 0.8; return i ? [' ', s] : [s]; }));
}

// ---------------- scroll scenes and small helpers

// scrub calls fn(p, e): p is 0 to 1 while the scene is pinned, e is 0 to 1 while it arrives. Both follow the scroll with a little weight.
export function scrub(el, fn) {
  const s = { el, p: 0, e: 0, first: true,
    step(dt) {
      if (!el.isConnected) { scrubs.delete(s); return false; }
      const r = el.getBoundingClientRect(), vh = window.innerHeight;
      const tp = clamp(-r.top / Math.max(1, r.height - vh)), te = clamp(1 - r.top / vh), f = s.first ? 1 : 1 - Math.exp(-9 * dt);
      s.first = false; s.p += (tp - s.p) * f; s.e += (te - s.e) * f;
      const done = Math.abs(tp - s.p) < 0.0006 && Math.abs(te - s.e) < 0.0006; if (done) { s.p = tp; s.e = te; }
      fn(s.p, s.e); return !done;
    } };
  scrubs.add(s); wake(s);
}
export function onEnter(el, fn, margin = '0px 0px -22% 0px') {
  const o = new IntersectionObserver(es => { if (es.some(e => e.isIntersecting)) { o.disconnect(); fn(); } }, { rootMargin: margin }); o.observe(el);
}
// put writes a style only when it changed, so a scroll step does not repaint what stayed the same
export function put(el, k, v) { const c = el._put || (el._put = {}); v = String(v); if (c[k] === v) return; c[k] = v; if (k[0] === '-') el.style.setProperty(k, v); else el.style[k] = v; }
export function anim(el, frames, opt) { if (still() || !el.animate) return Promise.resolve(); return el.animate(frames, opt).finished.catch(() => {}); }
export function collapse(el) {
  el.style.overflow = 'hidden'; el.style.pointerEvents = 'none';
  return anim(el, [{ height: el.offsetHeight + 'px', opacity: 1 }, { height: 0, opacity: 0, paddingTop: 0, paddingBottom: 0 }], { duration: 280, easing: 'cubic-bezier(.4,0,.2,1)' }).then(() => el.remove());
}
