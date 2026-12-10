'use strict';
// the frame — settings (phone/PC on the network or Tailscale, and the touchscreen itself),
// plus the first-run setup. Texts live in i18n.js.
const $ = s => document.querySelector(s);
const el = (tag, { dataset, ...props } = {}, ...kids) => { const e = Object.assign(document.createElement(tag), props); Object.assign(e.dataset, dataset || {}); e.append(...kids.filter(k => k !== null && k !== undefined && k !== false)); return e; };
const api = async (path, body, method) => {
  const r = await fetch(path, body === undefined && !method ? {} :
    { method: method || 'POST', headers: { 'X-Frame': '1', 'Content-Type': 'application/json' }, body: body === undefined ? undefined : JSON.stringify(body) });
  if (r.status === 401) { showLogin(); throw new Error(tr('err.login')); }
  if (!r.ok) throw new Error(errText((await r.text()).trim() || r.statusText));
  return r.status === 204 || r.status === 202 ? null : r.json();
};
let toastT;
const toast = t => { $('#toast').textContent = t; $('#toast').hidden = false; clearTimeout(toastT); toastT = setTimeout(() => $('#toast').hidden = true, 2600); };
// a question in the page (the screen's browser shows no system dialogs): resolves true/false, or the typed text with {input}
function ask(msg, { danger = false, input = null, ok: okText } = {}) {
  return new Promise(res => {
    const f = input !== null ? el('input', { value: input }) : null;
    const done = v => { box.remove(); res(v); };
    const ok = el('button', { type: 'button', className: danger ? 'danger' : '', textContent: okText || tr(input !== null ? 'ev.save' : 'continue'), onclick: () => done(f ? f.value : true) });
    const box = el('div', { className: 'ask' }, el('div', {}, el('p', { textContent: msg }), f || '',
      el('div', { className: 'row' }, el('button', { type: 'button', className: 'ghost', textContent: tr('cancel'), onclick: () => done(f ? null : false) }), ok)));
    document.body.append(box);
    if (f) { f.onkeydown = e => e.key === 'Enter' && ok.click(); f.focus(); } else ok.focus();
  });
}
const num = (n, o) => n.toLocaleString(LOCALE(), o);
const gb = b => b >= 1e9 ? num(b / 1e9, { maximumFractionDigits: 1 }) + ' GB' : num(Math.round(b / 1e6)) + ' MB';
const cap = s => s.charAt(0).toUpperCase() + s.slice(1);
const onScreen = new URLSearchParams(location.search).has('screen');
// back to the photos: opened over the screen, it just closes; otherwise the screen page loads
const toScreen = () => window !== parent ? parent.postMessage('frame-back', location.origin) : location.href = '/screen';
let cfg = null, albums = [], saveT, access = null;

// ---------- icons (thin line drawings, colour follows the text) ----------
const IC = {
  back: '<path d="M15 5l-7 7 7 7"/>', prev: '<path d="M17 5v14L7 12z"/>', next: '<path d="M7 5v14l10-7z"/>',
  pause: '<path d="M8 5v14M16 5v14"/>',
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/>',
  moon: '<path d="M20 14.5A8 8 0 1 1 9.5 4a6.5 6.5 0 0 0 10.5 10.5z"/>', eye: '<path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12z"/><circle cx="12" cy="12" r="3"/>',
  plus: '<path d="M12 5v14M5 12h14"/>', repeat: '<path d="M4 11a8 8 0 0 1 14-5l2 2M20 4v4h-4M20 13a8 8 0 0 1-14 5l-2-2M4 20v-4h4"/>', check: '<path d="M5 12l5 5L20 7"/>', x: '<path d="M6 6l12 12M18 6L6 18"/>',
};
const ic = n => `<svg viewBox="0 0 24 24" aria-hidden="true">${IC[n] || ''}</svg>`;
const icons = (root = document) => root.querySelectorAll('[data-ic]').forEach(e => e.innerHTML = ic(e.dataset.ic));

// ---------- language and theme ----------
const frameName = () => cfg?.name || tr('defaultName');
function applyLang(l) {
  setLang(l, cfg?.name);
  translatePage();
  $('#brandName').textContent = frameName();
  document.title = frameName() + ' · ' + tr('settings');
  $('#resetConfirm').placeholder = tr('reset.type', { phrase: tr('reset.phrase') });
  if (cfg && !$('#shell').hidden) { renderTabs(); renderForms(); }
}
function applyTheme(t) { document.documentElement.dataset.theme = t || 'auto'; }

// ---------- tabs ----------
const TABS = ['photos', 'show', 'overlays', 'weather', 'calendar', 'flights', 'schedule', 'network', 'system'];
let tab = 'photos';
function renderTabs() {
  $('#tabs').replaceChildren(...TABS.map((id, i) => el('button', { onclick: () => openTab(id), className: id === tab ? 'on' : '', dataset: { t: id } },
    el('span', { className: 'n mono', textContent: String(i + 1).padStart(2, '0') }), el('span', { textContent: tr('tab.' + id) }))));
}
function openTab(id) {
  tab = id;
  document.querySelectorAll('[data-tab]').forEach(s => s.hidden = s.dataset.tab !== id);
  document.querySelectorAll('#tabs button').forEach(b => b.classList.toggle('on', b.dataset.t === id));
  history.replaceState(null, '', location.pathname + location.search + '#' + id);
  ({ photos: loadPhotos, network: loadNetwork, system: loadSystem })[id]?.()?.catch?.(() => {});
  scrollTo({ top: 0 });
}

// ---------- sign in ----------
function showLogin() { $('#shell').hidden = true; $('#remote').hidden = true; $('#setup').hidden = true; $('#login').hidden = false; $('#loginPw').focus(); }
$('#loginForm').onsubmit = async e => {
  e.preventDefault();
  const r = await fetch('/api/login', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ password: $('#loginPw').value }) });
  if (r.ok) { $('#login').hidden = true; start(); } else $('#loginErr').textContent = errText(await r.text());
};

