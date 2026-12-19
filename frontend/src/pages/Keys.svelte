<script lang="ts">
  // My keys (Keys.dc.html): table of keys with type badge, short public key,
  // created date and backup status; the selected key's "Share your public
  // key" and "Backup & private key" panels. In Advanced mode "Details"
  // opens the AdvKey.dc.html view (KeyDetails).
  import { onMount, untrack } from 'svelte';
  import { api, call, type app } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import { formatDate } from '../lib/format';
  import { backupState, backupSummary, canPaper, canSOPS, primaryKey } from '../lib/keys';
  import { advanced, session } from '../lib/session.svelte';
  import { devParam } from '../lib/dev';
  import { toast, toastError } from '../lib/toasts.svelte';
  import type { AppError } from '../lib/errors';
  import Badge, { badgeFor } from '../components/Badge.svelte';
  import Button from '../components/Button.svelte';
  import KeyBox from '../components/KeyBox.svelte';
  import KeyText from '../components/KeyText.svelte';
  import ShareActions from '../components/ShareActions.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import Alert from '../components/Alert.svelte';
  import DlgNewKey from '../dialogs/DlgNewKey.svelte';
  import DlgImport from '../dialogs/DlgImport.svelte';
  import DlgDelete from '../dialogs/DlgDelete.svelte';
  import DlgExportPlain from '../dialogs/DlgExportPlain.svelte';
  import DlgBackupFile from '../dialogs/DlgBackupFile.svelte';
  import DlgTestBackup from '../dialogs/DlgTestBackup.svelte';
  import DlgPaper from '../dialogs/DlgPaper.svelte';
  import KeyDetails from './KeyDetails.svelte';
  import type { ImportTab } from '../components/ImportPanel.svelte';

  type DialogId = '' | 'new' | 'import' | 'delete' | 'plain' | 'sops' | 'backup' | 'test' | 'paper';

  let keys = $state<app.KeyDTO[]>([]);
  let loaded = $state(false);
  let selectedId = $state('');
  let dialog = $state<DialogId>('');
  let importTab = $state<ImportTab | undefined>(undefined);
  let details = $state(false);

  const selected = $derived(keys.find((k) => k.id === selectedId) ?? keys[0] ?? null);
  const hasPQ = $derived(keys.some((k) => k.type === 'pq'));
  const sum = $derived(selected ? backupSummary(selected, fmt) : null);

  async function load() {
    try {
      keys = await call(api.Keys.List());
      if (!keys.some((k) => k.id === selectedId)) selectedId = primaryKey(keys)?.id ?? '';
    } catch (e) {
      toastError(e as AppError);
    } finally {
      loaded = true;
    }
  }

  onMount(() => {
    load().then(() => {
      // Screenshot switches (mock builds only).
      const o = devParam('open') as DialogId | 'details' | null;
      const sel = devParam('key');
      if (sel) selectedId = keys.find((k) => k.label === sel)?.id ?? selectedId;
      if (o === 'details') details = true;
      else if (o) dialog = o;
    });
  });

  $effect(() => {
    void session.epoch;
    if (untrack(() => loaded)) load();
  });

  function close() {
    dialog = '';
    load();
  }

  function created(k: app.KeyDTO) {
    toast('success', 'newKey.created', { label: k.label });
    selectedId = k.id;
    close();
  }

  function fmt(ms: number): string {
    return formatDate(ms);
  }
</script>

