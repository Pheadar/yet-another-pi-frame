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
let bootName = ''; // before signing in: the name the frame gave with /api/setup
const frameName = () => cfg?.name || bootName || tr('defaultName');
function applyLang(l) {
  setLang(l, cfg?.name || bootName);
  translatePage();
  brief();
  $('#brandName').textContent = frameName();
  document.title = frameName() + ' · ' + tr('settings');
  $('#resetConfirm').placeholder = tr('reset.type', { phrase: tr('reset.phrase') });
  if (cfg && !$('#shell').hidden) { renderTabs(); renderForms(); }
}
function applyTheme(t) { document.documentElement.dataset.theme = t || 'auto'; }

// ---------- tabs ----------
// the nav groups the tabs under small headings; TABS stays flat so #hash links keep working
const TAB_GROUPS = [['tabg.slideshow', ['photos', 'show', 'clock', 'schedule', 'overlays']], ['tabg.pages', ['weather', 'calendar', 'flights']],
  ['tabg.extras', ['radar', 'youtube']], ['tabg.frame', ['network', 'system']]];
// "Advanced settings" (remembered per phone/screen): off, each page stops at its '#adv' mark and these tabs are hidden
const ADV_TABS = ['overlays'];
let advOn = localStorage.getItem('frame.adv') === '1';
// extras switched off in System → Features, or not installed on this frame (frame-features): their tabs, menu buttons and swipes go
const featOff = id => !!cfg && ((id === 'radar' && cfg.features?.radar === false) || ((id === 'flights' || id === 'flight') && cfg.features?.flights === false) ||
  (id === 'weather' && cfg.features?.weather === false) || (id === 'youtube' && cfg.installed?.youtube === false));
