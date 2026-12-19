<script lang="ts">
  // Public key as a QR code (DlgQR.dc.html, OQ-05: level M; long PQ keys
  // make a dense code, so "Save as .txt" is offered as the fallback; OQ-33:
  // no camera scanning yet, so the copy says "scan it with a phone").
  import { api, call, type app } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import { saveFile } from '../lib/files';
  import { publicFileName, safeFileName } from '../lib/keys';
  import { toast, toastError } from '../lib/toasts.svelte';
  import type { AppError } from '../lib/errors';
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';

  let { open, keyInfo, onclose }: { open: boolean; keyInfo: app.KeyDTO | null; onclose: () => void } = $props();
  let qr = $state<app.QRImage | null>(null);
  let error = $state<AppError | null>(null);

  $effect(() => {
    if (open && keyInfo) {
      qr = null;
      error = null;
      call(api.Keys.PublicQR(keyInfo.id)).then((q) => (qr = q), (e) => (error = e as AppError));
    }
  });

  async function saveImage() {
    if (!keyInfo) return;
    try {
      const p = await saveFile(t('qr.saveImageTitle'), `${safeFileName(keyInfo.label)}-public-key.png`, [{ displayName: 'PNG', pattern: '*.png' }]);
      if (!p) return;
      await call(api.Keys.SavePublicQR(keyInfo.id, p, false));
      toast('success', 'qr.savedImage', { path: p });
    } catch (e) {
      toastError(e as AppError);
    }
  }
  async function saveTxt() {
    if (!keyInfo) return;
    try {
      const p = await saveFile(t('share.saveTitle'), publicFileName(keyInfo.label), [{ displayName: 'Text', pattern: '*.txt' }]);
      if (!p) return;
      await call(api.Keys.SavePublic(keyInfo.id, p, false));
      toast('success', 'share.saved', { path: p });
    } catch (e) {
      toastError(e as AppError);
    }
  }
</script>

<Dialog {open} title={t('qr.title')} description={t('qr.subtitle')} {onclose}>
  <div class="body">
    <div class="code">
      {#if qr}
        <img src={qr.dataUrl} alt={t('qr.alt', { label: keyInfo?.label ?? '' })} />
      {:else if error}
        <p class="err" role="alert">{t(error.message)}</p>
      {:else}
        <span class="muted">{t('app.loading')}</span>
      {/if}
    </div>
    <div class="side">
      <strong>{keyInfo?.label}</strong>
      {#if qr?.dense}
        <p>{t('qr.dense')}</p>
      {/if}
      <p class:emph={qr?.dense}>{t('qr.fallback')}</p>
      {#if qr}<p class="tech">{t('qr.tech', { version: qr.version, level: qr.level, modules: qr.modules })}</p>{/if}
    </div>
  </div>
  {#snippet footer()}
    <Button onclick={saveImage} disabled={!qr}>{t('qr.saveImage')}</Button>
    <Button onclick={saveTxt}>{t('share.saveTxt')}</Button>
    <Button variant="primary" onclick={onclose}>{t('dialog.done')}</Button>
  {/snippet}
</Dialog>

<style>
  .body {
    display: flex;
    gap: 20px;
    align-items: center;
  }
  .code {
    flex-shrink: 0;
    width: 220px;
    height: 220px;
    border-radius: var(--radius-lg);
    border: 1px solid var(--border);
    background: #fff;
    display: flex;
    align-items: center;
    justify-content: center;
    overflow: hidden;
  }
  img {
    width: 100%;
    height: 100%;
    image-rendering: pixelated;
  }
  .side {
    display: flex;
    flex-direction: column;
    gap: 10px;
    font-size: var(--fs-13);
    line-height: 1.5;
    color: var(--text-2);
  }
  .side strong {
    font-size: var(--fs-md);
    color: var(--text);
  }
  .emph {
    font-weight: 600;
    color: var(--text);
  }
  .tech {
    font-size: var(--fs-sm);
    color: var(--text-muted);
  }
  .muted {
    color: var(--text-muted);
  }
  .err {
    padding: 12px;
    color: var(--danger-text);
    font-size: var(--fs-13);
  }
  @media (max-width: 560px) {
    .body {
      flex-direction: column;
    }
  }
</style>
