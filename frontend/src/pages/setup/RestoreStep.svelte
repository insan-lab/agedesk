<script lang="ts">
  // Restore path (after "I already have a key backup" + vault passphrase):
  // import from a backup file, a paper backup (typed or QR picture) or
  // pasted key text. Imported keys count as backed up (they came from a
  // backup). "Create a new key instead" goes back to the normal path.
  import { api, call, type app } from '../../lib/api';
  import { t } from '../../lib/i18n.svelte';
  import { primaryKey } from '../../lib/keys';
  import { toast, toastError } from '../../lib/toasts.svelte';
  import type { AppError } from '../../lib/errors';
  import Button from '../../components/Button.svelte';
  import ImportPanel from '../../components/ImportPanel.svelte';
  import DlgTrustPlugin from '../../dialogs/DlgTrustPlugin.svelte';

  let { label, onrestored, oncreated }: { label: string; onrestored: (k: app.KeyDTO) => void; oncreated: (k: app.KeyDTO) => void } = $props();
  let creating = $state(false);
  let trust = $state<app.PluginDTO[]>([]);
  let pending: app.KeyDTO | null = null;

  function imported(r: app.ImportResult) {
    toast('success', 'import.done', { count: r.added.length });
    const k = primaryKey(r.added) ?? r.added[0];
    if (r.plugins?.length) {
      pending = k;
      trust = r.plugins;
    } else onrestored(k);
  }

  async function createInstead() {
    creating = true;
    try {
      oncreated(await call(api.Keys.Generate(label, 'pq')));
    } catch (e) {
      toastError(e as AppError);
    } finally {
      creating = false;
    }
  }
</script>

<div class="wz-head">
  <h1>{t('wizard.restore.title')}</h1>
  <p>{t('wizard.restore.intro')}</p>
</div>
<ImportPanel tabs={['backup', 'paper', 'paste']} onimported={imported}>
  {#snippet footer(submit, busy)}
    <div class="wz-foot">
      <button type="button" class="wz-link" onclick={createInstead} disabled={busy || creating}>{t('wizard.restore.createInstead')}</button>
      <Button variant="primary" size="lg" loading={busy} onclick={submit}>{t('wizard.restore.submit')}</Button>
    </div>
  {/snippet}
</ImportPanel>
<DlgTrustPlugin
  open={trust.length > 0}
  plugins={trust}
  onclose={() => {
    trust = [];
    if (pending) onrestored(pending);
  }}
/>
