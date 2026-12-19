<script lang="ts">
  // Step 3 (Backup.dc.html): encrypted backup file (recommended, 10 words,
  // optional check) or paper backup. "Remind me later" leaves the reminder
  // on Home (D-025).
  import type { app } from '../../lib/api';
  import { t } from '../../lib/i18n.svelte';
  import Button from '../../components/Button.svelte';
  import ChoiceCard from '../../components/ChoiceCard.svelte';
  import BackupFileForm from '../../components/BackupFileForm.svelte';
  import DlgPaper from '../../dialogs/DlgPaper.svelte';

  interface Props {
    keyInfo: app.KeyDTO;
    onback: () => void;
    onlater: () => void;
    ondone: (tested: boolean) => void;
  }
  let { keyInfo, onback, onlater, ondone }: Props = $props();
  const uid = $props.id();
  let method = $state('file');
  let paperOpen = $state(false);
</script>

<div class="wz-head">
  <h1>{t('wizard.backup.title')}</h1>
  <p>{t('wizard.backup.introA')} <strong>{t('wizard.backup.introB')}</strong></p>
</div>
<div class="methods" role="radiogroup" aria-label={t('wizard.backup.how')}>
  <ChoiceCard name="{uid}-m" value="file" bind:group={method} radio={false} title={t('wizard.backup.file')} text={t('wizard.backup.fileText')}>
    {#snippet badge()}<span class="rec">{t('newKey.recommended')}</span>{/snippet}
  </ChoiceCard>
  <ChoiceCard name="{uid}-m" value="paper" bind:group={method} radio={false} title={t('wizard.backup.paper')} text={t('wizard.backup.paperText')} />
</div>

{#if method === 'file'}
  <BackupFileForm {keyInfo} ondone={(r) => ondone(r.tested)}>
    {#snippet footer(save, busy, phase, skip)}
      <div class="wz-foot">
        {#if phase === 'verify'}
          <span></span>
          <div class="right">
            <button type="button" class="wz-link" onclick={skip} disabled={busy}>{t('backup.skipCheck')}</button>
            <Button variant="primary" size="lg" loading={busy} onclick={save}>{t('backup.check')}</Button>
          </div>
        {:else}
          <Button variant="ghost" onclick={onback} disabled={busy}>{t('wizard.back')}</Button>
          <div class="right">
            <button type="button" class="wz-link warn" onclick={onlater} disabled={busy}>{t('wizard.backup.later')}</button>
            <Button variant="primary" size="lg" loading={busy} onclick={save}>{t('backup.save')}</Button>
          </div>
        {/if}
      </div>
    {/snippet}
  </BackupFileForm>
{:else}
  <p class="ptext">{t('wizard.backup.paperHow')}</p>
  <div class="wz-foot">
    <Button variant="ghost" onclick={onback}>{t('wizard.back')}</Button>
    <div class="right">
      <button type="button" class="wz-link warn" onclick={onlater}>{t('wizard.backup.later')}</button>
      <Button variant="primary" size="lg" onclick={() => (paperOpen = true)} aria-haspopup="dialog">{t('wizard.backup.showPaper')}</Button>
    </div>
  </div>
{/if}
<DlgPaper open={paperOpen} {keyInfo} onclose={() => (paperOpen = false)} ondone={() => ondone(false)} />

<style>
  .wz-head strong {
    color: var(--text);
  }
  .methods {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 12px;
  }
  .rec {
    padding: 1px 8px;
    border-radius: var(--radius-pill);
    background: var(--accent);
    color: #fff;
    font-size: var(--fs-xs);
    font-weight: 700;
  }
  .ptext {
    font-size: var(--fs-md);
    line-height: 1.5;
    color: var(--text-2);
  }
  @media (max-width: 600px) {
    .methods {
      grid-template-columns: 1fr;
    }
  }
</style>
