// Drag-to-select for the screenshot overlay.
//
// The overlay window covers exactly one monitor and shows that monitor's frozen
// screenshot stretched to the window, so a position in the window maps to a
// pixel of the screenshot by a plain ratio; display scaling does not matter.
(() => {
  const monitor = document.body.dataset.monitor;
  const shot = document.getElementById('shot');
  const box = document.getElementById('box');

  let anchor = null; // where the drag started, in window coordinates

  const post = (url, values) =>
    fetch(url, { method: 'POST', body: new URLSearchParams(values) });

  const cancel = () => post('/region/cancel', {});

  const rectOf = (e) => {
    const x = Math.min(anchor.x, e.clientX);
    const y = Math.min(anchor.y, e.clientY);
    return { x, y, w: Math.abs(e.clientX - anchor.x), h: Math.abs(e.clientY - anchor.y) };
  };

  const draw = (r) => {
    box.style.left = r.x + 'px';
    box.style.top = r.y + 'px';
    box.style.width = r.w + 'px';
    box.style.height = r.h + 'px';
  };

  const reset = () => {
    anchor = null;
    box.hidden = true;
    document.body.classList.remove('selecting');
  };

  window.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') cancel();
  });

  // Right click backs out, like most screenshot tools.
  window.addEventListener('contextmenu', (e) => {
    e.preventDefault();
    cancel();
  });

  window.addEventListener('pointerdown', (e) => {
    if (e.button !== 0) return;
    anchor = { x: e.clientX, y: e.clientY };
    document.body.setPointerCapture(e.pointerId);
    document.body.classList.add('selecting');
    box.hidden = false;
    draw(rectOf(e));
  });

  window.addEventListener('pointermove', (e) => {
    if (anchor) draw(rectOf(e));
  });

  window.addEventListener('pointerup', async (e) => {
    if (!anchor || e.button !== 0) return;
    const r = rectOf(e);
    reset();

    // Window -> screenshot pixels.
    const sx = shot.naturalWidth / window.innerWidth;
    const sy = shot.naturalHeight / window.innerHeight;
    try {
      await post('/region/submit', {
        monitor,
        x: Math.round(r.x * sx),
        y: Math.round(r.y * sy),
        w: Math.round(r.w * sx),
        h: Math.round(r.h * sy),
      });
      // On success the server closes this window; a too small selection is
      // simply ignored so the user can drag again.
    } catch (_) {
      // The window is being torn down.
    }
  });

  window.focus();
})();
