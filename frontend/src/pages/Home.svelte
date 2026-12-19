<script lang="ts">
  // Home (design/Main.dc.html, EmptyHome.dc.html), wired to real data:
  // recent activity from the vault, "Your protection" from keys/groups,
  // and the "Finish setting up" checklist (D-025) until it's done.
  import { onMount } from 'svelte';
  import { api, call, events, on, type app } from '../lib/api';
  import { t, lang } from '../lib/i18n.svelte';
  import { relativeTime, type When } from '../lib/format';
  import { navigate, session } from '../lib/session.svelte';
  import { dropTarget } from '../lib/drop';
  import { incoming } from '../lib/incoming.svelte';
  import { toast, toastError } from '../lib/toasts.svelte';
  import type { AppError } from '../lib/errors';
  import { needsBackupTest } from '../lib/keys';
  import Icon from '../components/Icon.svelte';
  import Badge, { type BadgeKind } from '../components/Badge.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import Button from '../components/Button.svelte';

  let history = $state<app.HistoryItem[]>([]);
  let keys = $state<app.KeyDTO[]>([]);
  let book = $state<app.AddressBook>({ contacts: [], groups: [] } as unknown as app.AddressBook);
  let loaded = $state(false);
  let now = $state(Date.now());

  async function load() {
    try {
      const [h, k, b] = await Promise.all([call(api.Vault.History()), call(api.Keys.List()), call(api.Contacts.List())]);
      history = h;
      keys = k;
      book = b;
    } catch (e) {
      toastError(e as AppError);
    } finally {
      loaded = true;
    }
  }

  onMount(() => {
    load();
    const iv = setInterval(() => (now = Date.now()), 30_000);
    // Paths from a drop or a launch with files: .age → Decrypt, the rest → Encrypt.
    const route = async () => {
      try {
        const paths = await call(api.System.TakeOpenPaths());
        const mode = await call(api.System.TakeOpenMode());
        if (!paths?.length) return;
        if (mode === 'encrypt' || mode === 'decrypt') {
          // Explorer / file-manager "Encrypt with AgeDesk" asked for this page (D-058).
          incoming.paths = paths;
          navigate(mode);
          return;
        }
        const target = dropTarget(await call(api.System.ClassifyPaths(paths)));
        if (!target) return;
        if (target.ignored) toast('info', 'home.dropIgnored', { count: target.ignored });
        incoming.paths = target.paths;
        navigate(target.route);
      } catch (e) {
        toastError(e as AppError);
      }
    };
    route();
    const off = on<string[]>(events.openPaths, route);
    return () => {
      clearInterval(iv);
      off();
    };
  });

  $effect(() => {
    // Reload when the vault state changes (e.g. after unlocking).
    void session.epoch;
    if (loaded) load();
  });

  const isNew = $derived(loaded && history.length === 0);
  const primary = $derived(keys.find((k) => k.badge.pq === 'yes') ?? keys[0]);
  const classicKey = $derived(keys.find((k) => k.type === 'x25519'));
  const team = $derived(
    [...book.groups].sort((a, b) => b.keys - a.keys || a.name.localeCompare(b.name))[0],
  );
  const setup = $derived(session.settings?.setup);
  const steps = $derived([
    { id: 'createKey', done: keys.length > 0, route: 'keys' as const, action: 'home.setup.doIt' },
    { id: primary && needsBackupTest(primary) ? 'backupTest' : 'backup', done: !!primary?.backedUp && !needsBackupTest(primary), route: 'keys' as const, action: 'home.setup.doIt' },
    { id: 'share', done: !!setup?.publicShared, route: 'keys' as const, action: 'home.setup.doIt' },
    { id: 'team', done: book.groups.length > 0, route: 'contacts' as const, action: 'home.import' },
  ]);
  const doneCount = $derived(steps.filter((s) => s.done).length);
  const showSetup = $derived(loaded && !setup?.dismissed && doneCount < steps.length);

  function when(ms: number): string {
    const w: When = relativeTime(ms, now, lang() === 'bn' ? 'bn-BD' : 'en-GB');
    switch (w.kind) {
      case 'justNow':
        return t('time.justNow');
      case 'minutesAgo':
        return t('time.minutesAgo', { count: w.count });
      case 'today':
        return t('time.today', { time: w.time });
      case 'yesterday':
        return t('time.yesterday');
      default:
        return w.date;
    }
  }

  function protectionBadge(p: string): BadgeKind {
    return p === 'pq' ? 'pq' : p === 'passphrase' ? 'passphrase' : p === 'classic' ? 'classic' : 'unknown';
  }

  function protectionLabel(p: string): string {
    const k = protectionBadge(p);
    return t(`home.protection.${k === 'unknown' ? 'unknown' : p}`);
  }

  async function dismissSetup() {
    try {
      const s = await call(api.Settings.DismissSetup());
      session.settings = s;
    } catch (e) {
      toastError(e as AppError);
    }
  }
</script>

