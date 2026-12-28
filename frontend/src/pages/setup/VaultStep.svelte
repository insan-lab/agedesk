<script lang="ts">
  // Step 2 (VaultPass.dc.html): vault passphrase with strength meter and an
  // 8-word generator (OQ-10, E-23), "type it again", static guidance about
  // the backup passphrase (enforced at step 3). Creates the vault, then the
  // post-quantum key (create mode).
  import { api, call, type app } from '../../lib/api';
  import { t } from '../../lib/i18n.svelte';
  import { applyVault } from '../../lib/session.svelte';
  import type { AppError } from '../../lib/errors';
  import Button from '../../components/Button.svelte';
  import PassphraseInput from '../../components/PassphraseInput.svelte';
  import Alert from '../../components/Alert.svelte';
  import Icon from '../../components/Icon.svelte';

  interface Props {
    mode: 'create' | 'restore';
    label: string;
    exists: boolean;
    hasKey: boolean;
    onback: () => void;
    ondone: (k: app.KeyDTO | null) => void;
  }
  let { mode, label, exists, hasKey, onback, ondone }: Props = $props();
  const VAULT_WORDS = 8;
  let pass = $state('');
  let confirm = $state('');
  let busy = $state(false);
  let error = $state<AppError | null>(null);
  const matchState = $derived(!confirm ? '' : confirm === pass ? 'match' : pass.startsWith(confirm) ? '' : 'nomatch');

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    if (busy) return;
    error = null;
    busy = true;
    try {
      if (!exists) {
        if (!pass) {
          error = { kind: 'empty-passphrase', message: 'errors.empty-passphrase.message', next: 'errors.empty-passphrase.next' };
          return;
        }
        const p = pass;
        const c = confirm;
        const st = await call(api.Vault.Create(p, c));
        pass = '';
        confirm = '';
        applyVault(st);
      }
      let k: app.KeyDTO | null = null;
      if (mode === 'create' && !hasKey) k = await call(api.Keys.Generate(label, 'pq'));
      ondone(k);
    } catch (err) {
      error = err as AppError;
    } finally {
      busy = false;
    }
  }
</script>

<form class="stack" onsubmit={submit} novalidate>
  <div class="wz-head">
    <h1>{t('wizard.vault.title')}</h1>
    <p>{t('wizard.vault.intro')}</p>
  </div>
  {#if exists}
    <Alert tone="success" icon title={t('wizard.vault.exists')}>{t('wizard.vault.existsText')}</Alert>
  {:else}
    <input type="text" name="username" value="AgeDesk vault" autocomplete="username" tabindex="-1" aria-hidden="true" readonly hidden />
    <PassphraseInput
      bind:value={pass}
      label={t('wizard.vault.pass')}
      words={VAULT_WORDS}
      strength
      autofocus
      autocomplete="new-password"
      tip={t('wizard.vault.tip')}
      disabled={busy}
    />
    <div class="confirm">
      <PassphraseInput bind:value={confirm} label={t('wizard.vault.again')} autocomplete="new-password" disabled={busy} invalid={matchState === 'nomatch'} />
      {#if matchState === 'match'}
        <span class="match" aria-live="polite"><Icon name="check" size={16} stroke={2.2} />{t('wizard.vault.match')}</span>
      {:else if matchState === 'nomatch'}
        <span class="nomatch" aria-live="polite">{t('wizard.vault.noMatch')}</span>
      {/if}
    </div>
    <div class="note">
      <p><strong>{t('wizard.vault.diffTitle')}</strong> {t('wizard.vault.diffText')}</p>
      <p>{t('wizard.vault.forgot')}</p>
    </div>
  {/if}
  {#if error}<Alert {error} />{/if}
  <div class="wz-foot">
    <Button variant="ghost" onclick={onback} disabled={busy}>{t('wizard.back')}</Button>
    <Button type="submit" variant="primary" size="lg" loading={busy}>{busy ? t('wizard.vault.creating') : t('wizard.continue')}</Button>
  </div>
</form>

<style>
  .stack {
    display: flex;
    flex-direction: column;
    gap: 22px;
  }
  .confirm {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .match {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: var(--fs-13);
    font-weight: 600;
    color: var(--accent-text);
  }
  .nomatch {
    font-size: var(--fs-13);
    font-weight: 600;
    color: var(--danger-text);
  }
  .note {
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding: 16px;
    border-radius: var(--radius-lg);
    background: var(--surface-2);
    font-size: var(--fs-md);
    line-height: 1.5;
    color: var(--text-2);
  }
  :global([data-theme='light']) .note {
    background: #f6f7f9;
  }
  .note strong {
    color: var(--text);
  }
</style>
