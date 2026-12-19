<script lang="ts">
  // App shell: skip link, sidebar + page for normal routes, full-screen
  // Unlock / Setup, global toasts. #app-shell is made inert while a dialog
  // is open (lib/focus.ts).
  import { tick } from 'svelte';
  import { api, call } from './lib/api';
  import { t } from './lib/i18n.svelte';
  import type { AppError } from './lib/errors';
  import { advanced, applySettings, navigate, session } from './lib/session.svelte';
  import { toastError } from './lib/toasts.svelte';
  import Sidebar from './components/Sidebar.svelte';
  import Toaster from './components/Toaster.svelte';
  import Home from './pages/Home.svelte';
  import Unlock from './pages/Unlock.svelte';
  import Setup from './pages/Setup.svelte';
  import Placeholder from './pages/Placeholder.svelte';
  import Keys from './pages/Keys.svelte';
  import Contacts from './pages/Contacts.svelte';
  import Settings from './pages/Settings.svelte';
  import Encrypt from './pages/Encrypt.svelte';
  import Decrypt from './pages/Decrypt.svelte';
  import Inspect from './pages/Inspect.svelte';
  import Tools from './pages/Tools.svelte';
  import DlgProgress from './dialogs/DlgProgress.svelte';
  import DlgPlugin from './dialogs/DlgPlugin.svelte';
  import { listenJobs } from './lib/jobs.svelte';
  import { listenPrompts } from './lib/prompts.svelte';

  let locking = $state(false);
  listenJobs();
  listenPrompts();

  // Component gallery: development / mock builds only (tree-shaken otherwise).
  const devTools = import.meta.env.DEV || import.meta.env.VITE_MOCK === '1';
  let gallery = $state<typeof import('./pages/Gallery.svelte').default | null>(null);
  if (devTools && location.hash === '#/gallery') {
    import('./pages/Gallery.svelte').then((m) => (gallery = m.default));
  }

  async function lockNow() {
    locking = true;
    session.manualLock = true;
    try {
      await call(api.Vault.Lock());
    } catch (e) {
      toastError(e as AppError);
    } finally {
      locking = false;
    }
  }

  async function setMode(adv: boolean) {
    try {
      applySettings(await call(api.Settings.SetMode(adv ? 'advanced' : 'simple')));
    } catch (e) {
      toastError(e as AppError);
    }
  }

  // Move focus to the page on navigation (screen readers announce it).
  let lastRoute = '';
  $effect(() => {
    const r = session.route;
    if (lastRoute && r !== lastRoute) {
      tick().then(() => document.getElementById('main')?.focus({ preventScroll: true }));
    }
    lastRoute = r;
  });

</script>

{#if session.failed}
  <div class="fail" role="alert">{t('app.startError')}</div>
{:else if !session.ready}
  <div class="boot" aria-busy="true"><span class="visually-hidden">{t('a11y.loading')}</span></div>
{:else}
  <div id="app-shell">
    <a class="skip-link" href="#main" onclick={(e) => { e.preventDefault(); document.getElementById('main')?.focus(); }}>
      {t('app.skipToContent')}
    </a>
    {#if session.route === 'unlock'}
      <Unlock />
    {:else if session.route === 'setup'}
      <Setup />
    {:else}
      <div class="layout">
        <Sidebar
          active={session.route}
          advanced={advanced()}
          ageVersion={session.info?.ageVersion ?? 'v1.4.0'}
          unlocked={session.vault.unlocked}
          secondsLeft={session.secondsLeft}
          autoLockMinutes={session.vault.autoLockMinutes}
          busy={locking}
          onlock={lockNow}
          onunlock={() => navigate('unlock')}
          onmode={setMode}
        />
        {#key session.route}
          {#if gallery}
            {@const G = gallery}
            <G />
          {:else if session.route === 'home'}
            <Home />
          {:else if session.route === 'keys'}
            <Keys />
          {:else if session.route === 'contacts'}
            <Contacts />
          {:else if session.route === 'settings'}
            <Settings />
          {:else if session.route === 'encrypt'}
            <Encrypt />
          {:else if session.route === 'decrypt'}
            <Decrypt />
          {:else if session.route === 'inspect'}
            <Inspect />
          {:else if session.route === 'tools'}
            <Tools />
          {:else}
            <Placeholder title={t(`page.${session.route}.title`)} />
          {/if}
        {/key}
      </div>
    {/if}
  </div>
  <DlgProgress />
  <DlgPlugin />
  <Toaster />
{/if}

<style>
  .layout {
    display: flex;
    min-height: 100vh;
    background: var(--bg);
  }
  .boot {
    min-height: 100vh;
    background: var(--side-bg);
  }
  .fail {
    padding: 40px;
    font-size: var(--fs-lg);
  }
</style>
