<script lang="ts">
  // Advanced tools (AdvTools.dc.html): power features that map to plain age
  // commands. In scope now: check a recipients file, build a recipients file
  // from a group, switch a file between armored and binary text, and the
  // header JSON (in Inspect). The rest is shown as "coming later" (OQ-32).
  import { onMount } from 'svelte';
  import { api, call, type app } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import { navigate } from '../lib/session.svelte';
  import { openFile, saveFile } from '../lib/files';
  import { baseName } from '../lib/decrypt';
  import { safeFileName } from '../lib/keys';
  import { toast, toastError } from '../lib/toasts.svelte';
  import type { AppError } from '../lib/errors';
  import Button from '../components/Button.svelte';
  import Badge from '../components/Badge.svelte';
  import Alert from '../components/Alert.svelte';
  import ErrorCard from '../components/ErrorCard.svelte';
  import KeyText from '../components/KeyText.svelte';

  const uid = $props.id();

  // ---- check a recipients file ----
  let recFile = $state('');
  let rec = $state<app.RecipientsReport | null>(null);
  let recError = $state<AppError | null>(null);
  let recBusy = $state(false);
  async function checkRecipients() {
    try {
      const p = await openFile(t('tools.rec.pick'), [{ displayName: 'Text', pattern: '*.txt' }, { displayName: t('decrypt.allFiles'), pattern: '*' }]);
      if (!p) return;
      recFile = p;
      recBusy = true;
      recError = null;
      rec = await call(api.Crypto.CheckRecipientsFile(p));
    } catch (e) {
      rec = null;
      recError = e as AppError;
    } finally {
      recBusy = false;
    }
  }

  // ---- build a recipients file from a group ----
  let groups = $state<app.GroupDTO[]>([]);
  let groupId = $state('');
  onMount(async () => {
    try {
      groups = (await call(api.Contacts.List())).groups ?? [];
      groupId = groups[0]?.id ?? '';
    } catch (e) {
      toastError(e as AppError);
    }
  });
  async function buildFile() {
    const g = groups.find((x) => x.id === groupId);
    if (!g) return;
    try {
      const p = await saveFile(t('tools.build.saveTitle'), `${safeFileName(g.name)}-recipients.txt`, [{ displayName: 'Text', pattern: '*.txt' }]);
      if (!p) return;
      await call(api.Contacts.ExportGroup(g.id, p, false));
      toast('success', 'tools.build.saved', { name: baseName(p) });
    } catch (e) {
      toastError(e as AppError);
    }
  }

  // ---- armored <-> binary ----
  let convMsg = $state('');
  let convError = $state<AppError | null>(null);
  async function convert() {
    convMsg = '';
    convError = null;
    try {
      const p = await openFile(t('tools.conv.pick'), [{ displayName: 'age', pattern: '*.age' }, { displayName: t('decrypt.allFiles'), pattern: '*' }]);
      if (!p) return;
      const [plan] = await call(api.Crypto.PlanDecrypt([p], '', false, false));
      if (plan?.error) throw plan.error;
      const base = baseName(p).replace(/\.age$/i, '');
      const out = await saveFile(t('tools.conv.saveTitle'), `${base} (${plan.armor ? 'binary' : 'armored'}).age`, [{ displayName: 'age', pattern: '*.age' }]);
      if (!out) return;
      const armored = await call(api.Crypto.ConvertArmor(p, out, false));
      convMsg = t(armored ? 'tools.conv.toArmored' : 'tools.conv.toBinary', { name: baseName(out) });
    } catch (e) {
      convError = e as AppError;
    }
  }

  const later = ['relock', 'folder', 'github', 'protect'] as const;
</script>

