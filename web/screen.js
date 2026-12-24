'use strict';
// the frame — screen, running fullscreen in the kiosk browser on the Pi.
// Works with touch, mouse or keyboard. All UI text lives in i18n.js.

// ---------- icons (simple line drawings; colour follows the text) ----------
const CLOUD = '<path d="M7 17h10a4 4 0 0 0 .5-7.97A6 6 0 0 0 6.1 10 3.5 3.5 0 0 0 7 17z"/>';
const RAINCLOUD = '<path d="M7 14h10a4 4 0 0 0 .5-7.97A6 6 0 0 0 6.1 7 3.5 3.5 0 0 0 7 14z"/>';
const ICONS = {
  play: '<path class="f" d="M8 5v14l11-7z"/>',
  pause: '<path class="f" d="M7 5h3.5v14H7zM13.5 5H17v14h-3.5z"/>',
  prev: '<path class="f" d="M18 5v14L8 12z"/><path d="M6 5v14"/>',
  next: '<path class="f" d="M6 5v14l10-7z"/><path d="M18 5v14"/>',
  hide: '<path d="M3 3l18 18M10.6 5.1A10 10 0 0 1 12 5c5 0 9 4.5 10 7a13 13 0 0 1-3.2 4.2M6.6 6.6A13 13 0 0 0 2 12c1 2.5 5 7 10 7a9.7 9.7 0 0 0 5.4-1.6M9.9 9.9a3 3 0 0 0 4.2 4.2"/>',
  moon: '<path d="M20 14.5A8 8 0 1 1 9.5 4a6.5 6.5 0 0 0 10.5 10.5z"/>',
  gear: '<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.8-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.8 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.8.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.8V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z"/>',
  back: '<path d="M15 5l-7 7 7 7"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  cal: '<rect x="3.5" y="5" width="17" height="15" rx="2"/><path d="M3.5 10h17M8 3v4M16 3v4"/>',
  radar: '<circle cx="12" cy="12" r="9"/><circle cx="12" cy="12" r="4.5"/><path d="M12 12l6-6"/><path class="f" d="M16 15h.01M8 9h.01" stroke-width="3"/>',
  plane: '<path d="M10.5 21l1.5-1 1.5 1v-1.5l-1-1V13l7 2.5V14l-7-4.5V4.5a1 1 0 0 0-1-1h0a1 1 0 0 0-1 1v5L3.5 14v1.5l7-2.5v5.5l-1 1z"/>',
  // weather
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/>',
  night: '<path d="M20 14.5A8 8 0 1 1 9.5 4a6.5 6.5 0 0 0 10.5 10.5z"/>',
  partly: '<path d="M8 2v1.5M3.5 7.5H2M4.6 4.1l1 1M11.4 4.1l-1 1"/><path d="M5 10a3.5 3.5 0 0 1 6.4-2"/><path d="M9 21h9a3.5 3.5 0 0 0 .4-6.98A5 5 0 0 0 8.7 14.2 3.4 3.4 0 0 0 9 21z"/>',
  cloud: CLOUD,
  fog: '<path d="M4 8h16M2 12h20M5 16h14M8 20h8"/>',
  rain: RAINCLOUD + '<path d="M8 17l-1 3M12 17l-1 3M16 17l-1 3"/>',
  snow: RAINCLOUD + '<path d="M8 18h.01M12 18h.01M16 18h.01M10 21h.01M14 21h.01" stroke-width="3"/>',
  storm: RAINCLOUD + '<path d="M13 14l-3 4h4l-3 4"/>',
};
const EMOJI = { sun: '☀️', night: '🌙', partly: '⛅', cloud: '☁️', fog: '🌫️', rain: '🌧️', snow: '🌨️', storm: '⛈️' };
const svg = n => `<svg class="i" viewBox="0 0 24 24" aria-hidden="true">${ICONS[n] || ''}</svg>`;
function wmoKind(c, day) {
  if (c === 0) return day ? 'sun' : 'night';
  if (c <= 2) return day ? 'partly' : 'cloud';
  if (c === 3) return 'cloud';
  if (c === 45 || c === 48) return 'fog';
  if ((c >= 71 && c <= 77) || c === 85 || c === 86) return 'snow';
  if (c >= 95) return 'storm';
  return 'rain';
}

const $ = s => document.querySelector(s);
const fmt = (s, o) => s.replace(/\{(\w+)\}/g, (_, k) => o[k] ?? '');
const cap = s => s.charAt(0).toUpperCase() + s.slice(1);
const api = (path, body) => fetch(path, body === undefined ? {} :
  { method: 'POST', headers: { 'X-Frame': '1', 'Content-Type': 'application/json' }, body: JSON.stringify(body) });

let cfg = null, list = [], order = [], pos = -1, paused = false, timer = null, front = $('#slideA'), back = $('#slideB');
let remote = false; // another screen (tablet, TV…) paired with this frame
// mirror: a copy of the main screen. It shows what the main screen shows (told by 'sync' events)
// and its own controls are sent to the main screen, which then moves every copy along.
let mirror = false, lastSync = null, syncN = 0;
// indep: an independent screen. Its own photos, look and night schedule (it sleeps and wakes itself)
let indep = false, ownDisp = null, ownOff = false, wakeUntil = 0, wasNight = false;
let mode = 'slideshow', busy = false;

// ---------- date/time formatting (all configurable) ----------
function fmtDate(d, o) {
  const c = o.capitalize ? cap : x => x, pad = x => String(x).padStart(2, '0');
  let s;
  if (o.style === 'numeric') {
    s = `${pad(d.getDate())}/${pad(d.getMonth() + 1)}` + (o.year ? `/${d.getFullYear()}` : '');
    if (o.weekday) s = c(T.daysShort[d.getDay()]) + ' ' + s;
  } else if (o.style === 'short') {
    s = `${d.getDate()} ${c(T.monthsShort[d.getMonth()])}` + (o.year ? ` ${d.getFullYear()}` : '');
    if (o.weekday) s = c(T.daysShort[d.getDay()]) + ', ' + s;
  } else {
    const of = tr('s.of') ? ` ${tr('s.of')} ` : ' '; // "7 de dezembro" / "7 December" / "7 decembrie"
    s = `${d.getDate()}${of}${c(T.months[d.getMonth()])}` + (o.year ? `${of}${d.getFullYear()}` : '');
    if (o.weekday) s = c(T.days[d.getDay()]) + ', ' + s;
  }
  return s;
}
// wall-clock time in another time zone, as a Date whose local fields match it
function zoned(d, tz) {
  if (!tz) return d;
  try { return new Date(d.toLocaleString('en-US', { timeZone: tz })); } catch { return d; }
}
function tickClock() {
  const c = cfg.clock, n = zoned(new Date(), c.timezone), pad = x => String(x).padStart(2, '0');
  let h = n.getHours(), suffix = '';
  if (c.hour12) { suffix = ' ' + (h < 12 ? tr('s.am') : tr('s.pm')); h = h % 12 || 12; }
  $('#time').textContent = (c.hour12 ? h : pad(h)) + ':' + pad(n.getMinutes()) + suffix;
  $('#date').textContent = c.show_date ? fmtDate(n, { style: c.date_style, weekday: c.weekday, year: c.year, capitalize: c.capitalize }) : '';
  $('#date').hidden = !c.show_date;
}

// ---------- slideshow ----------
function shuffle(a) { for (let i = a.length - 1; i > 0; i--) { const j = Math.random() * (i + 1) | 0; [a[i], a[j]] = [a[j], a[i]]; } return a; }

function setPlaylist(pl) {
  const cur = order[pos] !== undefined && list[order[pos]]?.id;
  list = pl || [];
  order = list.map((_, i) => i);
  if (cfg.slideshow.order === 'shuffle') shuffle(order);
  pos = Math.max(0, order.findIndex(i => list[i].id === cur));
  $('#empty').hidden = list.length > 0;
  $('#empty').textContent = tr('s.empty');
  if (list.length && !front.classList.contains('show') && !mirror) show(0); // a copy waits for the main screen
  if (!list.length) { front.classList.remove('show'); caption(null); }
}

