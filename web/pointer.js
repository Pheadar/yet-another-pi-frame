'use strict';
// A mouse pointer for the frame's own screen. The kiosk has no system cursor (a touchscreen
// doesn't need one), so this draws one when a mouse moves and hides it after 3 s or on touch.
// The touchscreen also reports itself as a USB mouse (it jumps to where the finger lands), so the
// pointer shows only for a real mouse: several small moves with no button held, not right after a press.
const framePointer = (() => {
  let el, t, shown = false, trail = null, lastDown = 0;
  const make = () => {
    el = document.createElement('div');
    el.id = 'mptr';
    el.innerHTML = '<svg viewBox="0 0 24 24" width="28" height="28"><path d="M5 2.5v17.2l4.6-4.4 2.9 6.6 3-1.3-2.9-6.5h6.4z" fill="#fff" stroke="#000" stroke-width="1.4" stroke-linejoin="round"/></svg>';
    el.style.cssText = 'position:fixed;left:0;top:0;z-index:2147483647;pointer-events:none;display:none;will-change:transform;filter:drop-shadow(0 1px 2px rgba(0,0,0,.5))';
    document.body.append(el);
  };
  const hide = () => { shown = false; trail = null; if (el) el.style.display = 'none'; };
  const place = e => {
    if (!el) make();
    el.style.transform = `translate(${e.clientX - 5}px,${e.clientY - 2}px)`;
    el.style.display = 'block';
    shown = true;
    clearTimeout(t); t = setTimeout(hide, 3000);
  };
  return function attach() {
    addEventListener('pointerdown', e => {
      lastDown = Date.now();
      if (e.pointerType === 'mouse' && shown) place(e); else hide();
    }, true);
    addEventListener('pointermove', e => {
      if (e.pointerType !== 'mouse') return hide();
      if (shown) return place(e);
      const now = Date.now();
      if (e.buttons || now - lastDown < 1500) { trail = null; return; }
      if (!trail || now - trail.t > 400) trail = { x: e.clientX, y: e.clientY, t: now, n: 0 };
      trail.n++; trail.t = now;
      if (trail.n >= 4 && Math.hypot(e.clientX - trail.x, e.clientY - trail.y) > 24) place(e);
    }, true);
  };
})();