// ---------- settings forms (schema-driven, auto-save) ----------
// [path, label key, type, options, hint key]; select options are [value, label key] ('=text' is shown as is)
const POS = [['top-left', 'pos.tl'], ['top-right', 'pos.tr'], ['bottom-left', 'pos.bl'], ['bottom-right', 'pos.br']];
const overlay = (p, what) => [
  [p + '.enabled', what, 'bool'],
  [p + '.position', 'f.position', 'select', POS],
  [p + '.size', 'f.size', 'range', [0.5, 2.5, 0.1]],
  [p + '.opacity', 'f.opacity', 'range', [0.2, 1, 0.05]],
];
const zones = () => (Intl.supportedValuesOf?.('timeZone') || []).map(z => [z, '=' + z.replace(/_/g, ' ')]);
const FORMS = {
  formShow: [
    ['slideshow.interval_sec', 'f.interval', 'number', [3, 3600]],
    ['slideshow.transition', 'f.transition', 'select', [['fade', 'o.fade'], ['none', 'o.none']]],
    ['slideshow.transition_ms', 'f.transitionMs', 'number', [0, 10000]],
    ['slideshow.order', 'f.order', 'select', [['shuffle', 'o.shuffle'], ['date', 'o.byDate'], ['name', 'o.byName']]],
    ['slideshow.fit', 'f.fit', 'select', [['contain', 'o.contain'], ['cover', 'o.cover']]],
    ['slideshow.background', 'f.background', 'select', [['blur', 'o.blur'], ['black', 'o.black']]],
    ['slideshow.albums', 'f.albums', 'albums', null, 'h.albums'],
    ['#', 'sec.pair'],
    ['slideshow.pair_portrait', 'f.pairPortrait', 'bool', null, 'h.pairPortrait'],
    ['slideshow.pair_chance', 'f.pairChance', 'number', [0, 100], 'h.pairChance'],
    ['#', 'sec.swipe'],
    ['slideshow.swipe_up', 'f.swipeUp', 'select', [['weather', 'tab.weather'], ['calendar', 'tab.calendar'], ['none', 'o.nothing']], 'h.swipe'],
    ['slideshow.swipe_down', 'f.swipeDown', 'select', [['weather', 'tab.weather'], ['calendar', 'tab.calendar'], ['none', 'o.nothing']]],
    ['#', 'sec.photoDate'],
    ['slideshow.show_date', 'f.photoDate', 'bool'],
    ['slideshow.date_pos', 'f.position', 'select', [['bottom', 'o.bottomCenter'], ['top', 'o.topCenter']]],
  ],
  formOverlays: [
    ['#', 'sec.look'],
    ['overlays.color', 'f.textColor', 'select', [['white', 'o.white'], ['black', 'o.black']]],
    ['overlays.style', 'f.textStyle', 'select', [['shadow', 'o.shadow'], ['outline', 'o.outline'], ['box', 'o.box'], ['none', 'o.nothing']]],
    ['overlays.shift', 'f.shift', 'bool', null, 'h.shift'],
    ['overlays.swap', 'f.swap', 'bool', null, 'h.swap'],
    ['overlays.swap_min', 'f.swapMin', 'number', [15, 180]],
    ['overlays.swap_max', 'f.swapMax', 'number', [15, 180]],
    ['#', 'sec.clock'],
    ...overlay('clock', 'f.showClock'),
    ['clock.hour12', 'f.hourFormat', 'select', [[false, 'o.h24'], [true, 'o.h12']]],
    ['clock.show_date', 'f.showDate', 'bool'],
    ['clock.date_style', 'f.dateStyle', 'select', [['long', 'o.dateLong'], ['short', 'o.dateShort'], ['numeric', 'o.dateNumeric']]],
    ['clock.weekday', 'f.weekday', 'bool'],
    ['clock.year', 'f.year', 'bool'],
    ['clock.capitalize', 'f.capitalize', 'bool', null, 'h.capitalize'],
    ['clock.timezone', 'f.clockZone', 'select', () => [['', 'o.frameZone'], ...zones()], 'h.clockZone'],
  ],
  formWeather: [
    ...overlay('weather', 'f.showWeather'),
    ['weather.place', 'f.place', 'place'],
    ['weather.extra', 'f.extra', 'places', null, 'h.extra'],
    ['weather.extra_size', 'f.extraSize', 'range', [0.4, 2, 0.05], 'h.extraSize'],
    ['weather.icons', 'f.icons', 'select', [['color', 'o.color'], ['white', 'o.iconWhite'], ['black', 'o.iconBlack'], ['none', 'o.noIcon']]],
    ['weather.units', 'f.units', 'select', [['celsius', '=°C'], ['fahrenheit', '=°F']]],
    ['weather.wind_unit', 'f.windUnit', 'select', [['ms', '=m/s'], ['kmh', '=km/h'], ['mph', '=mph'], ['kn', '=kn']]],
    ['weather.show_text', 'f.showText', 'bool'],
    ['weather.show_place', 'f.showPlace', 'bool'],
    ['weather.minmax', 'f.minmax', 'bool'],
    ['weather.rain', 'f.rain', 'bool'],
    ['weather.wind', 'f.wind', 'bool'],
  ],
  formCalendar: [
    ...overlay('calendar', 'f.showCal'),
    ['calendar.count', 'f.calCount', 'number', [1, 6]],
    ['calendar.days', 'f.calDays', 'number', [1, 400], 'h.calDays'],
    ['calendar.flights', 'f.calFlights', 'bool', null, 'h.calFlights'],
    ['#', 'f.events'],
    ['#events', 'f.eventList', 'evbtn', null, 'h.events'],
  ],
  formFlights: [
    ['flights.auto_show', 'f.flightAuto', 'bool', null, 'h.flightAuto'],
    ['flights.api_key', 'f.flightKey', 'flightkey', null, 'h.flightKey'],
    ['flights.list', 'f.flightList', 'flights', null, 'h.flights'],
    ['#demo', 'f.flightDemo', 'flightdemo', null, 'h.flightDemo'],
  ],
  formSchedule: [
    ['schedule.night_enabled', 'f.night', 'bool'],
    ['schedule.night_off', 'f.nightOff', 'time'], ['schedule.night_on', 'f.nightOn', 'time'],
    ['schedule.night_days', 'f.days', 'days', null, 'h.days'],
    ['schedule.touch_wake_min', 'f.touchWake', 'number', [0, 120], 'h.touchWake'],
    ['schedule.sun_follow', 'f.sunFollow', 'bool', null, 'h.sunFollow'],
    ['schedule.sun_max', 'f.sunMax', 'pct', [5, 100, 5, 100], null, () => tgt().schedule.sun_follow],
    ['schedule.sun_min', 'f.sunMin', 'pct', [5, 100, 5, 30], 'h.sunMin', () => tgt().schedule.sun_follow],
    ['schedule.brightness', 'f.brightness', 'points', null, null, () => !tgt().schedule.sun_follow],
    ['schedule.method', 'f.method', 'select', [['auto', 'o.auto'], ['hardware', 'o.ddc'], ['software', 'o.software']]],
  ],
  formSystem: [
    ['system.language', 'f.language', 'select', LANGS.map(l => [l, '=' + LANG_NAMES[l]])],
    ['name', 'f.name', 'text', () => tr('defaultName'), 'h.name'],
    ['system.theme', 'f.theme', 'select', [['auto', 'o.themeAuto'], ['light', 'o.light'], ['dark', 'o.dark']], 'h.theme'],
    ['#tz', 'f.systemZone', 'systz', null, 'h.systemZone'],
    ['greeting', 'f.greeting', 'text', () => tr('hello'), 'h.greeting'],
    ['greet_on_boot', 'f.greetOnBoot', 'bool', null, 'h.greetOnBoot'],
  ],
};
const label = k => k.startsWith('=') ? k.slice(1) : tr(k);
const getP = (o, p) => p.split('.').reduce((a, k) => a?.[k], o);
const setP = (o, p, v) => { const ks = p.split('.'), last = ks.pop(); ks.reduce((a, k) => a[k], o)[last] = v; };
// settings for: this frame (target '') or an independent screen, which has its own look.
// A screen's look is shown with the same paths as the frame's settings (language and theme under system)
let target = '', look = null;
const PER_SCREEN = ['formShow', 'formOverlays', 'formWeather', 'formSchedule', 'formSystem'];
const NOT_PER_SCREEN = new Set(['name', '#tz', 'greeting', 'greet_on_boot', 'schedule.method']);
const indepScreens = () => (cfg.screens || []).filter(s => s.independent && s.look);
function setTarget(id) {
  const sc = indepScreens().find(s => s.id === id), L = sc?.look;
  target = L ? id : '';
  look = L && { slideshow: L.slideshow, overlays: L.overlays, clock: L.clock, weather: L.weather, schedule: L.schedule,
    system: { language: L.language || cfg.system.language, theme: L.theme || cfg.system.theme } };
}
const tgt = () => look || cfg;
function targetPicker() {
  const s = el('select', { onchange: e => { setTarget(e.target.value); renderForms(); } },
    el('option', { value: '', textContent: tr('for.frame', { name: cfg.name || tr('defaultName') }) }),
    ...indepScreens().map(x => el('option', { value: x.id, textContent: x.name || tr('scr.unnamed'), selected: x.id === target })));
  return el('div', { className: 'field' }, el('label', { textContent: tr('for.label') }), el('div', {}, s), el('div', { className: 'hint', textContent: tr('h.for') }));
}
function save(after) {
  clearTimeout(saveT);
  $('#saveState').textContent = tr('saving');
  const id = target, l = look;
  saveT = setTimeout(async () => {
    try {
      if (id) await api('/api/screens/' + id + '/look', { slideshow: l.slideshow, overlays: l.overlays, clock: l.clock, weather: l.weather,
        schedule: l.schedule, language: l.system.language, theme: l.system.theme });
      else await api('/api/config', cfg);
      $('#saveState').textContent = tr('savedAt', { t: new Date().toLocaleTimeString(LOCALE(), { hour: '2-digit', minute: '2-digit' }) });
      after?.();
    } catch (e) { $('#saveState').textContent = '⚠ ' + e.message; toast(e.message); }
  }, 500);
}
function control([path, , type, opt]) {
  const o = tgt(), v = getP(o, path), set = x => {
    setP(o, path, x);
    if (target) save(); // another screen's look: not this page's
    else if (path === 'system.language' || path === 'name') save(() => applyLang(cfg.system.language));
    else if (path === 'system.theme') { applyTheme(x); save(); }
    else if (path === 'schedule.sun_follow') { save(); renderForms(); }
    else save();
  };
  if (typeof opt === 'function') opt = opt();
  switch (type) {
    case 'bool': return el('input', { type: 'checkbox', className: 'sw', checked: !!v, onchange: e => set(e.target.checked) });
    case 'number': return el('input', { type: 'number', min: opt[0], max: opt[1], value: v, inputMode: 'numeric', onchange: e => set(+e.target.value) });
    case 'text': return el('input', { value: v ?? '', placeholder: opt || '', onchange: e => set(e.target.value.trim()) });
    case 'time': return timeInput(v, set);
    case 'pct': return rangeInput(v || opt[3], opt[0], opt[1], opt[2], x => x + '%', set);
    case 'range': return rangeInput(v, opt[0], opt[1], opt[2], x => Math.round(x * 100) + '%', set);
    case 'select': {
      const s = el('select', { onchange: e => set(typeof opt[0][0] === 'boolean' ? e.target.value === 'true' : e.target.value) });
      opt.forEach(([k, l]) => s.append(el('option', { value: String(k), textContent: label(l), selected: k === v })));
      return s;
    }
    case 'systz': {
      const s = el('select', { onchange: async e => { try { await api('/api/access/timezone', { timezone: e.target.value }); toast(tr('saved')); } catch (err) { toast(err.message); } } });
      const fill = cur => {
        const list = zones();
        if (cur && !list.some(z => z[0] === cur)) list.unshift([cur, '=' + cur]);
        s.replaceChildren(...list.map(([k, l]) => el('option', { value: k, textContent: label(l), selected: k === cur })));
      };
      fill(access?.timezone || '');
      if (!access) loadAccess().then(a => fill(a?.timezone || ''));
      return s;
    }
    case 'albums': case 'days': {
      const items = type === 'days' ? T.daysShort.map((d, i) => [i, cap(d)]) : albums.map(a => [a.name, `${a.name} (${a.count})`]);
      const d = el('div', { className: 'chips' });
      if (!items.length) d.append(el('span', { className: 'small', textContent: tr('noAlbums') }));
      items.forEach(([k, l]) => d.append(el('label', { className: 'chip' }, el('input', { type: 'checkbox', checked: v.includes(k),
        onchange: e => set(e.target.checked ? [...getP(o, path), k] : getP(o, path).filter(x => x !== k)) }), el('span', { textContent: l }))));
      return d;
    }
    case 'points': {
      const d = el('div', { className: 'pts' });
      const draw = () => {
        d.replaceChildren();
        v.sort((a, b) => a.time.localeCompare(b.time)).forEach((p, i) => d.append(el('div', { className: 'row' },
          el('span', { className: 'small', textContent: tr('from') }), timeInput(p.time, x => { p.time = x; save(); }),
          rangeInput(p.level, 5, 100, 5, x => x + '%', x => { p.level = x; save(); }),
          el('button', { className: 'ghost icon', innerHTML: ic('x'), title: tr('remove'), onclick: () => { v.splice(i, 1); save(); draw(); } }))));
        d.append(el('div', {}, el('button', { className: 'ghost', textContent: '+ ' + tr('add'), onclick: () => { v.push({ time: '12:00', level: 100 }); save(); draw(); } })));
      };
      draw();
      return d;
    }
    case 'places': {
      const d = el('div', { className: 'pts' }), v = getP(o, path) || [];
      setP(o, path, v);
      const draw = () => {
        d.replaceChildren(...v.map((p, i) => el('div', { className: 'row' }, el('span', { className: 'grow', textContent: p.name }),
          el('button', { className: 'ghost', textContent: tr('remove'), onclick: () => { v.splice(i, 1); save(); draw(); } }))));
        if (v.length < 2) d.append(placeSearch(p => { v.push({ name: p.name, lat: p.latitude, lon: p.longitude }); save(); draw(); }, ''));
      };
      draw();
      return d;
    }
    case 'evbtn': return el('button', { type: 'button', textContent: tr('ev.edit') + ` (${(o.calendar.events || []).length})`, onclick: openEvents });
    case 'flights': return flightList(o, path);
    case 'flightkey': { // never sent back by the frame: only whether one is saved
      const k = el('input', { type: 'password', autocomplete: 'off', maxLength: 100, className: 'grow',
        placeholder: o.flights.key_set ? tr('fl.keySaved') : 'AviationStack', onchange: e => {
          const v = e.target.value.trim();
          if (!v) return;
          o.flights.api_key = v;
          save(() => { o.flights.api_key = ''; o.flights.key_set = true; k.value = ''; k.placeholder = tr('fl.keySaved'); clr.hidden = false; });
        } });
      const clr = el('button', { type: 'button', className: 'ghost', textContent: tr('fl.keyClear'), hidden: !o.flights.key_set,
        onclick: () => { o.flights.api_key = ''; o.flights.key_set = false; k.value = ''; k.placeholder = 'AviationStack'; clr.hidden = true; save(); } });
      return el('div', { className: 'row' }, k, clr);
    }
    case 'flightdemo': return el('button', { type: 'button', className: 'ghost', textContent: tr('fl.preview'),
      onclick: () => api('/api/screen/flight-demo', {}).then(() => toast(tr('fl.previewOn'))).catch(e => toast(e.message)) });
    case 'place':
      return placeSearch(p => { o.weather.place = p.name; o.weather.lat = p.latitude; o.weather.lon = p.longitude; save(); }, v || ' ');
  }
}
// a time: the phone's own picker; on the frame's screen (whose browser has none that works) − / + buttons
// a slider; on the frame's screen − / + buttons instead (a finger on a thin slider moves it, or the page, by accident)
function rangeInput(v, min, max, step, fmt, set) {
  if (!onScreen) {
    const out = el('span', { className: 'mono small', textContent: fmt(v) });
    return el('div', { className: 'rng' }, el('input', { type: 'range', min, max, step, value: v,
      oninput: e => out.textContent = fmt(+e.target.value), onchange: e => set(+e.target.value) }), out);
  }
  let x = +v;
  return el('div', { className: 'tpick' }, EV.stepper(d => {
    const n = +Math.min(max, Math.max(min, Math.round((x + d * step) / step) * step)).toFixed(3);
    if (n !== x) { x = n; set(x); }
  }, () => fmt(x)));
}
function timeInput(v, set) {
  if (!onScreen) return el('input', { type: 'time', value: v, onchange: e => set(e.target.value) });
  const f = EV.timeField(v || '00:00', set);
  f.el.className = 'tpick';
  return f.el;
}
const newId = () => Math.random().toString(36).slice(2, 14);
// "Edit events": on the frame's own screen, the settings close and its calendar page opens, where events are
// tapped to change them; anywhere else (a phone), the same page opens here
function openEvents() {
  if (onScreen) return window !== parent ? parent.postMessage('frame-calendar', location.origin) : location.href = '/screen#calendar';
  let fl = [];
  const list = el('div', { className: 'cal-list' });
  const draw = () => EV.list(list, cfg, fl, { edit });
  const store = async change => { clearTimeout(saveT); cfg.calendar.events = change(cfg.calendar.events || []); await api('/api/config', cfg); draw(); renderForms(); };
  const edit = e => EV.editor(e, { save: store, ask, toast });
  const page = el('div', { className: 'evpage' }, el('div', { className: 'top' },
    el('button', { type: 'button', className: 'ghost icon', innerHTML: ic('back'), title: tr('back'), onclick: () => { page.remove(); renderForms(); } }),
    el('h1', { textContent: tr('s.calendar') }),
    el('button', { type: 'button', innerHTML: ic('plus'), onclick: () => edit(null) }, el('span', { textContent: tr('s.addEvent') }))), list);
  document.body.append(page);
  draw();
  api('/api/flights').then(x => { fl = x || []; draw(); }).catch(() => {});
}
// flights to follow: one line each (day, number, route and who, what the frame knows); tap one to change it
function flightList(o, path) {
  const d = el('div', { className: 'cal-list fls' }), v = getP(o, path) || [];
  setP(o, path, v);
  let st = [];
  const hm = t => new Date(t).toLocaleTimeString(LOCALE(), { hour: '2-digit', minute: '2-digit' });
  const status = f => {
    const s = st.find(x => x.id === f.id);
    if (!s) return '';
    const sc = s.sched, dep = sc && (sc.dep_act || sc.dep_est || sc.dep);
    return [dep && s.state !== 'landed' && tr('fl.sched', { t: hm(dep) }), sc?.dep_delay > 0 && tr('fl.delay', { n: sc.dep_delay }),
      tr('fl.' + s.state, { t: s.landed ? hm(s.landed) : '' })].filter(Boolean).join(' · ');
  };
  const route = f => { const s = st.find(x => x.id === f.id); return s?.from && s?.to ? `${s.from.iata || s.from.name} → ${s.to.iata || s.to.name}` : ''; };
  const edit = f => {
    const isNew = !f;
    const n = el('input', { className: 'evt', value: f?.number || '', placeholder: tr('fl.number'), autocapitalize: 'characters', maxLength: 8 });
    const who = el('input', { className: 'evt', value: f?.note || '', placeholder: tr('fl.note'), maxLength: 40 });
    const date = EV.dateField(f?.date || '');
    const sh = EV.sheet(tr(isNew ? 'fl.new' : 'fl.edit'), [n, el('div', { className: 'evl', textContent: tr('fl.day') }), date.el, who,
      el('div', { className: 'evbtns' },
        isNew ? '' : el('button', { type: 'button', className: 'ghost del', textContent: tr('ev.delete'), onclick: async () => {
          if (!await ask(tr('fl.deleteConfirm', { n: f.number }), { danger: true, ok: tr('ev.delete') })) return;
          v.splice(v.indexOf(f), 1); save(); draw(); sh.close();
        } }),
        el('span', { className: 'grow' }),
        el('button', { type: 'button', className: 'ghost', textContent: tr('cancel'), onclick: () => sh.close() }),
        el('button', { type: 'button', textContent: tr('ev.save'), onclick: () => {
          const num = n.value.toUpperCase().replace(/\s/g, '');
          if (!/^[A-Z0-9]{2,3}[0-9]{1,4}[A-Z]?$/.test(num)) { toast(tr('fl.need')); return n.focus(); }
          const x = { id: f?.id || newId(), number: num, date: date.get(), note: who.value.trim() };
          if (isNew) v.push(x); else Object.assign(f, x);
          save(() => setTimeout(load, 4000)); // the frame looks the route up: show it once it has
          draw(); sh.close();
        } }))], { top: onScreen });
    if (isNew && !onScreen) n.focus();
  };
  const draw = () => {
    v.sort((a, b) => a.date.localeCompare(b.date));
    const rows = v.map(f => {
      const t = new Date(f.date + 'T12:00'), s = status(f);
      const r = el('div', { className: 'cev ed' + (st.find(x => x.id === f.id)?.state === 'done' ? ' old' : '') },
        el('div', { className: 'cd' }, el('b', { textContent: t.getDate() }), el('span', { textContent: T.monthsShort[t.getMonth()] + (t.getFullYear() !== new Date().getFullYear() ? ' ' + String(t.getFullYear()).slice(2) : '') })),
        el('div', { className: 'cm' }, el('div', { className: 'cn' }, el('span', { className: 'mono', textContent: f.number }),
          [route(f), f.note].filter(Boolean).length ? ' · ' + [route(f), f.note].filter(Boolean).join(' · ') : ''),
          s ? el('div', { className: 'ct', textContent: s }) : ''), el('div', { className: 'cu' }));
      EV.tap(r, () => edit(f));
      return r;
    });
    d.replaceChildren(...(rows.length ? rows : [el('p', { className: 'none', textContent: tr('fl.none') })]),
      el('div', { className: 'row' }, el('button', { type: 'button', className: 'ghost', innerHTML: ic('plus'), onclick: () => edit(null) }, el('span', { textContent: tr('fl.new') }))));
  };
  const load = () => api('/api/flights').then(x => { st = x || []; draw(); }).catch(() => {});
  draw(); load();
  return d;
}
// search box for a place (Open-Meteo geocoding); pick(p) gets the chosen result.
// value '' = the box empties after a pick (adding places); else it shows the pick
function placeSearch(pick, value) {
  const inp = el('input', { value: (value || '').trim(), placeholder: tr('place.search'), enterKeyHint: 'search' });
  const res = el('div', { className: 'results', hidden: true });
  const search = async () => {
    if (!inp.value.trim()) return;
    const list = await api('/api/places?q=' + encodeURIComponent(inp.value)).catch(e => (toast(e.message), []));
    res.replaceChildren(...(list?.length ? list.map(p => el('button', { type: 'button', className: 'ghost', onclick: () => {
      inp.value = value ? p.name : ''; res.hidden = true; pick(p);
    } }, el('b', { textContent: p.name }), el('span', { className: 'small', textContent: ' ' + [p.admin1, p.country].filter(Boolean).join(', ') })))
      : [el('p', { className: 'small', textContent: tr('place.none') })]));
    res.hidden = false;
  };
  inp.onkeydown = e => { if (e.key === 'Enter') { e.preventDefault(); search(); } };
  return el('div', { className: 'place' }, el('div', { className: 'row' }, inp, el('button', { type: 'button', className: 'ghost', textContent: tr('place.find'), onclick: search })), res);
}
function renderForms() {
  setTarget(target); // the settings may have been loaded again
  const many = indepScreens().length > 0;
  for (const [id, fields] of Object.entries(FORMS)) {
    const box = $('#' + id), per = PER_SCREEN.includes(id);
    box.replaceChildren();
    if (many && per) box.append(targetPicker());
    if (target && !per) { box.append(el('p', { className: 'small', textContent: tr('for.frameOnly') })); continue; }
    for (const f of fields) {
      if (target && NOT_PER_SCREEN.has(f[0])) continue;
      if (f[0] === '#') { box.append(el('h2', { textContent: tr(f[1]) })); continue; }
      if (f[5] && !f[5]()) continue; // shown only with another setting
      const row = el('div', { className: 'field' }, el('label', { textContent: tr(f[1]) }), el('div', {}, control(f)));
      if (f[4]) row.append(el('div', { className: 'hint', textContent: tr(f[4]) }));
      box.append(row);
    }
  }
}