<main id="main" class="page" tabindex="-1">
  <header class="hero">
    <h1>{isNew ? t('home.titleNew') : t('home.title')}</h1>
    <p>{t('home.subtitle')}</p>
  </header>

  <div class="actions">
    <a class="act" href="#/encrypt">
      <div class="tile accent"><Icon name="lock" size={22} stroke={2} /></div>
      <div class="act-text">
        <span class="act-title">{t('home.lock')}</span>
        {#if !isNew}<span class="act-sub">{t('home.lockText')}</span>{/if}
      </div>
    </a>
    <a class="act" href="#/decrypt">
      <div class="tile dark"><Icon name="unlock" size={22} stroke={2} /></div>
      <div class="act-text">
        <span class="act-title">{t('home.unlock')}</span>
        {#if !isNew}<span class="act-sub">{t('home.unlockText')}</span>{/if}
      </div>
    </a>
    <a class="act" href="#/inspect">
      <div class="tile light"><Icon name="search" size={22} stroke={2} /></div>
      <div class="act-text">
        <span class="act-title">{t('home.check')}</span>
        {#if !isNew}<span class="act-sub">{t('home.checkText')}</span>{/if}
      </div>
    </a>
  </div>

  {#if !isNew}
    <div class="drop drop-target" role="region" aria-label={t('home.dropLabel')}>
      <Icon name="upload" size={22} />
      <span>
        {#each t('home.drop', { age: '\u0000' }).split('\u0000') as part, i (i)}{#if i > 0}<strong>{t('home.dropAge')}</strong>{/if}{part}{/each}
      </span>
    </div>
  {/if}

  <div class="cols">
    <div class="col-main">
      {#if !loaded}
        <p class="muted">{t('app.loading')}</p>
      {:else if history.length === 0}
        <EmptyState
          headingId="recent-empty"
          title={t('home.emptyTitle')}
          text={session.vault.historyEnabled ? t('home.emptyText') : t('home.historyOff')}
        >
          {#snippet action()}
            <Button variant="primary" onclick={() => navigate('encrypt')}>{t('home.emptyAction')}</Button>
          {/snippet}
        </EmptyState>
      {:else}
        <section class="stack" aria-labelledby="recent-h">
          <h2 id="recent-h">{t('home.recent')}</h2>
          <div class="scroll">
            <table class="table">
              <thead>
                <tr>
                  <th scope="col" class="w44">{t('home.col.file')}</th>
                  <th scope="col" class="w18">{t('home.col.action')}</th>
                  <th scope="col" class="w20">{t('home.col.protection')}</th>
                  <th scope="col" class="w18">{t('home.col.when')}</th>
                </tr>
              </thead>
              <tbody>
                {#each history.slice(0, 8) as h, i (i)}
                  <tr>
                    <td class="file">{h.name || t('home.textMessage')}</td>
                    <td>{t(h.action === 'decrypt' ? 'home.action.decrypt' : 'home.action.encrypt')}</td>
                    <td><Badge kind={protectionBadge(h.protection)} label={protectionLabel(h.protection)} /></td>
                    <td class="muted">{when(h.timeMs)}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        </section>
      {/if}
    </div>

    <div class="col-side">
      {#if showSetup}
        <section class="stack" aria-labelledby="setup-h">
          <h2 id="setup-h">{t('home.setup', { done: doneCount, total: steps.length })}</h2>
          <ul class="list">
            {#each steps as s (s.id)}
              <li class="li">
                {#if s.done}
                  <span class="ok"><Icon name="check" stroke={2.4} /></span>
                  <span class="done-text">{t(`home.setup.${s.id}`)}</span>
                  <span class="visually-hidden">{t('home.setup.done')}</span>
                {:else}
                  <span class="todo" aria-hidden="true"></span>
                  <span class="grow">{t(`home.setup.${s.id}`)}</span>
                  <span class="visually-hidden">{t('home.setup.todo')}</span>
                  <a href="#/{s.route}" class="strong">{t(s.action)}</a>
                {/if}
              </li>
            {/each}
          </ul>
          {#if book.groups.length === 0}
            <p class="note">{t('home.setupNote')}</p>
          {/if}
          <button type="button" class="text-btn" onclick={dismissSetup}>{t('home.setup.dismiss')}</button>
        </section>
      {:else if loaded}
        <section class="stack" aria-labelledby="prot-h">
          <h2 id="prot-h">{t('home.protection')}</h2>
          <dl class="list">
            <div class="li between">
              <dt>{t('home.yourKey')}</dt>
              <dd class="strong">
                {#if primary}
                  {t(primary.badge.pq === 'yes' ? 'home.keyPq' : 'home.keyClassic', { label: primary.label })}
                {:else}
                  <a href="#/keys">{t('home.noKey')}</a>
                {/if}
              </dd>
            </div>
            <div class="li between">
              <dt>{t('home.backup')}</dt>
              <dd class="strong">
                {#if primary && needsBackupTest(primary)}
                  <a href="#/keys">{t('home.backupUntested')}</a>
                {:else if primary?.backedUp}
                  <span class="good">{t('home.backedUp')}</span>
                {:else}
                  <a href="#/keys">{t('home.backUpNow')}</a>
                {/if}
              </dd>
            </div>
            <div class="li between">
              <dt>{t('home.teamList')}</dt>
              <dd class="strong">
                {#if team}
                  {t('home.teamListValue', { name: team.name, count: team.keys })}
                {:else}
                  <a href="#/contacts">{t('home.import')}</a>
                {/if}
              </dd>
            </div>
            {#if classicKey && primary && primary.badge.pq === 'yes'}
              <div class="li between">
                <dt>{t('home.oldKey')}</dt>
                <dd class="strong"><a href="#/keys">{t('home.retire')}</a></dd>
              </div>
            {/if}
          </dl>
        </section>
      {/if}
    </div>
  </div>
</main>

<style>
  .page {
    flex: 1;
    min-width: 0;
    padding: 36px 44px;
    display: flex;
    flex-direction: column;
    gap: 28px;
  }
  .hero {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  h1 {
    font-size: var(--fs-hero);
    font-weight: 700;
    letter-spacing: -0.01em;
  }
  .hero p {
    font-size: var(--fs-15);
    color: var(--text-muted);
  }
  h2 {
    font-size: var(--fs-lg);
    font-weight: 700;
  }
  .actions {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 16px;
  }
  .act {
    display: flex;
    flex-direction: column;
    gap: 14px;
    padding: 22px;
    border-radius: var(--radius-xl);
    background: var(--surface);
    border: 1px solid var(--border);
    color: var(--text);
    text-decoration: none;
  }
  .act:hover {
    border-color: var(--accent);
    color: var(--text);
  }
  .tile {
    width: 44px;
    height: 44px;
    border-radius: var(--radius-md);
    display: flex;
    align-items: center;
    justify-content: center;
  }
  .tile.accent {
    background: var(--accent);
    color: #fff;
  }
  .tile.dark {
    background: var(--dark-tile);
    color: #fff;
  }
  .tile.light {
    background: var(--surface-muted);
    color: var(--text);
  }
  .act-text {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .act-title {
    font-size: var(--fs-xl);
    font-weight: 700;
  }
  .act-sub {
    font-size: var(--fs-13);
    color: var(--text-muted);
  }
  .drop {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 14px;
    height: 96px;
    border-radius: var(--radius-xl);
    border: 2px dashed var(--border-strong);
    background: var(--surface);
    color: var(--text-muted);
    font-size: var(--fs-15);
    text-align: center;
    padding: 0 16px;
  }
  .drop strong {
    color: var(--text);
  }
  :global(.wails-drop-target-active).drop {
    border-color: var(--accent);
    background: var(--accent-softer);
  }
  .cols {
    display: flex;
    flex-wrap: wrap;
    gap: 20px;
    align-items: flex-start;
  }
  .col-main {
    flex: 999 1 480px;
    min-width: 0;
  }
  .col-side {
    flex: 1 1 300px;
    min-width: 0;
  }
  .stack {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .scroll {
    overflow-x: auto;
  }
  .w44 {
    width: 44%;
  }
  .w18 {
    width: 18%;
  }
  .w20 {
    width: 20%;
  }
  .file {
    font-weight: 500;
    overflow-wrap: anywhere;
  }
  .muted {
    color: var(--text-muted);
  }
  .list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    border-radius: var(--radius-lg);
    background: var(--surface);
    border: 1px solid var(--border);
  }
  .li {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 14px 16px;
    border-bottom: 1px solid var(--border);
    font-size: var(--fs-md);
  }
  .li:last-child {
    border-bottom: 0;
  }
  .between {
    justify-content: space-between;
  }
  dt {
    color: var(--text-muted);
  }
  dd {
    margin: 0;
    text-align: right;
  }
  .strong {
    font-weight: 600;
  }
  .good {
    color: var(--accent-text);
  }
  .ok {
    color: var(--accent-text);
    display: inline-flex;
  }
  .todo {
    width: 18px;
    height: 18px;
    border-radius: 50%;
    border: 2px solid var(--border-strong);
    flex-shrink: 0;
  }
  .done-text {
    color: var(--text-muted);
    text-decoration: line-through;
  }
  .grow {
    flex-grow: 1;
  }
  .note {
    padding: 12px 14px;
    border-radius: var(--radius-md);
    background: var(--warn-bg);
    font-size: var(--fs-13);
    line-height: 1.5;
    color: var(--warn-strong);
  }
  .text-btn {
    align-self: flex-start;
    border: 0;
    background: transparent;
    color: var(--text-muted);
    font-size: var(--fs-13);
    text-decoration: underline;
    cursor: pointer;
    padding: 4px 0;
  }
  @media (max-width: 900px) {
    .page {
      padding: 28px 24px;
    }
    .actions {
      grid-template-columns: 1fr;
    }
  }
</style>
