// The radar page: a plain radar screen with the aircraft around the frame. No map; faint terrain contours, airports and range rings.
// The page asks /api/radar every few seconds (that also keeps the frame polling) and redraws about once a second,
// moving each aircraft along its track between answers (no heading is drawn: a mark and a thin trail). Tap an aircraft for its detail panel.
const RADAR = (() => {
  const KM_PER_NM = 1.852, DEG = Math.PI / 180, BASE_FONT = '"Frame Sans", sans-serif';
  let FONT = BASE_FONT; // the tactical theme swaps in a monospace stack
  const THEMES = {
    phosphor: { bg: '#050b08', ring: '#17402f', ringTx: '#2b7a5a', main: '#7fe3b0', air: '#ffd27a', gnd: '#7a8a82', apBig: '#4aa3ff', apSmall: '#c26bd6',
      ter: '#123a2a', coast: '#2c7a5a', panel: 'rgba(5,16,11,.94)', line: '#1d5a43', dimTx: '#5fae8a', warn: '#ff8f6b', sel: '#ffffff' },
    amber: { bg: '#0a0600', ring: '#42280a', ringTx: '#8a5a1c', main: '#ffb43c', air: '#ffcf6b', gnd: '#8a7650', apBig: '#ffe29a', apSmall: '#d68a3a',
      ter: '#3a2408', coast: '#8a5a1c', panel: 'rgba(14,8,0,.94)', line: '#5a3a10', dimTx: '#b07a2c', warn: '#ff7a4a', sel: '#fff0c8' },
    atc: { bg: '#080d14', ring: '#1d2c40', ringTx: '#4a6a90', main: '#a8c6e8', air: '#e8f1fb', gnd: '#6a7a8c', apBig: '#4aa3ff', apSmall: '#c26bd6',
      ter: '#152234', coast: '#3d5f88', panel: 'rgba(8,13,20,.94)', line: '#2a4060', dimTx: '#7c98b8', warn: '#ff8f6b', sel: '#ffffff' },
    // an original CRT look: glow, scanlines, dot grid, dashed rings, bearing numbers, blocky capitals (flags below; the other themes have none)
    tactical: { bg: '#010604', vig: ['#0d4a3a', '#000000'], ring: '#1f7a45', ringTx: '#35d46f', main: '#3dff7a', air: '#3dff7a', gnd: '#2a9a55', apBig: '#3dff7a', apSmall: '#2fcf68',
      ter: '#14502d', coast: '#35e070', panel: 'rgba(2,12,7,.94)', line: '#1d6a3c', dimTx: '#2fae5e', warn: '#ffb347', sel: '#c8ffd8',
      font: '"Share Tech Mono", ui-monospace, "Cascadia Mono", Consolas, "DejaVu Sans Mono", "Courier New", monospace', upper: true, glow: true, scan: true, dots: true, dash: true, brg: true, poly: true, big: true, hollow: true },
    night: { bg: '#050000', ring: '#2a0808', ringTx: '#5a1a1a', main: '#a83030', air: '#c84040', gnd: '#5a3030', apBig: '#9a3030', apSmall: '#7a2a40',
      ter: '#1c0606', coast: '#4a1212', panel: 'rgba(8,0,0,.94)', line: '#3a1010', dimTx: '#7a2828', warn: '#c04040', sel: '#d85858' },
  };
  let cv, ctx, data = null, got = 0, pollT, drawT, selected = null, selAp = null, hits = [], on = false, T = THEMES.phosphor, themeName = '';
  let seq = 0, failed = false;
  let ter = null, terTry = 0, terCv = null, terKey = '';
  const slots = new Map(), info = new Map(), apInfo = new Map();

  const fmtAlt = (a, units) => {
    if (a.ground) return 'GND';
    if (units === 'metric') return Math.round(a.alt * 0.3048 / 10) * 10 + ' m';
    return a.alt >= 6000 ? 'FL' + String(Math.round(a.alt / 100)).padStart(3, '0') : a.alt + ' ft';
  };
  const fmtSpd = (a, units) => units === 'metric' ? Math.round(a.gs * KM_PER_NM) + ' km/h' : Math.round(a.gs) + ' kt';
  const U = s => T.upper ? String(s).toUpperCase() : s;
  const glowOn = col => { if (T.glow) { ctx.shadowColor = col || T.main; ctx.shadowBlur = 6; } };
  const glowOff = () => { ctx.shadowBlur = 0; };
  const num = n => typeof window.fmtNum === 'function' ? window.fmtNum(n) : String(n);
  const DASH = '—';

  async function poll() {
    const my = ++seq;
    try {
      const r = await fetch('/api/radar');
      if (r.ok) {
        const j = await r.json();
        if (my === seq) { // an older answer arriving late is dropped
          if (data && (j.lat !== data.lat || j.lon !== data.lon)) { ter = null; terKey = ''; terTry = 0; selected = null; selAp = null; apInfo.clear(); slots.clear(); } // a new centre: nothing of the old place stays
          data = j; got = Date.now(); failed = false;
        }
      } else failed = true;
    } catch (e) { failed = true; /* offline: the page says so */ }
    if (data) pollTerrain();
    draw();
  }
  async function pollTerrain() {
    const want = data.lat.toFixed(3) + '-' + data.lon.toFixed(3) + '-' + Math.round(data.radius_km);
    if ((ter && ter.key === want) || Date.now() - terTry < 4000) return;
    terTry = Date.now();
    try {
      const r = await fetch('/api/radar/terrain');
      if (r.ok) { const j = await r.json(); if (j.ready && j.key === want) { ter = j; terKey = ''; draw(); } }
    } catch (e) { /* no terrain: nothing breaks */ }
  }
  function getInfo(a) {
    const e = info.get(a.id);
    if (e && Date.now() - e.t < 30 * 60000) return e.v;
    if (!e || !e.busy) {
      info.set(a.id, { t: e ? e.t : 0, v: e ? e.v : null, busy: true });
      fetch('/api/radar/info?hex=' + encodeURIComponent(a.id) + '&cs=' + encodeURIComponent(a.call || '')).then(r => r.ok ? r.json() : null)
        .then(v => { info.set(a.id, { t: Date.now(), v }); draw(); }).catch(() => info.set(a.id, { t: Date.now(), v: null }));
    }
    return e ? e.v : null;
  }

  // the details of one airport (city, runways, frequencies, traffic now): asked when it is tapped, renewed every 10 s while it stays selected
  function getAp(icao) {
    const e = apInfo.get(icao);
    if ((!e || (Date.now() - e.t > 10000 && !e.busy))) {
      apInfo.set(icao, { t: e ? e.t : 0, v: e ? e.v : null, busy: true });
      fetch('/api/radar/airport?icao=' + encodeURIComponent(icao)).then(r => r.ok ? r.json() : null)
        .then(v => { apInfo.set(icao, { t: Date.now(), v: v || (apInfo.get(icao) || {}).v || null }); draw(); }).catch(() => apInfo.set(icao, { t: Date.now(), v: (apInfo.get(icao) || {}).v || null }));
    }
    return e ? e.v : null;
  }

  // the aircraft outline for the detail panel (Plane Watch art, fetched by the frame on first use): only for the selected aircraft
  const sils = new Map();
  function getSil(a) {
    if (!a.type && !a.cat) return null;
    const k = (a.type || '') + '-' + (a.cat || ''); let e = sils.get(k);
    if (!e) {
      e = { img: null, ok: false, t: Date.now(), tint: null }; sils.set(k, e);
      const im = new Image();
      im.onload = () => { e.ok = true; draw(); };
      im.onerror = () => { e.t = Date.now(); };
      im.src = '/api/radar/silhouette?' + (a.type ? 't=' + encodeURIComponent(a.type) + '&' : '') + (a.cat ? 'c=' + encodeURIComponent(a.cat) : '');
      e.img = im;
    } else if (!e.ok && e.img.complete && Date.now() - e.t > 5 * 60000) sils.delete(k); // no art (or no network) last time: look again later
    return e.ok ? e : null;
  }
  // the outline drawn nose-up in the theme's aircraft colour, at s px
  function drawSil(e, x, y, s) {
    const d = devicePixelRatio || 1, px = Math.round(s * d);
    if (!e.tint || e.tint.col !== T.air || e.tint.px !== px) {
      const c = document.createElement('canvas'); c.width = c.height = px;
      const g = c.getContext('2d'); g.drawImage(e.img, 0, 0, px, px);
      g.globalCompositeOperation = 'source-in'; g.fillStyle = T.air; g.fillRect(0, 0, px, px);
      e.tint = { col: T.air, px, cv: c };
    }
    ctx.drawImage(e.tint.cv, x, y, s, s);
  }

  function size() {
    const d = devicePixelRatio || 1, w = cv.clientWidth, h = cv.clientHeight;
    if (cv.width !== Math.round(w * d) || cv.height !== Math.round(h * d)) { cv.width = Math.round(w * d); cv.height = Math.round(h * d); }
    ctx.setTransform(d, 0, 0, d, 0, 0);
    return [w, h, d];
  }

  // ---- label placement -------------------------------------------------------------------------------
  const DIRS = { ac: [[1, -1], [1, 1], [-1, -1], [-1, 1], [0, -1], [0, 1], [1, 0], [-1, 0]], ap: [[1, 1], [1, -1], [-1, 1], [-1, -1], [0, 1], [0, -1], [1, 0], [-1, 0]] };
  const ov = (a, b) => Math.max(0, Math.min(a.x + a.w, b.x + b.w) - Math.max(a.x, b.x)) * Math.max(0, Math.min(a.y + a.h, b.y + b.h) - Math.max(a.y, b.y));
  // the best box for one label size: {i, col (collision area), score}
  function bestSlot(it, w, h, placed, obst, B, prevI, dists) {
    let best = null, prev = null;
    const dirs = DIRS[it.kind];
    for (let i = 0; i < dirs.length * dists.length; i++) {
      const [dx, dy] = dirs[i % dirs.length], d = dists[Math.floor(i / dirs.length)];
      const r = { w, h, x: dx > 0 ? it.x + d : dx < 0 ? it.x - d - w : it.x - w / 2, y: dy > 0 ? it.y + d : dy < 0 ? it.y - d - h : it.y - h / 2 };
      let col = 0;
      for (const p of placed) col += ov(r, p) * 4;
      for (const p of obst) col += ov(r, p) * 2;
      const off = w * h - ov(r, { x: B.x, y: B.y, w: B.w, h: B.h });
      const c = { i, r, col, score: col + off * 20 + i * .5 };
      if (i === prevI && col === 0 && off === 0) prev = c;
      if (!best || c.score < best.score) best = c;
    }
    return prev || best;
  }
  function fit(it, placed, obst, B) {
    const pre = slots.get(it.key), dists = [it.u * 1.6, it.u * 2.8]; // close to the mark: no free slot near = no label
    const vars = it.lines.length > 1 && !it.keep ? (it.one ? [[it.lines[0]]] : [it.lines, [it.lines[0]]]) : [it.lines];
    let pick = null;
    vars.forEach((ls, vi) => {
      const w = Math.max(...ls.map(l => l.w)) + 4, h = it.fs * 1.15 * ls.length + 3;
      const c = bestSlot(it, w, h, placed, obst, B, pre && pre.v === vi ? pre.i : -1, dists);
      c.v = vi; c.ls = ls;
      if (!pick || (pick.col > 0 && c.col < pick.col)) pick = c;
    });
    if (pick.col > 0 && !it.keep) { slots.delete(it.key); return null; }
    slots.set(it.key, { i: pick.i, v: pick.v });
    const r = pick.r;
    r.x = Math.min(Math.max(r.x, B.x + 1), B.x + B.w - r.w - 1); r.y = Math.min(Math.max(r.y, B.y + 1), B.y + B.h - r.h - 1);
    placed.push(r);
    return { r, ls: pick.ls };
  }
  function drawLabel(it, f, alpha) {
    const { r, ls } = f;
    ctx.globalAlpha = alpha;
    ctx.fillStyle = T.bg + 'bb'; ctx.fillRect(r.x, r.y, r.w, r.h);
    // a thin connector from the mark whenever the box does not touch it
    const nx = Math.min(Math.max(it.x, r.x), r.x + r.w), ny = Math.min(Math.max(it.y, r.y), r.y + r.h), g = Math.hypot(nx - it.x, ny - it.y);
    if (g > it.mr + 1) { ctx.strokeStyle = it.col; ctx.globalAlpha = alpha * .5; ctx.lineWidth = 1; const k = it.mr / g; ctx.beginPath(); ctx.moveTo(it.x + (nx - it.x) * k, it.y + (ny - it.y) * k); ctx.lineTo(nx, ny); ctx.stroke(); ctx.globalAlpha = alpha; }
    glowOn(it.col);
    ls.forEach((l, i) => { ctx.font = (i === 0 && it.bold ? 'bold ' : '') + it.fs + 'px ' + FONT; text(l.s, r.x + 2, r.y + it.fs * (1.15 * i + 1), it.col); });
    glowOff();
    ctx.globalAlpha = 1;
  }

  // ---- terrain ---------------------------------------------------------------------------------------
  function drawTerrain(w, h, d, proj, cx, cy, R) {
    const key = [w, h, d, cx, cy, R, themeName, data.lat, data.lon, data.radius_km, ter && ter.key].join('|');
    if (key !== terKey) {
      terKey = key;
      if (!terCv) terCv = document.createElement('canvas');
      terCv.width = Math.round(w * d); terCv.height = Math.round(h * d);
      const c = terCv.getContext('2d'); c.setTransform(d, 0, 0, d, 0, 0);
      if (T.dots) { // an evenly spaced dot grid behind everything
        const sp = Math.max(14, R / 10); c.fillStyle = T.main; c.globalAlpha = .22;
        for (let x = cx % sp; x < w; x += sp) for (let y = cy % sp; y < h; y += sp) c.fillRect(x - .6, y - .6, 1.2, 1.2);
        c.globalAlpha = 1;
      }
      if (ter && ter.levels) {
        c.save(); c.beginPath(); c.arc(cx, cy, R, 0, 7); c.clip(); c.lineJoin = 'round';
        for (const lv of ter.levels) {
          c.strokeStyle = lv.coast ? T.coast : T.ter; c.lineWidth = lv.coast ? 1.4 : 1;
          c.beginPath();
          for (const ln of lv.lines) {
            for (let i = 0; i < ln.length; i += 2) { const [x, y] = proj(ln[i], ln[i + 1]); i ? c.lineTo(x, y) : c.moveTo(x, y); }
          }
          c.stroke();
        }
        c.restore();
      }
      if (T.scan) { c.fillStyle = 'rgba(0,0,0,.2)'; for (let y = 0; y < h; y += 3) c.fillRect(0, y, w, 1); } // faint scanlines, drawn once with the terrain
    }
    if (ter || T.dots || T.scan) ctx.drawImage(terCv, 0, 0, w, h);
  }

  // ---- the panel -------------------------------------------------------------------------------------
  const clip = (s, maxW) => { if (ctx.measureText(s).width <= maxW) return s; while (s.length > 1 && ctx.measureText(s + '…').width > maxW) s = s.slice(0, -1); return s + '…'; };

  function rows(a, ex, units, el, geo) {
    const m = units === 'metric', rngKm = ex.dist, rng = m ? rngKm : rngKm / KM_PER_NM;
    const alt = a.ground ? 'GND' : fmtAlt(a, units) + (a.geo != null && !a.ground ? ' (' + tr('s.rGeo') + ' ' + (m ? Math.round(a.geo * .3048 / 10) * 10 + ' m' : num(a.geo) + ' ft') + ')' : '');
    const vr = a.vr == null ? DASH : (a.vr > 0 ? '+' : '') + (m ? (a.vr * .00508).toFixed(1) + ' m/s' : num(a.vr) + ' ft/min');
    const ii = geo || {};
    return [
      [tr('s.rRange'), (rng < 10 ? rng.toFixed(1) : Math.round(rng)) + (m ? ' km' : ' nm') + ' / ' + String(Math.round(ex.brg)).padStart(3, '0') + '°'],
      [tr('s.rAlt'), alt],
      [tr('s.rSpd'), Math.round(a.gs) + ' kt / ' + Math.round(a.gs * KM_PER_NM) + ' km/h'],
      [tr('s.rVs'), vr],
      [tr('s.rTrk'), Math.round(a.trk) + '°'],
      [tr('s.rSq'), a.sqk || DASH],
      [tr('s.rReg'), (a.reg || DASH) + ' / ' + a.id.toUpperCase()],
      [tr('s.rOp'), ii.operator || a.op || DASH],
      [tr('s.rFrom'), (ii.from !== ii.to && ii.from) || DASH], // same both ends: a stale route record, not a real one
      [tr('s.rTo'), (ii.from !== ii.to && ii.to) || DASH],
      [tr('s.rAge'), Math.round(a.age + el) + ' s'],
    ];
  }
  // the panel's background, edge, title, small line under it and close button; returns the close button's left edge
  function panelFrame(P, wide, fp, pad, title, sub, col) {
    ctx.fillStyle = T.panel; ctx.fillRect(P.x, P.y, P.w, P.h);
    ctx.strokeStyle = T.line; ctx.lineWidth = 1; ctx.beginPath();
    wide ? (ctx.moveTo(P.x + .5, P.y), ctx.lineTo(P.x + .5, P.y + P.h)) : (ctx.moveTo(P.x, P.y + .5), ctx.lineTo(P.x + P.w, P.y + .5)); ctx.stroke();
    ctx.font = `bold ${fp * 1.7}px ${FONT}`; text(clip(title, P.w - pad * 2 - 90), P.x + pad, P.y + pad + fp * 1.5, col, 'left', true);
    ctx.font = `${fp * .9}px ${FONT}`;
    text(clip(sub, P.w - pad * 2 - 40), P.x + pad, P.y + pad + fp * 2.9, T.dimTx);
    const cs = 30, cbx = P.x + P.w - cs - 4, cby = P.y + 4;
    ctx.strokeStyle = T.main; ctx.lineWidth = 1.5; ctx.beginPath();
    ctx.moveTo(cbx + 9, cby + 9); ctx.lineTo(cbx + cs - 9, cby + cs - 9); ctx.moveTo(cbx + cs - 9, cby + 9); ctx.lineTo(cbx + 9, cby + cs - 9); ctx.stroke();
    hits.push({ type: 'close', x: cbx, y: cby, w: cs, h: cs });
    return { cbx };
  }
  const SURF = { asphalt: 's.sfAsphalt', concrete: 's.sfConcrete', grass: 's.sfGrass', gravel: 's.sfGravel' };
  const FREQ = [['TWR', 's.rApTwr'], ['GND', 's.rApGnd'], ['ATIS', 's.rApAtis'], ['APP', 's.rApApp']];
  // the airport's rows: fixed ones first, then runways and frequencies (the part cut with "+N more" when the panel is short), then the traffic
  function apRows(ap, inf, units, dist, brg) {
    const m = units === 'metric', i = inf || {}, head = [], mid = [];
    const rng = m ? dist : dist / KM_PER_NM;
    let country = i.country || '';
    try { if (country) country = new Intl.DisplayNames([typeof LANG === 'string' ? LANG : 'en'], { type: 'region' }).of(country) || country; } catch (e) { /* the code stays */ }
    if (i.city) head.push([tr('s.rApCity'), i.city]);
    if (country) head.push([tr('s.rApCountry'), country]);
    if (i.elev_ft != null) head.push([tr('s.rApElev'), m ? Math.round(i.elev_ft * .3048) + ' m' : num(i.elev_ft) + ' ft']);
    head.push([tr('s.rRange'), (rng < 10 ? rng.toFixed(1) : Math.round(rng)) + (m ? ' km' : ' nm') + ' / ' + String(Math.round(brg)).padStart(3, '0') + '°']);
    head.push([tr('s.rApType'), tr(ap.big ? 's.rApLarge' : 's.rApMedium')]);
    for (const r of i.rwys || []) {
      const p = [r.id || DASH];
      if (r.len_ft) p.push(m ? Math.round(r.len_ft * .3048) + ' m' : num(r.len_ft) + ' ft');
      if (SURF[r.surface]) p.push(tr(SURF[r.surface]));
      mid.push([tr('s.rApRwy'), p.join(' · ')]);
    }
    for (const [t, k] of FREQ) { const f = (i.freqs || []).filter(q => q.type === t).slice(0, 3).map(q => q.mhz); if (f.length) mid.push([tr(k), f.join(', ')]); }
    const tail = i.traffic != null ? [[tr('s.rApTraffic'), String(i.traffic)]] : [];
    return { head, mid, tail, n: head.length + mid.length + tail.length };
  }
  function drawAirportPanel(ap, ex, P, wide, units) {
    const fp = Math.max(11, Math.min(14, cv.clientWidth / 60)), pad = 12, rh = fp * 1.6;
    const inf = getAp(ap.icao);
    panelFrame(P, wide, fp, pad, ap.icao + (inf && inf.iata ? ' · ' + inf.iata : ''), ap.name || DASH, ap.big ? T.apBig : T.apSmall);
    const r = apRows(ap, inf, units, ex.dist, ex.brg), cols = wide ? 1 : 2, y0 = P.y + pad + fp * 3.6, cw = (P.w - pad * 2) / cols;
    const cap = cols * Math.max(2, Math.floor((P.h - (y0 - P.y) - fp * 1.6) / rh));
    let mid = r.mid;
    if (r.n > cap) { const keep = Math.max(0, cap - r.head.length - r.tail.length - 1); mid = r.mid.slice(0, keep).concat([['', tr('s.rMore', { n: r.mid.length - keep })]]); }
    [...r.head, ...mid, ...r.tail].forEach(([k, v], i) => {
      const c = i % cols, rr = Math.floor(i / cols), x = P.x + pad + c * cw, y = y0 + rr * rh + fp;
      if (!k) { ctx.font = `${fp * .9}px ${FONT}`; text(v, x + cw - 8, y, T.dimTx, 'right'); return; }
      ctx.font = `${fp * .9}px ${FONT}`; text(k, x, y, T.dimTx);
      const kw = ctx.measureText(k).width + 8; ctx.font = `${fp}px ${FONT}`;
      text(clip(v, cw - kw - 8), x + cw - 8, y, T.main, 'right');
    });
    ctx.font = `${fp * .7}px ${FONT}`; text(tr('s.rApCredit'), P.x + pad, P.y + P.h - 5, T.dimTx);
  }
  function drawPanel(a, ex, P, wide, units, el) {
    const fp = Math.max(11, Math.min(14, cv.clientWidth / 60)), pad = 12, rh = fp * 1.6;
    const { cbx } = panelFrame(P, wide, fp, pad, a.call || a.id.toUpperCase(), [a.type, a.desc].filter(Boolean).join(' · ') || DASH, T.air);
    const sil = getSil(a), ss = Math.min(fp * 3.3, 48);
    if (sil && !wide) drawSil(sil, cbx - 6 - ss, P.y + pad - 2, ss);
    const geo = getInfo(a), list = rows(a, ex, units, el, geo);
    ctx.font = `${fp}px ${FONT}`;
    const cols = wide ? 1 : 2, y0 = P.y + pad + fp * 3.6, cw = (P.w - pad * 2) / cols;
    if (sil && wide) { // the side panel has room under the rows: a large outline there
      const top = y0 + list.length * rh + fp * 2, bs = Math.round(Math.min(P.w - pad * 4, P.y + P.h - top - fp * 2.5));
      if (bs > 40) drawSil(sil, P.x + (P.w - bs) / 2, top, bs);
    }
    list.forEach(([k, v], i) => {
      const c = i % cols, r = Math.floor(i / cols), x = P.x + pad + c * cw, y = y0 + r * rh + fp;
      ctx.font = `${fp * .9}px ${FONT}`; text(k, x, y, T.dimTx);
      const kw = ctx.measureText(k).width + 8; ctx.font = `${fp}px ${FONT}`;
      text(clip(v, cw - kw - 8), x + cw - 8, y, T.main, 'right');
    });
    if (sil && y0 + Math.ceil(list.length / cols) * rh + fp * .9 <= P.h + P.y) { // the credit, only when there is room under the rows
      ctx.font = `${fp * .7}px ${FONT}`; text(tr('s.rCredit'), P.x + pad, P.y + P.h - 5, T.dimTx);
    }
  }
  function panelHeight(wide, avail, n = 11) {
    const fp = Math.max(11, Math.min(14, cv.clientWidth / 60));
    return wide ? avail : Math.min(avail * .6, 12 + fp * 3.6 + Math.ceil(n / 2) * fp * 1.6 + 10 + fp * .9);
  }

  // ---- the page --------------------------------------------------------------------------------------
  function draw() {
    if (!on || !cv) return;
    const [w, h, d] = size();
    const cfgT = data && data.theme, want = (data && data.night_auto && window.RADAR_DIM) ? 'night' : (cfgT || 'phosphor');
    if (want !== themeName) { themeName = want; T = THEMES[want] || THEMES.phosphor; FONT = T.font || BASE_FONT; if (T.font && document.fonts) document.fonts.load('12px "Share Tech Mono"').then(() => { terKey = ''; draw(); }, () => {}); const pe = cv.parentElement; if (pe) { pe.style.background = T.bg; pe.style.color = T.main; pe.style.setProperty('--rBtnBg', T.bg); pe.style.setProperty('--rBtnLine', T.ring); } } // the back and settings buttons follow the theme
    ctx.fillStyle = T.bg; ctx.fillRect(0, 0, w, h);
    hits = [];
    ctx.font = `${Math.min(w, h) / 100 * 2.4}px ${FONT}`;
    if (!data) { text(tr(failed ? 's.radarDown' : 's.radarLoading'), w / 2, h / 2, T.main, 'center'); return; }
    const units = data.units, rk = data.radius_km, el = (Date.now() - got) / 1000;
    const all = (data.aircraft || []).filter(a => a.age + el <= 60 && Math.hypot((a.lon - data.lon) * Math.cos(data.lat * DEG), a.lat - data.lat) * 111.19 <= data.radius_km * 1.1);
    const sel = all.find(a => a.id === selected) || null;
    if (!sel) selected = null;
    const selA = !sel && selAp ? (data.airports || []).find(p => p.icao === selAp) || null : null;
    if (!selA) selAp = null;
    const gear = document.getElementById('rGear'); if (gear) gear.hidden = !!(sel || selA); // the panel takes that corner
    // the strip along the bottom: the 5 nearest aircraft
    const kmx = (la, lo) => [(lo - data.lon) * Math.cos(data.lat * DEG) * 111.19, (la - data.lat) * 111.19];
    const adv = (a, sec) => {
      const kms = a.gs * KM_PER_NM / 3600, trk = a.trk * DEG;
      return [a.lat + Math.cos(trk) * kms * sec / 111.19, a.lon + Math.sin(trk) * kms * sec / (111.19 * Math.cos(a.lat * DEG))];
    };
    const ext = a => { const [la, lo] = adv(a, a.age + el), [dx, dy] = kmx(la, lo); return { la, lo, dist: Math.hypot(dx, dy), brg: (Math.atan2(dx, dy) / DEG + 360) % 360 }; };
    const E = new Map(all.map(a => [a.id, ext(a)]));
    const near = all.slice().sort((a, b) => E.get(a.id).dist - E.get(b.id).dist);
    const fp = Math.max(11, Math.min(14, w / 60)), sh = all.length ? fp * 4.2 : 0;
    // layout: radar area, side panel or bottom sheet
    const wideScreen = w >= 640 && w > h * 1.1;
    let region = { x: 0, y: 0, w, h: h - sh }, P = null;
    if (sel || selA) {
      if (wideScreen) { const pw = Math.min(Math.max(w * .3, 260), 360); P = { x: w - pw, y: 0, w: pw, h: h - sh }; region.w = w - pw; }
      else { const ph = panelHeight(false, h - sh, selA ? apRows(selA, (apInfo.get(selA.icao) || {}).v, units, 0, 0).n : 11); P = { x: 0, y: h - sh - ph, w, h: ph }; region.h = h - sh - ph; }
    }
    const u = Math.min(region.w, region.h) / 100, cx = region.x + region.w / 2, cy = region.y + region.h / 2, R = Math.min(region.w, region.h) / 2 - u * 7, k = R / rk;
    const proj = (la, lo) => [cx + (lo - data.lon) * Math.cos(data.lat * DEG) * 111.19 * k, cy - (la - data.lat) * 111.19 * k];
    // label size: 25% under the old base, smaller as the screen fills (5 aircraft or fewer: full, 20 or more: 70%), never under 10 px; the tapped one keeps the base
    const crowd = 1 - .3 * Math.min(1, Math.max(0, (all.length - 5) / 15)), fsSel = Math.max(10, u * 1.73), fs = Math.max(10, u * 1.73 * crowd), fsAp = Math.max(10, u * 1.8 * crowd);
    ctx.font = `${fsAp}px ${FONT}`;
    if (T.vig) { const g = ctx.createRadialGradient(cx, cy, 0, cx, cy, Math.max(w, h) * .62); g.addColorStop(0, T.vig[0]); g.addColorStop(1, T.vig[1]); ctx.fillStyle = g; ctx.fillRect(0, 0, w, h); }
    drawTerrain(w, h, d, proj, cx, cy, R);
    const obst = [], B = region, box = (x, y, r) => obst.push({ x: x - r, y: y - r, w: r * 2, h: r * 2 });
    // range rings, labelled in nm or km
    ctx.lineWidth = 1; ctx.strokeStyle = T.ring; glowOn(T.ring);
    for (let i = 1; i <= 4; i++) {
      const r = R * i / 4;
      if (T.dash) ctx.setLineDash([u * .7, u * .9]);
      ctx.beginPath(); ctx.arc(cx, cy, r, 0, 7); ctx.stroke(); ctx.setLineDash([]);
      const v = units === 'metric' ? rk * i / 4 : rk * i / 4 / KM_PER_NM, s = Math.round(v) + (units === 'metric' ? ' km' : ' nm');
      text(s, cx + u * .8, cy - r + u * 2.6, T.ringTx);
      obst.push({ x: cx + u * .8, y: cy - r + u * .4, w: ctx.measureText(s).width, h: u * 2.6 });
    }
    glowOff();
    ctx.beginPath(); ctx.moveTo(cx - R, cy); ctx.lineTo(cx + R, cy); ctx.moveTo(cx, cy - R); ctx.lineTo(cx, cy + R); ctx.stroke();
    if (T.brg) { // compass numbers around the outer ring, every 15 degrees
      glowOn(T.main); ctx.font = `${u * 1.5}px ${FONT}`; ctx.strokeStyle = T.main;
      for (let b = 0; b < 360; b += 15) {
        const a = b * DEG, sn = Math.sin(a), cs = -Math.cos(a);
        ctx.beginPath(); ctx.moveTo(cx + sn * R, cy + cs * R); ctx.lineTo(cx + sn * (R + u * (b % 90 ? .6 : 1.1)), cy + cs * (R + u * (b % 90 ? .6 : 1.1))); ctx.stroke();
        text(String(b).padStart(3, '0'), cx + sn * (R + u * 2.6), cy + cs * (R + u * 2.6) + u * .55, T.ringTx, 'center');
      }
      glowOff(); ctx.font = `${fsAp}px ${FONT}`;
    } else {
      text('N', cx, cy - R - u * 1.6, T.main, 'center', true);
      ctx.strokeStyle = T.main; ctx.beginPath(); ctx.moveTo(cx, cy - R); ctx.lineTo(cx, cy - R - u * 1.2); ctx.stroke();
    }
    ctx.strokeStyle = T.ringTx; ctx.beginPath(); ctx.arc(cx, cy, u * .7, 0, 7); ctx.stroke(); box(cx, cy, u);
    // airports: the symbol and runways to scale (the code is placed after the aircraft)
    const aps = [];
    for (const ap of data.airports || []) {
      const [x, y] = proj(ap.lat, ap.lon), col = ap.big ? T.apBig : T.apSmall;
      ctx.strokeStyle = col; ctx.lineWidth = 1.5;
      for (const rw of ap.rwy || []) {
        const a = proj(rw[0], rw[1]), b = proj(rw[2], rw[3]), n = Math.max(1, Math.ceil(Math.hypot(b[0] - a[0], b[1] - a[1]) / (u * .8)));
        ctx.beginPath(); ctx.moveTo(a[0], a[1]); ctx.lineTo(b[0], b[1]); ctx.stroke();
        for (let i = 0; i <= n; i++) box(a[0] + (b[0] - a[0]) * i / n, a[1] + (b[1] - a[1]) * i / n, 2.5);
      }
      ctx.beginPath();
      if (T.poly) { ctx.moveTo(x - u * 1.1, y + u * .75); ctx.lineTo(x + u * 1.1, y + u * .75); ctx.lineTo(x + u * .65, y - u * .75); ctx.lineTo(x - u * .65, y - u * .75); ctx.closePath(); } else ctx.arc(x, y, u, 0, 7);
      ctx.stroke(); box(x, y, u * 1.2);
      if (selA && ap.icao === selA.icao) { ctx.strokeStyle = T.sel; ctx.lineWidth = 1.5; ctx.beginPath(); ctx.arc(x, y, u * 2.2, 0, 7); ctx.stroke(); ctx.lineWidth = 1; box(x, y, u * 2.3); }
      hits.push({ ap: ap.icao, x, y, r: Math.max(u * 2, 16) }); // a little more than the symbol
      aps.push({ ap, x, y, col });
    }
    ctx.lineWidth = 1;
    // aircraft: a thin trail (fading to the old end) and a small mark; no heading is shown
    const labels = [];
    for (const a of all) {
      const t = a.age + el, e = E.get(a.id), [px, py] = proj(e.la, e.lo), isSel = a.id === selected;
      const fade = t > 20 ? Math.max(.35, 1 - (t - 20) / 60) : 1, col = a.ground ? T.gnd : T.air;
      const tl = a.ground && !isSel ? [] : (isSel ? a.trail : (a.trail || []).slice(-24)) || [];
      if (tl.length) {
        const pts = tl.map(p => proj(p[0], p[1])); pts.push([px, py]);
        ctx.strokeStyle = col; ctx.lineWidth = isSel ? 1.4 : 1; ctx.lineCap = 'round';
        const top = isSel ? .9 : .6;
        for (let i = 1; i < pts.length; i++) { ctx.globalAlpha = fade * (.08 + (top - .08) * i / (pts.length - 1)); ctx.beginPath(); ctx.moveTo(pts[i - 1][0], pts[i - 1][1]); ctx.lineTo(pts[i][0], pts[i][1]); ctx.stroke(); }
        ctx.lineWidth = 1; ctx.lineCap = 'butt';
      }
      ctx.globalAlpha = fade;
      const mr = u * (T.hollow ? .6 : T.big ? .95 : .7); glowOn(col);
      // a small triangle, nose along the track (an unknown or ground track points north)
      const tr0 = (a.trk || 0) * DEG, s0 = Math.sin(tr0), c0 = Math.cos(tr0), L = mr * 1.6, W = mr * 1.05;
      ctx.beginPath(); ctx.moveTo(px + s0 * L, py - c0 * L);
      ctx.lineTo(px - s0 * L * .7 - c0 * W, py + c0 * L * .7 - s0 * W);
      ctx.lineTo(px - s0 * L * .7 + c0 * W, py + c0 * L * .7 + s0 * W); ctx.closePath();
      if (a.ground || T.hollow) { ctx.strokeStyle = col; ctx.lineWidth = T.hollow ? 1.6 : 1; ctx.lineJoin = 'miter'; ctx.stroke(); ctx.lineWidth = 1; } // outline themes, and aircraft on the ground
      else { ctx.fillStyle = col; ctx.fill(); }
      glowOff(); box(px, py, mr * 1.4);
      if (isSel) { ctx.globalAlpha = 1; ctx.strokeStyle = T.sel; ctx.lineWidth = 1.5; ctx.beginPath(); ctx.arc(px, py, u * 2.2, 0, 7); ctx.stroke(); ctx.lineWidth = 1; box(px, py, u * 2.3); }
      ctx.globalAlpha = 1;
      const h0 = { id: a.id, x: px, y: py, bx: px, by: py, bw: 0, bh: 0 };
      hits.push(h0);
      if (a.ground && !isSel) continue; // parked and taxiing aircraft: the mark only, until tapped
      labels.push({ a, h0, x: px, y: py, mr: isSel ? u * 2.2 : mr, col, fade, isSel, dist: e.dist });
    }
    // data blocks: the tapped aircraft first, then the nearest. Busy screen (over 8 aircraft) or no room: the callsign only
    labels.sort((p, q) => (q.isSel - p.isSel) || p.dist - q.dist);
    const placed = [], busy = labels.length > 8;
    for (const L of labels) {
      const a = L.a, f0 = L.isSel ? fsSel : fs, l1 = U(a.call || a.id.toUpperCase()), l2 = U(fmtAlt(a, units) + '  ' + fmtSpd(a, units));
      ctx.font = `bold ${f0}px ${FONT}`; const w1 = ctx.measureText(l1).width;
      ctx.font = `${f0}px ${FONT}`; const w2 = ctx.measureText(l2).width;
      const it = { kind: 'ac', key: 'a:' + a.id, x: L.x, y: L.y, u, mr: L.mr, fs: f0, col: L.col, bold: true, keep: L.isSel, one: busy, lines: [{ s: l1, w: w1 }, { s: l2, w: w2 }] };
      const f = fit(it, placed, obst, B);
      if (!f) continue;
      drawLabel(it, f, L.fade);
      L.h0.bx = f.r.x; L.h0.by = f.r.y; L.h0.bw = f.r.w; L.h0.bh = f.r.h;
    }
    // airport codes, after the aircraft
    ctx.font = `${fsAp}px ${FONT}`;
    for (const p of aps) {
      const it = { kind: 'ap', key: 'p:' + p.ap.icao, x: p.x, y: p.y, u, mr: u + 1, fs: fsAp, col: p.col, lines: [{ s: U(p.ap.icao), w: ctx.measureText(U(p.ap.icao)).width }] };
      const f = fit(it, placed, obst, B);
      if (f) drawLabel(it, f, 1);
    }
    ctx.globalAlpha = 1;
    const down = failed || (!data.ok && !data.loading); // the last poll got nothing, here or at the networks
    if (data.loading && !failed) text(tr('s.radarLoading'), region.x + region.w / 2, region.y + region.h - u * 1.5, T.main, 'center');
    else if (down) { ctx.font = `${all.length ? fsAp * .85 : fsAp}px ${FONT}`; text(tr('s.radarDown'), region.x + region.w / 2, region.y + region.h - u * 1.5, T.warn, 'center'); } // aircraft under 60 s old stay drawn; the notice is then small
    else if (!all.length) text(tr('s.radarNone'), region.x + region.w / 2, region.y + region.h - u * 1.5, T.main, 'center');
    if (sel) drawPanel(sel, E.get(sel.id), P, wideScreen, units, el);
    else if (selA) { const [dx, dy] = kmx(selA.lat, selA.lon); drawAirportPanel(selA, { dist: Math.hypot(dx, dy), brg: (Math.atan2(dx, dy) / DEG + 360) % 360 }, P, wideScreen, units); }
    if (P) hits.push({ type: 'panel', x: P.x, y: P.y, w: P.w, h: P.h });
    // the strip
    if (sh) {
      const y0 = h - sh, n = Math.min(5, near.length, Math.max(2, Math.floor(w / 120))), cw = w / n;
      ctx.fillStyle = T.panel; ctx.fillRect(0, y0, w, sh);
      ctx.strokeStyle = T.line; ctx.beginPath(); ctx.moveTo(0, y0 + .5); ctx.lineTo(w, y0 + .5); ctx.stroke();
      near.filter(a => !a.ground).slice(0, n).forEach((a, i) => {
        const x = i * cw, e = E.get(a.id), dd = units === 'metric' ? e.dist : e.dist / KM_PER_NM, isS = a.id === selected;
        if (isS) { ctx.fillStyle = T.line; ctx.fillRect(x + 1, y0 + 1, cw - 2, sh - 1); }
        ctx.font = `bold ${fp}px ${FONT}`; text(clip(a.call || a.id.toUpperCase(), cw - 12), x + 8, y0 + fp * 1.3, T.air, 'left', true);
        ctx.font = `${fp * .9}px ${FONT}`;
        text(clip((a.type || DASH) + ' · ' + (dd < 10 ? dd.toFixed(1) : Math.round(dd)) + (units === 'metric' ? ' km' : ' nm'), cw - 12), x + 8, y0 + fp * 2.5, T.main);
        text(clip(fmtAlt(a, units), cw - 12), x + 8, y0 + fp * 3.6, T.dimTx);
        hits.push({ type: 'strip', id: a.id, x, y: y0, w: cw, h: sh });
      });
    }
  }

  function text(s, x, y, col, align = 'left', bold = false) {
    ctx.fillStyle = col; ctx.textAlign = align;
    if (bold && !/^bold/.test(ctx.font)) { const f = ctx.font; ctx.font = 'bold ' + f; ctx.fillText(s, x, y); ctx.font = f; } else ctx.fillText(s, x, y);
    ctx.textAlign = 'left';
  }

  function tap(e) {
    const r = cv.getBoundingClientRect(), x = e.clientX - r.left, y = e.clientY - r.top, inR = h => x >= h.x && x <= h.x + h.w && y >= h.y && y <= h.y + h.h;
    const ui = hits.filter(h => h.type);
    const c = ui.find(h => h.type === 'close' && inR(h));
    if (c) { selected = null; selAp = null; return draw(); }
    const s = ui.find(h => h.type === 'strip' && inR(h));
    if (s) { selected = s.id; selAp = null; return draw(); }
    if (ui.some(h => h.type === 'panel' && inR(h))) return;
    let best = null, bd = 1e9, bap = null, bad = 1e9;
    for (const h of hits) {
      if (h.type) continue;
      if (h.ap) { const dd = Math.hypot(h.x - x, h.y - y); if (dd < h.r && dd < bad) { bap = h.ap; bad = dd; } continue; }
      const inBlock = h.bw && x >= h.bx && x <= h.bx + h.bw && y >= h.by && y <= h.by + h.bh, dd = inBlock ? 0 : Math.hypot(h.x - x, h.y - y);
      if (dd < 36 && dd < bd) { best = h.id; bd = dd; }
    }
    if (best && !(bap && bad + 6 < bd)) { selAp = null; selected = best === selected ? null : best; } // an aircraft over an airport wins unless the airport is clearly nearer
    else if (bap) { selected = null; selAp = bap === selAp ? null : bap; }
    else { selected = null; selAp = null; }
    draw();
  }

  return {
    start(canvas, onTouch) {
      cv = canvas; ctx = cv.getContext('2d'); on = true; data = null; failed = false; ter = null; terTry = 0; selected = null; selAp = null; apInfo.clear(); themeName = ''; terKey = ''; slots.clear();
      if (!cv._tap) { cv._tap = true; cv.addEventListener('pointerup', e => { onTouch?.(); tap(e); }); }
      clearInterval(pollT); clearInterval(drawT);
      poll(); pollT = setInterval(poll, 5000); drawT = setInterval(draw, 1000);
    },
    stop() { on = false; clearInterval(pollT); clearInterval(drawT); },
    draw,
  };
})();
