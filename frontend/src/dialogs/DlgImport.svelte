<script lang="ts">
  // Import a key (DlgImport.dc.html). After a plugin key is added, the
  // plugin-approval dialog follows (OQ-14).
  import type { app } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import { toast } from '../lib/toasts.svelte';
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import ImportPanel, { type ImportTab } from '../components/ImportPanel.svelte';
  import DlgTrustPlugin from './DlgTrustPlugin.svelte';

  interface Props {
    open: boolean;
    initial?: ImportTab;
    onclose: () => void;
    onimported?: (r: app.ImportResult) => void;
  }
  let { open, initial, onclose, onimported }: Props = $props();
  let trust = $state<app.PluginDTO[]>([]);
  let busyNow = $state(false);

  function done(r: app.ImportResult) {
    toast('success', 'import.done', { count: r.added.length });
    onimported?.(r);
    if (r.plugins?.length) trust = r.plugins;
    else onclose();
  }
</script>

{#if open && !trust.length}
  <Dialog open title={t('import.title')} description={t('import.subtitle')} busy={busyNow} {onclose}>
    <ImportPanel {initial} onimported={done} onbusy={(b) => (busyNow = b)}>
      {#snippet footer(submit, busy)}
        <div class="foot">
          <Button onclick={onclose} disabled={busy}>{t('dialog.cancel')}</Button>
          <Button variant="primary" loading={busy} onclick={submit}>{t('import.submit')}</Button>
        </div>
      {/snippet}
    </ImportPanel>
  </Dialog>
{/if}
<DlgTrustPlugin
  open={trust.length > 0}
  plugins={trust}
  onclose={(ok) => {
    if (ok) toast('success', 'trust.allowed');
    trust = [];
    onclose();
  }}
/>

<style>
  .foot {
    display: flex;
    justify-content: flex-end;
    gap: 10px;
  }
</style>