function drawBg(canvas, img) {
  try {
    const c = canvas.getContext('2d');
    c.drawImage(img, 0, 0, canvas.width, canvas.height);
    c.fillStyle = 'rgba(0,0,0,.45)'; // darker, so the photo stands out
    c.fillRect(0, 0, canvas.width, canvas.height);
  } catch (e) { /* not loaded */ }
}
function loadImg(src) {
  return new Promise(res => { const i = new Image(); i.onload = () => (i.decode ? i.decode().catch(() => {}) : Promise.resolve()).then(() => res(i)); i.onerror = () => res(null); i.src = src; });
}
function caption(p) {
  const s = cfg.slideshow, d = p && new Date(p.taken);
  const on = s.show_date && d && d.getFullYear() > 1971;
  $('#caption').textContent = on ? fmtDate(d, { style: 'long', year: true, capitalize: cfg.clock.capitalize }) : '';
  placeOverlay($('#caption'), { enabled: on, position: s.date_pos === 'top' ? 'top-center' : 'bottom-center', size: 1, opacity: 0.85 }, mode === 'slideshow');
}

// two portrait photos side by side, now and then (on a landscape screen)
const portrait = p => p && p.h > p.w * 1.05;
let shown = { photo: '', pair: '' }; // what is on screen now (the first photo and its partner)
function partner(p, step) {
  const s = cfg.slideshow;
  if (!s.pair_portrait || step < 0 || !portrait(p) || innerWidth <= innerHeight || Math.random() * 100 >= (s.pair_chance ?? 50)) return null;
  // the next portrait photo not shown yet in this round; it moves up to be next, so it counts as shown
  for (let k = pos + 1; k < order.length && k < pos + 60; k++) if (portrait(list[order[k]])) {
    [order[pos + 1], order[k]] = [order[k], order[pos + 1]];
    return list[order[pos + 1]];
  }
  return null; // the last one of the round: alone, over its blurred copy
}

// step: +1/-1/0. from: +1 = new photo slides in from the right, -1 from the left (swipe).
// pairId: on a copy, the partner the main screen shows
let swipeHold;
async function show(step, from = 0, pairId) {
  clearTimeout(timer); clearTimeout(swipeHold);
  if (!list.length || busy) return;
  busy = true;
  pos = (pos + step + order.length) % order.length;
  if (pos === 0 && step > 0 && cfg.slideshow.order === 'shuffle' && order.length > 2 && !mirror) shuffle(order);
  const p = list[order[pos]], s = cfg.slideshow;
  const p2 = mirror ? (pairId && list.find(x => x.id === pairId)) || null : partner(p, step);
  const [img, th, img2] = await Promise.all([loadImg('/photo/' + p.id), s.background === 'blur' ? loadImg('/thumb/' + p.id) : null, p2 && loadImg('/photo/' + p2.id)]);
  if (img) {
    const [i1, i2] = back.querySelectorAll('img');
    i1.src = img.src;
    if (img2) i2.src = img2.src;
    back.className = 'slide' + (s.fit === 'cover' ? ' cover' : '') + (img2 ? ' pair' : '');
    shown = { photo: p.id, pair: img2 ? p2.id : '' };
    if (img2 && !mirror) pos++; // the partner was the next photo: it has been shown
    $('#bg').classList.toggle('black', s.background !== 'blur');
    if (th) drawBg($('#bg'), th);
    if (from) {
      const ms = 450;
      for (const el of [back, front]) el.style.transitionDuration = '0ms';
      back.style.transform = `translateX(${from * 100}%)`;
      back.classList.add('show');
      void back.offsetWidth;
      for (const el of [back, front]) el.style.transitionDuration = ms + 'ms';
      back.style.transform = 'translateX(0)';
      front.style.transform = `translateX(${-from * 100}%)`;
      const old = front;
      setTimeout(() => { old.classList.remove('show'); old.style.transitionDuration = '0ms'; old.style.transform = ''; }, ms);
    } else {
      const dur = s.transition === 'none' ? 0 : s.transition_ms;
      back.style.transform = ''; front.style.transform = '';
      back.style.transitionDuration = front.style.transitionDuration = dur + 'ms';
      void back.offsetWidth;
      back.classList.add('show');
      front.classList.remove('show');
    }
    [front, back] = [back, front];
    caption(p);
    publish(from);
  }
  busy = false;
  if (mirror) { if (lastSync) applySync(lastSync); return; } // caught up with the main screen, no timer of its own
  if (!paused && screenOn) timer = setTimeout(() => show(1), cfg.slideshow.interval_sec * 1000);
}

// the main screen tells the copies what it shows
function publish(dir = 0) {
  if (remote) return;
  api('/api/screen/sync', { photo: shown.photo, pair: shown.pair, mode, paused, dir, n: ++syncN }).catch(() => {});
}
// a copy follows it
function applySync(s) {
  lastSync = s;
  if (!s || !cfg) return;
  if (s.mode !== mode && PAGES.has(s.mode) && Date.now() > pageHold) setMode(s.mode); // not right after switching here
  if (s.paused !== paused) { paused = s.paused; $('#cPause').innerHTML = svg(paused ? 'play' : 'pause'); }
  if (busy) return; // show() catches up when it's done
  const i = order.findIndex(k => list[k].id === s.photo);
  if (i >= 0 && (i !== pos || (s.pair || '') !== shown.pair || !front.classList.contains('show'))) show(i - pos, s.dir || 0, s.pair);
}


function setPaused(v) {
  paused = v;
  $('#cPause').innerHTML = svg(v ? 'play' : 'pause');
  toast(v ? tr('s.paused') : tr('s.playing'));
  if (!v) show(1); else { clearTimeout(timer); publish(); }
}

// ---------- overlays ----------
let mirrored = false;
const POS = { 'top-left': 'tl', 'top-right': 'tr', 'bottom-left': 'bl', 'bottom-right': 'br', 'top-center': 'tc', 'bottom-center': 'bc' };
const MIRROR = { tl: 'tr', tr: 'tl', bl: 'br', br: 'bl', tc: 'tc', bc: 'bc' };
function placeOverlay(el, o, visible) {
  let p = POS[o.position] || 'bl';
  if (mirrored) p = MIRROR[p];
  el.classList.remove('tl', 'tr', 'bl', 'br', 'tc', 'bc');
  el.classList.add(p);
  el.style.scale = String(o.size || 1); // its own property: applies at once (the transform eases the pixel shift)
  el.style.opacity = o.opacity ?? 1;
  el.hidden = !(o.enabled && visible);
}
// overlays sharing a corner stack up instead of covering each other (the clock nearest the edge)
function stackOverlays() {
  const seen = {};
  for (const el of ['#ovClock', '#ovWeather', '#ovCal'].map(q => $(q))) {
    el.style.marginTop = el.style.marginBottom = '';
    if (el.hidden) continue;
    const corner = ['tl', 'tr', 'bl', 'br', 'tc', 'bc'].find(c => el.classList.contains(c)), off = seen[corner] || 0;
    if (off) el.style[corner[0] === 't' ? 'marginTop' : 'marginBottom'] = off + 'px';
    seen[corner] = off + el.getBoundingClientRect().height * 0.92;
  }
}
function applyOverlays() {
  const b = document.body.classList, o = cfg.overlays;
  b.toggle('dark-text', o.color === 'black');
  for (const st of ['shadow', 'outline', 'box', 'none']) b.toggle('st-' + st, o.style === st);
  const full = mode !== 'slideshow'; // a page that covers the whole screen
  renderMenu();
  placeOverlay($('#ovClock'), cfg.clock, !full);
  placeOverlay($('#ovWeather'), cfg.weather, !full);
  renderCal();
  $('#wExtra').style.fontSize = (cfg.weather.extra_size || 0.8) + 'em';
  caption(list[order[pos]]);
}