<main id="main" class="page" tabindex="-1">
  <header class="titles">
    <h1>{t('tools.title')}</h1>
    <p>{t('tools.subtitle')}</p>
  </header>

  <div class="grid">
    <section class="card" aria-labelledby="{uid}-rec">
      <h2 id="{uid}-rec">{t('tools.rec.title')}</h2>
      <p class="text">{t('tools.rec.text')}</p>
      <div><Button onclick={checkRecipients} loading={recBusy} aria-haspopup="dialog">{t('tools.rec.choose')}</Button></div>
      {#if recError}<ErrorCard error={recError} compact />{/if}
      {#if rec}
        <div class="res" role="region" aria-label={t('tools.rec.result')}>
          <p class="sum">
            <strong>{baseName(recFile)}</strong>:
            {t('tools.rec.keys', { count: rec.keys })}
            {#if rec.class === 'pq'}<Badge kind="pq" />{:else if rec.class === 'classic'}<Badge kind="classic" />{/if}
          </p>
          {#if rec.error}<ErrorCard error={rec.error} compact />{/if}
          <ul class="lines">
            {#each rec.lines as l (`${l.line}-${l.text ?? ''}`)}
              <li class:bad={!!l.error}>
                <span class="ln">{t('tools.rec.line', { line: l.line })}</span>
                {#if l.error}
                  <span>{t(l.error.message)}</span>
                {:else}
                  <span class="k"><KeyText value={l.text ?? ''} compact /></span>
                  {#if l.label}<span class="muted">{l.label}</span>{/if}
                {/if}
              </li>
            {/each}
          </ul>
        </div>
      {/if}
    </section>

    <section class="card" aria-labelledby="{uid}-build">
      <h2 id="{uid}-build">{t('tools.build.title')}</h2>
      <p class="text">{t('tools.build.text')}</p>
      {#if groups.length}
        <label class="sel"><span>{t('tools.build.group')}</span>
          <select class="field-input" bind:value={groupId}>
            {#each groups as g (g.id)}<option value={g.id}>{g.name}</option>{/each}
          </select>
        </label>
        <div><Button onclick={buildFile} aria-haspopup="dialog">{t('tools.build.go')}</Button></div>
      {:else}
        <Alert tone="info">{t('tools.build.none')}</Alert>
        <div><Button onclick={() => navigate('contacts')}>{t('tools.build.contacts')}</Button></div>
      {/if}
    </section>

    <section class="card" aria-labelledby="{uid}-conv">
      <h2 id="{uid}-conv">{t('tools.conv.title')}</h2>
      <p class="text">{t('tools.conv.text')}</p>
      <div><Button onclick={convert} aria-haspopup="dialog">{t('tools.conv.go')}</Button></div>
      {#if convMsg}<Alert tone="success" icon live>{convMsg}</Alert>{/if}
      {#if convError}<ErrorCard error={convError} compact />{/if}
    </section>

    <section class="card" aria-labelledby="{uid}-json">
      <h2 id="{uid}-json">{t('tools.json.title')}</h2>
      <p class="text">{t('tools.json.text')}</p>
      <div><Button onclick={() => navigate('inspect')}>{t('tools.json.go')}</Button></div>
    </section>

    {#each later as id (id)}
      <section class="card soon" aria-labelledby="{uid}-{id}">
        <div class="sh">
          <h2 id="{uid}-{id}">{t(`tools.${id}.title`)}</h2>
          <span class="tag">{t('tools.later')}</span>
        </div>
        <p class="text">{t(`tools.${id}.text`)}</p>
        <div><Button disabled>{t(`tools.${id}.go`)}</Button></div>
      </section>
    {/each}

    <section class="card" aria-labelledby="{uid}-plug">
      <h2 id="{uid}-plug">{t('tools.plugins.title')}</h2>
      <p class="text">{t('tools.plugins.text')}</p>
      <div><Button onclick={() => navigate('settings')}>{t('tools.plugins.go')}</Button></div>
    </section>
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
  .grid {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 18px;
    align-items: start;
  }
  .card {
    padding: 22px;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .soon {
    opacity: 0.7;
  }
  .sh {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
  }
  .tag {
    font-size: var(--fs-sm);
    font-weight: 600;
    padding: 2px 10px;
    border-radius: var(--radius-pill);
    background: var(--surface-muted);
    color: var(--text-muted);
    white-space: nowrap;
  }
  h2 {
    font-size: var(--fs-lg);
    font-weight: 700;
  }
  .text {
    font-size: var(--fs-md);
    line-height: 1.5;
    color: var(--text-2);
  }
  .muted {
    color: var(--text-muted);
    font-size: var(--fs-13);
  }
  .sel {
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-size: var(--fs-md);
    font-weight: 600;
  }
  .res {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .sum {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    font-size: var(--fs-md);
  }
  .lines {
    list-style: none;
    margin: 0;
    padding: 0;
    max-height: 260px;
    overflow: auto;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .lines li {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    align-items: baseline;
    padding: 8px 10px;
    border-radius: var(--radius);
    background: var(--surface-muted);
    font-size: var(--fs-13);
  }
  .lines li.bad {
    background: var(--danger-bg);
    color: var(--danger-text);
  }
  .ln {
    font-weight: 700;
    min-width: 54px;
  }
  .k {
    font-family: var(--font-mono);
    min-width: 0;
    overflow-wrap: anywhere;
  }
  @media (max-width: 980px) {
    .page {
      padding: 28px 24px;
    }
    .grid {
      grid-template-columns: 1fr;
    }
  }
</style>
