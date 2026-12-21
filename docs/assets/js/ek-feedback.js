// Feedback for actions, shared by every site. One small message at the bottom of the screen (screen readers read it out), and the
// button that was pressed says "Copied" for a moment. This file carries its own styles, so a page needs only this one script.
//   ekCopy(text, { button, done })     copy text, then show the message and flash the button
//   ekToast(text, 'ok' | 'error')      show a message
//   ekFlash(button, label)             flash a button
//   <button data-ek-copy="text" data-ek-done="Link copied">   no script at all; data-ek-copy="#id" copies that element's text
(() => {
  const STYLE = `
.ek-toast { position:fixed;left:50%;bottom:max(22px,env(safe-area-inset-bottom));z-index:200;display:flex;align-items:center;gap:10px;max-width:min(92vw,520px);padding:11px 18px 11px 14px;border:1px solid var(--ek-border);border-radius:999px;background:var(--ek-panel-solid,var(--ek-panel,#151e2f));color:var(--ek-text);font:600 14px/1.3 var(--ek-font-body,inherit);box-shadow:0 14px 34px rgba(0,0,0,.32);opacity:0;transform:translate(-50%,10px);pointer-events:none;transition:opacity .16s ease,transform .16s ease; }
.ek-toast::before { content:"✓";flex:none;display:grid;place-items:center;width:20px;height:20px;border-radius:50%;background:var(--ek-ok,#4fd1a5);color:var(--ek-bg,#06251c);font-size:12px;font-weight:900; }
.ek-toast.is-error::before { content:"!";background:var(--ek-danger,#f0716f);color:var(--ek-bg,#2a0908); }
.ek-toast.is-on { opacity:1;transform:translate(-50%,0); }
.is-done { border-color:var(--ek-ok,#4fd1a5) !important; }
.ek-btn.is-done,.copy-code.is-done { color:var(--ek-ok,#4fd1a5) !important; }
@media (prefers-reduced-motion:reduce) { .ek-toast { transition:none; } }
@media print { .ek-toast { display:none; } }
`;
  let box, hideTimer, styled = false;
  const style = () => { if (styled) return; styled = true; const el = document.createElement('style'); el.textContent = STYLE; document.head.append(el); };
  // The message area is on the page, empty, before there is anything to say: a screen reader announces changes to an
  // area it already knows, and can miss one that arrives with its first message already in it.
  const region = () => {
    if (box) return;
    box = document.createElement('div'); box.className = 'ek-toast'; box.setAttribute('role', 'status'); box.setAttribute('aria-live', 'polite');
    document.body.append(box);
  };
  const toast = (text, kind = 'ok') => {
    style();
    region();
    clearTimeout(hideTimer); box.className = `ek-toast is-${kind}`; box.textContent = text;
    void box.offsetWidth; box.classList.add('is-on');
    hideTimer = setTimeout(() => box.classList.remove('is-on'), kind === 'error' ? 4200 : 2400);
  };
  const flash = (button, label = 'Done') => {
    if (!button || button.dataset.ekBusy) return;
    style(); button.dataset.ekBusy = '1'; button.classList.add('is-done');
    // A plain text button also changes its words; an icon, a swatch or a menu item only gets the highlight.
    const plain = !button.querySelector('svg, img, [class]') && !button.matches('.ek-menu-item, .ek-btn-icon') && button.textContent.trim().length > 0;
    const before = button.textContent;
    if (plain) button.textContent = `${label} ✓`;
    setTimeout(() => { if (plain) button.textContent = before; button.classList.remove('is-done'); delete button.dataset.ekBusy; }, 1800);
  };
  const copy = async (text, { button, done = 'Copied', label = 'Copied', fail = 'Could not copy. Select the text and copy it yourself.' } = {}) => {
    try { await navigator.clipboard.writeText(text); } catch { toast(fail, 'error'); return false; }
    toast(done); flash(button, label); return true;
  };
  style(); region();
  Object.assign(window, { ekToast: toast, ekFlash: flash, ekCopy: copy });
  document.addEventListener('click', event => {
    const button = event.target.closest?.('[data-ek-copy]'); if (!button) return;
    const source = button.dataset.ekCopy, text = source.startsWith('#') ? document.querySelector(source)?.textContent ?? '' : source;
    copy(text.trim(), { button, done: button.dataset.ekDone || 'Copied' });
  });
})();
