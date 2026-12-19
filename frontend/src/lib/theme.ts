// Applies the theme: "system" follows prefers-color-scheme (and updates
// live), "light"/"dark" override it. Sets html[data-theme].
export type ThemeSetting = 'system' | 'light' | 'dark';

let current: ThemeSetting = 'system';
let mq: MediaQueryList | undefined;

function effective(): 'light' | 'dark' {
  if (current !== 'system') return current;
  return mq?.matches ? 'dark' : 'light';
}

function paint() {
  document.documentElement.dataset.theme = effective();
}

export function applyTheme(setting: ThemeSetting) {
  current = setting;
  if (!mq && typeof window.matchMedia === 'function') {
    mq = window.matchMedia('(prefers-color-scheme: dark)');
    mq.addEventListener('change', paint);
  }
  paint();
}
