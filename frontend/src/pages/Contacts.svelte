<script lang="ts">
  // Contacts & groups (Contacts.dc.html). Works while the vault is locked
  // (public keys only). Counts are keys, not people (D-026). Group class
  // chips follow the mixing rule (mixed groups can't exist, E-29). "Me"
  // rows are your own keys (include myself).
  import { onMount, untrack } from 'svelte';
  import { api, call, type app } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import { formatDate } from '../lib/format';
  import { saveFile } from '../lib/files';
  import { safeFileName } from '../lib/keys';
  import type { KeyClass } from '../lib/mixing';
  import { advanced, session } from '../lib/session.svelte';
  import { devParam } from '../lib/dev';
  import { toast, toastError } from '../lib/toasts.svelte';
  import type { AppError } from '../lib/errors';
  import Button from '../components/Button.svelte';
  import Badge from '../components/Badge.svelte';
  import KeyText from '../components/KeyText.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import ConfirmDialog from '../components/ConfirmDialog.svelte';
  import DlgAddContact from '../dialogs/DlgAddContact.svelte';
  import DlgImportRecipients from '../dialogs/DlgImportRecipients.svelte';
  import DlgAddMember, { type MeKey } from '../dialogs/DlgAddMember.svelte';
  import DlgText from '../dialogs/DlgText.svelte';

  type Dlg = '' | 'add' | 'import' | 'member' | 'newGroup' | 'renameGroup' | 'deleteGroup' | 'renameContact' | 'deleteContact';
  let book = $state<app.AddressBook>({ contacts: [], groups: [] } as unknown as app.AddressBook);
  let me = $state<MeKey[]>([]);
  let loaded = $state(false);
  let sel = $state('all');
  // The biggest group is shown first (Contacts.dc.html opens the team list).
  let picked = false;
  let dialog = $state<Dlg>('');
  let target = $state<app.ContactDTO | null>(null);
  let busy = $state(false);
  let error = $state<AppError | null>(null);

  async function load() {
    try {
      book = await call(api.Contacts.List());
      const mine = await call(api.Contacts.Me()).catch(() => [] as app.RecipientDTO[]);
      let labels = new Map<string, string>();
      if (session.vault.unlocked) {
        const ks = await call(api.Keys.List()).catch(() => [] as app.KeyDTO[]);
        labels = new Map(ks.map((k) => [k.public, k.label]));
      }
      me = mine.map((r) => ({ public: r.text, label: labels.get(r.text) ?? t('contacts.myKey'), cls: r.class as KeyClass, kind: r.kind }));
      if (!picked && book.groups.length) sel = [...book.groups].sort((a, b) => b.keys - a.keys)[0].id;
      picked = true;
      if (sel !== 'all' && !book.groups.some((g) => g.id === sel)) sel = 'all';
    } catch (e) {
      toastError(e as AppError);
    } finally {
      loaded = true;
    }
  }

  onMount(() => {
    load().then(() => {
      const g = devParam('group');
      if (g) sel = book.groups.find((x) => x.name === g)?.id ?? sel;
      const o = devParam('open') as Dlg | null;
      if (o) dialog = o;
    });
  });
  $effect(() => {
    void session.epoch;
    if (untrack(() => loaded)) load();
  });

  const group = $derived(book.groups.find((g) => g.id === sel) ?? null);
  const rows = $derived(group ? book.contacts.filter((c) => group.members.includes(c.id)) : book.contacts);
  const meRows = $derived(sel === 'all' ? me.filter((m) => !book.contacts.some((c) => c.recipient.text === m.public)) : []);
  const allCount = $derived(book.contacts.length);

  function badgeKind(r: app.RecipientDTO) {
    if (r.pq) return r.kind.includes('tag') ? 'hardware-pq' : 'pq';
    if (r.kind.startsWith('ssh')) return 'ssh';
    if (r.kind === 'tag') return 'hardware-classic';
    if (r.class === 'classic' && r.kind === 'plugin') return 'hardware-classic';
    if (r.class === 'unknown-plugin') return 'plugin';
    return 'x25519';
  }
  function badgeLabel(r: app.RecipientDTO): string | undefined {
    if (r.kind === 'ssh-ed25519') return 'SSH ed25519';
    if (r.kind === 'ssh-rsa') return 'SSH RSA';
    return undefined;
  }

  function close() {
    dialog = '';
    error = null;
    load();
  }

  async function exportGroup() {
    if (!group) return;
    try {
      const p = await saveFile(t('contacts.exportTitle'), `${safeFileName(group.name)}-recipients.txt`, [{ displayName: 'Text', pattern: '*.txt' }]);
      if (!p) return;
      await call(api.Contacts.ExportGroup(group.id, p, false));
      toast('success', 'contacts.exported', { path: p });
    } catch (e) {
      toastError(e as AppError);
    }
  }
  async function copySops() {
    if (!group) return;
    try {
      const list = await call(api.Contacts.GroupCommaList(group.id));
      await call(api.Clipboard.CopyPublic(list));
      toast('success', 'contacts.sopsCopied');
    } catch (e) {
      toastError(e as AppError);
    }
  }
  async function removeFromGroup(c: app.ContactDTO) {
    if (!group) return;
    try {
      await call(api.Contacts.UpdateGroup(group.id, group.name, group.members.filter((m) => m !== c.id)));
      toast('success', 'contacts.removedFromGroup', { name: c.name, group: group.name });
      load();
    } catch (e) {
      toastError(e as AppError);
    }
  }
  async function run(f: () => Promise<unknown>, msg: string, params?: Record<string, string>) {
    busy = true;
    error = null;
    try {
      await f();
      toast('success', msg, params);
      close();
    } catch (e) {
      error = e as AppError;
    } finally {
      busy = false;
    }
  }
