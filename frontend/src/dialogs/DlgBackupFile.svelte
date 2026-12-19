<script lang="ts">
  // "Backup file" from My keys: the same form as wizard step 3.
  import type { app } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import { toast } from '../lib/toasts.svelte';
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import BackupFileForm from '../components/BackupFileForm.svelte';

  let { open, keyInfo, onclose, ondone }: { open: boolean; keyInfo: app.KeyDTO | null; onclose: () => void; ondone: () => void } = $props();
</script>

{#if open && keyInfo}
  <Dialog open title={t('backupDlg.title', { label: keyInfo.label })} description={t('backup.intro')} {onclose}>
    <BackupFileForm
      {keyInfo}
      ondone={(r) => {
        toast('success', r.tested ? 'backup.doneTested' : 'backup.done');
        ondone();
      }}
    >
      {#snippet footer(save, busy, phase, skip)}
        <div class="foot">
          {#if phase === 'verify'}
            <Button onclick={skip} disabled={busy}>{t('backup.skipCheck')}</Button>
            <Button variant="primary" loading={busy} onclick={save}>{t('backup.check')}</Button>
          {:else}
            <Button onclick={onclose} disabled={busy}>{t('dialog.cancel')}</Button>
            <Button variant="primary" loading={busy} onclick={save}>{t('backup.save')}</Button>
          {/if}
        </div>
      {/snippet}
    </BackupFileForm>
  </Dialog>
{/if}

<style>
  .foot {
    display: flex;
    justify-content: flex-end;
    gap: 10px;
  }
</style>
