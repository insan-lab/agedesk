<script lang="ts" module>
  import type { KeyClass as KC } from '../lib/mixing';
  export interface MeKey {
    public: string;
    label: string;
    cls: KC;
    kind: string;
  }
</script>

<script lang="ts">
  // Add members to a group. Keys that would mix post-quantum and classic
  // are disabled with the reason (D-008); unknown plugin keys are allowed
  // with a warning (D-033). "Me" entries add one of your own keys.
  import { api, call, type app } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import { canJoin, combine, type KeyClass } from '../lib/mixing';
  import type { AppError } from '../lib/errors';
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import Alert from '../components/Alert.svelte';
  import Badge from '../components/Badge.svelte';

  interface Props {
    open: boolean;
    group: app.GroupDTO | null;
    contacts: app.ContactDTO[];
    me: MeKey[];
    onclose: () => void;
    ondone: () => void;
  }
  let { open, group, contacts, me, onclose, ondone }: Props = $props();
  let picked = $state<string[]>([]);
  let busy = $state(false);
  let error = $state<AppError | null>(null);
  $effect(() => {
    if (open) {
      picked = [];
      error = null;
    }
  });

  type Item = { id: string; name: string; cls: KeyClass; me?: MeKey; kind: string };
  const items = $derived.by((): Item[] => {
    if (!group) return [];
    const inGroup = new Set(group.members);
    const contactKeys = new Set(contacts.map((c) => c.recipient.text));
    const list: Item[] = me
      .filter((m) => !contactKeys.has(m.public))
      .map((m) => ({ id: `me:${m.public}`, name: t('contacts.meName', { label: m.label }), cls: m.cls, me: m, kind: m.kind }));
    for (const c of contacts) {
      if (!inGroup.has(c.id)) list.push({ id: c.id, name: c.name, cls: c.recipient.class as KeyClass, kind: c.recipient.kind });
    }
    return list;
  });
  // The class of the group plus what's picked so far.
  const current = $derived.by(() => {
    let c = (group?.class ?? '') as KeyClass;
    for (const id of picked) {
      const it = items.find((x) => x.id === id);
      if (it) c = combine(c, it.cls);
    }
    return c;
  });

  function verdict(it: Item) {
    return picked.includes(it.id) ? 'ok' : canJoin(current, it.cls);
  }

  function toggle(id: string, on: boolean) {
    picked = on ? [...picked, id] : picked.filter((x) => x !== id);
  }

  async function save() {
    if (!group || !picked.length) return;
    busy = true;
    error = null;
    try {
      const ids: string[] = [];
      for (const id of picked) {
        const it = items.find((x) => x.id === id)!;
        if (it.me) ids.push((await call(api.Contacts.EnsureMe(it.me.public, it.name))).id);
        else ids.push(id);
      }
      await call(api.Contacts.UpdateGroup(group.id, group.name, [...group.members, ...ids]));
      ondone();
    } catch (e) {
      error = e as AppError;
    } finally {
      busy = false;
    }
  }
</script>

<Dialog {open} title={t('addMember.title', { name: group?.name ?? '' })} description={t('addMember.text')} {busy} {onclose}>
  {#if items.length === 0}
    <p class="empty">{t('addMember.none')}</p>
  {:else}
    <ul class="list">
      {#each items as it (it.id)}
        {@const v = verdict(it)}
        <li class:off={v === 'mixed'}>
          <label>
            <input type="checkbox" checked={picked.includes(it.id)} disabled={v === 'mixed'} onchange={(e) => toggle(it.id, e.currentTarget.checked)} />
            <span class="nm">{it.name}{#if it.me}<span class="you">{t('contacts.you')}</span>{/if}</span>
            <Badge kind={it.cls === 'pq' ? 'pq' : it.kind.startsWith('ssh') ? 'ssh' : it.cls === 'classic' ? 'classic' : 'plugin'} />
          </label>
          {#if v === 'mixed'}
            <span class="why">{current === 'pq' ? t('addMember.whyClassic') : t('addMember.whyPq')}</span>
          {:else if v === 'unknown' && picked.includes(it.id)}
            <span class="why warn">{t('addMember.unknownPlugin')}</span>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
  <p class="rule">{t('contacts.mixRule')}</p>
  {#if error}<Alert {error} />{/if}
  {#snippet footer()}
    <Button onclick={onclose} disabled={busy}>{t('dialog.cancel')}</Button>
    <Button variant="primary" loading={busy} disabled={!picked.length} onclick={save}>{picked.length ? t('addMember.submit', { count: picked.length }) : t('addMember.submitNone')}</Button>
  {/snippet}
</Dialog>

<style>
  .list {
    margin: 0;
    padding: 0;
    list-style: none;
    max-height: 360px;
    overflow: auto;
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
  }
  li {
    padding: 8px 14px;
    border-bottom: 1px solid var(--border);
  }
  li:last-child {
    border-bottom: 0;
  }
  label {
    display: flex;
    align-items: center;
    gap: 12px;
    min-height: 36px;
    cursor: pointer;
  }
  .off label {
    cursor: not-allowed;
    opacity: 0.6;
  }
  input {
    width: 18px;
    height: 18px;
    accent-color: var(--accent);
  }
  .nm {
    flex: 1;
    font-weight: 600;
  }
  .you {
    margin-left: 8px;
    font-size: var(--fs-sm);
    color: var(--accent-text);
  }
  .why {
    display: block;
    padding-left: 30px;
    font-size: var(--fs-sm);
    color: var(--text-muted);
  }
  .why.warn {
    color: var(--warn-text);
  }
  .rule,
  .empty {
    font-size: var(--fs-13);
    color: var(--text-muted);
    line-height: 1.5;
  }
</style>
