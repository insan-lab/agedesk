<script lang="ts">
  // Vault unlock screen (design/Unlock.dc.html). "Unlock with YubiKey" is
  // left out (OQ-25 A: the vault is scrypt-only). The key count comes from
  // the public index (E-07).
  import { api, call } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import { errorParams, type AppError } from '../lib/errors';
  import { applySettings, applyVault, navigate, session } from '../lib/session.svelte';
  import { toast } from '../lib/toasts.svelte';
  import Button from '../components/Button.svelte';
  import Icon from '../components/Icon.svelte';
  import PassphraseInput from '../components/PassphraseInput.svelte';
  import ConfirmDialog from '../components/ConfirmDialog.svelte';
  import Checkbox from '../components/Checkbox.svelte';
  import { devParam } from '../lib/dev';

  const choices = [10, 30, 0, 1, 5, 15, 60];
  let pass = $state('');
  let busy = $state(false);
  let error = $state<AppError | null>(null);
  const errId = $props.id();
  let startOver = $state(devParam('open') === 'startover');
  let understood = $state(false);
  let soBusy = $state(false);
  let soError = $state<AppError | null>(null);

  // "Forgot it?": move the vault aside (never deleted) and run the wizard,
  // which restores from a key backup (OQ-45).
  async function doStartOver() {
    soBusy = true;
    soError = null;
    try {
      const dest = await call(api.Vault.StartOver());
      startOver = false;
      toast('info', 'startOver.done', { path: dest }, 0);
      applyVault(await call(api.Vault.Status()));
      navigate('setup');
    } catch (e) {
      soError = e as AppError;
    } finally {
      soBusy = false;
    }
  }

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    if (busy) return;
    if (!pass) {
      error = { kind: 'empty-passphrase', message: 'errors.empty-passphrase.message', next: 'errors.empty-passphrase.next' };
      return;
    }
    busy = true;
    error = null;
    // Hand the passphrase to Go and drop our copy right away.
    const p = pass;
    pass = '';
    try {
      const st = await call(api.Vault.Unlock(p));
      applyVault(st);
      toast('success', 'unlock.unlocked', undefined, 3000);
      if (session.route === 'unlock') navigate('home');
    } catch (err) {
      error = err as AppError;
    } finally {
      busy = false;
    }
  }

  async function setAutoLock(e: Event) {
    const minutes = Number((e.currentTarget as HTMLSelectElement).value);
    try {
      applySettings(await call(api.Settings.SetAutoLock(minutes)));
    } catch (err) {
      error = err as AppError;
    }
  }
</script>

<div class="screen">
  <div class="brand">
    <div class="logo"><Icon name="lock" size={24} stroke={2} /></div>
    <span>{t('app.name')}</span>
  </div>

  <main id="main" tabindex="-1">
    <form class="card-form" onsubmit={submit} aria-labelledby="unlock-title" novalidate>
      <div class="head">
        <h1 id="unlock-title">{t('unlock.title')}</h1>
        <p>{t('unlock.intro')}</p>
      </div>

      <input type="text" name="username" value="AgeDesk vault" autocomplete="username" tabindex="-1" aria-hidden="true" readonly hidden />
      <PassphraseInput
        bind:value={pass}
        label={t('unlock.passphrase')}
        autocomplete="current-password"
        autofocus
        invalid={!!error}
        describedby={error ? errId : undefined}
        disabled={busy}
      />

      {#if error}
        <div class="error" id={errId} role="alert">
          <strong>{t(error.message, errorParams(error))}</strong>
          <span>{t(error.next, errorParams(error))}</span>
        </div>
      {/if}

      <label class="row">
        {t('unlock.lockAgainAfter')}
        <select class="field-select" value={String(session.vault.autoLockMinutes)} onchange={setAutoLock}>
          {#each choices as m (m)}
            <option value={String(m)}>{t(`unlock.autoLock.${m}`)}</option>
          {/each}
        </select>
      </label>

      <Button type="submit" variant="primary" size="lg" block loading={busy}>
        {busy ? t('unlock.working') : t('unlock.submit')}
      </Button>

      <div class="or" aria-hidden="true"><span></span>{t('unlock.or')}<span></span></div>

      <Button variant="secondary" block onclick={() => navigate('encrypt')}>{t('unlock.withoutKeys')}</Button>

      <p class="forgot">
        {t('unlock.forgot')}
        <a href="#/setup" onclick={(e) => { e.preventDefault(); understood = false; soError = null; startOver = true; }}>{t('unlock.restore')}</a>
      </p>
    </form>
  </main>

  <p class="count">{t('unlock.keyCount', { count: session.vault.keyCount })}</p>
</div>

<ConfirmDialog
  open={startOver}
  title={t('startOver.title')}
  description={t('startOver.text')}
  confirmLabel={t('startOver.submit')}
  busy={soBusy}
  error={soError}
  canConfirm={understood}
  onclose={() => (startOver = false)}
  onconfirm={doStartOver}
>
  <ul class="so">
    <li>{t('startOver.p1')}</li>
    <li>{t('startOver.p2')}</li>
    <li>{t('startOver.p3')}</li>
  </ul>
  <Checkbox bind:checked={understood}>{t('startOver.ok')}</Checkbox>
</ConfirmDialog>

<style>
  .screen {
    min-height: 100vh;
    padding: 40px 24px;
    background: var(--side-bg);
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 24px;
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 12px;
    font-size: var(--fs-3xl);
    font-weight: 700;
    color: #fff;
  }
  .logo {
    width: 44px;
    height: 44px;
    border-radius: var(--radius-lg);
    background: var(--accent);
    color: #fff;
    display: flex;
    align-items: center;
    justify-content: center;
  }
  main {
    width: 100%;
    max-width: 440px;
  }
  .card-form {
    width: 100%;
    padding: 32px;
    border-radius: var(--radius-3xl);
    background: var(--surface);
    color: var(--text);
    border: 1px solid transparent;
    display: flex;
    flex-direction: column;
    gap: 18px;
  }
  :global([data-theme='dark']) .card-form {
    border-color: var(--border);
  }
  .head {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  h1 {
    font-size: var(--fs-4xl);
    font-weight: 700;
  }
  .head p {
    font-size: var(--fs-md);
    line-height: 1.5;
    color: var(--text-2);
  }
  .row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    min-height: 44px;
    font-size: var(--fs-md);
  }
  .error {
    display: flex;
    flex-direction: column;
    gap: 4px;
    padding: 12px 14px;
    border-radius: var(--radius-md);
    background: var(--danger-bg);
    color: var(--danger-text);
    font-size: var(--fs-13);
    line-height: 1.45;
  }
  .or {
    display: flex;
    align-items: center;
    gap: 10px;
    color: var(--text-muted);
    font-size: var(--fs-sm);
  }
  .or span {
    flex-grow: 1;
    height: 1px;
    background: var(--border);
  }
  .forgot {
    font-size: var(--fs-13);
    color: var(--text-muted);
    text-align: center;
  }
  .forgot a {
    font-weight: 600;
  }
  .so {
    margin: 0;
    padding-left: 20px;
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-size: var(--fs-md);
    line-height: 1.5;
    color: var(--text-2);
  }
  .count {
    font-size: var(--fs-sm);
    color: var(--side-muted);
  }
</style>
