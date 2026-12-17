'use strict';
// On-screen keyboard for the touchscreen; extra letters follow the language (i18n.js LANG). Used by the
// settings page on the screen.
// attachOSK(osk, win, scroll): osk is the keyboard's container element; win is
// the window whose text fields should open it (the page itself, or a same-origin
// iframe); scroll(field) brings the field into view above the keyboard.
function attachOSK(osk, win, scroll) {
  const st = attachOSK.state || (attachOSK.state = { target: null, shift: false, sym: false });
  const L = [['1234567890', 'qwertyuiop', 'asdfghjkl', 'zxcvbnm'], ['1234567890', '@#€%&*-+()', '!"\'/:;?_=', '.,~^ºª<>']];
  const btn = (text, cls, fn) => { const b = document.createElement('button'); b.type = 'button'; b.textContent = text; if (cls) b.className = cls; b.onclick = () => { st.key = Date.now(); fn(); }; return b; }; // any key (⇧, ?123 too) keeps it open
  const row = (...kids) => { const r = document.createElement('div'); r.className = 'r'; r.append(...kids); return r; };
  const ev = (t, type) => new (t.ownerDocument.defaultView[type === 'input' ? 'Event' : 'KeyboardEvent'])(type,
    type === 'input' ? { bubbles: true } : { key: 'Enter', code: 'Enter', keyCode: 13, which: 13, bubbles: true });
  const hide = () => { osk.hidden = true; };
  const type = c => {
    const t = st.target;
    if (!t) return;
    st.key = Date.now();
    // a number field drops a half-typed value ('-', '1.'), so keep what was typed here
    // the first key on a number field replaces its value (like a selected field)
    const cur = st.fresh ? (c === '\b' ? t.value : '') : t.type === 'number' && st.typed != null && st.typedFor === t ? st.typed : t.value;
    st.fresh = false;
    const v = c === '\b' ? cur.slice(0, -1) : cur + c;
    st.typed = v; st.typedFor = t;
    t.value = v;
    t.dispatchEvent(ev(t, 'input'));
    if (st.shift && c !== '\b') { st.shift = false; draw(); }
  };
  const enter = () => {
    const t = st.target;
    if (t) {
      t.dispatchEvent(ev(t, 'keydown'));
      t.dispatchEvent(new (t.ownerDocument.defaultView.Event)('change', { bubbles: true }));
      st.start = t.value;
      st.key = 0; // OK closes it: the field may lose focus now
      if (t.form) t.form.requestSubmit ? t.form.requestSubmit() : t.form.submit();
      t.blur();
    }
    hide();
  };
  // number fields get a number pad: digits, and '.' / '-' only where the field takes them
  const numeric = t => t && (t.type === 'number' || t.inputMode === 'numeric' || t.inputMode === 'decimal');
  const drawPad = t => {
    osk.replaceChildren();
    osk.classList.add('pad');
    const k = c => btn(c, '', () => type(c));
    ['123', '456', '789'].forEach(r => osk.append(row(...[...r].map(k))));
    const dec = t.inputMode === 'decimal' || (t.step && t.step !== 'any' && !Number.isInteger(+t.step));
    osk.append(row(btn('⌫', 'w', () => type('\b')), ...(t.min !== '' && +t.min < 0 ? [k('-')] : []), k('0'), ...(dec ? [k('.')] : []), btn('OK', 'w', enter)));
  };
  const draw = () => {
    if (numeric(st.target)) return drawPad(st.target);
    osk.classList.remove('pad');
    osk.replaceChildren();
    L[+st.sym].forEach((r, i) => {
      const keys = [...r].map(c => { const k = st.shift ? c.toUpperCase() : c; return btn(k, '', () => type(k)); });
      if (i === 3) { keys.unshift(btn('⇧', 'w' + (st.shift ? ' on' : ''), () => { st.shift = !st.shift; draw(); })); keys.push(btn('⌫', 'w', () => type('\b'))); }
      osk.append(row(...keys));
    });
    const extra = { pt: 'çãéá', ro: 'ăâîșț' }[typeof LANG === 'string' ? LANG : ''] || 'é';
    osk.append(row(btn(st.sym ? 'abc' : '?123', 'w', () => { st.sym = !st.sym; draw(); }),
      ...[...extra].map(c => { const k = st.shift ? c.toUpperCase() : c; return btn(k, '', () => type(k)); }),
      btn(' ', 'sp', () => type(' ')), btn('.', '', () => type('.')), btn('OK', 'w', enter)));
  };
  if (!osk.dataset.ready) { osk.dataset.ready = 1; osk.addEventListener('pointerdown', e => e.preventDefault()); } // keep focus in the field
  // a field typed into and then left (without OK) still reports the change, as a real keyboard would
  const changed = () => {
    const t = st.target;
    if (t?.isConnected && st.start != null && t.value !== st.start) {
      st.start = t.value;
      t.dispatchEvent(new (t.ownerDocument.defaultView.Event)('change', { bubbles: true }));
    }
  };
  const isText = t => t?.matches?.('input:not([type=checkbox]):not([type=radio]):not([type=range]):not([type=file]):not([type=time]):not([type=button]):not([type=submit]), textarea');
  const open = t => {
    if (!isText(t) || t.readOnly || t.disabled) return;
    if (st.target === t && !osk.hidden) return;
    if (st.target !== t) { changed(); st.typed = null; st.start = t.value; st.fresh = numeric(t); }
    st.target = t; osk.hidden = false; draw();
    setTimeout(() => scroll(t), 60);
  };
  win.addEventListener('focusin', e => open(e.target));
  // a tap on a field opens it too (in case the browser focused the field without telling)
  win.addEventListener('click', e => { if (isText(e.target)) { if (win.document.activeElement !== e.target) e.target.focus(); open(e.target); } });
  // a key just pressed never closes the keyboard: if the field lost focus to the page's reaction, it gets it back
  win.addEventListener('focusout', () => setTimeout(() => {
    if (isText(win.document.activeElement)) return;
    if (Date.now() - (st.key || 0) < 600 && st.target?.isConnected) { st.target.focus(); return; }
    changed();
    st.target = null;
    hide();
  }, 100));
}
