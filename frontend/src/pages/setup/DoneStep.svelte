<script lang="ts">
  // Step 5 (SetupDone.dc.html) from real data (D-026, E-31: keys, not
  // people). The file-manager tip (D-061) names the right-click entry the
  // installer / install-user.sh adds; the button says "Go to Home" (E-26).
  import { onMount } from 'svelte';
  import { api, call, type app } from '../../lib/api';
  import { t } from '../../lib/i18n.svelte';
  import { session } from '../../lib/session.svelte';
  import Button from '../../components/Button.svelte';
  import Icon from '../../components/Icon.svelte';

  interface Props {
    keyInfo: app.KeyDTO | null;
    team: app.GroupDTO | null;
    tested: boolean;
    onhome: () => void;
    onlock: () => void;
  }
  let { keyInfo, team, tested, onhome, onlock }: Props = $props();
  let shared = $state(false);
  let os = $state('');
  onMount(async () => {
    try {
      os = (await call(api.System.Info())).os;
    } catch {
      // The tip is optional.
    }
    try {
      shared = (await call(api.Settings.Get())).setup.publicShared;
    } catch {
      shared = !!session.settings?.setup.publicShared;
    }
  });
  const backedUp = $derived(!!keyInfo?.backedUp);
  const kind = $derived(keyInfo?.backup?.kind ?? '');
</script>

<div class="center">
  <div class="big"><Icon name="check" size={30} stroke={2.4} /></div>
  <h1>{t('wizard.done.title')}</h1>
  <p>{t('wizard.done.intro')}</p>
</div>
<ul class="list">
  <li>
    <span class="ic ok"><Icon name="check" stroke={2.2} /></span>
    <span class="grow">{t('wizard.done.key')} <strong>{keyInfo?.label}</strong></span>
    <span class="aside">{t('wizard.done.inVault')}</span>
  </li>
  <li>
    <span class="ic" class:ok={backedUp}>{#if backedUp}<Icon name="check" stroke={2.2} />{:else}<Icon name="alert" stroke={2} />{/if}</span>
    <span class="grow">
      {#if !backedUp}{t('wizard.done.noBackup')}{:else if kind === 'paper'}{t('wizard.done.paper')}{:else if kind === 'restored'}{t('wizard.done.restored')}{:else if tested}{t('wizard.done.fileTested')}{:else}{t('wizard.done.file')}{/if}
    </span>
    <span class="aside">{backedUp ? '' : t('wizard.done.noBackupAside')}</span>
  </li>
  <li>
    <span class="ic" class:ok={shared}>{#if shared}<Icon name="check" stroke={2.2} />{:else}<Icon name="info" stroke={2} />{/if}</span>
    <span class="grow">{shared ? t('wizard.done.shared') : t('wizard.done.notShared')}</span>
    <span class="aside">{shared ? t('wizard.done.sendNow') : t('wizard.done.inMyKeys')}</span>
  </li>
  <li>
    <span class="ic" class:ok={!!team}>{#if team}<Icon name="check" stroke={2.2} />{:else}<Icon name="info" stroke={2} />{/if}</span>
    <span class="grow">{team ? t('wizard.done.team') : t('wizard.done.noTeam')}</span>
    <span class="aside">{team ? t('home.teamListValue', { name: team.name, count: team.keys }) : t('wizard.done.inContacts')}</span>
  </li>
</ul>
{#if os === 'windows' || os === 'linux'}
  <p class="tip"><Icon name="info" size={16} stroke={2} /> {t(os === 'windows' ? 'wizard.done.tipExplorer' : 'wizard.done.tipFiles')}</p>
{/if}
<div class="acts">
  <Button size="lg" onclick={onlock}>{t('wizard.done.lockTest')}</Button>
  <Button variant="primary" size="lg" onclick={onhome}>{t('wizard.done.home')}</Button>
</div>

<style>
  .center {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 10px;
    text-align: center;
  }
  .big {
    width: 64px;
    height: 64px;
    border-radius: 50%;
    background: var(--accent);
    color: #fff;
    display: flex;
    align-items: center;
    justify-content: center;
    margin-bottom: 4px;
  }
  h1 {
    font-size: 28px;
    font-weight: 700;
    letter-spacing: -0.01em;
  }
  .center p {
    font-size: var(--fs-15);
    color: var(--text-2);
  }
  .list {
    margin: 0;
    padding: 0;
    list-style: none;
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
  }
  .list li {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 13px 16px;
    border-bottom: 1px solid var(--border);
    font-size: var(--fs-md);
  }
  .list li:last-child {
    border-bottom: 0;
  }
  .ic {
    display: inline-flex;
    color: var(--warn-text);
  }
  .ic.ok {
    color: var(--accent-text);
  }
  .grow {
    flex: 1;
  }
  .aside {
    color: var(--text-muted);
    font-size: var(--fs-md);
    text-align: right;
  }
  .tip {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    margin: 0;
    font-size: var(--fs-md);
    color: var(--text-2);
  }
  .acts {
    display: flex;
    justify-content: center;
    gap: 10px;
    flex-wrap: wrap;
  }
</style>
