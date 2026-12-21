// From the shared theme at design.eknath.dev. Do not edit this copy. 
// Product pages: the light and dark button, and a Copy button on every code block of a guide.
// Needs ek-theme-preference.js (in the head) and ek-feedback.js.
(() => {
  document.querySelectorAll('[data-ek-theme-toggle]').forEach(button => {
    const label = () => {
      const other = document.documentElement.dataset.theme === 'light' ? 'dark' : 'light';
      button.setAttribute('aria-label', `Use the ${other} theme`);
      button.title = `Use the ${other} theme`;
    };
    label();
    window.addEventListener('ek-theme-change', label);
    button.addEventListener('click', () => window.EKTheme.save(document.documentElement.dataset.theme === 'light' ? 'dark' : 'light'));
  });
  document.querySelectorAll('.ek-doc-body pre').forEach(pre => {
    const box = document.createElement('div'); box.className = 'ek-pre';
    pre.replaceWith(box);
    const button = document.createElement('button');
    button.type = 'button'; button.className = 'ek-btn ek-btn-sm'; button.textContent = 'Copy';
    button.addEventListener('click', () => window.ekCopy(pre.textContent.replace(/\n$/, ''), { button, done: 'Copied' }));
    box.append(button, pre);
  });
})();
