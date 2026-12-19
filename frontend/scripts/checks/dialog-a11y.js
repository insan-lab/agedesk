// Scripted check for Dialog.svelte (run on #/gallery?dialog=1 of a mock
// build via scripts/a11y-check.sh): initial focus, inert app shell, Tab
// wrap-around, Esc closes and un-inerts. Writes results to document.title.
(async () => {
  const r = [];
  const a = () => document.activeElement;
  r.push('autofocus=' + a().hasAttribute('data-autofocus'));
  r.push('inert=' + document.getElementById('app-shell').hasAttribute('inert'));
  const dlg = document.querySelector('[role=alertdialog]');
  const ov = dlg.parentElement;
  const f = [...dlg.querySelectorAll('button:not([disabled]),input')];
  f[f.length - 1].focus();
  ov.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', bubbles: true }));
  r.push('wrap=' + (a() === f[0]));
  ov.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
  await new Promise((x) => setTimeout(x, 100));
  r.push('closed=' + !document.querySelector('[role=alertdialog]'));
  r.push('uninert=' + !document.getElementById('app-shell').hasAttribute('inert'));
  document.title = r.join(' ');
})();
