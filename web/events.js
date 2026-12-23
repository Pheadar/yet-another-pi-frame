'use strict';
// the frame — the calendar page's list and the event editor, shared by the screen (screen.js) and the
// settings on a phone (admin.js). No native date/time pickers: the screen's browser has none that work by touch,
// so days and times are picked with − / + buttons (held down, they repeat). Texts live in i18n.js.
const EV = (() => {
  const pad = n => String(n).padStart(2, '0');
  const capF = s => s.charAt(0).toUpperCase() + s.slice(1);
  const mk = (tag, cls, text) => { const e = document.createElement(tag); if (cls) e.className = cls; if (text !== undefined) e.textContent = text; return e; };
  const ICO = {
    plane: '<path d="M10.5 21l1.5-1 1.5 1v-1.5l-1-1V13l7 2.5V14l-7-4.5V4.5a1 1 0 0 0-1-1h0a1 1 0 0 0-1 1v5L3.5 14v1.5l7-2.5v5.5l-1 1z"/>',
    repeat: '<path d="M4 11a8 8 0 0 1 14-5l2 2M20 4v4h-4M20 13a8 8 0 0 1-14 5l-2-2M4 20v-4h4"/>',
    plus: '<path d="M12 5v14M5 12h14"/>', minus: '<path d="M5 12h14"/>', back: '<path d="M15 5l-7 7 7 7"/>',
    check: '<path d="M5 12l5 5L20 7"/>', box: '<rect x="4" y="4" width="16" height="16" rx="3"/>',
  };
  const icon = n => `<svg class="evi" viewBox="0 0 24 24" aria-hidden="true">${ICO[n] || ''}</svg>`;
  const dayStart = d => new Date(d.getFullYear(), d.getMonth(), d.getDate());
  const hhmm = d => pad(d.getHours()) + ':' + pad(d.getMinutes());
  const iso = d => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
  // the best known departure time of a flight (AviationStack, with a key), unix ms
  const depTime = f => f?.sched && (f.sched.dep_act || f.sched.dep_est || f.sched.dep) || 0;
  // a flight's time on its airport's clock (off: minutes east of UTC), as the ticket shows it
  const known = off => typeof off === 'number';
  const airClock = (ms, off) => { const a = new Date(ms + off * 60000); return pad(a.getUTCHours()) + ':' + pad(a.getUTCMinutes()); };
  // …and this device's time beside it when the clocks differ: "13:00 local time (10:00 here)"
  const airport = (ms, off) => {
    const d = new Date(ms);
    if (!known(off) || -d.getTimezoneOffset() === off) return hhmm(d);
    return tr('fl.localHere', { t: airClock(ms, off), h: hhmm(d) });
  };

  // every coming event within `days`, soonest first: {title, t (Date), allDay, flight, ev (the stored event)}
  function upcoming(cfg, flights, days) {
    const now = new Date(), end = dayStart(now).getTime() + (days + 1) * 86400e3, out = [];
    for (const e of cfg?.calendar?.events || []) {
      const [y, m, d] = e.date.split('-').map(Number);
      const at = yy => { const t = new Date(yy, m - 1, d); if (e.time) t.setHours(+e.time.slice(0, 2), +e.time.slice(3)); return t; };
      // an all-day event lasts the day; one with a time, an hour after it starts
      const over = t => (e.time ? t.getTime() + 3600e3 : t.getTime() + 86400e3) <= now.getTime();
      let t = at(e.yearly ? Math.max(y, now.getFullYear()) : y);
      if (over(t)) { if (!e.yearly) continue; t = at(t.getFullYear() + 1); }
      out.push({ title: e.title, t, allDay: !e.time, ev: e });
    }
    for (const f of cfg?.flights?.list || []) {
      const st = (flights || []).find(x => x.id === f.id);
      if (st && (st.state === 'done' || st.state === 'landed')) continue;
      const [y, m, d] = f.date.split('-').map(Number), dep = depTime(st);
      const t = dep ? new Date(dep) : new Date(y, m - 1, d);
      if (t.getTime() + 2 * 86400e3 <= now.getTime()) continue;
      out.push({ title: flightTitle(f), f, t, allDay: !dep, flight: st || { state: 'later' },
        hm: dep && known(st.sched.dep_off) ? airClock(dep, st.sched.dep_off) : '' }); // the ticket's time
    }
    return out.filter(e => e.t.getTime() < end).sort((a, b) => a.t - b.t);
  }
  const flightTitle = f => [f.note, f.number].filter(Boolean).join(' · ');
  // one-off events and flights already over, newest first (kept so they can be changed or deleted)
  function past(cfg, coming) {
    const shown = new Set(coming.map(e => e.ev || e.f));
    return [...(cfg?.calendar?.events || []).filter(e => !e.yearly), ...(cfg?.flights?.list || [])]
      .filter(e => !shown.has(e)).sort((a, b) => (b.date + (b.time || '')).localeCompare(a.date + (a.time || '')));
  }
  // "in 12 days", "tomorrow 18:00", "today", "in 25 min", "in the air"
  function until(e) {
    if (e.flight?.state === 'airborne') return tr('fl.airborne');
    if (e.flight?.state === 'cancelled') return tr('fl.cancelled');
    const now = new Date(), days = Math.round((dayStart(e.t) - dayStart(now)) / 86400e3);
    if (days <= 0) {
      if (e.allDay) return tr('s.today');
      const min = Math.round((e.t - now) / 60000);
      return min <= 0 ? tr('cal.now') : min < 60 ? tr('cal.inMin', { n: min }) : tr('cal.todayAt', { t: e.hm || hhmm(e.t) });
    }
    if (days === 1) return e.allDay ? tr('s.tomorrow') : tr('cal.tomorrowAt', { t: e.hm || hhmm(e.t) });
    return tr('cal.inDays', { n: days });
  }

  // a tap that ignores scrolling (the finger moved) — pages may pass their own guard against double taps
  function tap(el, fn, guard = () => true) {
    let at = null;
    el.addEventListener('pointerdown', e => { at = [e.clientX, e.clientY]; });
    el.addEventListener('pointerup', e => {
      if (e.button > 0 || !at) return;
      const moved = Math.hypot(e.clientX - at[0], e.clientY - at[1]) > 12;
      at = null;
      e.stopPropagation();
      if (!moved && guard()) fn(e);
    });
    el.addEventListener('pointercancel', () => { at = null; });
    el.addEventListener('click', e => { if (e.detail === 0 && guard()) fn(e); }); // keyboard
  }

  // a calendar row: day, weekday, title (+ time), how long until
  function row(day, wk, title, sub, right, kind) {
    const r = mk('div', 'cev' + (kind ? ' ' + kind : ''));
    const d = mk('div', 'cd'); d.append(mk('b', '', day), mk('span', '', wk));
    const m = mk('div', 'cm'), n = mk('div', 'cn');
    if (kind?.includes('fl')) n.insertAdjacentHTML('beforeend', icon('plane') + ' ');
    n.append(title);
    if (kind?.includes('yr')) n.insertAdjacentHTML('beforeend', ' ' + icon('repeat'));
    m.append(n);
    if (sub) m.append(mk('div', 'ct', sub));
    r.append(d, m, mk('div', 'cu', right || ''));
    return r;
  }
  // the list: by month (a month stays together), with edit(ev) and editFlight(f), rows are tapped to change them
  function list(box, cfg, flights, { edit, editFlight, guard, redraw } = {}) {
    const ev = upcoming(cfg, flights, 400);
    let month = '', grp = box;
    box.replaceChildren();
    if (!ev.length) box.append(mk('p', 'none', tr('s.noEvents')));
    const group = h => { grp = mk('section'); grp.append(mk('h2', '', h)); box.append(grp); };
    for (const e of ev) {
      const k = e.t.getFullYear() + '-' + e.t.getMonth();
      if (k !== month) { month = k; group(capF(T.months[e.t.getMonth()]) + ' ' + e.t.getFullYear()); }
      const r = row(String(e.t.getDate()), capF(T.daysShort[e.t.getDay()]), e.title, e.allDay ? '' : e.hm || hhmm(e.t), capF(until(e)),
        [e.flight ? 'fl' : '', e.ev?.yearly ? 'yr' : '', (e.ev ? edit : editFlight) ? 'ed' : ''].filter(Boolean).join(' '));
      if (e.ev && edit) tap(r, () => edit(e.ev), guard);
      else if (e.f && editFlight) tap(r, () => editFlight(e.f), guard);
      grp.append(r);
    }
    const old = edit ? past(cfg, upcoming(cfg, flights, 36500)) : [];
    if (!old.length) return;
    // past one-off events stay out of the way until asked for
    const more = button(`${tr('ev.past')} (${old.length})`, 'pastbtn' + (box.showPast ? ' on' : ''), null);
    more.setAttribute('aria-expanded', !!box.showPast);
    tap(more, () => { box.showPast = !box.showPast; redraw ? redraw() : list(box, cfg, flights, { edit, editFlight, guard }); }, guard);
    group(''); grp.replaceChildren(more);
    if (box.showPast) {
      for (const e of old) {
        const t = new Date(e.date + 'T12:00');
        const fl = !!e.number;
        const r = row(String(t.getDate()), T.monthsShort[t.getMonth()] + ' ' + String(t.getFullYear()).slice(2), fl ? flightTitle(e) : e.title, e.time, '', fl ? 'fl ed old' : 'ed old');
        tap(r, () => fl ? editFlight(e) : edit(e), guard);
        grp.append(r);
      }
    }
  }

  // − value + ; held down it repeats. step(d) changes the value, show() gives its text
  function stepper(step, show, cls = '') {
    const v = mk('span', 'sv');
    const draw = () => { v.textContent = show(); };
    const b = (n, d) => {
      const x = mk('button', 'sb'); x.type = 'button'; x.innerHTML = icon(n); x.setAttribute('aria-label', d > 0 ? '+' : '−');
      let t1, t2;
      const stop = () => { clearTimeout(t1); clearInterval(t2); };
      x.addEventListener('pointerdown', e => {
        e.preventDefault(); // keeps the keyboard's field focused elsewhere from scrolling
        step(d); draw(); stop();
        t1 = setTimeout(() => { t2 = setInterval(() => { step(d); draw(); }, 110); }, 450);
      });
      for (const ev of ['pointerup', 'pointercancel', 'pointerleave']) x.addEventListener(ev, stop);
      x.addEventListener('click', e => { if (e.detail === 0) { step(d); draw(); } });
      return x;
    };
    const s = mk('div', 'stp ' + cls);
    s.append(b('minus', -1), v, b('plus', 1));
    draw();
    s.redraw = draw;
    return s;
  }
  const daysIn = (y, m) => new Date(y, m, 0).getDate(); // m 1-12
  // date picker: day, month, year. get() → 'YYYY-MM-DD'; year(false) hides the year (every year)
  function dateField(value) {
    const t = value ? new Date(value + 'T12:00') : new Date();
    let y = t.getFullYear(), m = t.getMonth() + 1, d = t.getDate();
    const fix = () => { d = Math.min(d, daysIn(y, m)); };
    const wrap = (x, lo, hi) => x < lo ? hi : x > hi ? lo : x;
    const yr = stepper(s => { y = Math.min(Math.max(y + s, 2000), 2100); fix(); dd.redraw(); }, () => String(y), 's-yr');
    const mm = stepper(s => { m = wrap(m + s, 1, 12); fix(); dd.redraw(); }, () => T.monthsShort[m - 1], 's-mo');
    const dd = stepper(s => { d = wrap(d + s, 1, daysIn(y, m)); }, () => String(d), 's-dy');
    const box = mk('div', 'evrow dt');
    box.append(dd, mm, yr);
    return { el: box, get: () => `${y}-${pad(m)}-${pad(d)}`, year: on => { yr.hidden = !on; } };
  }
  // time picker: hours, minutes (5 by 5); change(value) after each step
  function timeField(value, change) {
    let h = value ? +value.slice(0, 2) : 12, mi = value ? +value.slice(3, 5) : 0;
    const get = () => pad(h) + ':' + pad(mi);
    const hs = stepper(s => { h = (h + s + 24) % 24; change?.(get()); }, () => pad(h), 's-hr');
    const ms = stepper(s => { mi = (Math.round(mi / 5) * 5 + s * 5 + 60) % 60; change?.(get()); }, () => pad(mi), 's-mi');
    const box = mk('div', 'evrow');
    box.append(hs, mk('span', 'colon', ':'), ms);
    return { el: box, get };
  }
  // a check button (no native switch on the screen's page)
  function toggle(label, on, change) {
    const b = mk('button', 'tog'); b.type = 'button';
    const draw = () => { b.innerHTML = icon(on ? 'check' : 'box'); b.append(label); b.classList.toggle('on', on); };
    b.onclick = () => { on = !on; draw(); change?.(on); };
    draw();
    return { el: b, get: () => on };
  }
  const button = (text, cls, fn) => { const b = mk('button', cls, text); b.type = 'button'; b.onclick = fn; return b; };
  // a sheet over the page; top: stays clear of the screen's on-screen keyboard. Returns {box, close}
  function sheet(title, kids, { top = false } = {}) {
    const box = mk('div', 'evx' + (top ? ' top' : '')), s = mk('div', 'sh');
    s.append(mk('h3', '', title), ...kids);
    box.append(s);
    document.body.append(box);
    return { box, close: () => box.remove() };
  }
  // a question in the page (no system dialogs on the screen): resolves true/false
  function ask(msg, { danger = false, top = false, ok = tr('continue') } = {}) {
    return new Promise(res => {
      const done = v => { sh.close(); res(v); };
      const sh = sheet(msg, [mk('div', 'evbtns')], { top });
      sh.box.querySelector('.evbtns').append(button(tr('cancel'), 'ghost', () => done(false)), button(ok, danger ? 'danger' : '', () => done(true)));
    });
  }
  // fetch the settings, change their events (or flights), send them back (the screen has no copy of its own to keep)
  async function store(change, flights = false) {
    const get = await fetch('/api/config');
    if (!get.ok) throw new Error(errText((await get.text()).trim()));
    const c = await get.json();
    if (flights) c.flights.list = change(c.flights.list || []);
    else c.calendar.events = change(c.calendar.events || []);
    const r = await fetch('/api/config', { method: 'POST', headers: { 'X-Frame': '1', 'Content-Type': 'application/json' }, body: JSON.stringify(c) });
    if (!r.ok) throw new Error(errText((await r.text()).trim()));
    return c;
  }
  const newId = () => Math.random().toString(36).slice(2, 14);
  // the editor for one event (null: a new one). opts: save(change) stores a change to the event list,
  // ask(msg) for the delete question, toast(text), top (the screen: clear of its keyboard), done() after a change
  function editor(e, { save = store, ask: q = ask, toast, top = false, done } = {}) {
    const isNew = !e;
    e = e ? { ...e } : { id: newId(), title: '', date: '', time: '', yearly: false };
    const title = mk('input', 'evt'); title.value = e.title; title.placeholder = tr('ev.title'); title.maxLength = 60;
    title.setAttribute('enterkeyhint', 'done');
    const date = dateField(e.date || iso(new Date()));
    const tm = timeField(e.time), at = toggle(tr('ev.atTime'), !!e.time, on => { tm.el.hidden = !on; allDay.hidden = on; });
    const allDay = mk('span', 'small', tr('ev.allDay'));
    tm.el.hidden = !e.time; allDay.hidden = !!e.time;
    const yr = toggle(tr('ev.yearly'), e.yearly, on => date.year(!on));
    date.year(!e.yearly);
    let busy = false;
    const run = async change => {
      if (busy) return;
      busy = true;
      try { await save(change); sh.close(); done?.(); } catch (err) { toast?.(err.message); } finally { busy = false; }
    };
    const ok = button(tr('ev.save'), '', () => {
      const n = { ...e, title: title.value.trim(), date: date.get(), time: at.get() ? tm.get() : '', yearly: yr.get() };
      if (!n.title) { toast?.(tr('ev.need')); title.focus(); return; }
      run(list => { const i = list.findIndex(x => x.id === n.id); if (i >= 0) list[i] = n; else list.push(n); return list; });
    });
    const del = isNew ? '' : button(tr('ev.delete'), 'ghost del', async () => {
      if (await q(tr('ev.deleteConfirm', { t: e.title }), { danger: true, top, ok: tr('ev.delete') })) run(list => list.filter(x => x.id !== e.id));
    });
    const btns = mk('div', 'evbtns');
    btns.append(del, mk('span', 'grow'), button(tr('cancel'), 'ghost', () => sh.close()), ok);
    const lab = k => mk('div', 'evl', tr(k));
    const sh = sheet(tr(isNew ? 'ev.new' : 'ev.change'), [title,
      lab('ev.date'), mk('div', 'evrow wrap'), lab('ev.time'), mk('div', 'evrow wrap'), btns], { top });
    const [r1, r2] = sh.box.querySelectorAll('.evrow.wrap');
    r1.append(date.el, yr.el); r2.append(at.el, tm.el, allDay);
    if (isNew && !top) title.focus();
    return sh;
  }
  // the editor for one followed flight (null: a new one), opened from the calendar page and the Flights settings
  function flightEditor(f, { save = change => store(change, true), ask: q = ask, toast, top = false, done } = {}) {
    const isNew = !f;
    const input = (value, hint, max) => { const i = mk('input', 'evt'); i.value = value; i.placeholder = hint; i.maxLength = max; return i; };
    const n = input(f?.number || '', tr('fl.number'), 8), who = input(f?.note || '', tr('fl.note'), 40);
    n.setAttribute('autocapitalize', 'characters');
    const date = dateField(f?.date || iso(new Date()));
    let busy = false;
    const run = async change => {
      if (busy) return;
      busy = true;
      try { await save(change); sh.close(); done?.(); } catch (err) { toast?.(err.message); } finally { busy = false; }
    };
    const ok = button(tr('ev.save'), '', () => {
      const num = n.value.toUpperCase().replace(/\s/g, '');
      if (!/^[A-Z0-9]{2,3}[0-9]{1,4}[A-Z]?$/.test(num)) { toast?.(tr('fl.need')); return n.focus(); }
      const x = { id: f?.id || newId(), number: num, date: date.get(), note: who.value.trim() };
      run(list => { const i = list.findIndex(y => y.id === x.id); if (i >= 0) list[i] = x; else list.push(x); return list; });
    });
    const del = isNew ? '' : button(tr('ev.delete'), 'ghost del', async () => {
      if (await q(tr('fl.deleteConfirm', { n: f.number }), { danger: true, top, ok: tr('ev.delete') })) run(list => list.filter(y => y.id !== f.id));
    });
    const btns = mk('div', 'evbtns');
    btns.append(del, mk('span', 'grow'), button(tr('cancel'), 'ghost', () => sh.close()), ok);
    const sh = sheet(tr(isNew ? 'fl.new' : 'fl.edit'), [n, mk('div', 'evl', tr('fl.day')), date.el, who, btns], { top });
    if (isNew && !top) n.focus();
    return sh;
  }
  return { flightEditor, stepper, upcoming, until, list, tap, editor, sheet, ask, store, dateField, timeField, toggle, button, icon, depTime, airport, newId };
})();
