// Focus helpers for modal dialogs: focus trap, initial focus, restoring
// focus, and making the rest of the app inert while a dialog is open.
const FOCUSABLE =
  'a[href], button:not([disabled]), input:not([disabled]):not([type="hidden"]), select:not([disabled]), ' +
  'textarea:not([disabled]), [tabindex]:not([tabindex="-1"]), [contenteditable="true"]';

export function focusables(root: HTMLElement): HTMLElement[] {
  return Array.from(root.querySelectorAll<HTMLElement>(FOCUSABLE)).filter(
    (el) => !el.hasAttribute('inert') && el.getClientRects().length > 0,
  );
}

let openCount = 0;

/**
 * modal is a Svelte action for a dialog's overlay element: it moves the
 * node to <body>, makes #app-shell inert, focuses [data-autofocus] or the
 * first focusable element, traps Tab, calls onEscape on Esc and restores
 * focus when the dialog closes.
 */
export function modal(node: HTMLElement, opts: { onEscape: () => void }) {
  let options = opts;
  const previous = document.activeElement as HTMLElement | null;
  document.body.appendChild(node);
  const shell = document.getElementById('app-shell');
  openCount++;
  shell?.setAttribute('inert', '');

  queueMicrotask(() => {
    const target = node.querySelector<HTMLElement>('[data-autofocus]') ?? focusables(node)[0] ?? node;
    target.focus();
  });

  function onKey(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.stopPropagation();
      e.preventDefault();
      options.onEscape();
      return;
    }
    if (e.key !== 'Tab') return;
    const list = focusables(node);
    if (list.length === 0) {
      e.preventDefault();
      return;
    }
    const first = list[0];
    const last = list[list.length - 1];
    const active = document.activeElement;
    if (e.shiftKey && (active === first || !node.contains(active))) {
      e.preventDefault();
      last.focus();
    } else if (!e.shiftKey && (active === last || !node.contains(active))) {
      e.preventDefault();
      first.focus();
    }
  }
  node.addEventListener('keydown', onKey);

  return {
    update(o: { onEscape: () => void }) {
      options = o;
    },
    destroy() {
      node.removeEventListener('keydown', onKey);
      openCount--;
      if (openCount === 0) shell?.removeAttribute('inert');
      node.remove();
      if (previous && document.contains(previous)) previous.focus();
    },
  };
}
