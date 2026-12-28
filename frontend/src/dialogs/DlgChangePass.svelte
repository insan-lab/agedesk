<script lang="ts">
  // Change vault passphrase: current, new (strength ≥ policy, 8-word
  // generator), confirm. Go re-encrypts the vault and SSH files and purges
  // the .bak (D-031).
  import { api, call } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import type { AppError } from '../lib/errors';
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import Alert from '../components/Alert.svelte';
  import PassphraseInput from '../components/PassphraseInput.svelte';

  let { open, onclose, ondone }: { open: boolean; onclose: () => void; ondone: () => void } = $props();
  const uid = $props.id();
  let oldPass = $state('');
  let newPass = $state('');
  let confirm = $state('');
  let busy = $state(false);
  let error = $state<AppError | null>(null);
  $effect(() => {
    if (open) {
      oldPass = newPass = confirm = '';
      error = null;
    }
  });

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    if (busy) return;
    busy = true;
    error = null;
    const [o, n, c] = [oldPass, newPass, confirm];
    try {
      await call(api.Vault.ChangePassphrase(o, n, c));
      oldPass = newPass = confirm = '';
      ondone();
    } catch (err) {
      error = err as AppError;
    } finally {
      busy = false;
    }
  }
</script>

<Dialog {open} title={t('changePass.title')} description={t('changePass.text')} {busy} {onclose}>
  <form id="{uid}-f" class="stack" onsubmit={submit} novalidate>
    <input type="text" name="username" value="AgeDesk vault" autocomplete="username" tabindex="-1" aria-hidden="true" readonly hidden />
    <PassphraseInput bind:value={oldPass} label={t('changePass.old')} autofocus disabled={busy} />
    <PassphraseInput bind:value={newPass} label={t('changePass.new')} words={8} strength autocomplete="new-password" tip={t('wizard.vault.tip')} disabled={busy} />
    <PassphraseInput bind:value={confirm} label={t('wizard.vault.again')} autocomplete="new-password" disabled={busy} />
    {#if error}<Alert {error} />{/if}
  </form>
  {#snippet footer()}
    <Button onclick={onclose} disabled={busy}>{t('dialog.cancel')}</Button>
    <Button variant="primary" type="submit" form="{uid}-f" loading={busy}>{busy ? t('changePass.working') : t('changePass.submit')}</Button>
  {/snippet}
</Dialog>

<style>
  .stack {
    display: flex;
    flex-direction: column;
    gap: 16px;
  }
</style>
