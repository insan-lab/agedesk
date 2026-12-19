<script lang="ts">
  // Encrypt ("Lock files", design/Encrypt.dc.html, EncryptText.dc.html,
  // AdvEncrypt.dc.html): two tabs. The page loads the address book once and
  // hands it to both tabs.
  import { onMount } from 'svelte';
  import { api, call, type app } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import { advanced } from '../lib/session.svelte';
  import { toastError } from '../lib/toasts.svelte';
  import type { AppError } from '../lib/errors';
  import type { KeyClass } from '../lib/mixing';
  import Tabs from '../components/Tabs.svelte';
  import FilesTab from './encrypt/FilesTab.svelte';
  import TextTab from './encrypt/TextTab.svelte';

  let tab = $state<'files' | 'text'>('files');
  let book = $state<app.AddressBook>({ contacts: [], groups: [] } as unknown as app.AddressBook);
  let meClass = $state<KeyClass>('');
  let hasMe = $state(false);
  let ready = $state(false);

  async function load() {
    try {
      const [b, me] = await Promise.all([call(api.Contacts.List()), call(api.Contacts.Me())]);
      book = b;
      hasMe = me.length > 0;
      meClass = (me.find((m) => m.class === 'pq')?.class ?? me[0]?.class ?? '') as KeyClass;
    } catch (e) {
      toastError(e as AppError);
    } finally {
      ready = true;
    }
  }
  onMount(load);

  const title = $derived(tab === 'text' ? t('encrypt.titleText') : advanced() ? t('encrypt.titleAdv') : t('encrypt.title'));
  const subtitle = $derived(tab === 'text' ? t('encrypt.subtitleText') : advanced() ? t('encrypt.subtitleAdv') : t('encrypt.subtitle'));
</script>

<main id="main" class="page" tabindex="-1">
  <header class="head">
    <div class="titles">
      <h1>{title}</h1>
      <p>{subtitle}</p>
    </div>
    <div class="tabs">
      <Tabs
        idBase="enc"
        label={t('encrypt.tabs')}
        value={tab}
        tabs={[
          { id: 'files', label: t('encrypt.tabFiles') },
          { id: 'text', label: t('encrypt.tabText') },
        ]}
        onchange={(id) => (tab = id as 'files' | 'text')}
      />
    </div>
  </header>

  <div id="enc-panel" role="tabpanel" aria-labelledby="enc-tab-{tab}" class="panel">
    {#if !ready}
      <p class="muted">{t('app.loading')}</p>
    {:else if tab === 'files'}
      <FilesTab {book} {meClass} {hasMe} onbook={load} />
    {:else}
      <TextTab {book} {meClass} {hasMe} />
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
  .muted {
    color: var(--text-muted);
  }
  @media (max-width: 900px) {
    .page {
      padding: 28px 24px;
    }
  }
</style>
