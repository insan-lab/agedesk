<script lang="ts">
  // Export an unprotected key file (DlgExportPlain.dc.html): danger note,
  // "Save to" a chosen keys.txt or append to SOPS keys.txt (resolved path
  // shown, OQ-08), vault passphrase to confirm (always, OQ-28).
  import { api, call, type app } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import { saveFile } from '../lib/files';
  import { toast } from '../lib/toasts.svelte';
  import type { AppError } from '../lib/errors';
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import Alert from '../components/Alert.svelte';
  import PassphraseInput from '../components/PassphraseInput.svelte';

  interface Props {
    open: boolean;
    keyInfo: app.KeyDTO | null;
    mode: 'file' | 'sops';
    onclose: () => void;
  }
  let { open, keyInfo, mode: initialMode, onclose }: Props = $props();
  const uid = $props.id();
  let mode = $state<'file' | 'sops'>('file');
  let pass = $state('');
  let busy = $state(false);
  let error = $state<AppError | null>(null);
  let sops = $state<app.SOPSInfo | null>(null);

  $effect(() => {
    if (open) {
      mode = initialMode;
      pass = '';
      error = null;
      call(api.Keys.SOPSPath()).then((s) => (sops = s), () => {});
    }
  });

  async function go(e?: SubmitEvent) {
    e?.preventDefault();
    if (!keyInfo || busy) return;
    if (!pass) {
      error = { kind: 'empty-passphrase', message: 'errors.empty-passphrase.message', next: 'errors.vault-confirm.next' };
      return;
    }
    error = null;
    try {
      if (mode === 'file') {
        const path = await saveFile(t('export.saveTitle'), 'keys.txt', [{ displayName: 'Text', pattern: '*.txt' }]);
        if (!path) return;
        busy = true;
        const p = pass;
        pass = '';
        await call(api.Keys.ExportPlain([keyInfo.id], p, path));
        toast('success', 'export.savedFile', { path });
      } else {
        busy = true;
        const p = pass;
        pass = '';
        const r = await call(api.Keys.AddToSOPS([keyInfo.id], p));
        toast('success', r.added.length ? 'export.sopsAdded' : 'export.sopsAlready', { path: r.path });
      }
      onclose();
    } catch (err) {
      error = err as AppError;
    } finally {
      busy = false;
    }
  }
</script>

<Dialog {open} title={t('export.title')} description={t('export.subtitle')} role="alertdialog" {busy} {onclose}>
  <form id="{uid}-f" class="stack" onsubmit={go} novalidate>
    <Alert tone="warn" title={t('export.warnTitle')}>{t('export.warnText')}</Alert>
    <label class="row">
      {t('export.saveTo')}
      <select class="field-select" bind:value={mode}>
        <option value="file">{t('export.toFile')}</option>
        <option value="sops">{t('export.toSops')}</option>
      </select>
    </label>
    {#if mode === 'sops' && sops}
      <p class="path">
        {t(sops.fromEnv ? 'export.sopsPathEnv' : 'export.sopsPath')} <code>{sops.path}</code>
        {sops.exists ? t('export.sopsExists') : t('export.sopsNew')}
      </p>
    {/if}
    <PassphraseInput bind:value={pass} label={t('export.vaultPass')} disabled={busy} invalid={!!error} />
    {#if error}<Alert {error} />{/if}
  </form>
  {#snippet footer()}
    <Button onclick={onclose} disabled={busy} data-autofocus>{t('dialog.cancel')}</Button>
    <Button variant="primary" type="submit" form="{uid}-f" loading={busy}>{t('export.submit')}</Button>
  {/snippet}
</Dialog>

<style>
  .stack {
    display: flex;
    flex-direction: column;
    gap: 16px;
  }
  .row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    font-size: var(--fs-md);
  }
  .path {
    font-size: var(--fs-13);
    color: var(--text-muted);
    line-height: 1.5;
  }
  code {
    font-family: var(--font-mono);
    font-size: var(--fs-sm);
    color: var(--text);
    overflow-wrap: anywhere;
  }
</style>