</script>

<main id="main" class="page" tabindex="-1">
  <header class="head">
    <div class="titles">
      <h1>{t('page.contacts.title')}</h1>
      <p>{t('contacts.subtitle')}</p>
    </div>
    <div class="acts">
      <Button onclick={() => (dialog = 'import')} aria-haspopup="dialog">{t('contacts.import')}</Button>
      <Button variant="primary" onclick={() => (dialog = 'add')} aria-haspopup="dialog">{t('contacts.add')}</Button>
    </div>
  </header>

  {#if loaded && book.contacts.length === 0 && me.length === 0}
    <EmptyState icon="contacts" headingId="c-empty" title={t('contacts.emptyTitle')} text={t('contacts.emptyText')}>
      {#snippet action()}
        <div class="row">
          <Button onclick={() => (dialog = 'import')}>{t('contacts.import')}</Button>
          <Button variant="primary" onclick={() => (dialog = 'add')}>{t('contacts.add')}</Button>
        </div>
      {/snippet}
    </EmptyState>
  {:else}
    <div class="cols">
      <nav class="groups card" aria-labelledby="g-h">
        <h2 id="g-h" class="gh">{t('contacts.groups')}</h2>
        <ul>
          {#each book.groups as g (g.id)}
            <li>
              <button type="button" class="gbtn" class:on={sel === g.id} aria-current={sel === g.id ? 'true' : undefined} onclick={() => (sel = g.id)}>
                <span class="gname">{g.name}</span>
                {#if g.class === 'classic'}<span class="chip warn">{t('contacts.classicChip')}</span>{/if}
                <span class="count" aria-label={t('contacts.keyCount', { count: g.keys })}>{g.keys}</span>
              </button>
            </li>
          {/each}
          <li>
            <button type="button" class="gbtn" class:on={sel === 'all'} aria-current={sel === 'all' ? 'true' : undefined} onclick={() => (sel = 'all')}>
              <span class="gname">{t('contacts.all')}</span>
              <span class="count" aria-label={t('contacts.keyCount', { count: allCount })}>{allCount}</span>
            </button>
          </li>
        </ul>
        <button type="button" class="newg" onclick={() => (dialog = 'newGroup')} aria-haspopup="dialog">{t('contacts.newGroup')}</button>
      </nav>

      <section class="main" aria-labelledby="sel-h">
        <div class="ghead">
          <div class="gtitle">
            <h2 id="sel-h">{group ? group.name : t('contacts.all')}</h2>
            {#if group?.class === 'pq'}<span class="chip good">{t('contacts.allPq')}</span>{/if}
            {#if group?.class === 'classic'}<span class="chip warn">{t('contacts.allClassic')}</span>{/if}
            {#if group?.class === 'unknown-plugin'}<span class="chip">{t('contacts.pluginGroup')}</span>{/if}
          </div>
          {#if group}
            <div class="acts">
              <Button size="sm" onclick={exportGroup} disabled={!group.keys} aria-haspopup="dialog">{t('contacts.export')}</Button>
              {#if advanced()}<Button size="sm" onclick={copySops} disabled={!group.keys}>{t('contacts.copySops')}</Button>{/if}
              <Button size="sm" onclick={() => (dialog = 'member')} aria-haspopup="dialog">{t('contacts.addMember')}</Button>
              <Button size="sm" variant="ghost" onclick={() => (dialog = 'renameGroup')} aria-haspopup="dialog">{t('contacts.renameGroup')}</Button>
              <Button size="sm" variant="ghost" onclick={() => (dialog = 'deleteGroup')} aria-haspopup="dialog">{t('contacts.deleteGroup')}</Button>
            </div>
          {/if}
        </div>

        {#if rows.length === 0 && meRows.length === 0}
          <p class="empty">{group ? t('contacts.groupEmpty') : t('contacts.noContacts')}</p>
        {:else}
          <div class="scroll">
            <table class="table">
              <thead>
                <tr>
                  <th scope="col">{t('contacts.col.name')}</th>
                  <th scope="col">{t('contacts.col.type')}</th>
                  <th scope="col">{t('contacts.col.public')}</th>
                  <th scope="col">{t('contacts.col.added')}</th>
                  <th scope="col" class="w-act"><span class="visually-hidden">{t('contacts.col.actions')}</span></th>
                </tr>
              </thead>
              <tbody>
                {#each meRows as m (m.public)}
                  <tr>
                    <th scope="row">{t('contacts.meName', { label: m.label })} <span class="you">{t('contacts.you')}</span></th>
                    <td><Badge kind={badgeKind({ pq: m.cls === 'pq', kind: m.kind, class: m.cls } as app.RecipientDTO)} label={badgeLabel({ kind: m.kind } as app.RecipientDTO)} /></td>
                    <td class="pub"><KeyText value={m.public} head={11} tail={4} compact /></td>
                    <td class="muted">—</td>
                    <td></td>
                  </tr>
                {/each}
                {#each rows as c (c.id)}
                  <tr>
                    <th scope="row">{c.name}{#if c.mine}<span class="you">{t('contacts.you')}</span>{/if}</th>
                    <td><Badge kind={badgeKind(c.recipient)} label={badgeLabel(c.recipient)} /></td>
                    <td class="pub"><KeyText value={c.recipient.text} head={c.recipient.text.startsWith('ssh-') ? 18 : 11} tail={4} compact /></td>
                    <td class="muted">{formatDate(c.addedMs)}</td>
                    <td class="rowacts">
                      <button type="button" class="mini" aria-label={t('contacts.renameAria', { name: c.name })} onclick={() => ((target = c), (dialog = 'renameContact'))}>{t('contacts.rename')}</button>
                      {#if group}
                        <button type="button" class="mini" aria-label={t('contacts.removeAria', { name: c.name, group: group.name })} onclick={() => removeFromGroup(c)}>{t('contacts.remove')}</button>
                      {:else}
                        <button type="button" class="mini danger" aria-label={t('contacts.deleteAria', { name: c.name })} onclick={() => ((target = c), (dialog = 'deleteContact'))}>{t('contacts.delete')}</button>
                      {/if}
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
        <p class="foot">
          {t('contacts.footer', { count: rows.length + meRows.length })}
          {t('contacts.mixRule')}
        </p>
      </section>
    </div>
  {/if}
</main>

<DlgAddContact open={dialog === 'add'} groups={book.groups} initialGroup={group?.id ?? ''} onclose={close} onadded={(c) => toast('success', 'addContact.done', { name: c.name })} />
<DlgImportRecipients open={dialog === 'import'} onclose={close} ondone={() => load()} />
<DlgAddMember open={dialog === 'member'} {group} contacts={book.contacts} {me} onclose={close} ondone={() => (toast('success', 'addMember.done'), close())} />
<DlgText
  open={dialog === 'newGroup'}
  title={t('contacts.newGroupTitle')}
  label={t('contacts.groupName')}
  value=""
  hint={t('contacts.newGroupHint')}
  submitLabel={t('contacts.createGroup')}
  onclose={close}
  onsubmit={async (v) => {
    const g = await call(api.Contacts.AddGroup(v, []));
    sel = g.id;
    close();
  }}
/>
<DlgText
  open={dialog === 'renameGroup'}
  title={t('contacts.renameGroupTitle')}
  label={t('contacts.groupName')}
  value={group?.name ?? ''}
  submitLabel={t('adv.renameSubmit')}
  onclose={close}
  onsubmit={async (v) => {
    if (group) await call(api.Contacts.UpdateGroup(group.id, v, group.members));
    close();
  }}
/>
<DlgText
  open={dialog === 'renameContact'}
  title={t('contacts.renameTitle')}
  label={t('addContact.name')}
  value={target?.name ?? ''}
  submitLabel={t('adv.renameSubmit')}
  onclose={close}
  onsubmit={async (v) => {
    if (target) await call(api.Contacts.Update(target.id, v, target.note ?? ''));
    close();
  }}
/>
<ConfirmDialog
  open={dialog === 'deleteGroup'}
  title={t('contacts.deleteGroupTitle', { name: group?.name ?? '' })}
  description={t('contacts.deleteGroupText')}
  confirmLabel={t('contacts.deleteGroup')}
  {busy}
  {error}
  onclose={close}
  onconfirm={() => run(() => call(api.Contacts.RemoveGroup(group!.id)), 'contacts.groupDeleted', { name: group?.name ?? '' })}
/>
<ConfirmDialog
  open={dialog === 'deleteContact'}
  title={t('contacts.deleteTitle', { name: target?.name ?? '' })}
  description={t('contacts.deleteText')}
  confirmLabel={t('contacts.delete')}
  {busy}
  {error}
  onclose={close}
  onconfirm={() => run(() => call(api.Contacts.Remove(target!.id)), 'contacts.deleted', { name: target?.name ?? '' })}
/>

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
  .acts,
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
  }
  .cols {
    display: flex;
    gap: 20px;
    align-items: flex-start;
  }
  .groups {
    flex: 0 0 210px;
    padding: 18px 10px 10px;
    gap: 6px;
  }
  .gh {
    padding: 0 10px 6px;
    font-size: var(--fs-sm);
    font-weight: 600;
    color: var(--text-muted);
    text-transform: uppercase;
    letter-spacing: 0.04em;
  }
  .groups ul {
    margin: 0;
    padding: 0;
    list-style: none;
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .gbtn {
    width: 100%;
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 44px;
    padding: 0 12px;
    border: 0;
    border-radius: var(--radius-md);
    background: transparent;
    color: var(--text);
    font-size: var(--fs-md);
    text-align: left;
    cursor: pointer;
  }
  .gbtn:hover {
    background: var(--surface-2);
  }
  .gbtn.on {
    background: var(--accent-soft);
    color: var(--accent-text);
    font-weight: 600;
  }
  .gname {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .count {
    font-weight: 600;
  }
  .newg {
    margin-top: 6px;
    min-height: 44px;
    border-radius: var(--radius-md);
    border: 1px dashed var(--border-strong);
    background: transparent;
    color: var(--text-muted);
    font-size: var(--fs-md);
    font-weight: 600;
    text-align: left;
    padding: 0 12px;
    cursor: pointer;
  }
  .newg:hover {
    border-color: var(--accent);
    color: var(--text);
  }
  .main {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
  .ghead {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    align-items: center;
    gap: 10px;
  }
  .gtitle {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .gtitle h2 {
    font-size: var(--fs-xl);
    font-weight: 700;
  }
  .chip {
    padding: 2px 8px;
    border-radius: var(--radius-pill);
    background: var(--neutral-bg);
    color: var(--neutral-text);
    font-size: var(--fs-sm);
    font-weight: 600;
    white-space: nowrap;
  }
  .chip.good {
    background: var(--accent-soft);
    color: var(--accent-text);
  }
  .chip.warn {
    background: var(--warn-bg);
    color: var(--warn-text);
    font-size: var(--fs-xs);
  }
  .scroll {
    overflow-x: auto;
  }
  .w-act {
    width: 1%;
  }
  th[scope='row'] {
    font-weight: 600;
    min-width: 130px;
  }
  .table th,
  .table td {
    padding-left: 14px;
    padding-right: 10px;
  }
  .you {
    margin-left: 8px;
    font-size: var(--fs-sm);
    font-weight: 600;
    color: var(--accent-text);
  }
  .pub {
    white-space: nowrap;
  }
  .muted {
    color: var(--text-muted);
    white-space: nowrap;
  }
  .rowacts {
    white-space: nowrap;
  }
  .mini {
    min-height: 32px;
    padding: 0 4px;
    border: 0;
    background: transparent;
    color: var(--text-muted);
    font-size: var(--fs-sm);
    font-weight: 600;
    text-decoration: underline;
    cursor: pointer;
  }
  .mini:hover {
    color: var(--text);
  }
  .mini.danger {
    color: var(--danger);
  }
  :global([data-theme='dark']) .mini.danger {
    color: var(--danger-text);
  }
  .empty,
  .foot {
    font-size: var(--fs-13);
    color: var(--text-muted);
    line-height: 1.5;
  }
  @media (max-width: 1000px) {
    .cols {
      flex-direction: column;
      align-items: stretch;
    }
    .groups {
      flex-basis: auto;
    }
    .page {
      padding: 28px 24px;
    }
  }
</style>