const tabShown = id => (advOn || !ADV_TABS.includes(id)) && !featOff(id);
const TABS = TAB_GROUPS.flatMap(g => g[1]);
let tab = 'photos';
// a tab changes the address (#weather…), so the browser's back button returns to the previous one.
// On a phone the list folds into one button showing the open tab.
function renderTabs() {
  const menu = el('button', { type: 'button', className: 'menu', onclick: () => $('#tabs').classList.toggle('open') }, el('span', { className: 'grow', textContent: tr('tab.' + tab) }));
  $('#tabs').replaceChildren(menu, ...TAB_GROUPS.flatMap(([g, ids]) => [el('div', { className: 'grp', textContent: tr(g) }), ...ids.filter(tabShown).map(id => el('button', { onclick: () => { $('#tabs').classList.remove('open'); if (id !== tab) location.hash = id; },
    className: id === tab ? 'on' : '', dataset: { t: id } },
    el('span', { className: 'n mono', textContent: String(TABS.filter(tabShown).indexOf(id) + 1).padStart(2, '0') }), el('span', { textContent: tr('tab.' + id) })))]));
}
$('#advToggle').checked = advOn;
$('#advToggle').onchange = e => { advOn = e.target.checked; localStorage.setItem('frame.adv', advOn ? '1' : '0'); applyAdv(); };
function applyAdv() {
  document.querySelectorAll('[data-adv]').forEach(x => x.hidden = !advOn);
  renderTabs(); renderForms(); openTab(tabShown(tab) ? tab : 'clock');
}
addEventListener('hashchange', () => { const h = location.hash.slice(1); if (cfg && TABS.includes(h) && tabShown(h) && h !== tab) openTab(h); });
function openTab(id) {
  tab = id;
  document.querySelectorAll('[data-tab]').forEach(s => s.hidden = s.dataset.tab !== id);
  document.querySelectorAll('#tabs button').forEach(b => b.classList.toggle('on', b.dataset.t === id));
  const m = $('#tabs .menu span'); if (m) m.textContent = tr('tab.' + id);
  history.replaceState(null, '', location.pathname + location.search + '#' + id);
  ({ photos: loadPhotos, network: loadNetwork, system: loadSystem, youtube: loadYoutube })[id]?.()?.catch?.(() => {});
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
// a field shown only while every given setting is on (or, with a function, true)
const when = (...ps) => () => ps.every(p => typeof p === 'function' ? p() : getP(tgt(), p));
const overlay = (p, what) => [[p + '.enabled', what, 'bool']];
const overlayLook = p => [
  [p + '.position', 'f.position', 'select', POS, null, when(p + '.enabled')],
  [p + '.size', 'f.size', 'range', [0.5, 2.5, 0.1], null, when(p + '.enabled')],
  [p + '.opacity', 'f.opacity', 'range', [0.2, 1, 0.05], null, when(p + '.enabled')],
];
const zones = () => (Intl.supportedValuesOf?.('timeZone') || []).map(z => [z, '=' + z.replace(/_/g, ' ')]);
const secs = s => s < 60 ? s + ' s' : s % 3600 === 0 ? s / 3600 + ' h' : s % 60 ? `${Math.floor(s / 60)} min ${s % 60} s` : s / 60 + ' min';
// a length of time in seconds, typed (or − / +) in seconds, minutes or hours
const UNITS = [[1, 'u.sec', 3, 3600], [60, 'u.min', 1, 1440], [3600, 'u.hours', 1, 24]];
function durBox(v, set) {
  let u = UNITS.findLast(([m]) => v >= m && v % m === 0) || UNITS[0];
  const box = el('div', { className: 'row' });
  const draw = () => {
    const n = Math.max(u[2], Math.min(u[3], Math.round(v / u[0])));
    const us = el('select', { onchange: e => { u = UNITS.find(x => String(x[0]) === e.target.value); v = Math.max(u[2], Math.min(u[3], n)) * u[0]; set(v); draw(); } },
      ...UNITS.map(x => el('option', { value: String(x[0]), textContent: tr(x[1]), selected: x === u })));
    box.replaceChildren(numBox(n, u[2], u[3], '', x => { v = x * u[0]; set(v); }), us);
  };
  draw();
  return box;
}
// YouTube: the TV skipper (iSponsorBlockTV) runs only on the Pi where it is installed
const SPONSOR_CATS = ['sponsor', 'selfpromo', 'intro', 'outro', 'music_offtopic', 'interaction', 'exclusive_access', 'preview', 'filler', 'hook'];
let ytState = null; // {available, running, devices} from the frame
const ytOk = () => !!ytState?.available;
async function loadYoutube() {
  ytState = await api('/api/sponsor').catch(() => ({ available: false }));
  renderForms();
}
// pairing or removing a TV is stored by the frame itself: take the new list over
async function ytRefresh() {
  const c = await api('/api/config').catch(() => null);
  if (c) cfg.sponsor.devices = c.sponsor.devices;
  await loadYoutube();
}
const named = m => v => tr(m[v]);
// preset choices ('preset'): v values, fmt label, and the range and unit of "Other…"
const FORMS = {
  formShow: [
    ['slideshow.interval_sec', 'f.interval', 'preset', { v: [10, 30, 60, 300, 900, 1800, 3600], fmt: secs, other: durBox }],
    ['slideshow.albums', 'f.albums', 'albums', null, 'h.albums'],
    ['slideshow.show_date', 'f.photoDate', 'bool'],
    ['#adv'],
    ['slideshow.order', 'f.order', 'select', [['shuffle', 'o.shuffle'], ['date', 'o.byDate'], ['name', 'o.byName']]],
    ['slideshow.fit', 'f.fit', 'select', [['contain', 'o.contain'], ['cover', 'o.cover']]],
    ['slideshow.background', 'f.background', 'select', [['blur', 'o.blur'], ['black', 'o.black']]],
    ['slideshow.transition', 'f.transition', 'select', [['fade', 'o.fade'], ['none', 'o.none']]],
    ['slideshow.transition_ms', 'f.transitionLen', 'preset', { v: [500, 1500, 3000], fmt: named({ 500: 'o.fast', 1500: 'o.normal', 3000: 'o.slow' }), min: 0, max: 10000, unit: 'ms' },
      null, () => tgt().slideshow.transition !== 'none'],
    ['slideshow.date_pos', 'f.position', 'select', [['bottom', 'o.bottomCenter'], ['top', 'o.topCenter']], null, when('slideshow.show_date')],
    ['#', 'sec.pair'],
    ['slideshow.pair_portrait', 'f.pairPortrait', 'bool', null, 'h.pairPortrait'],
    ['slideshow.pair_chance', 'f.pairChance', 'pct', [10, 100, 10, 50], 'h.pairChance', when('slideshow.pair_portrait')],
    ['#', 'sec.swipe'],
    ['slideshow.swipe_up', 'f.swipeUp', 'select', [['weather', 'tab.weather'], ['calendar', 'tab.calendar'], ['radar', 's.radar'], ['none', 'o.nothing']], 'h.swipe'],
    ['slideshow.swipe_down', 'f.swipeDown', 'select', [['weather', 'tab.weather'], ['calendar', 'tab.calendar'], ['radar', 's.radar'], ['none', 'o.nothing']]],
    ['#', 'sec.menu'],
    ['slideshow.menu', 'f.menu', 'menu', null, 'h.menu'],
  ],
  formOverlays: [
    ['#', 'sec.look'],
    ['overlays.color', 'f.textColor', 'select', [['white', 'o.white'], ['black', 'o.black']]],
    ['overlays.style', 'f.textStyle', 'select', [['shadow', 'o.shadow'], ['outline', 'o.outline'], ['box', 'o.box'], ['none', 'o.nothing']]],
    ['overlays.shift', 'f.shift', 'bool', null, 'h.shift'],
    ['overlays.swap', 'f.swap', 'bool', null, 'h.swap'],
    ['overlays.swap_min', 'f.swapEvery', 'swaprange', null, null, when('overlays.swap')],
  ],
  formClock: [
    ...overlay('clock', 'f.showClock'),
    ['clock.hour12', 'f.hourFormat', 'select', [[false, 'o.h24'], [true, 'o.h12']], null, when('clock.enabled')],
    ['clock.show_date', 'f.showDate', 'bool', null, null, when('clock.enabled')],
    ['#adv'],
    ...overlayLook('clock'),
    ['clock.date_style', 'f.dateStyle', 'select', [['long', 'o.dateLong'], ['short', 'o.dateShort'], ['numeric', 'o.dateNumeric']], null, when('clock.enabled', 'clock.show_date')],
    ['clock.weekday', 'f.weekday', 'bool', null, null, when('clock.enabled', 'clock.show_date')],
    ['clock.year', 'f.year', 'bool', null, null, when('clock.enabled', 'clock.show_date')],
    ['clock.capitalize', 'f.capitalize', 'bool', null, 'h.capitalize', when('clock.enabled', 'clock.show_date')],
    ['clock.timezone', 'f.clockZone', 'zone', null, 'h.clockZone', when('clock.enabled')],
  ],
  formWeather: [
    ...overlay('weather', 'f.showWeather'),
    ['weather.place', 'f.place', 'place'],
    ['weather.extra', 'f.extra', 'places', null, 'h.extra'],
    ['weather.units', 'f.units', 'select', [['celsius', '=°C'], ['fahrenheit', '=°F']]],
    ['#adv'],
    ...overlayLook('weather'),
    ['weather.extra_size', 'f.extraSize', 'range', [0.4, 2, 0.05], 'h.extraSize'],
    ['weather.icons', 'f.icons', 'select', [['color', 'o.color'], ['white', 'o.iconWhite'], ['black', 'o.iconBlack'], ['none', 'o.noIcon']]],
    ['weather.wind_unit', 'f.windUnit', 'select', [['ms', '=m/s'], ['kmh', '=km/h'], ['mph', '=mph'], ['kn', '=kn']]],
    ['weather.show_text', 'f.showText', 'bool'],
    ['weather.show_place', 'f.showPlace', 'bool'],
    ['weather.minmax', 'f.minmax', 'bool'],
    ['weather.rain', 'f.rain', 'bool'],
    ['weather.wind', 'f.wind', 'bool'],
  ],
  formCalendar: [
    ...overlay('calendar', 'f.showCal'),
    ['#', 'f.events'],
    ['#events', 'f.eventList', 'evbtn', null, 'h.events'],
    ['#adv'],
    ...overlayLook('calendar'),
    ['calendar.count', 'f.calCount', 'preset', { v: [1, 2, 3, 4, 5, 6], fmt: String }, null, when('calendar.enabled')],
    ['calendar.days', 'f.calDays', 'preset', { v: [7, 14, 30, 91, 365], fmt: named({ 7: 'o.week', 14: 'o.2weeks', 30: 'o.month', 91: 'o.3months', 365: 'o.year' }),
      min: 1, max: 400, unit: 'u.days' }, 'h.calDays', when('calendar.enabled')],
    ['calendar.flights', 'f.calFlights', 'bool', null, 'h.calFlights'],
  ],
  formFlights: [
    ['flights.list', 'f.flightList', 'flights', null, 'h.flights'],
    ['flights.auto_show', 'f.flightAuto', 'bool', null, 'h.flightAuto'],
    ['#adv'],
    ['flights.api_key', 'f.flightKey', 'flightkey', null, 'h.flightKey'],
    ['#demo', 'f.flightDemo', 'flightdemo', null, 'h.flightDemo'],
  ],
  formRadar: [
    ['radar.radius_km', 'f.radarRange', 'preset', { v: [25, 50, 100, 150, 250], fmt: n => n + ' km', min: 10, max: 250, unit: 'km' }, 'h.radar'],
    ['radar.theme', 'f.radarTheme', 'select', [['phosphor', 'o.thPhosphor'], ['amber', 'o.thAmber'], ['atc', 'o.thAtc'], ['tactical', 'o.thTactical'], ['night', 'o.thNight']]],
    ['#adv'],
    ['radar.place', 'f.radarPlace', 'radarplace'],
    ['radar.night_auto', 'f.radarNight', 'bool', null, 'h.radarNight'],
    ['radar.units', 'f.radarUnits', 'select', [['aviation', 'o.aviation'], ['metric', 'o.metricUnits']]],
  ],
  formYoutube: [
    ['#status', 'yt.status', 'ytstatus'],
    ['sponsor.enabled', 'f.ytOn', 'bool', null, 'h.ytOn', ytOk],
    ['#devices', 'yt.devices', 'ytdevices', null, null, ytOk],
    ['#add', 'yt.add', 'ytadd', null, 'yt.howto', ytOk],
    ['#adv'],
    ['sponsor.categories', 'yt.cats', 'cats', null, 'h.ytCats', ytOk],
    ['sponsor.mute_ads', 'f.ytMute', 'bool', null, null, ytOk],
    ['sponsor.skip_ads', 'f.ytSkipAds', 'bool', null, null, ytOk],
    ['sponsor.auto_play', 'f.ytAuto', 'bool', null, null, ytOk],
    ['#offset', 'yt.offset', 'ytoffset', null, 'h.ytOffset', () => ytOk() && cfg.sponsor.devices.length > 0],
  ],
  formSchedule: [
    ['schedule.night_enabled', 'f.night', 'bool'],
    ['schedule.night_off', 'f.nightOff', 'time', null, null, when('schedule.night_enabled')],
    ['schedule.night_on', 'f.nightOn', 'time', null, null, when('schedule.night_enabled')],
    ['schedule.sun_follow', 'f.sunFollow', 'bool', null, 'h.sunFollow'],
    ['schedule.sun_max', 'f.sunMax', 'pct', [5, 100, 5, 100], null, () => tgt().schedule.sun_follow],
    ['schedule.sun_min', 'f.sunMin', 'pct', [5, 100, 5, 30], 'h.sunMin', () => tgt().schedule.sun_follow],
    ['schedule.brightness', 'f.brightness', 'points', null, null, () => !tgt().schedule.sun_follow],
    ['#adv'],
    ['schedule.night_days', 'f.days', 'days', null, 'h.days', when('schedule.night_enabled')],
    ['schedule.touch_wake_min', 'f.touchWake', 'preset', { v: [2, 5, 10, 30, 60], fmt: m => m + ' min', min: 1, max: 120, unit: 'min' }, 'h.touchWake'],
    ['schedule.method', 'f.method', 'select', [['auto', 'o.auto'], ['hardware', 'o.ddc'], ['software', 'o.software']]],
  ],
  formSystem: [
    ['system.language', 'f.language', 'select', LANGS.map(l => [l, '=' + LANG_NAMES[l]])],
    ['name', 'f.name', 'text', () => tr('defaultName'), 'h.name'],
    ['greeting', 'f.greeting', 'text', () => tr('hello'), 'h.greeting'],
    ['#', 'sec.features'],
    ['features.weather', 'tab.weather', 'bool'],
    ['features.flights', 'tab.flights', 'bool'],
    ['features.radar', 'tab.radar', 'bool', null, 'h.features'],
    ['#adv'],
    ['system.theme', 'f.theme', 'select', [['auto', 'o.themeAuto'], ['light', 'o.light'], ['dark', 'o.dark']], 'h.theme'],
    ['greet_on_boot', 'f.greetOnBoot', 'bool', null, 'h.greetOnBoot'],
    ['#tz', 'f.systemZone', 'systz', null, 'h.systemZone'],
  ],
};
// overlays that would share a corner (the screen stacks them): named under each one's position
const CORNER = { clock: 'tab.clock', weather: 'tab.weather', calendar: 'tab.calendar' };
function sharing(path) {
  const o = tgt(), k = path.split('.')[0], at = getP(o, path);
  return Object.keys(CORNER).filter(x => x !== k && (o[x] || cfg[x])?.enabled && (o[x] || cfg[x]).position === at).map(x => tr(CORNER[x]));
}
const label = k => k.startsWith('=') ? k.slice(1) : tr(k);
const getP = (o, p) => p.split('.').reduce((a, k) => a?.[k], o);
const setP = (o, p, v) => { const ks = p.split('.'), last = ks.pop(); ks.reduce((a, k) => a[k], o)[last] = v; };
// settings for: this frame (target '') or an independent screen, which has its own look.
// A screen's look is shown with the same paths as the frame's settings (language and theme under system)
let target = '', look = null;
const PER_SCREEN = ['formShow', 'formOverlays', 'formClock', 'formWeather', 'formSchedule', 'formSystem'];
const NOT_PER_SCREEN = new Set(['name', '#tz', 'greeting', 'greet_on_boot', 'schedule.method', 'sec.features', 'features.weather', 'features.flights', 'features.radar']);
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
    else if (path === 'sponsor.enabled') save(() => setTimeout(loadYoutube, 1500));
    else save();
    if (path.startsWith('features.')) renderTabs();
    if ((type === 'bool' || type === 'select') && path !== 'system.language') renderForms(); // fields that depend on it appear or go
  };
  if (typeof opt === 'function') opt = opt();
  switch (type) {
    case 'bool': return el('input', { type: 'checkbox', className: 'sw', checked: !!v, onchange: e => set(e.target.checked) });
    case 'preset': return presetInput(v, opt, set);
    case 'swaprange': { // "every 30–60 min": both ends at once
      const ov = o.overlays, same = (a, b) => a[0] === b[0] && a[1] === b[1];
      const put = ([a, b]) => { ov.swap_min = Math.min(a, b); ov.swap_max = Math.max(a, b); save(); };
      return presetInput([ov.swap_min, ov.swap_max], { v: [[15, 30], [30, 60], [60, 120], [120, 180]], fmt: ([a, b]) => `${a}–${b} min`, same,
        other: (cur, put2) => el('div', { className: 'row' },
          numBox(cur[0], 15, 180, 'min', x => put2([x, Math.max(x, ov.swap_max)])), el('span', { textContent: '–' }),
          numBox(cur[1], 15, 180, 'min', x => put2([Math.min(ov.swap_min, x), x]))) }, put);
    }
    case 'zone': return zonePick(v || '', set, [['', 'o.frameZone']]).el;
    case 'text': return el('input', { value: v ?? '', placeholder: opt || '', onchange: e => set(e.target.value.trim()) });
    case 'time': return timeInput(v, set);
    case 'pct': return rangeInput(v || opt[3], opt[0], opt[1], opt[2], x => x + '%', set);
    case 'range': return rangeInput(v, opt[0], opt[1], opt[2], x => Math.round(x * 100) + '%', set);
    case 'select': {
      const s = el('select', { onchange: e => set(typeof opt[0][0] === 'boolean' ? e.target.value === 'true' : e.target.value) });
      opt.filter(([k]) => !(path.startsWith('slideshow.swipe_') && featOff(k))).forEach(([k, l]) => s.append(el('option', { value: String(k), textContent: label(l), selected: k === v })));
      return s;
    }
    case 'systz': {
      const z = zonePick(access?.timezone || browserZone(), async tz => { try { await api('/api/access/timezone', { timezone: tz }); toast(tr('saved')); } catch (err) { toast(err.message); } });
      if (!access) loadAccess().then(a => z.fill(a?.timezone || browserZone()));
      return z.el;
    }
    case 'menu': { // the home menu's buttons: tick to show, arrows to reorder
      const ALL = ['pause', 'hide', 'off', 'settings', 'weather', 'calendar', 'flight', 'radar'], NAME = { pause: 'm.pause', hide: 's.hide', off: 's.off', settings: 's.settings', weather: 's.weather', calendar: 's.calendar', flight: 's.flight', radar: 's.radar' };
      const d = el('div', { className: 'pts' });
      const draw = () => {
        const on = Array.isArray(getP(o, path)) ? getP(o, path) : ['pause', 'hide', 'off', 'settings', 'weather', 'calendar', 'flight'];
        const rows = [...on.filter(x => ALL.includes(x)), ...ALL.filter(x => !on.includes(x))].filter(x => !featOff(x));
        const hid = on.filter(x => featOff(x)); // switched-off extras keep their place for when they come back
        const put = (order, ticked) => { set([...order.filter(x => ticked.has(x)), ...hid]); };
        const tick = new Set(on);
        d.replaceChildren(...rows.map((id, i) => el('div', { className: 'row' },
          el('input', { type: 'checkbox', className: 'sw', checked: tick.has(id), onchange: e => { e.target.checked ? tick.add(id) : tick.delete(id); put(rows, tick); } }),
          el('span', { className: 'grow', textContent: label(NAME[id]) }),
          el('button', { type: 'button', className: 'ghost icon', textContent: '↑', disabled: i === 0, title: tr('o.up'), onclick: () => { [rows[i - 1], rows[i]] = [rows[i], rows[i - 1]]; put(rows, tick); draw(); } }),
          el('button', { type: 'button', className: 'ghost icon', textContent: '↓', disabled: i === rows.length - 1, title: tr('o.down'), onclick: () => { [rows[i + 1], rows[i]] = [rows[i], rows[i + 1]]; put(rows, tick); draw(); } }))));
      };
      draw();
      return d;
    }
    case 'albums': case 'days': case 'cats': {
      const items = type === 'days' ? T.daysShort.map((d, i) => [i, cap(d)]) : type === 'cats' ? SPONSOR_CATS.map(k => [k, tr('cat.' + k)]) : albums.map(a => [a.name, `${a.name} (${a.count})`]);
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
      const d = el('div', { className: 'pts places' }), v = getP(o, path) || [];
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
    case 'ytstatus': {
      if (!ytState) return el('span', { className: 'small', textContent: '…' });
      return el('span', { className: 'small mono', textContent: tr(!ytState.available ? 'yt.na' : ytState.running ? 'yt.running' : 'yt.stopped') });
    }
    case 'ytdevices': {
      const devs = o.sponsor.devices;
      if (!devs.length) return el('p', { className: 'small', textContent: tr('yt.none') });
      return el('div', { className: 'pts' }, ...devs.map(d => el('div', { className: 'row' }, el('span', { className: 'grow', textContent: d.name }),
        el('button', { type: 'button', className: 'ghost', textContent: tr('remove'),
          onclick: () => api('/api/sponsor/device/' + encodeURIComponent(d.screen_id), undefined, 'DELETE').then(ytRefresh).catch(e => toast(e.message)) }))));
    }
    case 'ytadd': { // the TV shows a 12-digit code under YouTube > Settings > Link with TV code
      const inp = el('input', { inputMode: 'numeric', autocomplete: 'off', maxLength: 17, placeholder: '000 000 000 000', className: 'grow mono' });
      const go = el('button', { type: 'button', textContent: tr('yt.pair'), onclick: async () => {
        if (inp.value.replace(/[\s-]/g, '').length !== 12) return toast(errText('badcode'));
        go.disabled = true;
        try { await api('/api/sponsor/pair', { code: inp.value }); toast(tr('yt.paired')); await ytRefresh(); }
        catch (e) { toast(e.message); go.disabled = false; }
      } });
      return el('div', { className: 'row ytadd' }, inp, go);
    }
    case 'ytoffset': return el('div', { className: 'pts' }, ...o.sponsor.devices.map(d => el('div', { className: 'row' },
      el('span', { className: 'grow', textContent: d.name }), numBox(d.offset || 0, 0, 5000, 'ms', x => { d.offset = x; save(); }))));
    case 'radarplace': {
      const r = o.radar, d = el('div', { className: 'place' });
      const cur = el('p', { className: 'small', textContent: r.place || (r.lat || r.lon ? r.lat.toFixed(2) + ', ' + r.lon.toFixed(2) : tr('f.radarSame')) });
      const same = el('button', { type: 'button', className: 'ghost', textContent: tr('f.radarSame'), hidden: !(r.place || r.lat || r.lon),
        onclick: () => { r.place = ''; r.lat = 0; r.lon = 0; save(); draw(); } });
      d.append(cur, same, placeSearch(p => { r.place = p.name; r.lat = p.latitude; r.lon = p.longitude; save(); draw(); }, ''));
      return d;
    }
    case 'place':      return placeSearch(p => { o.weather.place = p.name; o.weather.lat = p.latitude; o.weather.lon = p.longitude; save(); }, v || ' ');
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
// a few common choices as buttons, and "Other…" for any value in range (when the field has one)
function presetInput(v, { v: list, fmt, min, max, unit, same = (a, b) => a === b, other }, set) {
  const d = el('div', { className: 'chips' });
  let custom = !list.some(x => same(x, v));
  const pick = x => { v = x; set(x); };
  const draw = () => {
    d.replaceChildren(...list.map(x => el('button', { type: 'button', className: 'chipb' + (!custom && same(x, v) ? ' on' : ''),
      textContent: fmt(x), onclick: () => { custom = false; pick(x); draw(); } })));
    if (max === undefined && !other) return;
    d.append(el('button', { type: 'button', className: 'chipb' + (custom ? ' on' : ''), textContent: tr('o.other'), onclick: () => { custom = true; draw(); } }));
    if (custom) d.append(other ? other(v, x => { pick(x); }) : numBox(v, min, max, unit, pick));
  };
  draw();
  return d;
}
// a number with its unit: typed on a phone, − / + on the frame's screen
function numBox(v, min, max, unit, set) {
  const u = unit?.includes('.') ? tr(unit) : unit || '';
  if (onScreen) return rangeInput(v, min, max, max >= 5000 ? 100 : max >= 1000 ? 5 : 1, x => (x + ' ' + u).trim(), set);
  let x = +v;
  const clamp = n => Math.min(max, Math.max(min, Math.round(n) || min));
  const put = n => { n = clamp(n); inp.value = n; if (n !== x) { x = n; set(x); } };
  const inp = el('input', { inputMode: 'numeric', value: x, className: 'numv', onchange: e => put(+e.target.value) });
  const btn = (d, t) => el('button', { type: 'button', className: 'ghost nb', textContent: t, onclick: () => put(x + d) });
  return el('div', { className: 'num' }, btn(-1, '−'), inp, btn(1, '+'), u ? el('span', { className: 'small', textContent: u }) : null); // big − / +: no tiny arrows
}
// a time zone: the likely ones first; "Search…" finds any of the ~400 others by typing part of the name
const NEAR_ZONES = ['Europe/Lisbon', 'Atlantic/Madeira', 'Atlantic/Azores', 'Europe/Bucharest', 'Europe/London', 'Europe/Madrid', 'Europe/Paris', 'UTC'];
const browserZone = () => Intl.DateTimeFormat().resolvedOptions().timeZone || '';
function zonePick(cur, set, first = []) {
  const MORE = '\u0001more', zl = z => z.replace(/_/g, ' ');
  const s = el('select', { onchange: e => e.target.value === MORE ? find() : (cur = e.target.value, set(cur)) });
  const q = el('input', { placeholder: tr('tz.search'), hidden: true, autocomplete: 'off', spellcheck: false });
  const res = el('div', { className: 'results', hidden: true });
  const fill = c => {
    cur = c;
    const top = [...new Set([c, ...NEAR_ZONES])].filter(z => z && !first.some(f => f[0] === z)).map(z => [z, '=' + zl(z)]);
    s.replaceChildren(...[...first, ...top].map(([k, l]) => el('option', { value: k, textContent: label(l), selected: k === c })), el('option', { value: MORE, textContent: tr('tz.more') }));
  };
  const find = () => { s.value = cur; q.hidden = false; q.value = ''; q.focus(); res.hidden = true; };
  q.oninput = () => {
    const t = q.value.trim().toLowerCase().replace(/\s+/g, ' ');
    const hits = t ? zones().map(z => z[0]).filter(z => zl(z).toLowerCase().includes(t)).slice(0, 8) : [];
    res.replaceChildren(...(hits.length ? hits.map(z => el('button', { type: 'button', className: 'ghost', textContent: zl(z),
      onclick: () => { fill(z); set(z); q.hidden = res.hidden = true; } })) : [el('p', { className: 'small', textContent: tr('place.none') })]));
    res.hidden = !t;
  };
  fill(cur);
  return { el: el('div', { className: 'place' }, s, q, res), fill };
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
  if (!featOff('flights')) api('/api/flights').then(x => { fl = x || []; draw(); }).catch(() => {});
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
    return [dep && s.state !== 'landed' && tr('fl.sched', { t: EV.airport(dep, sc.dep_off) }), sc?.dep_delay > 0 && tr('fl.delay', { n: sc.dep_delay }),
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
  const load = () => featOff('flights') ? Promise.resolve() : api('/api/flights').then(x => { st = x || []; draw(); }).catch(() => {});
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
    const into = box;
    for (const f of fields) {
      if (target && (NOT_PER_SCREEN.has(f[0]) || NOT_PER_SCREEN.has(f[1]))) continue;
      if (f[0] === '#') { into.append(el('h2', { textContent: tr(f[1]), dataset: { sec: f[1] } })); continue; }
      if (f[0] === '#adv') { // the rest shows only with "Advanced settings" on
        if (!advOn) break;
        box.append(el('h2', { className: 'advh', textContent: tr('adv') })); continue;
      }
      if (f[5] && !f[5]()) continue; // shown only with another setting
      const row = el('div', { className: ['ytdevices', 'ytadd', 'ytoffset', 'cats'].includes(f[2]) ? 'field stack' : 'field' }, el('label', { textContent: tr(f[1]) }), el('div', {}, control(f)));
      if (f[4]) row.append(el('div', { className: 'hint', textContent: tr(f[4]) }));
      const near = /^(clock|weather|calendar)\.position$/.test(f[0]) ? sharing(f[0]) : [];
      if (near.length) row.append(el('div', { className: 'hint warn', textContent: tr('h.shared', { w: near.join(', ') }) }));
      into.append(row);
    }
  }
  brief();
}
// a long help text shows its first sentence; "More" shows the rest
function brief(root = document) {
  root.querySelectorAll('.hint, p.small[data-t]').forEach(h => {
    const t = h.textContent;
    if (h.querySelector('.more') || h.dataset.open === t || t.length < 110) return;
    const i = t.search(/[.!?](\s|$)/);
    if (i < 0 || i > t.length - 25) return;
    h.replaceChildren(t.slice(0, i + 1) + ' ', el('button', { type: 'button', className: 'more', textContent: tr('more'),
      onclick: () => { h.dataset.open = t; h.textContent = t; } }));
  });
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
  if (!($('#wifiGroup').hidden = w.managed === false)) $('#wifiNow').replaceChildren(...wifiNow(w));
  $('#wifiErr').textContent = w.busy ? tr('connecting') : errText(w.error || '');
  loadWifi.t = setTimeout(loadWifi, w.busy ? 2000 : 10000);
}
// 👁 button that shows or hides a password field's text
function showPw(pw) {
  const b = el('button', { type: 'button', className: 'ghost', textContent: '👁', title: tr('pw.show') });
  b.onpointerdown = e => e.preventDefault(); // keep the field (and the on-screen keyboard) focused
  b.onclick = () => { pw.type = pw.type === 'password' ? 'text' : 'password'; b.classList.toggle('on', pw.type === 'text'); };
  return b;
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
        el('span', { className: 'small mono', textContent: ` ${n.secure ? '🔒' : ''} ${n.signal}%` })), pw, n.secure ? showPw(pw) : '', el('button', { textContent: tr('connect'), onclick: go }));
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
  if (cfg?.installed?.remote === false) return box.replaceChildren(el('span', { className: 'small', textContent: tr('ts.notChosen') }));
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
  $('#tsBox').closest('.field').hidden = $('#accSsh').closest('.field').hidden = !a.appliance; // off the Pi: the computer's own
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

// "Add photos" on the frame's own screen: its browser cannot pick files, so it shows how to send them
// from a phone or computer (a code for the camera, and the address)
async function addElsewhere() {
  let url = '';
  try { const s = await api('/api/system'); url = (s.urls[1] || s.urls[0]) + '/admin'; } catch { }
  const box = el('div', { className: 'ask' }, el('div', { className: 'away' },
    el('h3', { textContent: tr('photos.awayTitle') }),
    el('p', { textContent: tr('photos.awayHow') }),
    url && el('div', { className: 'row' }, el('img', { className: 'qr', src: '/api/qr?text=' + encodeURIComponent(url), alt: '' }), el('b', { className: 'mono', textContent: url })),
    el('div', { className: 'row' }, el('button', { type: 'button', textContent: tr('continue'), onclick: () => box.remove() }))));
  box.onclick = e => e.target === box && box.remove();
  document.body.append(box);
}

// ---------- system ----------
async function loadSystem() {
  const s = await api('/api/system');
  const h = Math.floor(s.uptime / 3600);
  $('#sysInfo').textContent = [tr('sys.version', { v: s.version }), tr('sys.uptime', { d: Math.floor(h / 24), h: h % 24 }), s.temp_c && `CPU ${s.temp_c.toFixed(0)} °C`,
    tr('sys.free', { s: gb(s.disk.free) }), ...(s.ips || [])].filter(Boolean).join(' · ');
  $('#reboot').hidden = $('#poweroff').hidden = !s.appliance; // off the Pi: not this program's computer to restart
  loadBackups();
}
$('#pwSave').onclick = async () => {
  if ($('#pwNew').value !== $('#pwNew2').value) { $('#pwMsg').textContent = tr('pw.mismatch'); return; }
  try { await api('/api/password', { current: $('#pwCur').value, new: $('#pwNew').value }); $('#pwMsg').textContent = tr('pw.changed'); $('#pwCur').value = $('#pwNew').value = $('#pwNew2').value = ''; }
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
      loadAccess().then(a => { tsView(ts, a?.tailscale); ts.parentNode.hidden = !a?.appliance; });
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
  if (!tabShown(tab)) tab = 'clock';
  document.querySelectorAll('[data-adv]').forEach(x => x.hidden = !advOn);
  renderTabs();
  await loadPhotos().catch(() => {});
  renderForms();
  openTab(tab);
  const sec = new URLSearchParams(location.search).get('section'); // e.g. the radar button on the screen: open at that section
  if (sec) document.querySelector('[data-sec="sec.' + sec + '"]')?.scrollIntoView();
  const es = new EventSource('/api/events');
  es.addEventListener('wifi', e => { setOfflineNet(JSON.parse(e.data)); !$('[data-tab=network]').hidden && loadWifi(); });
// offline: the internet pages are greyed out (CSS: body.offline-net)
function setOfflineNet(w) {
  const off = !!w && !w.online;
  document.body.classList.toggle('offline-net', off); $('#offBanner').hidden = !off;
  $('#openGroup').hidden = off; // no other device can reach the frame without a network
}
api('/api/wifi').then(setOfflineNet).catch(() => {});
  es.addEventListener('config', e => { const c = JSON.parse(e.data); if (c.system.language !== LANG) { cfg = c; applyLang(c.system.language); } });
}
(async function boot() {
  icons();
  if (new URLSearchParams(location.search).has('back')) { $('#back').hidden = false; $('#back').onclick = toScreen; } // from another screen
  if (onScreen) {
    document.body.classList.add('screen'); document.documentElement.classList.add('screen'); // bigger: rem follows <html>
    framePointer();
    screenSelects();
    $('#back').hidden = false; $('#back').onclick = toScreen;
    $('#logout').hidden = true; // nobody signs out of the screen itself
    $('#upFiles').closest('label').addEventListener('click', e => { e.preventDefault(); addElsewhere(); }); // no file picker here
    attachOSK($('#osk'), window, t => scrollBy({ top: t.getBoundingClientRect().top - innerHeight * 0.22, behavior: 'smooth' }));
  }
  let s;
  try { s = await (await fetch('/api/setup')).json(); } catch { s = { needed: false, language: 'en' }; }
  bootName = s.name || '';
  applyLang(s.language);
  if (s.needed) {
    if (onScreen) { $('#back').hidden = true; W.online = (await api('/api/wifi').catch(() => ({ online: true }))).online; }
    applyTheme(onScreen ? 'dark' : 'auto');
    return wizard(s);
  }
  start();
})();