// Burn-in protection: static pixels for hours can leave temporary image retention
// on LCDs. Overlays drift a few pixels every couple of minutes (pixel shift) and
// swap sides at a random moment every swap_min..swap_max minutes.
let nextSwap = 0;
function burnIn() {
  const o = cfg.overlays, r = () => o.shift ? `calc(var(--u) * ${(Math.random() * 3 - 1.5).toFixed(2)})` : '0px';
  for (const el of [...document.querySelectorAll('.ov')]) { el.style.setProperty('--sx', r()); el.style.setProperty('--sy', r()); }
  const lo = Math.max(15, o.swap_min || 30), hi = Math.max(lo, Math.min(180, o.swap_max || 60));
  if (!o.swap) { if (mirrored) { mirrored = false; applyOverlays(); } nextSwap = 0; return; }
  if (!nextSwap) nextSwap = Date.now() + (lo + Math.random() * (hi - lo)) * 60e3;
  else if (Date.now() >= nextSwap) { mirrored = !mirrored; applyOverlays(); nextSwap = 0; burnIn(); }
}

async function loadWeather() {
  const c = cfg.weather;
  if (!c.enabled) return;
  try {
    const w = await (await fetch('/api/weather')).json();
    const kind = wmoKind(w.code, w.is_day), u = w.units === 'fahrenheit' ? '°F' : '°';
    $('#wIcon').innerHTML = c.icons === 'none' ? '' : c.icons === 'color' ? EMOJI[kind] : svg(kind);
    $('#wIcon').style.color = c.icons === 'black' ? '#111' : c.icons === 'white' ? '#fff' : '';
    $('#wTemp').textContent = Math.round(w.temp) + u;
    // rain chance as a drop that fills from the bottom (shown from 10 %)
    const rp = Math.max(0, Math.min(100, +w.rain || 0)), DROP = 'M12 2.5C12 2.5 5 10.8 5 15.2a7 7 0 0 0 14 0C19 10.8 12 2.5 12 2.5z';
    $('#wDrop').hidden = !(c.rain && rp >= 10);
    $('#wDrop').innerHTML = `<svg viewBox="0 0 24 24"><clipPath id="wDropC"><rect x="0" y="${(22.2 - 19.7 * rp / 100).toFixed(2)}" width="24" height="24"/></clipPath><path d="${DROP}" clip-path="url(#wDropC)" fill="currentColor"/><path d="${DROP}" fill="none" stroke="currentColor" stroke-width="1.6"/></svg>`;
    $('#wMore').innerHTML = [c.show_place && esc(w.place), c.show_text && esc(T.wmo[w.code]),
      c.minmax && `${Math.round(w.min)}${u} · ${Math.round(w.max)}${u}`, c.rain && w.rain >= 20 && `${w.rain}% ${esc(tr('s.rain'))}`,
      c.wind && w.wind != null && windHTML(w.wind, w.wind_dir)].filter(Boolean).join(' · ');
    $('#wMore').hidden = !$('#wMore').textContent;
    $('#wExtra').replaceChildren(...(w.extra || []).map(x => {
      const k = wmoKind(x.code, x.is_day), row = document.createElement('div');
      row.innerHTML = c.icons === 'none' ? '' : c.icons === 'color' ? EMOJI[k] : svg(k);
      row.append(` ${Math.round(x.temp)}${u} ${x.place}` + (c.minmax ? ` · ${Math.round(x.min)}${u} · ${Math.round(x.max)}${u}` : ''));
      if (c.wind && x.wind != null) row.insertAdjacentHTML('beforeend', ' · ' + windHTML(x.wind, x.wind_dir));
      return row;
    }));
    $('#wExtra').hidden = !w.extra?.length;
    stackOverlays();
  } catch (e) { /* offline: keep last */ }
}

// wind: speed arrives in m/s; the arrow points where the wind blows (it comes from wind_dir)
const WIND_UNITS = { ms: [1, 'm/s'], kmh: [3.6, 'km/h'], mph: [2.23694, 'mph'], kn: [1.94384, 'kn'] };
function windHTML(ms, dir) {
  const [k, unit] = WIND_UNITS[cfg.weather.wind_unit] || WIND_UNITS.ms, v = Math.round(ms * k);
  const arrow = v ? `<svg class="warr" viewBox="0 0 24 24" style="transform:rotate(${+dir || 0}deg)"><path d="M12 24 5.5 14H10.5V0h3v14h6.5z"/></svg>` : '';
  return `<span class="wwind">${arrow}${v} ${unit}</span>`;
}