// ---------- lists on the frame's screen ----------
// Its browser shows a dropdown's choices at the bottom of the screen, and they don't scroll: there, each dropdown
// opens its own list under (or above) the field. The real <select> stays underneath, so its value and events still work.
function screenSelects() {
  const menu = el('div', { id: 'pick', hidden: true });
  document.body.append(menu);
  const close = () => { menu.hidden = true; menu.sel = menu.btn = null; };
  const vd = Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, 'value');
  const wrap = s => {
    if (s.dataset.pick) return;
    s.dataset.pick = 1;
    const b = el('button', { type: 'button', className: 'pickb' });
    const sync = () => { b.textContent = s.selectedOptions[0]?.textContent || ''; b.disabled = s.disabled; b.hidden = s.hidden; };
    s.after(b);
    sync();
    s.addEventListener('change', sync);
    new MutationObserver(sync).observe(s, { childList: true, subtree: true, attributes: true, characterData: true });
    Object.defineProperty(s, 'value', { configurable: true, get() { return vd.get.call(this); }, set(v) { vd.set.call(this, v); sync(); } });
    b.onclick = () => menu.sel === s ? close() : open(s, b);
  };
  const open = (s, b) => {
    menu.replaceChildren(...[...s.options].filter(o => !o.hidden).map(o => el('button', { type: 'button', className: o.selected ? 'on' : '',
      disabled: o.disabled, textContent: o.textContent, onclick: () => { close(); vd.set.call(s, o.value); s.dispatchEvent(new Event('change', { bubbles: true })); } })));
    menu.sel = s; menu.btn = b; menu.hidden = false; menu.style.maxHeight = '';
    // the whole list, borders included (a short list never gets a scroll bar)
    const r = b.getBoundingClientRect(), below = innerHeight - r.bottom - 12, above = r.top - 12, want = menu.scrollHeight + menu.offsetHeight - menu.clientHeight;
    const down = below >= Math.min(want, 240) || below >= above, h = Math.min(want, down ? below : above);
    Object.assign(menu.style, { maxHeight: h + 'px', minWidth: r.width + 'px', top: (down ? r.bottom + 4 : r.top - 4 - h) + 'px',
      left: Math.max(8, Math.min(r.left, innerWidth - Math.max(r.width, menu.offsetWidth) - 8)) + 'px' });
    const on = menu.querySelector('.on');
    if (on) menu.scrollTop = on.offsetTop - h / 2;
  };
  addEventListener('pointerdown', e => { if (!menu.hidden && !menu.contains(e.target) && !menu.btn?.contains(e.target)) close(); }, true);
  addEventListener('scroll', e => { if (!menu.hidden && e.target !== menu) close(); }, true);
  document.querySelectorAll('select').forEach(wrap);
  new MutationObserver(ms => ms.forEach(m => m.addedNodes.forEach(n => {
    if (n.nodeType === 1) (n.matches('select') ? [n] : n.querySelectorAll('select')).forEach(wrap);
  }))).observe(document.body, { childList: true, subtree: true });
}

