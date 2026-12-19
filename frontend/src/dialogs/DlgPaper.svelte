<script lang="ts">
  // Paper backup: confirm with the vault passphrase (OQ-28), then show the
  // printable page in a full-window layer with Print. The images are
  // dropped when the layer closes. "I've printed it" records the backup.
  import { api, call, type app } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import { session } from '../lib/session.svelte';
  import { modal } from '../lib/focus';
  import { toastError } from '../lib/toasts.svelte';
  import type { AppError } from '../lib/errors';
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import Alert from '../components/Alert.svelte';
  import PassphraseInput from '../components/PassphraseInput.svelte';
  import PaperSheet from '../components/PaperSheet.svelte';

  interface Props {
    open: boolean;
    keyInfo: app.KeyDTO | null;
    onclose: () => void;
    ondone?: () => void;
  }
  let { open, keyInfo, onclose, ondone }: Props = $props();
  let pass = $state('');
  let busy = $state(false);
  let error = $state<AppError | null>(null);
  let paper = $state<app.PaperBackup | null>(null);

  function close() {
    paper = null;
    pass = '';
    error = null;
    onclose();
  }

  async function show(e?: SubmitEvent) {
    e?.preventDefault();
    if (!keyInfo || busy) return;
    busy = true;
    error = null;
    const p = pass;
    pass = '';
    try {
      paper = await call(api.Keys.PaperBackup(keyInfo.id, p));
    } catch (err) {
      error = err as AppError;
    } finally {
      busy = false;
    }
  }

  async function printed() {
    if (!keyInfo) return;
    try {
      await call(api.Keys.ConfirmPaperBackup(keyInfo.id));
      ondone?.();
      close();
    } catch (e) {
      toastError(e as AppError);
    }
  }
</script>

{#if open && !paper}
  <Dialog open title={t('paper.dlgTitle')} description={t('paper.dlgText')} role="alertdialog" {busy} onclose={close}>
    <form id="paper-form" class="stack" onsubmit={show} novalidate>
      <Alert tone="warn" title={t('paper.warnTitle')}>{t('paper.warnText')}</Alert>
      <PassphraseInput bind:value={pass} label={t('export.vaultPass')} autofocus disabled={busy} invalid={!!error} />
      {#if error}<Alert {error} />{/if}
    </form>
    {#snippet footer()}
      <Button onclick={close} disabled={busy}>{t('dialog.cancel')}</Button>
      <Button variant="primary" type="submit" form="paper-form" loading={busy}>{t('paper.show')}</Button>
    {/snippet}
  </Dialog>
{/if}

{#if open && paper}
  <div class="layer print-root" role="dialog" aria-modal="true" aria-label={t('paper.dlgTitle')} use:modal={{ onEscape: close }}>
    <div class="bar no-print">
      <span>{t('paper.barText')}</span>
      <div class="acts">
        <Button onclick={close}>{t('dialog.close')}</Button>
        <Button onclick={() => window.print()}>{t('paper.print')}</Button>
        <Button variant="primary" onclick={printed}>{t('paper.printed')}</Button>
      </div>
    </div>
    <div class="scroll">
      <PaperSheet {paper} version={session.info?.version ?? ''} />
    </div>
  </div>
{/if}

<style>
  .stack {
    display: flex;
    flex-direction: column;
    gap: 16px;
  }
  .layer {
    position: fixed;
    inset: 0;
    z-index: 150;
    display: flex;
    flex-direction: column;
    background: var(--overlay);
  }
  .bar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 12px;
    padding: 12px 20px;
    background: var(--surface);
    color: var(--text);
    font-size: var(--fs-md);
    border-bottom: 1px solid var(--border);
  }
  .acts {
    display: flex;
    gap: 10px;
  }
  .scroll {
    flex: 1;
    overflow: auto;
    padding: 24px;
    display: flex;
    justify-content: center;
  }
  @media print {
    .layer {
      position: static;
      background: #fff;
    }
    .scroll {
      padding: 0;
      overflow: visible;
    }
  }
</style>
