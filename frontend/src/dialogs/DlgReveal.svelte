<script lang="ts">
  // Reveal for 30 s (AdvKey.dc.html, OQ-27): Advanced only, vault
  // passphrase first, the secret is an image (no text, no copy) that is
  // dropped after 30 seconds or when the dialog closes.
  import { onDestroy } from 'svelte';
  import { api, call, type app } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import type { AppError } from '../lib/errors';
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import Alert from '../components/Alert.svelte';
  import PassphraseInput from '../components/PassphraseInput.svelte';

  let { open, keyInfo, onclose }: { open: boolean; keyInfo: app.KeyDTO | null; onclose: () => void } = $props();
  const uid = $props.id();
  let pass = $state('');
  let busy = $state(false);
  let error = $state<AppError | null>(null);
  let shown = $state<app.Reveal | null>(null);
  let left = $state(0);
  let timer: ReturnType<typeof setInterval> | undefined;

  function close() {
    clearInterval(timer);
    shown = null;
    pass = '';
    error = null;
    onclose();
  }
  onDestroy(() => clearInterval(timer));

  async function reveal(e: SubmitEvent) {
    e.preventDefault();
    if (!keyInfo || busy) return;
    busy = true;
    error = null;
    const p = pass;
    pass = '';
    try {
      shown = await call(api.Keys.Reveal(keyInfo.id, p));
      left = shown.seconds;
      timer = setInterval(() => {
        left--;
        if (left <= 0) close();
      }, 1000);
    } catch (err) {
      error = err as AppError;
    } finally {
      busy = false;
    }
  }
</script>

<Dialog {open} title={t('reveal.title', { label: keyInfo?.label ?? '' })} role="alertdialog" {busy} onclose={close}>
  {#if shown}
    <div class="secret"><img src={shown.keyImage} alt={t('reveal.alt', { count: shown.length })} /></div>
    <p class="left" aria-live="polite">{t('reveal.left', { count: left })}</p>
    <Alert tone="warn">{shown.captureBlocked ? t('reveal.captureBlocked') : t('reveal.noOneWatching')}</Alert>
  {:else}
    <form id="{uid}-f" class="stack" onsubmit={reveal} novalidate>
      <p class="text">{t('reveal.text')}</p>
      <PassphraseInput bind:value={pass} label={t('export.vaultPass')} autofocus disabled={busy} invalid={!!error} />
      {#if error}<Alert {error} />{/if}
    </form>
  {/if}
  {#snippet footer()}
    {#if shown}
      <Button variant="primary" onclick={close}>{t('reveal.hide')}</Button>
    {:else}
      <Button onclick={close} disabled={busy}>{t('dialog.cancel')}</Button>
      <Button variant="primary" type="submit" form="{uid}-f" loading={busy}>{t('reveal.submit')}</Button>
    {/if}
  {/snippet}
</Dialog>

<style>
  .stack {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
  .text {
    font-size: var(--fs-md);
    color: var(--text-2);
    line-height: 1.5;
  }
  .secret {
    padding: 12px;
    border-radius: var(--radius-md);
    background: #fff;
    border: 1px solid var(--border);
    overflow-x: auto;
  }
  .secret img {
    display: block;
    max-width: 100%;
  }
  .left {
    font-size: var(--fs-13);
    color: var(--text-muted);
  }
</style>