// ---------- photos ----------
let photos = [], selected = new Set();
async function loadPhotos() {
  const r = await api('/api/photos');
  photos = r.photos; albums = r.albums;
  const used = r.disk.total - r.disk.free;
  $('#diskUsed').style.width = (100 * used / r.disk.total) + '%';
  const pbytes = photos.reduce((s, p) => s + p.bytes, 0);
  $('#diskText').textContent = tr('photos.disk', { n: num(photos.length), size: gb(pbytes), free: gb(r.disk.free), total: gb(r.disk.total),
    more: num(Math.floor(r.disk.free / Math.max(pbytes / Math.max(photos.length, 1), 400e3))) });
  // albums are picked from a list; "New album…" asks for a name
  const names = [...new Set([...albums.map(a => a.name), tr('photos.defaultAlbum')])];
  const up = $('#upAlbum'), was = up.value && up.value !== NEW_ALBUM ? up.value : albums[0]?.name || tr('photos.defaultAlbum');
  up.replaceChildren(...names.map(n => el('option', { value: n, textContent: n, selected: n === was })), el('option', { value: NEW_ALBUM, textContent: tr('photos.newAlbum') }));
  $('#upNew').hidden = true;
  $('#moveSel').replaceChildren(el('option', { value: '', textContent: tr('photos.move'), selected: true, disabled: true }),
    ...albums.map(a => el('option', { value: a.name, textContent: a.name })), el('option', { value: NEW_ALBUM, textContent: tr('photos.newAlbum') }));
  const f = $('#filterAlbum'), cur = f.value;
  f.replaceChildren(el('option', { value: '', textContent: tr('photos.allAlbums') }), ...albums.map(a => el('option', { value: a.name, textContent: `${a.name} (${a.count})`, selected: a.name === cur })));
  drawGrid();
  if (cfg) renderForms();
}
function drawGrid() {
  const f = $('#filterAlbum').value, list = photos.filter(p => !f || p.album === f);
  $('#grid').replaceChildren(...list.map(p => {
    const d = el('div', { className: 'ph' + (selected.has(p.id) ? ' sel' : '') + (p.hidden ? ' hid' : ''), title: `${p.name} · ${p.album}`,
      onclick: () => { selected.has(p.id) ? selected.delete(p.id) : selected.add(p.id); d.classList.toggle('sel'); } },
      el('img', { src: '/thumb/' + p.id, loading: 'lazy', alt: '' }), el('i', { className: 'tick', innerHTML: ic('check') }));
    if (p.hidden) d.append(el('span', { className: 'mono', textContent: tr('photos.hidden') }));
    return d;
  }));
  if (!list.length) $('#grid').append(el('p', { className: 'small empty', textContent: tr('photos.none') }));
}
$('#filterAlbum').onchange = drawGrid;
$('#showSel').onclick = () => { const id = [...selected].pop(); if (id) api('/api/screen/show/' + id, {}).then(() => toast(tr('photos.showing'))); else toast(tr('photos.pickOne')); };
document.querySelectorAll('[data-r]').forEach(b => b.onclick = () => api('/api/screen/' + b.dataset.r, {}).then(() => setTimeout(mirrorTick, 700)).catch(e => toast(e.message)));
$('#selAll').onclick = () => { const f = $('#filterAlbum').value; photos.filter(p => !f || p.album === f).forEach(p => selected.add(p.id)); drawGrid(); };
const NEW_ALBUM = '\u0001new';
$('#upAlbum').onchange = e => { const n = e.target.value === NEW_ALBUM; $('#upNew').hidden = !n; if (n) { $('#upNew').value = ''; setTimeout(() => $('#upNew').focus(), 50); } };
$('#moveSel').onchange = async e => {
  let a = e.target.value;
  e.target.value = '';
  if (!selected.size) return toast(tr('photos.pickOne'));
  if (a === NEW_ALBUM) a = await ask(tr('photos.newName'), { input: '' });
  if (a && a.trim()) forSel(id => api('/api/photos/' + id, { album: a.trim() }));
};
async function forSel(fn) { for (const id of [...selected]) await fn(id).catch(e => toast(e.message)); selected.clear(); loadPhotos(); }
$('#delSel').onclick = async () => selected.size && await ask(tr('photos.deleteConfirm', { n: selected.size }), { danger: true }) && forSel(id => api('/api/photos/' + id, undefined, 'DELETE'));
$('#hideSel').onclick = () => forSel(id => api('/api/photos/' + id, { hidden: !photos.find(p => p.id === id).hidden }));
$('#upFiles').onchange = async e => {
  const files = [...e.target.files];
  let done = 0, errs = [];
  for (let i = 0; i < files.length; i += 5) { // small batches: progress + modest memory use on the Pi
    const fd = new FormData();
    const up = $('#upAlbum').value;
    fd.append('album', (up === NEW_ALBUM ? $('#upNew').value : up).trim() || tr('photos.defaultAlbum'));
    files.slice(i, i + 5).forEach(f => fd.append('files', f));
    $('#upStatus').textContent = tr('photos.sending', { n: Math.min(i + 5, files.length), of: files.length });
    try {
      const r = await fetch('/api/photos', { method: 'POST', headers: { 'X-Frame': '1' }, body: fd });
      if (!r.ok) throw new Error(errText(await r.text()));
      const j = await r.json(); done += (j.added || []).length; errs.push(...(j.errors || []).map(errText));
    } catch (err) { errs.push(err.message); }
  }
  $('#upStatus').textContent = tr('photos.added', { n: done }) + (errs.length ? ' ' + tr('errors') + ': ' + errs.join('; ') : '');
  e.target.value = '';
  loadPhotos();
};