// ---------- weather page: main place in full, the others as cards ----------
let forecasts = [], wSel = 0, weatherIdle;
const wIco = (code, day) => { const k = wmoKind(code, day); return cfg.weather.icons === 'color' || cfg.weather.icons === 'none' ? `<span class="emo">${EMOJI[k]}</span>` : svg(k); };
const deg = (t, f) => Math.round(t) + (f.units === 'fahrenheit' ? '°F' : '°');
const hm = s => s.slice(11, 16);
function dayName(date, i) {
  if (i === 0) return tr('s.today');
  if (i === 1) return tr('s.tomorrow');
  const d = new Date(date + 'T12:00');
  return cap(T.daysW[d.getDay()]) + `, ${d.getDate()}`;
}
async function loadForecast() {
  if (forecasts.length) drawForecast(); // at once; the fresh forecast follows
  try {
    const r = await fetch('/api/weather/forecast');
    if (!r.ok) throw new Error();
    forecasts = await r.json();
  } catch { if (!forecasts.length) { $('#wMain').textContent = tr('s.noWeather'); $('#wOthers').replaceChildren(); return; } }
  wSel = Math.min(wSel, forecasts.length - 1);
  drawForecast();
}
// smooth lines (SVG); series: [{v:[...], cls, fill, range:[lo,hi]}]; series without a range share one scale
function lineChart(series, h = 40) {
  const all = series.filter(s => !s.range).flatMap(s => s.v), W = 100;
  const shared = [Math.min(...all) - 1, Math.max(...all) + 1];
  const pts = (v, [lo, hi]) => v.map((t, i) => [v.length > 1 ? i * W / (v.length - 1) : W / 2, h - 3 - (t - lo) / (hi - lo || 1) * (h - 6)]);
  const path = p => p.reduce((d, [x, y], i) => {
    if (!i) return `M${x},${y}`;
    const [x0, y0] = p[i - 1], [xm, ym] = p[i - 2] || p[i - 1], [xp, yp] = p[i + 1] || [x, y];
    return d + ` C${x0 + (x - xm) / 6},${y0 + (y - ym) / 6} ${x - (xp - x0) / 6},${y - (yp - y0) / 6} ${x},${y}`;
  }, '');
  series = [...series].sort((a, b) => !!b.fill - !!a.fill); // areas behind lines
  return `<svg class="chart" viewBox="0 0 ${W} ${h}" preserveAspectRatio="none">` + series.map(s => {
    const p = pts(s.v, s.range || shared), d = path(p);
    return (s.fill ? `<path class="area ${s.cls}" d="${d} L${W},${h} L0,${h}Z"/>` : '') + `<path class="ln ${s.cls}" d="${d}"/>`;
  }).join('') + '</svg>';
}
function hoursHTML(f, step) {
  return f.hours.filter((_, i) => i % step === 0).map(h => `<div class="hr"><span>${hm(h.time)}</span>${wIco(h.code, h.is_day)}<b>${deg(h.temp, f)}</b><span class="rn">${h.rain >= 10 ? h.rain + '%' : ''}</span></div>`).join('');
}
// place names come from settings and a geocoding service: text, never markup
const esc = t => String(t ?? '').replace(/[&<>"']/g, c => `&#${c.charCodeAt(0)};`);
function drawForecast() {
  const f = forecasts[wSel]; if (!f) return;
  const place = esc(f.place);
  $('#wTitle').textContent = tr('s.weatherTitle');
  $('#wUpd').textContent = tr('s.updated', { t: new Date().toTimeString().slice(0, 5) });
  const d0 = f.days[0] || {};
  $('#wMain').innerHTML = `
    <div class="wnow">${wIco(f.code, f.is_day)}<div><div class="wplace">${place}</div><div class="wbig">${deg(f.temp, f)}</div>
      <div>${T.wmo[f.code] || ''} · ${deg(d0.min ?? f.temp, f)} · ${deg(d0.max ?? f.temp, f)}</div>
      <div class="small">${tr('s.feels')} ${deg(f.feels, f)} · ${tr('s.humidity')} ${f.humidity}% · ${tr('s.wind')} ${windHTML(f.wind, f.wind_dir)}${d0.sunrise ? ` · ☀ ${hm(d0.sunrise)}–${hm(d0.sunset)}` : ''}</div></div></div>
    <h2>${tr('s.next24')} <span class="lg"><i class="w"></i>${tr('s.temp')} <i class="r"></i>${tr('s.rainProb')}</span></h2>${lineChart([{ v: f.hours.map(h => h.temp), cls: 'warm' }, { v: f.hours.map(h => h.rain), cls: 'rain', fill: true, range: [0, 100] }], 30)}<div class="hours">${hoursHTML(f, 2)}</div>`;
  $('#wDays').innerHTML = `<h2>${tr('s.next7')} · ${place}</h2>` + lineChart([{ v: f.days.map(d => d.max), cls: 'warm' }, { v: f.days.map(d => d.min), cls: 'warm low' }, { v: f.days.map(d => d.rain), cls: 'rain', fill: true, range: [0, 100] }], 34) + f.days.map((d, i) => `<div class="dy"><div><b>${dayName(d.date, i)}</b><div class="dd">${T.wmo[d.code] || ''}</div></div>${wIco(d.code, true)}<div class="dt"><b>${deg(d.min, f)} · ${deg(d.max, f)}</b><div class="rn">${d.rain >= 10 ? d.rain + '% ' + tr('s.rain') : ''}</div></div></div>`).join('');
  $('#wOthers').replaceChildren(...forecasts.map((o, i) => {
    if (i === wSel) return '';
    const b = document.createElement('button'), od = o.days[0] || {};
    b.className = 'wcard';
    b.innerHTML = `<div class="wch">${wIco(o.code, o.is_day)}<div><div class="wplace">${esc(o.place)}</div><div><b>${deg(o.temp, o)}</b> · ${deg(od.min ?? o.temp, o)} · ${deg(od.max ?? o.temp, o)} <span class="small">${T.wmo[o.code] || ''}${od.rain >= 10 ? ` · ${od.rain}%` : ''}${cfg.weather.wind ? ` · ${windHTML(o.wind, o.wind_dir)}` : ''}</span></div></div></div>${lineChart([{ v: o.hours.map(h => h.temp), cls: 'warm' }, { v: o.hours.map(h => h.rain), cls: 'rain', fill: true, range: [0, 100] }], 22)}<div class="hours mini">${hoursHTML(o, 6)}</div>`;
    b.onclick = () => { wSel = i; drawForecast(); };
    return b;
  }));
  $('#wOthers').hidden = forecasts.length < 2;
  fitWeather();
  idleBack(); // back to the photos after 2 min
}
// any screen size or shape: the whole page as big as it can be with nothing spilling over or cut
function fitWeather() {
  const w = $('#weather');
  if (w.hidden) return;
  const parts = [w, ...w.querySelectorAll('.wbody, .wleft, #wMain, #wDays, #wOthers, .wcard, .hours, .hr, .dy')];
  const over = () => parts.some(e => e.offsetParent && (e.scrollHeight > e.clientHeight + 1 || e.scrollWidth > e.clientWidth + 1));
  // the biggest size that fits (portrait has room to grow), found in a few layouts
  let lo = 0.45, hi = innerHeight > innerWidth ? 2.4 : 1.3;
  w.style.setProperty('--wk', hi);
  if (!over()) return;
  for (let i = 0; i < 6; i++) {
    const k = (lo + hi) / 2;
    w.style.setProperty('--wk', k);
    if (over()) hi = k; else lo = k;
  }
  w.style.setProperty('--wk', lo);
}
addEventListener('resize', () => { if (mode === 'weather') fitWeather(); if (mode === 'flight') drawFlight(); if (mode === 'radar') RADAR.draw(); });
onTap($('#wBack'), () => input('slideshow'));

function setMode(m) {
  if (window.WIFI_OFFLINE && (m === 'weather' || m === 'flight' || m === 'radar')) m = 'slideshow'; // need the internet
  if (m === 'flight' && !activeFlight()) m = 'slideshow';
  if (mode === 'flight' && m !== 'flight') { flightHold = Date.now() + 10 * 60000; demo = null; } // back to the photos: the map comes back in 10 min
  if (m !== 'calendar') { document.querySelectorAll('.evx').forEach(x => x.remove()); $('#osk').hidden = true; }
  mode = m;
  $('#weather').hidden = m !== 'weather';
  $('#calendar').hidden = m !== 'calendar';
  $('#flight').hidden = m !== 'flight';
  $('#radar').hidden = m !== 'radar';
  if (m === 'radar') { RADAR.start($('#rCanvas'), idleBack); idleBack(); } else RADAR.stop();
  clearTimeout(weatherIdle);
  if (m === 'weather') loadForecast();
  if (m === 'calendar') drawCalendar();
  if (m === 'flight') drawFlight();
  document.body.classList.toggle('page', m !== 'slideshow'); // photos hidden but kept decoded: coming back is instant
  if (m !== 'slideshow') hideControls();
  applyOverlays();
  publish();
}

// pages other than the photos go back to them after 2 minutes untouched
function idleBack() {
  clearTimeout(weatherIdle);
  if (!mirror) weatherIdle = setTimeout(() => (mode === 'weather' || mode === 'calendar' || mode === 'radar') && setMode('slideshow'), 120000);
}

// ---------- calendar: events (yearly ones come back) and the flights; the list and its editor are in events.js ----------
const pad2 = x => String(x).padStart(2, '0');
const hhmm = d => pad2(d.getHours()) + ':' + pad2(d.getMinutes());
const upcoming = days => EV.upcoming(cfg, flights, days);
const until = EV.until;
function renderCal() {
  const c = cfg?.calendar, el = $('#ovCal');
  if (!c) return;
  const ev = c.enabled ? upcoming(c.days || 30).filter(e => c.flights !== false || !e.flight).slice(0, c.count || 3) : [];
  el.replaceChildren(...ev.map((e, i) => {
    const row = document.createElement('div');
    row.className = 'ce';
    row.innerHTML = i ? '' : svg(e.flight ? 'plane' : 'cal');
    const b = document.createElement('b');
    b.textContent = cap(until(e));
    row.append(b, ' · ' + e.title);
    return row;
  }));
  placeOverlay(el, c, mode === 'slideshow' && ev.length > 0);
  stackOverlays();
}
// events are added and changed here, on the frame's own screen
const tapOK = () => { if (Date.now() - lastTap < TAP_QUIET) return false; lastTap = Date.now(); return true; };
const editEvent = e => EV.editor(e, { toast, top: true,
  save: change => EV.store(change).then(c => { cfg.calendar.events = c.calendar.events; drawCalendar(); }) });
const editFlight = f => EV.flightEditor(f, { toast, top: true,
  save: change => EV.store(change, true).then(c => { cfg.flights.list = c.flights.list; drawCalendar(); }) });
function drawCalendar() {
  const box = $('#calList');
  box.classList.remove('split');
  // another screen has no rights of its own: a tap there opens the events page in the settings
  EV.list(box, cfg, flights, { edit: remote ? () => openSettings('#events') : editEvent, editFlight: remote ? () => openSettings('#events') : editFlight, guard: tapOK, redraw: drawCalendar });
  // more than fits: columns can only grow sideways, so the months go into two (or one) columns that scroll down together
  if (box.scrollWidth > box.clientWidth + 2) {
    const secs = [...box.children], hs = secs.map(x => x.offsetHeight), half = hs.reduce((a, b) => a + b, 0) / 2;
    const cols = innerWidth > innerHeight ? [document.createElement('div'), document.createElement('div')] : [document.createElement('div')];
    let h = 0;
    secs.forEach((x, i) => { cols[cols.length > 1 && h >= half ? 1 : 0].append(x); h += hs[i]; });
    box.classList.add('split');
    box.replaceChildren(...cols);
  }
  idleBack();
}
onTap($('#calBack'), () => input('slideshow'));
onTap($('#calAdd'), () => remote ? openSettings('#events') : editEvent(null));

// ---------- the settings open over the screen, which stays loaded underneath: Back is instant ----------
function openSettings(hash = '', query = '') {
  if ($('#adm')) return;
  const f = document.createElement('iframe'), th = cfg?.system?.theme;
  f.id = 'adm';
  f.style.background = th === 'light' || (th !== 'dark' && !matchMedia('(prefers-color-scheme: dark)').matches) ? '#fff' : '#000';
  f.src = (remote ? '/admin?back=1' : '/admin?screen=1') + query + hash;
  hideControls();
  $('#greeting').before(f);
  document.body.classList.add('adm');
  // left open, they close after 5 minutes untouched (only on the frame itself; a copy elsewhere is someone's PC)
  const idle = () => { clearTimeout(admIdle); if (!remote) admIdle = setTimeout(closeSettings, 5 * 60000); };
  f.onload = () => { for (const ev of ['pointerdown', 'keydown', 'wheel']) f.contentWindow.addEventListener(ev, idle, { passive: true }); };
  idle();
}
let admIdle;
function closeSettings() { clearTimeout(admIdle); $('#adm')?.remove(); document.body.classList.remove('adm'); }
addEventListener('message', e => {
  if (e.origin !== location.origin) return;
  if (e.data === 'frame-back') closeSettings();
  if (e.data === 'frame-calendar') { closeSettings(); setMode('calendar'); } // "Edit events" in the settings
});

// ---------- flights: the map while a plane flies ----------
let flights = [], flightHold = 0, demo = null, demoT;
// the best known departure time (AviationStack, with a key), unix ms
const depTime = EV.depTime;
// about to leave (30 min before, up to an hour late), flying, or just landed
const soon = f => f.state === 'soon' && Date.now() < depTime(f) + 60 * 60000;
const activeFlight = () => demo || flights.find(f => f.state === 'airborne') || flights.find(soon) || flights.find(f => f.state === 'landed');
// the home menu: the buttons the settings list, in that order (the flight one only while there is a flight)
const MENU_DEFAULT = ['pause', 'hide', 'off', 'settings', 'weather', 'calendar', 'flight'];
function renderMenu() {
  const bar = $('#controls');
  if (!bar || !cfg) return;
  const ids = Array.isArray(cfg.slideshow?.menu) ? cfg.slideshow.menu : MENU_DEFAULT;
  const btn = id => bar.querySelector(`[data-cmd="${id}"]`);
  const shown = ids.filter(id => btn(id));
  bar.querySelectorAll('[data-cmd]').forEach(b => b.hidden = true);
  shown.forEach(id => {
    const b = btn(id);
    b.hidden = id === 'hide' && remote || id === 'flight' && !activeFlight();
    bar.append(b); // reorders
  });
}
function onFlights(list) {
  flights = Array.isArray(list) ? list : [];
  if (!cfg) return;
  renderCal();
  const f = activeFlight();
  renderMenu();
  if (mode === 'flight') { f ? drawFlight() : setMode('slideshow'); return; }
  if (f && (f.state === 'airborne' || f.state === 'soon') && cfg.flights?.auto_show && mode === 'slideshow' && !mirror && screenOn && Date.now() > flightHold) setMode('flight');
}
// the preview from the settings: a made-up flight, Lisbon to London, a bit past halfway
function demoFlight() {
  const from = { name: 'Lisboa', iata: 'LIS', lat: 38.7813, lon: -9.1359 }, to = { name: 'London', iata: 'LHR', lat: 51.4706, lon: -0.4619 };
  const path = greatCircle([from.lat, from.lon], [to.lat, to.lon], 40).slice(0, 23), [lat, lon] = path[path.length - 1];
  return { number: 'TP1350', note: tr('fl.demo'), airline: 'TAP', state: 'airborne', from, to, path,
    pos: { lat, lon, alt: 37000, speed: 450, track: 25, at: Date.now() } };
}
const RAD = Math.PI / 180;
function distKm(a, b) {
  const h = Math.sin((b[0] - a[0]) * RAD / 2) ** 2 + Math.cos(a[0] * RAD) * Math.cos(b[0] * RAD) * Math.sin((b[1] - a[1]) * RAD / 2) ** 2;
  return 12742 * Math.asin(Math.sqrt(h));
}
function greatCircle(a, b, n = 64) {
  const [p1, l1, p2, l2] = [a[0] * RAD, a[1] * RAD, b[0] * RAD, b[1] * RAD], d = distKm(a, b) / 6371;
  if (!d) return [a, b];
  const out = [];
  for (let i = 0; i <= n; i++) {
    const f = i / n, A = Math.sin((1 - f) * d) / Math.sin(d), B = Math.sin(f * d) / Math.sin(d);
    const x = A * Math.cos(p1) * Math.cos(l1) + B * Math.cos(p2) * Math.cos(l2), y = A * Math.cos(p1) * Math.sin(l1) + B * Math.cos(p2) * Math.sin(l2), z = A * Math.sin(p1) + B * Math.sin(p2);
    out.push([Math.atan2(z, Math.hypot(x, y)) / RAD, Math.atan2(y, x) / RAD]);
  }
  return out;
}
// Web Mercator, 0..1 across the world; longitudes kept near the origin's (a route over the date line stays whole)
const mx = (lon, ref) => (lon + 360 * Math.round((ref - lon) / 360) + 180) / 360;
const my = lat => { const s = Math.sin(Math.max(-85, Math.min(85, lat)) * RAD); return 0.5 - Math.log((1 + s) / (1 - s)) / (4 * Math.PI); };
// not seen by the networks but flying by the schedule: where the clock puts it along the route
function estPos(f) {
  const sc = f.sched, d = depTime(f), a = sc && (sc.arr_est || sc.arr && sc.arr + (sc.dep_delay || 0) * 60000);
  if (!d || !a || a <= d) return null;
  const r = greatCircle([f.from.lat, f.from.lon], [f.to.lat, f.to.lon], 100);
  const i = Math.min(99, Math.floor(Math.max(0, Math.min(1, (Date.now() - d) / (a - d))) * 100)), [p, q] = [r[i], r[i + 1]];
  const y = Math.sin((q[1] - p[1]) * RAD) * Math.cos(q[0] * RAD), x = Math.cos(p[0] * RAD) * Math.sin(q[0] * RAD) - Math.sin(p[0] * RAD) * Math.cos(q[0] * RAD) * Math.cos((q[1] - p[1]) * RAD);
  return { lat: p[0], lon: p[1], alt: 0, speed: 0, track: Math.atan2(y, x) / RAD, at: Date.now(), est: true };
}
function drawFlight() {
  const a = activeFlight();
  if (!a || !a.from || !a.to) return;
  const f = a.state === 'airborne' && !a.pos ? { ...a, pos: estPos(a) } : a;
  const box = $('#fMap'), W = box.clientWidth, H = box.clientHeight, ref = f.from.lon;
  const route = greatCircle([f.from.lat, f.from.lon], [f.to.lat, f.to.lon]);
  const all = [...route, ...(f.pos ? [[f.pos.lat, f.pos.lon]] : [])];
  const xs = all.map(p => mx(p[1], ref)), ys = all.map(p => my(p[0]));
  const [x0, x1, y0, y1] = [Math.min(...xs), Math.max(...xs), Math.min(...ys), Math.max(...ys)];
  // the biggest zoom that fits the route, leaving room for the bar at the bottom
  // (tiles come in whole zoom levels: they are drawn a bit bigger to fill the gap)
  const zf = Math.max(2, Math.min(10, Math.log2(Math.min(W * 0.8 / (256 * Math.max(x1 - x0, 1e-4)), H * 0.5 / (256 * Math.max(y1 - y0, 1e-4))))));
  const z = Math.floor(zf), TS = 256 * 2 ** (zf - z), S = TS * 2 ** z, cx = (x0 + x1) / 2 * S, cy = (y0 + y1) / 2 * S + H * 0.08;
  const px = (lat, lon) => [mx(lon, ref) * S - cx + W / 2, my(lat) * S - cy + H / 2];
  const n = 2 ** z, tiles = [];
  for (let tx = Math.floor((cx - W / 2) / TS); tx <= Math.floor((cx + W / 2) / TS); tx++)
    for (let ty = Math.max(0, Math.floor((cy - H / 2) / TS)); ty <= Math.min(n - 1, Math.floor((cy + H / 2) / TS)); ty++) {
      const img = new Image();
      img.src = `/tiles/osm/${z}/${((tx % n) + n) % n}/${ty}.png`;
      img.style.left = (tx * TS - cx + W / 2) + 'px'; img.style.top = (ty * TS - cy + H / 2) + 'px';
      img.style.width = img.style.height = (TS + 0.5) + 'px';
      tiles.push(img);
    }
  $('#fTiles').replaceChildren(...tiles);
  const line = pts => pts.map(p => px(p[0], p[1]).map(v => v.toFixed(1)).join(',')).join(' ');
  const flown = [...(f.path || []), ...(f.pos && f.state !== 'landed' ? [[f.pos.lat, f.pos.lon]] : [])];
  const pp = f.pos && f.state === 'airborne' ? px(f.pos.lat, f.pos.lon) : null;
  // an airport label drops below its dot when the plane is close, so the plane isn't hidden behind it
  const apt = a => { const [x, y] = px(a.lat, a.lon), near = pp && Math.hypot(pp[0] - x, pp[1] - y) < 60; return `<circle class="apt" cx="${x}" cy="${y}" r="5"/><text x="${x}" y="${near ? y + 26 : y - 12}" text-anchor="middle">${esc(a.iata || a.name)}</text>`; };
  let plane = '';
  if (pp) plane = `<g transform="translate(${pp[0]},${pp[1]}) rotate(${f.pos.track || 0}) scale(2.4) translate(-12,-12)"><path class="plane" d="${ICONS.plane.match(/d="([^"]+)"/)[1]}"/></g>`;
  $('#fSvg').innerHTML = `<polyline class="route" points="${line(route)}"/>` + (flown.length > 1 ? `<polyline class="flown" points="${line(flown)}"/>` : '') + apt(f.from) + apt(f.to) + plane;
  // the bar: who, where from and to, when it lands, how high and fast, how far along
  const p = f.pos, here = p && [p.lat, p.lon], total = distKm([f.from.lat, f.from.lon], [f.to.lat, f.to.lon]);
  const left = here ? distKm(here, [f.to.lat, f.to.lon]) : total, done = f.state === 'landed' ? 1 : Math.max(0, Math.min(1, 1 - left / total));
  let status, extra = '';
  const sc = f.sched;
  if (f.state === 'landed') status = tr('fl.landedAt', { t: hhmm(new Date(f.landed)) });
  else if (f.state === 'soon') { // the departure card: when it leaves, and any delay
    const dep = new Date(depTime(f)), min = Math.round((dep - Date.now()) / 60000);
    status = tr('fl.departs', { t: EV.airport(+dep, sc.dep_off) }) + (min > 0 ? ' · ' + tr('cal.inMin', { n: min }) : '');
    extra = [sc.dep_delay > 0 && tr('fl.delay', { n: sc.dep_delay }), sc.arr_est || sc.arr ? tr('fl.planned', { t: EV.airport(sc.arr_est || sc.arr, sc.arr_off) }) : ''].filter(Boolean).join(' · ');
  } else {
    const kmh = (p?.speed || 0) * 1.852;
    // still climbing: the schedule (moved by the departure delay) beats the slow climb speed
    const plan = sc && (sc.arr_est || (sc.arr && sc.arr + (sc.dep_delay || 0) * 60000));
    // a jet still climbing in the first half of the trip will soon cruise near 850 km/h: its current speed overstates the time left
    const climbing = kmh > 150 && kmh < 850 && (p?.alt || 0) >= 20000 && (p?.alt || 0) < 32000 && done < 0.5 && left > 1500;
    if (kmh > 150 || plan) {
      const ms = plan && (kmh <= 150 || (p?.alt || 0) < 30000 && done < 0.5) ? Math.max(0, plan - Date.now()) : left / (climbing ? 850 : kmh) * 3600e3 + (p?.alt || 0) / 3000 * 60e3; // + the slower descent (~11 min from 34,000 ft)
      const eta = new Date(Date.now() + ms), mins = Math.round(ms / 60000), h = Math.floor(mins / 60), m = mins % 60;
      status = tr('fl.lands', { t: sc ? EV.airport(+eta, sc.arr_off) : hhmm(eta) }) + ' · ' + tr('fl.left', { t: h ? `${h} h ${pad2(m)}` : `${m} min` });
    } else if (sc && (sc.arr_est || sc.arr)) status = tr('fl.lands', { t: EV.airport(sc.arr_est || sc.arr, sc.arr_off) });
    else status = tr('fl.airborne');
    if (p?.est) extra = tr('fl.estimated');
    else if (p) extra = `${Math.round(p.alt * 0.3048).toLocaleString(LOCALE())} m · ${Math.round(kmh)} km/h` +
      (Date.now() - p.at > 5 * 60000 ? ' · ' + tr('fl.lastSeen', { t: hhmm(new Date(p.at)) }) : '');
  }
  $('#fBar').innerHTML = `<div><div class="fn">${esc(f.number)}${f.note ? `<small>${esc(f.note)}</small>` : ''}</div>` +
    `<div class="fr">${esc(f.from.iata)} ${esc(f.from.name)} → ${esc(f.to.iata)} ${esc(f.to.name)}</div></div>` +
    `<div><div class="fs">${esc(status)}</div><div class="fx">${esc(extra)}</div></div><div class="prog"><i style="width:${(done * 100).toFixed(1)}%"></i></div>`;
}
onTap($('#fBack'), () => input('slideshow'));
onTap($('#rBack'), () => input('slideshow'));
onTap($('#rGear'), () => openSettings('#radar')); // the settings at the radar section; Back returns here, the radar still underneath

// ---------- input: drag/swipe, tap, mouse, keyboard ----------
// buttons act when the finger lifts (no waiting for the click), once: taps closer than TAP_QUIET
// are dropped, so a double tap can't open a page and then hit what appears under the finger
const TAP_QUIET = 450;
let lastTap = 0;
function onTap(el, fn) {
  let at = null;
  el.addEventListener('pointerdown', e => { at = [e.clientX, e.clientY]; });
  el.addEventListener('pointerup', e => {
    if (e.button > 0) return;
    e.stopPropagation();
    if (at && Math.hypot(e.clientX - at[0], e.clientY - at[1]) > 20) return; // a swipe that ended here, not a tap
    if (Date.now() - lastTap < TAP_QUIET) return;
    lastTap = Date.now();
    fn(e);
  });
  el.addEventListener('click', e => { if (e.detail === 0 && Date.now() - lastTap >= TAP_QUIET) { lastTap = Date.now(); fn(e); } }); // keyboard
}
onTap($('#ovCal'), () => input('calendar'));
var ctlTimer; // var: setMode may hide the menu before this line runs
function showControls() {
  $('#controls').hidden = false; clearTimeout(ctlTimer);
  ctlTimer = setTimeout(hideControls, 7000);
}
function hideControls() { clearTimeout(ctlTimer); $('#controls').hidden = true; }
function command(c) {
  if (PAGES.has(c) || c.startsWith('show:')) closeSettings(); // a page picked (here or on a phone): the settings give way
  if (c.startsWith('show:')) { // a photo picked on another device
    const i = order.findIndex(k => list[k].id === c.slice(5));
    if (i >= 0) { if (mode !== 'slideshow') setMode('slideshow'); show(i - pos); }
    return;
  }
  switch (c) {
    case 'next': show(1); break;
    case 'swipe-next': if (mode === 'slideshow') show(1, 1); break; // swiped on a copy: slide, like a swipe here
    case 'swipe-prev': if (mode === 'slideshow') show(-1, -1); break;
    case 'prev': show(-1); break;
    case 'pause': setPaused(!paused); break;
    case 'play': setPaused(false); break;
    case 'slideshow': setMode('slideshow'); break;
    case 'weather': setMode(mode === 'weather' ? 'slideshow' : 'weather'); break;
    case 'calendar': setMode(mode === 'calendar' ? 'slideshow' : 'calendar'); break;
    case 'radar': setMode(mode === 'radar' ? 'slideshow' : 'radar'); break;
    case 'flight': setMode(mode === 'flight' ? 'slideshow' : 'flight'); break;
    case 'flight-demo': demo = demoFlight(); setMode('flight'); clearTimeout(demoT); demoT = setTimeout(() => demo && setMode('slideshow'), 60000); break;
    case 'settings': openSettings(); break;
    case 'off': if (indep) { ownOff = true; wakeUntil = 0; ownDisplay(); } else api('/api/screen/off', {}); break;
    case 'hide': { const p = list[order[pos]]; if (p) api('/api/photos/' + p.id, { hidden: true }).then(() => toast(tr('s.hidden'))); break; }
  }
}
// what this screen's own controls do: on a copy, the shared ones go to the main screen
const SHARED = new Set(['next', 'prev', 'swipe-next', 'swipe-prev', 'pause', 'play', 'slideshow', 'weather', 'calendar', 'flight', 'radar']);
// Switching pages also happens here at once, so a copy never waits on (or gets stuck by) the main screen
let pageHold = 0;
const PAGES = new Set(['slideshow', 'weather', 'calendar', 'flight', 'radar']);
function input(c) {
  if (!mirror || !SHARED.has(c)) return command(c);
  api('/api/screen/' + c, {}).catch(() => {});
  if (PAGES.has(c)) { pageHold = Date.now() + 2500; command(c); }
}
// the menu stays open only for the in-place buttons (previous, pause, next)
document.querySelectorAll('[data-cmd]').forEach(b => onTap(b, () => {
  const c = b.dataset.cmd;
  if (c === 'prev' || c === 'next' || c === 'pause') showControls(); else hideControls();
  input(c);
}));
// a swipe up or down on the photos opens a page (settings); the other way, back on that page, returns
function swipeV(up) {
  const s = cfg.slideshow || {}, to = up ? s.swipe_up : s.swipe_down;
  if (mode === 'slideshow') { if (to === 'weather' || to === 'calendar' || to === 'radar') { hideControls(); input(to); } }
  else if ((mode === 'weather' || mode === 'calendar' || mode === 'radar') && to !== mode) input('slideshow');
}

// the screen is dark: a touch only wakes it, and must not press what lies underneath
let waking = false;
addEventListener('pointerdown', e => { if (screenOn) return; waking = true; touched(); e.stopImmediatePropagation(); }, true);
for (const ev of ['pointermove', 'pointerup', 'pointercancel', 'click'])
  addEventListener(ev, e => {
    if (!waking) return;
    e.stopImmediatePropagation();
    if (ev !== 'pointermove') { clearTimeout(waking.t); waking = { t: setTimeout(() => waking = false, 400) }; }
  }, true);

let drag = null;
addEventListener('pointerdown', e => {
  touched();
  if ((mode === 'weather' || mode === 'calendar' || mode === 'radar') && !mirror) idleBack();
  if (!$('#greeting').hidden) { $('#greeting').hidden = true; return; }
  if (Date.now() - lastTap < TAP_QUIET) return; // a second, too quick tap: it would hit the page that just opened
  if (e.target.closest('button, input, .card, #greeting, #ovCal, .evx, #osk')) return;
  const cl = e.target.closest('#calList');
  if (cl && cl.scrollHeight > cl.clientHeight + 2) return; // the list scrolls: a swipe there is for it
  drag = { x: e.clientX, y: e.clientY, t: Date.now(), dx: 0, axis: '' };
});
addEventListener('pointermove', e => {
  if (!drag) return;
  const dx = e.clientX - drag.x, dy = e.clientY - drag.y;
  if (!drag.axis && Math.hypot(dx, dy) > 12) drag.axis = Math.abs(dx) > Math.abs(dy) ? 'x' : 'y';
  if (drag.axis === 'x' && mode === 'slideshow' && list.length > 1 && !busy) {
    drag.dx = dx;
    front.style.transitionDuration = '0ms';
    front.style.transform = `translateX(${dx}px)`;
  }
});
addEventListener('pointerup', e => {
  if (!drag) return;
  const d = drag, dx = e.clientX - d.x, dy = e.clientY - d.y; drag = null;
  if (d.axis === 'x' && mode === 'slideshow') {
    if (Math.abs(dx) > innerWidth * 0.15 || (Math.abs(dx) > 40 && Date.now() - d.t < 300)) {
      if (mirror) { // keep the photo where the finger left it: the main screen's answer slides the next one in from there
        clearTimeout(swipeHold);
        swipeHold = setTimeout(() => { front.style.transitionDuration = '250ms'; front.style.transform = ''; }, 2500);
        input(dx < 0 ? 'swipe-next' : 'swipe-prev');
      }
      else show(dx < 0 ? 1 : -1, dx < 0 ? 1 : -1);
    }
    else { front.style.transitionDuration = '250ms'; front.style.transform = ''; }
  } else if (d.axis === 'y') { if (Math.abs(dy) > Math.min(innerHeight * 0.12, 120)) swipeV(dy < 0); }
  else if (mode === 'slideshow') $('#controls').hidden ? showControls() : hideControls();
});
addEventListener('pointercancel', () => { if (drag) { front.style.transform = ''; drag = null; } });
addEventListener('keydown', e => {
  touched();
  if (e.target.closest?.('input')) return; // typing an event's name
  const k = { ArrowRight: 'next', ArrowLeft: 'prev', ' ': 'pause', s: 'settings', Escape: 'slideshow' }[e.key];
  if (k) { e.preventDefault(); input(k); }
});

// ---------- setup (Wi-Fi), Google import, greeting, display ----------
function renderWifi(w) {
  $('#setup').hidden = remote || (!w.hotspot && !w.busy);
  window.WIFI_OFFLINE = !w.online;
  $('#reconnect').hidden = remote || !w.stay_offline;
  $('#reconnect').title = tr('s.offlineHelp');
  ['#cWeather', '#cFlightB', '#cRadarB'].forEach(s => $(s).classList.toggle('offline-off', !w.online));
  if (!w.online && ['weather', 'flight', 'radar'].includes(mode)) setMode('slideshow');
  $('#wifiQr').hidden = !w.hotspot || !w.hotspot_pass; // no empty white square while the hotspot is still starting
  if (w.hotspot && w.hotspot_pass) {
    $('#wifiQr').src = '/api/wifi/qr?' + encodeURIComponent(w.hotspot_pass || '');
    $('#setupPass').textContent = tr('s.setupPass', { ssid: w.hotspot_ssid, pass: w.hotspot_pass });
  }
  $('#setupErr').textContent = w.busy ? tr('s.connecting') : (w.error || '');
}
$('#setupHere').onclick = () => location.href = '/admin?screen=1#wifi';
$('#setupClose').onclick = $('#stayOff').onclick = () => fetch('/api/wifi/stay-offline', { method: 'POST', headers: { 'X-Frame': '1' } });
$('#reconnect').onclick = () => fetch('/api/wifi/reconnect', { method: 'POST', headers: { 'X-Frame': '1' } });


function greet(text) {
  if (!text) return;
  $('#greeting div').textContent = text;
  $('#greeting').hidden = false;
  clearTimeout(greet.t); greet.t = setTimeout(() => $('#greeting').hidden = true, 30000);
}
$('#greeting').addEventListener('pointerdown', e => { e.stopPropagation(); $('#greeting').hidden = true; });

let screenOn = true;
function renderDisplay(d) {
  // software dimming (monitor without DDC/CI) and a black fallback when "off"
  window.RADAR_DIM = !d.on || !!d.dark; // the radar's night theme: real night (sun down, or the night schedule), never just a dim setting
  $('#dim').style.opacity = !d.on ? 1 : Math.min(0.85, 1 - d.soft / 100);
  if (d.on === screenOn) return;
  screenOn = d.on;
  // screen off: stop all work (slideshow, animations, polling) to save power
  document.body.classList.toggle('sleep', !d.on);
  if (!d.on) { clearTimeout(timer); closeSettings(); hideControls(); if (mode !== 'slideshow') setMode('slideshow'); }
  else { tickClock(); loadWeather(); if (mirror) applySync(lastSync); else if (!paused) show(1); }
}

// a touch wakes the screen (for a while at night); an independent screen does it itself
function touched() {
  if (!indep) return api('/api/screen/touch', {});
  if (ownOff) ownOff = false;
  else if (!screenOn && cfg.schedule.touch_wake_min > 0) wakeUntil = Date.now() + cfg.schedule.touch_wake_min * 60000;
  else return;
  ownDisplay();
}
function ownDisplay(d) {
  if (d) ownDisp = d;
  if (!ownDisp) return;
  if (wasNight && ownDisp.on) ownOff = false; // the "On at" time also undoes "Screen off"
  wasNight = !ownDisp.on;
  const on = ownDisp.on && !ownOff || Date.now() < wakeUntil;
  renderDisplay({ ...ownDisp, on });
}

let toastT;
function toast(t) { $('#toast').textContent = t; $('#toast').hidden = false; clearTimeout(toastT); toastT = setTimeout(() => $('#toast').hidden = true, 1800); }

// ---------- boot ----------
function applyConfig(c) {
  const first = !cfg, oldShow = cfg && JSON.stringify(cfg.slideshow);
  cfg = c;
  labels();
  applyOverlays(); tickClock(); loadWeather(); burnIn();
  if (!first && oldShow !== JSON.stringify(c.slideshow)) refresh();
  if (mode === 'calendar') drawCalendar(); // an event changed here or on a phone
}
async function refresh() {
  const s = await (await fetch('/api/screen/state')).json();
  if (!s.configured) { location.href = '/admin?screen=1'; return; } // first run: the setup
  // the frame was updated (new release or new web files): load the new pages
  if ((refresh.version && s.version !== refresh.version) || (refresh.assets && s.assets !== refresh.assets)) { location.reload(); return; }
  refresh.version = s.version; refresh.assets = s.assets;
  remote = !!s.remote; mirror = !!s.mirror; indep = !!s.independent;
  if (!cfg) applyConfig(s.config); else cfg = s.config;
  setPlaylist(s.playlist);
  if (mirror) s.sync ? applySync(s.sync) : list.length && !front.classList.contains('show') && show(0);
  if (s.greet) greet(cfg.greeting || tr('hello'));
  indep ? ownDisplay(s.display) : renderDisplay(s.display); renderWifi(s.wifi);
}
function connect() {
  const es = new EventSource('/api/events');
  const on = (n, f) => es.addEventListener(n, e => f(JSON.parse(e.data)));
  // other screens get their own settings (an independent one has its own look) from the state
  on('config', c => remote ? fetch('/api/screen/state').then(r => r.json()).then(s => applyConfig(s.config)).catch(() => {}) : applyConfig(c));
  on('photos', () => refresh());
  on('display', d => indep || renderDisplay(d));
  on('reset', () => { // factory reset: forget everything stored in this browser, then the frame reboots
    try { localStorage.clear(); sessionStorage.clear(); } catch { }
    setMode('slideshow'); greet(tr('s.resetting'));
  });
  on('wifi', renderWifi);
  on('greeting', g => greet(g.text || tr('hello')));
  on('command', c => { if (indep) return; if (!mirror || !SHARED.has(c) && !c.startsWith('show:')) command(c); }); // a copy follows 'sync' instead
  on('sync', s => { if (mirror) applySync(s); });
  on('flight', onFlights);
  on('screens', () => remote && location.reload()); // removed? then this screen stops
  es.onerror = () => { es.close(); setTimeout(() => { refresh().catch(() => {}); connect(); }, 5000); };
}
function labels() {
  setLang(cfg?.system?.language, cfg?.name);
  document.body.classList.toggle('light', cfg?.system?.theme === 'light');
  $('#cHide').textContent = tr('s.hide'); $('#cOff').textContent = tr('s.off'); $('#cSettings').textContent = tr('s.settings'); $('#cWeather').textContent = tr('s.weather');
  $('#cCal').textContent = tr('s.calendar'); $('#cFlight').textContent = tr('s.flight'); $('#cRadar').textContent = tr('s.radar'); $('#rBack').title = tr('back'); $('#rGear').title = tr('s.settings'); $('#calTitle').textContent = tr('s.calendar'); $('#calAddL').textContent = tr('s.addEvent');
  $('#setup h1').textContent = tr('s.setupTitle'); $('#setupStep1').textContent = tr('s.setupStep1'); $('#setupStep2').textContent = tr('s.setupStep2');
  $('#setupHere').textContent = tr('s.setupHere'); $('#setupClose').title = tr('s.stayOff'); translatePage();
}
(async function boot() {
  document.querySelectorAll('[data-icon]').forEach(el => el.innerHTML = svg(el.dataset.icon));
  for (;;) { try { await refresh(); break; } catch (e) { await new Promise(r => setTimeout(r, 3000)); } }
  if (!cfg) return; // going to the setup
  framePointer(); // the page hides the system cursor (touch); a mouse gets this one
  if (!remote) attachOSK($('#osk'), window, () => {}); // typing an event's name; the editor stays above it
  connect();
  fetch('/api/flights').then(r => r.json()).then(onFlights).catch(() => {});
  // Low power: wake only when something can change on screen.
  (function clockLoop() {
    if (screenOn) { tickClock(); renderCal(); if (mode === 'flight') drawFlight(); }
    if (indep) fetch('/api/screen/display').then(r => r.json()).then(ownDisplay).catch(() => {});
    const ms = 60000 - Date.now() % 60000;
    setTimeout(clockLoop, ms + 20);
  })();
  setInterval(() => screenOn && loadWeather(), 15 * 60 * 1000);
  setInterval(() => screenOn && burnIn(), 2 * 60 * 1000);
  if (location.hash === '#weather') setMode('weather');
  if (location.hash === '#calendar') setMode('calendar');
})();
