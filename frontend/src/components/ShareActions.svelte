<script lang="ts">
  // Copy / Save as .txt… / Show QR for a public key (SharePub, My keys).
  // Copying a public key isn't auto-cleared (OQ-31); the toast says it's
  // safe to share.
  import { api, call, type app } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import { saveFile } from '../lib/files';
  import { publicFileName } from '../lib/keys';
  import { toast, toastError } from '../lib/toasts.svelte';
  import type { AppError } from '../lib/errors';
  import Button from './Button.svelte';
  import DlgQR from '../dialogs/DlgQR.svelte';

  let { keyInfo, wide = false, onshared }: { keyInfo: app.KeyDTO; wide?: boolean; onshared?: () => void } = $props();
  let qrOpen = $state(false);

  async function copy() {
    try {
      await call(api.Keys.CopyPublic(keyInfo.id));
      toast('success', 'share.copied');
      onshared?.();
    } catch (e) {
      toastError(e as AppError);
    }
  }
  async function save() {
    try {
      const p = await saveFile(t('share.saveTitle'), publicFileName(keyInfo.label), [{ displayName: 'Text', pattern: '*.txt' }]);
      if (!p) return;
      await call(api.Keys.SavePublic(keyInfo.id, p, false));
      toast('success', 'share.saved', { path: p });
      onshared?.();
    } catch (e) {
      toastError(e as AppError);
    }
  }
</script>

<div class="row" class:wide>
  <Button variant="primary" onclick={copy} disabled={!keyInfo.public}>{t('share.copy')}</Button>
  <Button onclick={save} disabled={!keyInfo.public}>{t('share.saveTxt')}</Button>
  <Button onclick={() => (qrOpen = true)} disabled={!keyInfo.public} aria-haspopup="dialog">{t('share.showQr')}</Button>
</div>
<DlgQR open={qrOpen} {keyInfo} onclose={() => (qrOpen = false)} />

<style>
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
  }
  .wide {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
</style>