// ---------- Wi-Fi ----------
const quality = s => tr(s >= 70 ? 'wifi.excellent' : s >= 50 ? 'wifi.good' : s >= 30 ? 'wifi.fair' : 'wifi.weak');
const band = f => parseInt(f) >= 5000 ? '5 GHz' : parseInt(f) >= 2400 ? '2.4 GHz' : '';
function wifiNow(w) {
  return w.hotspot ? [el('b', { textContent: tr('wifi.waiting') })]
    : w.ssid ? [el('b', { textContent: tr('wifi.connectedTo', { ssid: w.ssid }) }),
      el('div', { className: 'small mono', textContent: [tr('wifi.signal', { s: w.signal, q: quality(w.signal) }), band(w.freq), w.rate, w.ip].filter(Boolean).join(' · ') }),
      el('div', { className: 'bar sig' }, el('div', { style: `width:${w.signal}%` }))]
    : [el('b', { textContent: w.online ? tr('wifi.cable') : tr('wifi.none') })];
}
async function loadWifi() {
  clearTimeout(loadWifi.t);
  if ($('[data-tab=network]').hidden) return;
  const w = await api('/api/wifi');
  $('#wifiNow').replaceChildren(...wifiNow(w));
  $('#wifiSaved').textContent = w.saved?.length ? tr('wifi.saved') + ' ' + w.saved.join(', ') : '';
  $('#wifiErr').textContent = w.busy ? tr('connecting') : errText(w.error || '');
  loadWifi.t = setTimeout(loadWifi, w.busy ? 2000 : 10000);
}
// a list of networks to join; done() after a connect request
function wifiList(ul, done) {
  ul.replaceChildren(el('li', { className: 'small', textContent: tr('wifi.searching') }));
  return api('/api/wifi/scan').then(list => {
    ul.replaceChildren(...(list || []).map(n => {
      const pw = el('input', { type: 'password', placeholder: tr('password'), hidden: !n.secure, autocomplete: 'off' });
      const go = async () => { await api('/api/wifi/connect', { ssid: n.ssid, password: pw.value }); toast(tr('connecting')); done?.(); };
      pw.onkeydown = e => e.key === 'Enter' && go();
      return el('li', { className: n.active ? 'on' : '' }, el('span', { className: 'grow', textContent: n.ssid },
        el('span', { className: 'small mono', textContent: ` ${n.secure ? '🔒' : ''} ${n.signal}%` })), pw, el('button', { textContent: tr('connect'), onclick: go }));
    }));
    if (!list?.length) ul.replaceChildren(el('li', { className: 'small', textContent: tr('wifi.noneFound') }));
  }).catch(e => ul.replaceChildren(el('li', { className: 'err', textContent: e.message })));
}
$('#wifiScan').onclick = () => wifiList($('#wifiList'), () => setTimeout(loadWifi, 1500));

