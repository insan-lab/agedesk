<script lang="ts">
  // Delete a key (DlgDelete.dc.html): warning, "I have a backup" checkbox,
  // type the key's name to confirm (checked again in Go).
  import { api, call, type app } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import type { AppError } from '../lib/errors';
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import TextField from '../components/TextField.svelte';
  import Checkbox from '../components/Checkbox.svelte';
  import Alert from '../components/Alert.svelte';

  let { open, keyInfo, onclose, ondeleted }: { open: boolean; keyInfo: app.KeyDTO | null; onclose: () => void; ondeleted: () => void } =
    $props();
  let typed = $state('');
  let sure = $state(false);
  let busy = $state(false);
  let error = $state<AppError | null>(null);
  $effect(() => {
    if (open) {
      typed = '';
      sure = false;
      error = null;
    }
  });
  const ok = $derived(!!keyInfo && sure && typed.trim() === keyInfo.label);

  async function del() {
    if (!keyInfo || !ok) return;
    busy = true;
    try {
      await call(api.Keys.Delete(keyInfo.id, typed));
      ondeleted();
    } catch (e) {
      error = e as AppError;
    } finally {
      busy = false;
    }
  }
</script>

<Dialog {open} title={t('delete.title', { label: keyInfo?.label ?? '' })} description={t('delete.subtitle')} role="alertdialog" {busy} {onclose}>
  <Alert tone="danger" title={t('delete.warnTitle')}>{t('delete.warnText')}</Alert>
  <Checkbox bind:checked={sure}>{t('delete.sure')}</Checkbox>
  <TextField bind:value={typed} label={t('delete.type')} hint={t('delete.typeHint', { label: keyInfo?.label ?? '' })} />
  {#if error}<Alert {error} />{/if}
  {#snippet footer()}
    <Button onclick={onclose} disabled={busy} data-autofocus>{t('dialog.cancel')}</Button>
    <Button variant="danger" disabled={!ok} loading={busy} onclick={del}>{t('delete.submit')}</Button>
  {/snippet}
</Dialog>
