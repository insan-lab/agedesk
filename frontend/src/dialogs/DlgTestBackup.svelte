<script lang="ts">
  // "Test a backup": open a backup file with its passphrase in Go and check
  // that it holds this key (D-032). Nothing is imported.
  import { api, call, type app } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import { toast } from '../lib/toasts.svelte';
  import type { AppError } from '../lib/errors';
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import Alert from '../components/Alert.svelte';
  import FilePick from '../components/FilePick.svelte';
  import PassphraseInput from '../components/PassphraseInput.svelte';

  let { open, keyInfo, onclose, ondone }: { open: boolean; keyInfo: app.KeyDTO | null; onclose: () => void; ondone: () => void } = $props();
  let path = $state('');
  let pass = $state('');
  let busy = $state(false);
  let error = $state<AppError | null>(null);
  $effect(() => {
    if (open) {
      path = '';
      pass = '';
      error = null;
    }
  });

  async function test() {
    if (!keyInfo || busy) return;
    if (!path) return void (error = { kind: 'no-file-chosen', message: 'errors.no-file-chosen.message', next: 'errors.no-file-chosen.next' });
    busy = true;
    error = null;
    const p = pass;
    pass = '';
    try {
      await call(api.Keys.CheckBackup(keyInfo.id, path, p));
      toast('success', 'testBackup.passed', { label: keyInfo.label });
      ondone();
    } catch (e) {
      error = e as AppError;
    } finally {
      busy = false;
    }
  }
</script>

<Dialog {open} title={t('testBackup.title')} description={t('testBackup.text', { label: keyInfo?.label ?? '' })} {busy} {onclose}>
  <FilePick bind:value={path} what="key-backup.age" title={t('import.pickBackup')} filters={[{ displayName: 'age', pattern: '*.age;*.txt' }]} />
  <PassphraseInput bind:value={pass} label={t('import.backupPass')} autocomplete="off" disabled={busy} />
  {#if error}<Alert {error} />{/if}
  {#snippet footer()}
    <Button onclick={onclose} disabled={busy}>{t('dialog.cancel')}</Button>
    <Button variant="primary" loading={busy} onclick={test}>{t('testBackup.submit')}</Button>
  {/snippet}
</Dialog>