// ---------- access: local network, Tailscale, SSH ----------
async function loadAccess() { access = await api('/api/access').catch(() => null); return access; }
function tsView(box, ts) {
  const st = ts?.state;
  clearTimeout(tsView.t);
  const poll = () => { tsView.t = setTimeout(async () => { const a = await loadAccess(); if (a && box.isConnected) tsView(box, a.tailscale); }, 3000); };
  const btn = (k, action, cls = '') => el('button', { className: cls, textContent: tr(k), onclick: async e => {
    if (action === 'disconnect' && access?.via === 'tailscale' && !await ask(tr('ts.offWarn'))) return;
    e.target.disabled = true;
    try { await api('/api/access/tailscale/' + action, {}); } catch (err) { toast(err.message); }
    const a = await loadAccess(); tsView(box, a?.tailscale);
  } });
  if (!ts || st === 'missing' || st === 'error') return box.replaceChildren(el('span', { className: 'small', textContent: tr('ts.missing') }));
  if (st === 'Running') return box.replaceChildren(el('div', { className: 'grow' }, el('b', { textContent: '✓ ' + tr('ts.on') }),
    el('div', { className: 'small mono', textContent: [ts.name, ...(ts.ips || []).slice(0, 1)].filter(Boolean).join(' · ') })), btn('ts.disconnect', 'disconnect', 'ghost'));
  if (ts.auth_url) {
    poll();
    return box.replaceChildren(el('div', { className: 'ts-login' },
      el('img', { className: 'qr', src: '/api/qr?text=' + encodeURIComponent(ts.auth_url), alt: '' }),
      el('div', {}, el('p', { className: 'small', textContent: tr('ts.scan') }), el('a', { href: ts.auth_url, target: '_blank', rel: 'noopener', className: 'mono small', textContent: ts.auth_url }),
        el('div', { className: 'row' }, btn('cancel', 'disconnect', 'ghost')))));
  }
  if (st === 'Starting') { poll(); return box.replaceChildren(el('span', { className: 'small', textContent: tr('connecting') })); }
  box.replaceChildren(el('span', { className: 'small grow', textContent: tr(st === 'Stopped' ? 'ts.stopped' : 'ts.off') }), btn('ts.connect', 'connect'));
}
async function loadNetwork() {
  loadWifi().catch(() => {}); loadOpen().catch(() => {}); drawScreens(); $('#scrNew').hidden = true;
  const a = await loadAccess();
  if (!a) return;
  $('#accessVia').textContent = tr('access.via.' + a.via);
  $('#accLan').checked = a.lan;
  $('#accSsh').checked = a.ssh === 'on'; $('#accSsh').disabled = a.ssh === 'unavailable';
  $('#sshState').textContent = a.ssh === 'unavailable' ? tr('access.sshNA') : '';
  tsView($('#tsBox'), a.tailscale);
}
// other screens (tablets, TVs…) showing this frame through a secret link
function drawScreens() {
  const list = cfg.screens || [];
  $('#scrList').replaceChildren(...list.map(s => el('li', {}, el('span', { className: 'grow', textContent: s.name || tr('scr.unnamed') },
    el('span', { className: 'small mono', textContent: ' · ' + tr('scr.added', { d: s.added }) })),
    el('label', { className: 'row small', title: tr('scr.mirror') }, tr('scr.mirror'),
      el('input', { type: 'checkbox', className: 'sw', checked: !s.independent, onchange: async e => {
        try { await api('/api/screens/' + s.id, { independent: !e.target.checked }); cfg = await api('/api/config'); renderForms(); } catch (err) { toast(err.message); }
      } })),
    el('button', { className: 'ghost', textContent: tr('remove'), onclick: async () => {
      if (!await ask(tr('scr.removeConfirm', { n: s.name || tr('scr.unnamed') }), { danger: true })) return;
      await api('/api/screens/' + s.id, undefined, 'DELETE').catch(e => toast(e.message));
      cfg = await api('/api/config'); drawScreens();
    } }))));
  if (!list.length) $('#scrList').replaceChildren(el('li', { className: 'small', textContent: tr('scr.none') }));
}
$('#scrAdd').onclick = async () => {
  try {
    const r = await api('/api/screens', { name: $('#scrName').value.trim() });
    $('#scrName').value = '';
    $('#scrNew').hidden = false;
    $('#scrNew').replaceChildren(el('img', { className: 'qr', src: '/api/qr?text=' + encodeURIComponent(r.url), alt: '' }),
      el('div', { className: 'grow' }, el('p', { className: 'small', textContent: tr('scr.link') }), el('p', { className: 'mono small', style: 'word-break:break-all', textContent: r.url })));
    cfg = await api('/api/config'); drawScreens();
  } catch (e) { toast(e.message); }
};
$('#accLan').onchange = async e => {
  if (!e.target.checked && access?.via === 'lan' && !await ask(tr('access.lanOffWarn'))) { e.target.checked = true; return; }
  cfg.access.lan = e.target.checked; save();
};
$('#accSsh').onchange = async e => {
  try { await api('/api/access/ssh', { on: e.target.checked }); $('#sshState').textContent = tr('access.applying'); setTimeout(loadNetwork, 4000); }
  catch (err) { toast(err.message); e.target.checked = !e.target.checked; }
};
async function loadOpen() {
  const s = await api('/api/system');
  const url = s.urls[1] || s.urls[0];
  $('#adminQr').src = '/api/qr?text=' + encodeURIComponent(url + '/admin');
  $('#urls').replaceChildren(...s.urls.map(u => el('li', { textContent: u + '/admin' })));
  return s;
}