<main id="main" class="page" tabindex="-1">
  {#if details && selected && advanced()}
    <KeyDetails keyInfo={selected} onback={() => ((details = false), load())} onchanged={load} />
  {:else}
    <header class="head">
      <div class="titles">
        <h1>{t('page.keys.title')}</h1>
        <p>{t('keys.subtitle')}</p>
      </div>
      <div class="acts">
        <Button onclick={() => ((importTab = undefined), (dialog = 'import'))} aria-haspopup="dialog">{t('keys.import')}</Button>
        <Button variant="primary" onclick={() => (dialog = 'new')} aria-haspopup="dialog">{t('keys.new')}</Button>
      </div>
    </header>

    {#if loaded && keys.length === 0}
      <EmptyState icon="key" headingId="keys-empty" title={t('keys.emptyTitle')} text={t('keys.emptyText')}>
        {#snippet action()}
          <Button variant="primary" onclick={() => (dialog = 'new')}>{t('keys.new')}</Button>
        {/snippet}
      </EmptyState>
    {:else if keys.length}
      <div class="scroll">
        <table class="table keys">
          <caption class="visually-hidden">{t('keys.caption')}</caption>
          <thead>
            <tr>
              <th scope="col" class="w24">{t('keys.col.name')}</th>
              <th scope="col" class="w16">{t('keys.col.type')}</th>
              <th scope="col" class="w30">{t('keys.col.public')}</th>
              <th scope="col" class="w14">{t('keys.col.created')}</th>
              <th scope="col" class="w16">{t('keys.col.backup')}</th>
            </tr>
          </thead>
          <tbody>
            {#each keys as k (k.id)}
              {@const sel = selected?.id === k.id}
              {@const bs = backupState(k)}
              <tr class:sel onclick={() => (selectedId = k.id)}>
                <th scope="row">
                  <button type="button" class="rowbtn" aria-pressed={sel} onclick={() => (selectedId = k.id)}>
                    {k.label}
                  </button>
                  {#if sel}<span class="selmark">{t('keys.selected')}</span>{/if}
                </th>
                <td><Badge kind={badgeFor(k.badge)} label={k.badge.detail || undefined} /></td>
                <td class="pub">
                  {#if k.public}<KeyText value={k.public} head={k.public.startsWith('ssh-') ? 18 : 12} tail={4} compact />{:else}<span class="muted">{t('keys.noPublic')}</span>{/if}
                </td>
                <td class="muted">{fmt(k.createdMs)}</td>
                <td class="bs {bs}">{t(`keys.state.${bs}`)}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>

      {#if selected}
        {#if selected.unavailable}
          <Alert tone="danger" title={t('keys.unavailableTitle')}>{t('keys.unavailableText')}</Alert>
        {/if}
        <div class="panels">
          <section class="card" aria-labelledby="pk-h">
            <div class="ph">
              <h2 id="pk-h">{t('keys.shareTitle')}</h2>
              <span class="safe">{t('keys.safe')}</span>
            </div>
            <p class="small">{t('keys.shareText')}</p>
            {#if selected.public}
              <KeyBox value={selected.public} head={36} tail={16} />
              <ShareActions keyInfo={selected} />
            {:else}
              <p class="small">{t('keys.noPublicText')}</p>
            {/if}
          </section>

          <section class="card" aria-labelledby="bk-h">
            <div class="ph">
              <h2 id="bk-h">{t('keys.backupTitle')}</h2>
              <span class="never">{t('keys.never')}</span>
            </div>
            {#if sum}<p class="small" class:bad={backupState(selected) === 'notBackedUp'}>{t(sum.key, sum.params)}</p>{/if}
            <div class="grid3">
              <Button size="sm" onclick={() => (dialog = 'backup')} aria-haspopup="dialog">{t('keys.backupFile')}</Button>
              <Button size="sm" onclick={() => (dialog = 'paper')} disabled={!canPaper(selected)} aria-haspopup="dialog" title={canPaper(selected) ? undefined : t('keys.paperNative')}>
                {t('keys.paper')}
              </Button>
              <Button size="sm" onclick={() => (dialog = 'test')} aria-haspopup="dialog">{t('keys.test')}</Button>
            </div>
            {#if !canPaper(selected)}<p class="tiny">{t('keys.paperNative')}</p>{/if}
            <div class="links">
              {#if canSOPS(selected)}
                <button type="button" class="link warn" onclick={() => (dialog = 'plain')} aria-haspopup="dialog">{t('keys.exportPlain')}</button>
                <button type="button" class="link warn" onclick={() => (dialog = 'sops')} aria-haspopup="dialog">{t('keys.addSops')}</button>
              {/if}
              <button type="button" class="link danger" onclick={() => (dialog = 'delete')} aria-haspopup="dialog">{t('keys.delete')}</button>
              {#if advanced()}
                <button type="button" class="link" onclick={() => (details = true)}>{t('keys.details')}</button>
              {/if}
            </div>
          </section>
        </div>
      {/if}
    {/if}
  {/if}
</main>

<DlgNewKey
  open={dialog === 'new'}
  {hasPQ}
  onclose={() => (dialog = '')}
  oncreated={created}
  onhardware={() => ((importTab = 'hardware'), (dialog = 'import'))}
/>
<DlgImport
  open={dialog === 'import'}
  initial={importTab}
  onclose={close}
  onimported={(r) => {
    if (r.added[0]) selectedId = r.added[0].id;
  }}
/>
<DlgDelete
  open={dialog === 'delete'}
  keyInfo={selected}
  onclose={() => (dialog = '')}
  ondeleted={() => {
    toast('success', 'delete.done');
    selectedId = '';
    close();
  }}
/>
<DlgExportPlain open={dialog === 'plain' || dialog === 'sops'} mode={dialog === 'sops' ? 'sops' : 'file'} keyInfo={selected} onclose={() => (dialog = '')} />
<DlgBackupFile open={dialog === 'backup'} keyInfo={selected} onclose={close} ondone={close} />
<DlgTestBackup open={dialog === 'test'} keyInfo={selected} onclose={() => (dialog = '')} ondone={close} />
<DlgPaper open={dialog === 'paper'} keyInfo={selected} onclose={close} ondone={() => toast('success', 'paper.recorded')} />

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
    align-items: flex-end;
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
  .acts {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
  }
  .scroll {
    overflow-x: auto;
  }
  .w24 {
    width: 24%;
  }
  .w16 {
    width: 16%;
  }
  .w30 {
    width: 30%;
  }
  .w14 {
    width: 14%;
  }
  .keys tbody tr {
    cursor: pointer;
  }
  .keys tbody tr:hover td,
  .keys tbody tr:hover th {
    background: var(--surface-2);
  }
  .keys tr.sel td,
  .keys tr.sel th {
    background: var(--accent-softer);
  }
  .keys th[scope='row'] {
    font-weight: 600;
  }
  .rowbtn {
    border: 0;
    background: transparent;
    padding: 0;
    font: inherit;
    font-weight: 600;
    color: inherit;
    cursor: pointer;
    text-align: left;
  }
  .selmark {
    font-size: var(--fs-sm);
    color: var(--accent-text);
    font-weight: 600;
    margin-left: 4px;
  }
  .pub {
    white-space: nowrap;
  }
  .muted {
    color: var(--text-muted);
  }
  .bs {
    font-weight: 600;
  }
  .bs.untested {
    color: var(--warn-strong);
  }
  .bs.backedUp {
    color: var(--accent-text);
  }
  .bs.notBackedUp {
    color: var(--danger);
  }
  :global([data-theme='dark']) .bs.notBackedUp {
    color: var(--danger-text);
  }
  .bs.onDevice {
    color: var(--text-muted);
    font-weight: 400;
  }
  .panels {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 20px;
    align-items: start;
  }
  .ph {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 10px;
  }
  h2 {
    font-size: var(--fs-15);
    font-weight: 700;
  }
  .safe {
    font-size: var(--fs-sm);
    font-weight: 600;
    color: var(--accent-text);
  }
  .never {
    font-size: var(--fs-sm);
    font-weight: 600;
    color: var(--danger);
  }
  :global([data-theme='dark']) .never {
    color: var(--danger-text);
  }
  .small {
    font-size: var(--fs-13);
    color: var(--text-muted);
    line-height: 1.5;
  }
  .small.bad {
    color: var(--danger-text);
    font-weight: 600;
  }
  .tiny {
    margin-top: -6px;
    font-size: var(--fs-sm);
    color: var(--text-muted);
  }
  .grid3 {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 8px;
  }
  .grid3 :global(.btn) {
    height: 44px;
  }
  .links {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 18px;
    padding-top: 12px;
    border-top: 1px solid var(--border);
  }
  .link {
    min-height: 44px;
    padding: 0;
    border: 0;
    background: transparent;
    color: var(--accent-text);
    font-size: var(--fs-13);
    font-weight: 600;
    text-decoration: underline;
    cursor: pointer;
  }
  .link.warn {
    color: var(--warn-text);
  }
  .link.danger {
    color: var(--danger);
  }
  :global([data-theme='dark']) .link.danger {
    color: var(--danger-text);
  }
  @media (max-width: 1000px) {
    .panels {
      grid-template-columns: 1fr;
    }
    .page {
      padding: 28px 24px;
    }
  }
</style>
