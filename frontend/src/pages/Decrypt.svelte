<script lang="ts">
  // Decrypt ("Unlock files", design/Decrypt.dc.html, DecryptText.dc.html):
  // two tabs, like Encrypt. Files are unlocked as a job (progress dialog),
  // pasted text in memory.
  import { t } from '../lib/i18n.svelte';
  import Tabs from '../components/Tabs.svelte';
  import FilesTab from './decrypt/FilesTab.svelte';
  import TextTab from './decrypt/TextTab.svelte';

  let tab = $state<'files' | 'text'>('files');
</script>

<main id="main" class="page" tabindex="-1">
  <header class="head">
    <div class="titles">
      <h1>{tab === 'text' ? t('decrypt.titleText') : t('decrypt.title')}</h1>
      <p>{tab === 'text' ? t('decrypt.subtitleText') : t('decrypt.subtitle')}</p>
    </div>
    <div class="tabs">
      <Tabs
        idBase="dec"
        label={t('decrypt.tabs')}
        value={tab}
        tabs={[
          { id: 'files', label: t('decrypt.tabFiles') },
          { id: 'text', label: t('decrypt.tabText') },
        ]}
        onchange={(id) => (tab = id as 'files' | 'text')}
      />
    </div>
  </header>

  <div id="dec-panel" role="tabpanel" aria-labelledby="dec-tab-{tab}" class="panel">
    {#if tab === 'files'}
      <FilesTab />
    {:else}
      <TextTab />
    {/if}
  </div>
</main>

<style>
  .page {
    flex: 1;
    min-width: 0;
    padding: 36px 44px;
    display: flex;
    flex-direction: column;
    gap: 22px;
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    align-items: flex-start;
    gap: 16px;
  }
  .titles {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  h1 {
    font-size: var(--fs-hero);
    font-weight: 700;
    letter-spacing: -0.01em;
  }
  .titles p {
    font-size: var(--fs-15);
    color: var(--text-muted);
  }
  .tabs {
    min-width: 260px;
  }
  @media (max-width: 900px) {
    .page {
      padding: 28px 24px;
    }
  }
</style>