// ---------- system ----------
async function loadSystem() {
  const s = await api('/api/system');
  const h = Math.floor(s.uptime / 3600);
  $('#sysInfo').textContent = [tr('sys.version', { v: s.version }), tr('sys.uptime', { d: Math.floor(h / 24), h: h % 24 }), s.temp_c && `CPU ${s.temp_c.toFixed(0)} °C`,
    tr('sys.free', { s: gb(s.disk.free) }), ...(s.ips || [])].filter(Boolean).join(' · ');
  loadBackups();
}
$('#pwSave').onclick = async () => {
  try { await api('/api/password', { current: $('#pwCur').value, new: $('#pwNew').value }); $('#pwMsg').textContent = tr('pw.changed'); $('#pwCur').value = $('#pwNew').value = ''; }
  catch (e) { $('#pwMsg').textContent = e.message; }
};
async function loadBackups() {
  const d = await api('/api/backups');
  $('#backupDates').replaceChildren(...d.map(x => el('option', { value: x, textContent: new Date(x + 'T12:00').toLocaleDateString(LOCALE(), { day: 'numeric', month: 'long', year: 'numeric' }) })));
  $('#backupDates').hidden = $('#restoreDate').hidden = !d.length;
}
async function restore(body, what) {
  if (!await ask(tr('backup.confirm', { what }))) return;
  try { await api('/api/backup/restore', body); cfg = await api('/api/config'); applyLang(cfg.system.language); $('#backupMsg').textContent = tr('backup.restored'); }
  catch (e) { $('#backupMsg').textContent = e.message; }
}
$('#restoreDate').onclick = () => restore({ date: $('#backupDates').value }, $('#backupDates').selectedOptions[0]?.textContent);
$('#restoreFile').onchange = async e => {
  const f = e.target.files[0]; e.target.value = '';
  if (!f) return;
  let body; try { body = JSON.parse(await f.text()); } catch { $('#backupMsg').textContent = tr('err.bad_backup'); return; }
  restore(body, f.name);
};
$('#greetTest').onclick = () => api('/api/screen/greeting', {});
$('#reboot').onclick = async () => await ask(tr('sys.rebootConfirm')) && api('/api/system/reboot', {}).then(() => toast(tr('sys.rebooting')));
$('#poweroff').onclick = async () => await ask(tr('sys.poweroffConfirm')) && api('/api/system/poweroff', {}).then(() => toast(tr('sys.poweringOff')));
// factory reset: 1) confirm dialog, 2) password + typed phrase
const resetClose = () => { $('#resetForm').hidden = true; $('#resetStart').hidden = false; $('#resetPw').value = $('#resetConfirm').value = ''; $('#resetMsg').textContent = ''; };
$('#resetStart').onclick = async () => { if (await ask(tr('reset.confirm'), { danger: true })) { $('#resetStart').hidden = true; $('#resetForm').hidden = false; } };
$('#resetCancel').onclick = resetClose;
const phraseOK = () => $('#resetConfirm').value.trim().toLocaleUpperCase() === tr('reset.phrase');
$('#resetConfirm').oninput = $('#resetPw').oninput = () => $('#resetGo').disabled = !phraseOK() || !$('#resetPw').value;
$('#resetGo').onclick = async () => {
  $('#resetGo').disabled = true; $('#resetMsg').textContent = tr('reset.erasing');
  try {
    await api('/api/system/reset', { password: $('#resetPw').value, confirm: tr('reset.phrase') });
    document.body.replaceChildren(el('section', { className: 'center' }, el('div', { className: 'narrow' }, el('h1', { textContent: tr('reset.done') }), el('p', { className: 'lead', textContent: tr('reset.doneText') }))));
  } catch (e) { $('#resetMsg').textContent = e.message; $('#resetGo').disabled = false; }
};
$('#logout').onclick = () => api('/api/logout', {}).then(() => location.reload());

// ---------- live view of the real screen ----------
let mirrorT, mirrorUrl;
async function mirrorTick() {
  clearTimeout(mirrorT);
  if ($('#mirror').hidden) return;
  if (!document.hidden) {
    try {
      const r = await fetch('/api/screen/shot', { cache: 'no-store' });
      if (r.status === 401) return showLogin();
      if (r.status === 204) { $('#mirrorMsg').textContent = tr('mirror.off'); $('#mirrorImg').hidden = true; }
      else if (r.ok) {
        if (mirrorUrl) URL.revokeObjectURL(mirrorUrl);
        $('#mirrorImg').src = mirrorUrl = URL.createObjectURL(await r.blob());
        $('#mirrorImg').hidden = false; $('#mirrorMsg').textContent = '';
      }
    } catch { $('#mirrorMsg').textContent = tr('mirror.lost'); }
  }
  mirrorT = setTimeout(mirrorTick, 2000);
}
$('#mirrorBtn').onclick = () => { $('#mirror').hidden = !$('#mirror').hidden; $('#mirrorBtn').classList.toggle('on', !$('#mirror').hidden); mirrorTick(); };
document.addEventListener('visibilitychange', mirrorTick);

