// App-wide state: backend info, settings, vault status, current route,
// lock countdown. Only public data lives here — never keys or passphrases.
import { api, call, events, on, type app } from './api';
import { parseHash, resolve, type RouteId } from './routes';
import { setLang, type Lang } from './i18n.svelte';
import { applyTheme, type ThemeSetting } from './theme';
import { toast } from './toasts.svelte';
import { devParam } from './dev';

export const session = $state({
  ready: false,
  failed: false,
  info: null as app.Info | null,
  settings: null as app.Settings | null,
  vault: { exists: false, unlocked: false, keyCount: 0, autoLockMinutes: 10 } as app.VaultStatus,
  /** requested route (from the hash) and the one actually shown */
  requested: 'home' as RouteId,
  route: 'home' as RouteId,
  deadlineMs: 0,
  secondsLeft: 0,
  /** bumped when data shown on pages may have changed (unlock, lock) */
  epoch: 0,
  /** set while the user presses Lock now (no "locked itself" toast) */
  manualLock: false,
  /** the first-run wizard is in progress (keeps the setup route) */
  wizard: false,
});

export function advanced(): boolean {
  return session.settings?.mode === 'advanced';
}

function applyRoute() {
  const r = resolve(session.requested, session.vault, advanced(), session.wizard);
  session.route = r;
  if (r !== session.requested) {
    // Keep the URL honest without adding history entries.
    history.replaceState(null, '', `#/${r}`);
  }
}

export function navigate(id: RouteId) {
  session.requested = id;
  if (location.hash !== `#/${id}`) location.hash = `#/${id}`;
  applyRoute();
}

/** setWizard starts/ends the first-run wizard. */
export function setWizard(on: boolean) {
  session.wizard = on;
  applyRoute();
}

export function applySettings(s: app.Settings) {
  session.settings = s;
  setLang(s.language as Lang);
  applyTheme(s.theme as ThemeSetting);
  applyRoute();
}

export function applyVault(v: app.VaultStatus) {
  const was = session.vault.unlocked;
  session.vault = v;
  session.deadlineMs = v.countdown?.deadlineMs ?? 0;
  session.secondsLeft = v.countdown?.secondsLeft ?? 0;
  if (was !== v.unlocked) session.epoch++;
  applyRoute();
}

export async function refreshVault() {
  applyVault(await call(api.Vault.Status()));
}

let lastPing = 0;
const PING_EVERY = 10_000;

/** activity restarts the auto-lock countdown (throttled UI ping). */
export function activity() {
  if (!session.vault.unlocked) return;
  const now = Date.now();
  if (now - lastPing < PING_EVERY) return;
  lastPing = now;
  api.Vault.Touch()
    .then((c) => {
      session.deadlineMs = c.deadlineMs;
      session.secondsLeft = c.secondsLeft;
    })
    .catch(() => {});
}

function tick() {
  if (session.deadlineMs > 0) {
    session.secondsLeft = Math.max(0, Math.ceil((session.deadlineMs - Date.now()) / 1000));
  }
}

export async function init() {
  try {
    const [info, settings, vault] = await Promise.all([
      call(api.System.Info()),
      call(api.Settings.Get()),
      call(api.Vault.Status()),
    ]);
    session.info = info;
    session.requested = parseHash(location.hash);
    // Screenshots of later wizard steps (mock builds only).
    if (devParam('step')) session.wizard = true;
    applySettings(settings);
    applyVault(vault);
  } catch {
    session.failed = true;
    return;
  }
  window.addEventListener('hashchange', () => {
    session.requested = parseHash(location.hash);
    applyRoute();
  });
  for (const ev of ['pointerdown', 'keydown', 'wheel', 'touchstart']) {
    window.addEventListener(ev, activity, { passive: true, capture: true });
  }
  setInterval(tick, 1000);
  on(events.vaultLocked, () => {
    const wasUnlocked = session.vault.unlocked;
    refreshVault().catch(() => {});
    if (wasUnlocked && !session.manualLock) toast('info', 'unlock.lockedToast', undefined, 0);
    session.manualLock = false;
  });
  on(events.vaultUnlocked, () => refreshVault().catch(() => {}));
  on<app.Countdown>(events.vaultCountdown, (c) => {
    session.deadlineMs = c.deadlineMs;
    session.secondsLeft = c.secondsLeft;
  });
  session.ready = true;
}
