<script lang="ts">
  // Step 4 (SharePub.dc.html): share the public key (Copy / Save as .txt… /
  // Show QR, E-25) and optionally import the team list (recipients.txt).
  import type { app } from '../../lib/api';
  import { t } from '../../lib/i18n.svelte';
  import Button from '../../components/Button.svelte';
  import KeyBox from '../../components/KeyBox.svelte';
  import ShareActions from '../../components/ShareActions.svelte';
  import Icon from '../../components/Icon.svelte';
  import DlgImportRecipients from '../../dialogs/DlgImportRecipients.svelte';

  interface Props {
    keyInfo: app.KeyDTO;
    team: app.GroupDTO | null;
    teamFile: string;
    onteam: (g: app.GroupDTO | null, file: string) => void;
    onback: () => void;
    onnext: () => void;
  }
  let { keyInfo, team, teamFile, onteam, onback, onnext }: Props = $props();
  let importOpen = $state(false);
  let summary = $state('');
</script>

<div class="wz-head">
  <h1>{t('wizard.share.title')}</h1>
  <p>{t('wizard.share.intro')}</p>
</div>
<KeyBox value={keyInfo.public} head={36} tail={16} />
<ShareActions {keyInfo} wide />

<section class="team" aria-labelledby="team-h">
  <h2 id="team-h">{t('wizard.share.teamTitle')}</h2>
  <p>{t('wizard.share.teamText')}</p>
  {#if teamFile}
    <div class="done">
      <Icon name="check" stroke={2.2} />
      <span><strong>{teamFile}</strong> · {summary}</span>
      <Button size="sm" onclick={() => (importOpen = true)}>{t('file.change')}</Button>
    </div>
  {:else}
    <div><Button onclick={() => (importOpen = true)} aria-haspopup="dialog">{t('wizard.share.import')}</Button></div>
  {/if}
</section>

<div class="wz-foot">
  <Button variant="ghost" onclick={onback}>{t('wizard.back')}</Button>
  <Button variant="primary" size="lg" onclick={onnext}>{t('wizard.share.finish')}</Button>
</div>

<DlgImportRecipients
  open={importOpen}
  onclose={() => (importOpen = false)}
  ondone={(r, path) => {
    const n = r.added.length + r.duplicates.length;
    const g = r.group ?? null;
    summary = g
      ? t('wizard.share.teamDone', { name: g.name, count: g.keys, kind: g.class === 'pq' ? t('wizard.share.pqKeys') : t('wizard.share.keys') })
      : t('wizard.share.teamDoneNoGroup', { count: n });
    onteam(g ?? team, path.split(/[\\/]/).pop() ?? path);
  }}
/>

<style>
  .team {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 18px;
    border-radius: var(--radius-lg);
    border: 1px solid var(--border);
  }
  h2 {
    font-size: var(--fs-15);
    font-weight: 700;
  }
  .team p {
    font-size: var(--fs-md);
    color: var(--text-2);
  }
  .done {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 12px 14px;
    border-radius: var(--radius-md);
    background: var(--accent-softer);
    color: var(--accent-text);
    font-size: var(--fs-md);
  }
  .done span {
    flex: 1;
    color: var(--text);
  }
</style>