// ---------- first-run setup ----------
// on the screen: language → Wi-Fi (if offline) → password → place → access → done
// another device: language → code + password → place → access → done
const W = { i: 0, steps: [], lang: 'en', local: false, online: true, place: null, tz: '' };
function wizard(s) {
  W.local = s.local; W.lang = s.language || 'en';
  $('#setup').hidden = false; $('#login').hidden = true; $('#shell').hidden = true; $('#remote').hidden = true;
  W.steps = ['lang', ...(W.local && !W.online ? ['wifi'] : []), 'pw', 'place', 'access', 'done'];
  step(0);
  if (W.local) { // set up from a phone instead? then the screen moves on by itself
    const es = new EventSource('/api/events');
    es.addEventListener('setup', () => { if (!W.mine && ['lang', 'wifi', 'pw'].includes(W.steps[W.i])) finishOnScreen(); });
  }
}
async function finishOnScreen() { await api('/api/setup/finish', {}).catch(() => {}); toScreen(); }
function step(i) {
  W.i = i;
  const id = W.steps[i], body = $('#stepBody');
  $('#stepDots').replaceChildren(...W.steps.map((_, k) => el('i', { className: k < i ? 'done' : k === i ? 'on' : '' })));
  const head = (title, text) => [el('p', { className: 'eyebrow mono', textContent: tr('setup.step', { n: i + 1, of: W.steps.length }) }),
    el('h1', { textContent: title }), text ? el('p', { className: 'lead', textContent: text }) : null];
  const canBack = i > 0 && id !== 'done' && W.steps[i - 1] !== 'pw';
  const nav = (...btns) => el('div', { className: 'navrow' }, canBack ? el('button', { className: 'ghost', textContent: tr('back'), onclick: () => step(i - 1) }) : el('span'), el('span', { className: 'grow' }), ...btns);
  const next = (k = 'continue', fn) => el('button', { textContent: tr(k), onclick: async e => {
    e.target.disabled = true;
    try { if (await (fn ? fn() : true) !== false) return step(i + 1); } catch (err) { toast(err.message); }
    e.target.disabled = false;
  } });
  let kids = [];
  switch (id) {
    case 'lang':
      kids = [el('h1', { className: 'hello', textContent: tr('hello') }),
        el('div', { className: 'choices' }, ...LANGS.map(l => el('button', { className: 'choice' + (l === W.lang ? ' on' : ''), onclick: () => { W.lang = l; applyLang(l); step(i); } },
          el('b', { textContent: LANG_NAMES[l] }), el('span', { className: 'small', textContent: I18N[l]['setup.langHint'] })))),
        nav(next())];
      break;
    case 'wifi': {
      const ul = el('ul', { className: 'list' }), now = el('div'), cont = next();
      cont.disabled = true;
      const poll = async () => {
        if (W.steps[W.i] !== 'wifi') return;
        const w = await api('/api/wifi').catch(() => null);
        if (w) {
          now.replaceChildren(...wifiNow(w), el('p', { className: 'err', textContent: w.busy ? tr('connecting') : errText(w.error || '') }));
          cont.disabled = !w.online;
          if (w.hotspot) now.append(el('div', { className: 'ts-login' }, el('img', { className: 'qr', src: '/api/wifi/qr?' + encodeURIComponent(w.hotspot_pass || ''), alt: '' }),
            el('p', { className: 'small', textContent: tr('setup.wifiPhone', { ssid: w.hotspot_ssid, pass: w.hotspot_pass }) })));
        }
        setTimeout(poll, 2500);
      };
      kids = [...head(tr('setup.wifiTitle'), tr('setup.wifiText')), now, el('div', { className: 'row' }, el('button', { className: 'ghost', textContent: tr('wifi.scan'), onclick: () => wifiList(ul) })), ul,
        nav(el('button', { className: 'ghost', textContent: tr('skip'), onclick: () => step(i + 1) }), cont)];
      poll(); wifiList(ul);
      break;
    }
    case 'pw': {
      const pw = el('input', { type: 'password', placeholder: tr('pw.new'), autocomplete: 'new-password' });
      const pw2 = el('input', { type: 'password', placeholder: tr('pw.repeat'), autocomplete: 'new-password' });
      const code = el('input', { placeholder: tr('setup.code'), inputMode: 'numeric', autocomplete: 'one-time-code', maxLength: 6, className: 'mono code' });
      const err = el('p', { className: 'err' }), other = el('div', { className: 'aside' });
      const go = next('continue', async () => {
        if (pw.value.length < 8) { err.textContent = tr('err.password_short'); return false; }
        if (pw.value !== pw2.value) { err.textContent = tr('pw.mismatch'); return false; }
        W.mine = true;
        try { await api('/api/setup', { password: pw.value, code: code.value.trim(), language: W.lang }); }
        catch (e) { W.mine = false; err.textContent = e.message; return false; }
        cfg = await api('/api/config');
      });
      kids = [...head(tr('setup.pwTitle'), tr(W.local ? 'setup.pwText' : 'setup.pwTextRemote')), W.local ? null : code, pw, pw2, err, nav(go), W.local ? other : null];
      if (W.local) Promise.all([api('/api/setup/code'), loadOpen()]).then(([c, s]) => {
        const url = (s.urls[1] || s.urls[0]) + '/admin';
        other.replaceChildren(el('img', { className: 'qr', src: '/api/qr?text=' + encodeURIComponent(url), alt: '' }),
          el('div', {}, el('p', { className: 'small', textContent: tr('setup.orPhone') }), el('p', { className: 'mono', textContent: url }),
            el('p', {}, el('span', { className: 'small', textContent: tr('setup.codeIs') + ' ' }), el('b', { className: 'mono code', textContent: c.code }))));
      }).catch(() => {});
      break;
    }
    case 'place': {
      const chosen = el('p', { className: 'mono small', textContent: cfg.weather.place || '' });
      const tz = el('select'), name = el('input', { value: cfg.name || '', placeholder: tr('defaultName') });
      const fill = cur => tz.replaceChildren(...zones().map(([k, l]) => el('option', { value: k, textContent: label(l), selected: k === cur })));
      fill(W.tz || Intl.DateTimeFormat().resolvedOptions().timeZone);
      loadAccess().then(a => { if (!W.tz && a?.timezone && !/^(Etc\/)?UTC$/.test(a.timezone)) fill(a.timezone); });
      kids = [...head(tr('setup.placeTitle'), tr('setup.placeText')),
        placeSearch(p => { W.place = p; chosen.textContent = [p.name, p.admin1, p.country].filter(Boolean).join(', '); if (p.timezone) { W.tz = p.timezone; fill(p.timezone); } }, ''), chosen,
        el('label', { className: 'stack' }, el('span', { className: 'small', textContent: tr('f.systemZone') }), tz),
        el('label', { className: 'stack' }, el('span', { className: 'small', textContent: tr('f.name') }), name),
        nav(next('continue', async () => {
          if (W.place) Object.assign(cfg.weather, { place: W.place.name, lat: W.place.latitude, lon: W.place.longitude });
          cfg.name = name.value.trim();
          await api('/api/config', cfg);
          await api('/api/access/timezone', { timezone: tz.value }).catch(() => {});
        }))];
      break;
    }
    case 'access': {
      const lan = el('input', { type: 'checkbox', className: 'sw', checked: cfg.access.lan, onchange: e => { cfg.access.lan = e.target.checked; } });
      const ts = el('div', { className: 'row' });
      loadAccess().then(a => tsView(ts, a?.tailscale));
      kids = [...head(tr('setup.accessTitle'), tr('setup.accessText')),
        el('div', { className: 'field' }, el('label', { textContent: tr('access.lan') }), el('div', {}, lan), el('div', { className: 'hint', textContent: tr('access.lanHint') })),
        el('div', { className: 'field' }, el('label', { textContent: tr('access.tailscale') }), ts, el('div', { className: 'hint', textContent: tr('access.tailscaleHint') })),
        nav(next('continue', async () => {
          if (!cfg.access.lan && access?.via === 'lan' && !await ask(tr('access.lanOffWarn'))) return false;
          await api('/api/config', cfg);
        }))];
      break;
    }
    case 'done':
      kids = [el('p', { className: 'eyebrow mono', textContent: '✓' }), el('h1', { textContent: tr('setup.doneTitle') }), el('p', { className: 'lead', textContent: tr(W.local ? 'setup.doneText' : 'setup.doneTextRemote') }),
        el('div', { className: 'navrow' }, el('span', { className: 'grow' }), el('button', { textContent: tr(W.local ? 'setup.start' : 'setup.openSettings'), onclick: () => W.local ? finishOnScreen() : location.reload() }))];
      break;
  }
  body.replaceChildren(...kids.filter(Boolean));
}

// ---------- boot ----------
async function start() {
  try { cfg = await api('/api/config'); } catch (e) { return; }
  applyTheme(cfg.system.theme);
  $('#shell').hidden = false; $('#remote').hidden = onScreen;
  applyLang(cfg.system.language);
  tab = TABS.includes(location.hash.slice(1)) ? location.hash.slice(1) : location.hash === '#wifi' ? 'network' : 'photos';
  renderTabs();
  await loadPhotos().catch(() => {});
  renderForms();
  openTab(tab);
  const es = new EventSource('/api/events');
  es.addEventListener('wifi', () => !$('[data-tab=network]').hidden && loadWifi());
  es.addEventListener('config', e => { const c = JSON.parse(e.data); if (c.system.language !== LANG) { cfg = c; applyLang(c.system.language); } });
}
(async function boot() {
  icons();
  if (new URLSearchParams(location.search).has('back')) { $('#back').hidden = false; $('#back').onclick = toScreen; } // from another screen
  if (onScreen) {
    document.body.classList.add('screen');
    framePointer();
    screenSelects();
    $('#back').hidden = false; $('#back').onclick = toScreen;
    attachOSK($('#osk'), window, t => scrollBy({ top: t.getBoundingClientRect().top - innerHeight * 0.22, behavior: 'smooth' }));
  }
  let s;
  try { s = await (await fetch('/api/setup')).json(); } catch { s = { needed: false, language: 'en' }; }
  applyLang(s.language);
  if (s.needed) {
    if (onScreen) { $('#back').hidden = true; W.online = (await api('/api/wifi').catch(() => ({ online: true }))).online; }
    applyTheme(onScreen ? 'dark' : 'auto');
    return wizard(s);
  }
  start();
})();
