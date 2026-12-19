<script lang="ts">
  // Decrypt → Files (Decrypt.dc.html): drop .age files, see what each one
  // needs (key, passphrase, packed folder), unlock them, then see for every
  // file what opened it and where it went. Output names come from Go
  // (PlanDecrypt); the job runs in Go and reports through lib/jobs.svelte.ts.
  // Previews are decrypted in memory and dropped on Hide, navigation and lock.
  import { onDestroy, onMount } from 'svelte';
  import { devParam } from '../../lib/dev';
  import { api, call, events, on, type app } from '../../lib/api';
  import { t } from '../../lib/i18n.svelte';
  import { advanced, navigate, session } from '../../lib/session.svelte';
  import { incoming, takeIncoming } from '../../lib/incoming.svelte';
  import { formatBytes } from '../../lib/format';
  import {
    baseName, decryptBlocker, dirName, hasPacked, needsKeys, needsPassphrase, previewKind, retryPaths,
  } from '../../lib/decrypt';
  import { job, running, startTracking, type JobMeta, type JobResult } from '../../lib/jobs.svelte';
  import { toastError } from '../../lib/toasts.svelte';
  import type { ErrorActionId } from '../../lib/errorActions';
  import type { AppError } from '../../lib/errors';
  import Icon from '../../components/Icon.svelte';
  import Button from '../../components/Button.svelte';
  import Checkbox from '../../components/Checkbox.svelte';
  import Alert from '../../components/Alert.svelte';
  import Badge from '../../components/Badge.svelte';
  import ErrorCard from '../../components/ErrorCard.svelte';
  import ConfirmDialog from '../../components/ConfirmDialog.svelte';
  import DlgPassphrase from '../../dialogs/DlgPassphrase.svelte';

  const uid = $props.id();

  let paths = $state<string[]>([]);
  let items = $state<app.DecryptItem[]>([]);
  let planning = $state(false);
  let planError = $state<AppError | null>(null);
  let nextTo = $state(true);
  let outDir = $state('');
  let extract = $state(true);
  let overwrite = $state(false);
  let starting = $state(false);
  let startError = $state<AppError | null>(null);
  let confirmOpen = $state(false);
  /** results so far, by input path (a retry replaces the failed ones) */
  let results = $state<Record<string, JobResult>>({});

  // The passphrase lives here until the files are done (OQ-62), never longer.
  let pass = '';
  /** paths: the files asking for a passphrase; run: the files to unlock afterwards */
  let ask = $state<{ purpose: 'unlock' | 'preview'; paths: string[]; run: string[] } | null>(null);
  let askError = $state<AppError | null>(null);

  type Shown = { name: string; kind: 'text' | 'image'; text?: string; dataUrl?: string; path: string };
  let shown = $state<Shown | null>(null);
  let previewing = $state('');
  let previewError = $state<AppError | null>(null);
  let myJob = '';

  const adv = $derived(advanced());
  const unlocked = $derived(session.vault.unlocked);
  const usable = $derived(items.filter((i) => !i.error));
  const busy = $derived(starting || running());
  const pending = $derived(usable.filter((i) => !results[i.path] || results[i.path].error));
  const done = $derived(Object.values(results).filter((r) => !r.error).length);
  const blocker = $derived(decryptBlocker({ rows: pending.length ? pending : items, unlocked, busy, planning }));
  const showLocked = $derived(needsKeys(pending) && !unlocked);
  const names = $derived((ask?.paths ?? []).map(baseName));

  // ---- adding files ----
  function addPaths(list: string[]) {
    const have = new Set(paths);
    const add = list.filter((p) => p && !have.has(p));
    if (add.length) paths = [...paths, ...add];
  }
  async function browse() {
    try {
      const dlg = { title: t('decrypt.browseTitle'), filters: [{ displayName: 'age', pattern: '*.age' }, { displayName: t('decrypt.allFiles'), pattern: '*' }] } as unknown as app.FileDialog;
      addPaths((await call(api.System.OpenFilesDialog(dlg))) ?? []);
    } catch (e) {
      toastError(e as AppError);
    }
  }
  async function chooseOut() {
    try {
      const p = await call(api.System.OpenDirDialog({ title: t('encrypt.outFolderTitle') } as app.FileDialog));
      if (p) outDir = p;
    } catch (e) {
      toastError(e as AppError);
    }
  }
  async function takePending() {
    try {
      addPaths(await call(api.System.TakeOpenPaths()));
    } catch (e) {
      toastError(e as AppError);
    }
  }
  function removePath(p: string) {
    paths = paths.filter((x) => x !== p);
    delete results[p];
    if (shown?.path === p) hide();
  }
  onMount(() => {
    addPaths(takeIncoming());
    takePending();
    // Screenshot presets (mock builds only): ?preview=text|image
    const pv = devParam('preview');
    if (pv) setTimeout(() => doPreview(paths[0]), 400);
    return on(events.openPaths, takePending);
  });

  // ---- plan: what each file needs, and the output names ----
  let pseq = 0;
  $effect(() => {
    const ps = [...paths];
    const dir = nextTo ? '' : outDir;
    const ex = extract;
    const ow = adv && overwrite;
    const n = ++pseq;
    if (ps.length === 0) {
      items = [];
      planError = null;
      return;
    }
    planning = true;
    call(api.Crypto.PlanDecrypt(ps, dir, ex, ow))
      .then((r) => {
        if (n !== pseq) return;
        items = r;
        planError = null;
      })
      .catch((e) => n === pseq && (planError = e as AppError))
      .finally(() => n === pseq && (planning = false));
  });

  // ---- unlocking ----
  function clicked() {
    if (blocker) return;
    if (adv && overwrite && pending.some((i) => i.replaces)) confirmOpen = true;
    else begin(pending.map((i) => i.path));
  }
  /** begin asks for the passphrase if a passphrase file is in the list, then starts. */
  function begin(list: string[]) {
    confirmOpen = false;
    startError = null;
    const need = items.filter((i) => list.includes(i.path) && i.passphrase);
    if (need.length && !pass) {
      askError = null;
      ask = { purpose: 'unlock', paths: need.map((i) => i.path), run: list };
      return;
    }
    start(list);
  }
  async function start(list: string[]) {
    starting = true;
    startError = null;
    const sel = items.filter((i) => list.includes(i.path) && !i.error);
    try {
      const id = await call(
        api.Crypto.StartDecrypt({ paths: sel.map((i) => i.path), passphrase: pass, outDir: nextTo ? '' : outDir, extract, overwrite: adv && overwrite } as app.DecryptRequest),
      );
      myJob = id;
      const meta: JobMeta = {
        kind: 'decrypt',
        subtitle: 'progress.decrypt.sub',
        params: {},
        deleteOriginal: false,
        items: sel.map((i) => ({ path: i.path, name: i.name, outName: i.outName })),
      };
      startTracking(id, meta);
    } catch (e) {
      const err = e as AppError;
      if (err.kind === 'passphrase-required') {
        ask = { purpose: 'unlock', paths: sel.filter((i) => i.passphrase).map((i) => i.path), run: list };
        askError = null;
      } else startError = err;
    } finally {
      starting = false;
    }
  }

  // The job ended: keep the results, ask again for a wrong passphrase.
  function finish(list: JobResult[]) {
    myJob = '';
    for (const r of list) results[r.input] = r;
    const again = retryPaths(list);
    pass = '';
    if (again.length) {
      askError = list.find((r) => r.error?.kind === 'wrong-passphrase')?.error ?? null;
      ask = { purpose: 'unlock', paths: again, run: again };
    }
  }
  $effect(() => {
    const d = job.done;
    if (myJob && d && d.id === myJob) finish(d.results);
  });
  $effect(() => {
    const e = job.error;
    if (!myJob || !e || e.id !== myJob) return;
    if (e.error?.kind === 'canceled') {
      myJob = '';
      pass = '';
    } else {
      finish(e.results);
      if (!e.results.length) startError = e.error;
    }
  });

  function submitPass(p: string) {
    if (!ask) return;
    pass = p;
    const a = ask;
    ask = null;
    if (a.purpose === 'preview') doPreview(a.paths[0]);
    else start(a.run);
  }
  function cancelPass() {
    ask = null;
    askError = null;
    pass = '';
  }

  function onAction(id: ErrorActionId) {
    if (id === 'unlock') {
      incoming.paths = [...paths];
      navigate('unlock');
    } else if (id === 'passphrase') begin(pending.map((i) => i.path));
    else if (id === 'retry') begin(pending.map((i) => i.path));
    else if (id === 'folder') {
      nextTo = false;
      chooseOut();
    }
  }

  // ---- "Keep as .tar instead": decrypt that one again without extracting ----
  async function keepTar(path: string) {
    extract = false;
    delete results[path];
    await Promise.resolve();
    begin([path]);
  }

  // ---- preview (in memory, OQ-18) ----
  async function doPreview(path: string) {
    if (!path || previewing) return;
    const it = items.find((i) => i.path === path);
    if (it?.passphrase && !pass) {
      askError = null;
      ask = { purpose: 'preview', paths: [path], run: [] };
      return;
    }
    previewing = path;
    previewError = null;
    shown = null;
    try {
      const p = await call(api.Crypto.Preview(path, pass));
      shown = { path, name: p.name, kind: p.kind as 'text' | 'image', text: p.text, dataUrl: p.dataUrl };
    } catch (e) {
      const err = e as AppError;
      if (err.kind === 'wrong-passphrase') {
        pass = '';
        askError = err;
        ask = { purpose: 'preview', paths: [path], run: [] };
      } else previewError = err;
    } finally {
      previewing = '';
    }
  }
  function hide() {
    shown = null;
    previewError = null;
  }
  // Gone when the vault locks, and when leaving this screen.
  $effect(() => {
    if (!unlocked) hide();
  });
  onDestroy(() => {
    shown = null;
    pass = '';
  });

  function reset() {
    paths = [];
    results = {};
    startError = null;
    hide();
    pass = '';
  }

  const itemOf = (p: string) => items.find((i) => i.path === p);
  const badgeOf = (c?: string) => (c === 'yes' ? 'pq' : c === 'no' ? 'classic' : c === 'passphrase' ? 'passphrase' : null);
</script>

<div class="stack">
  <section class="card" aria-labelledby="{uid}-files">
    <h2 id="{uid}-files">{t('decrypt.files')}</h2>
    <div class="drop drop-target" role="group" aria-label={t('decrypt.dropLabel')}>
      <Icon name="upload" size={22} />
      <span>
        {t('decrypt.drop')}
        <button type="button" class="browse" onclick={browse} aria-haspopup="dialog">{t('file.browse')}</button>
      </span>
    </div>

    {#if planError}<ErrorCard error={planError} compact />{/if}

    {#if items.length}
      <ul class="files" aria-label={t('decrypt.files')}>
        {#each items as it (it.path)}
          {@const r = results[it.path]}
          <li class="file" class:bad={!!it.error || !!r?.error} class:ok={r && !r.error}>
            <div class="top">
              <span class="ic"><Icon name={r && !r.error ? 'unlock' : 'lock'} size={20} /></span>
              <span class="meta">
                <strong>{it.name}</strong>
                {#if r && !r.error}
                  <span class="sub okline"><Icon name="check" size={14} stroke={2.6} /> {t('decrypt.unlocked', { size: formatBytes(r.bytes ?? 0) })}</span>
                {:else if !it.error}
                  <span class="sub">
                    {formatBytes(it.size)} →
                    {it.extract ? t('decrypt.asFolder', { name: it.outName }) : it.outName}
                    {#if it.passphrase} · {t('decrypt.needsPass')}{/if}
                  </span>
                  {#if it.renamed}<span class="sub">{t('encrypt.renamed')}</span>{/if}
                  {#if it.replaces}<span class="sub warn">{t('encrypt.replaces')}</span>{/if}
                {/if}
              </span>
              {#if !r}
                {#if !it.error && previewKind(it.name) !== 'none' && !it.extract}
                  <Button size="sm" onclick={() => doPreview(it.path)} loading={previewing === it.path}>{t('decrypt.preview')}</Button>
                {/if}
              {:else if r.kind === 'file' && previewKind(it.name) !== 'none'}
                <Button size="sm" onclick={() => doPreview(it.path)} loading={previewing === it.path}>{t('decrypt.preview')}</Button>
              {/if}
              {#if !busy}
                <button type="button" class="x" onclick={() => removePath(it.path)} aria-label={t('encrypt.removeFile', { name: it.name })}>
                  <Icon name="close" size={16} stroke={2.2} />
                </button>
              {/if}
            </div>

            {#if it.error}
              <ErrorCard error={it.error} path={it.path} compact onaction={onAction} />
            {:else if r?.error}
              <ErrorCard error={r.error} path={it.path} compact onaction={onAction} />
            {:else if r}
              <dl class="facts">
                <div>
                  <dt>{t('decrypt.openedWith')}</dt>
                  <dd>
                    {r.openedWith || t('decrypt.yourPass')}
                    {#if badgeOf(r.openedClass)}<Badge kind={badgeOf(r.openedClass)!} />{/if}
                  </dd>
                </div>
                <div>
                  <dt>{t('decrypt.inside')}</dt>
                  <dd>{r.kind === 'folder' ? t('decrypt.insideFolder', { count: r.files ?? 0 }) : t('decrypt.insideFile')}</dd>
                </div>
                <div>
                  <dt>{t('decrypt.savedTo')}</dt>
                  <dd class="mono">{r.kind === 'folder' ? r.output : dirName(r.output ?? '') || '.'}</dd>
                </div>
              </dl>
              {#if r.kind === 'folder'}
                <p class="note">{t('decrypt.noTemp')}</p>
                {#if r.skipped}<Alert tone="warn">{t('decrypt.skipped', { count: r.skipped })}</Alert>{/if}
                <div><Button size="sm" onclick={() => keepTar(it.path)}>{t('decrypt.keepTar')}</Button></div>
              {/if}
            {/if}
          </li>
        {/each}
      </ul>
    {/if}

    {#if shown || previewError}
      <div class="preview" role="region" aria-label={t('decrypt.previewTitle')}>
        <div class="phead">
          <strong>{shown ? t('decrypt.previewOf', { name: shown.name }) : t('decrypt.previewTitle')}</strong>
          <Button size="sm" onclick={hide}>{t('decrypt.hide')}</Button>
        </div>
        {#if shown?.kind === 'image'}
          <img class="pimg" src={shown.dataUrl} alt={t('decrypt.previewImageAlt', { name: shown.name })} />
        {:else if shown}
          <pre class="ptext">{shown.text}</pre>
        {:else if previewError?.kind === 'too-large'}
          <Alert tone="info">{t('decrypt.tooLarge')}</Alert>
        {:else if previewError}
          <ErrorCard error={previewError} compact />
        {/if}
        <p class="note">{t('decrypt.previewNote')}</p>
      </div>
    {/if}

    {#if items.length}
      <div class="opts">
        {#if hasPacked(usable)}
          <Checkbox bind:checked={extract}>{t('decrypt.extract')} <span class="muted">{t('decrypt.extractNote')}</span></Checkbox>
        {/if}
        <Checkbox bind:checked={nextTo}>{t('decrypt.nextTo')}</Checkbox>
        {#if !nextTo}
          <div class="outrow">
            <span class="muted outp">{outDir || t('encrypt.noOutFolder')}</span>
            <Button size="sm" onclick={chooseOut} aria-haspopup="dialog">{t('encrypt.chooseFolder')}</Button>
          </div>
        {/if}
        {#if adv}
          <Checkbox bind:checked={overwrite}>{t('encrypt.overwrite')}</Checkbox>
        {/if}
        <p class="hint">{t('decrypt.permsNote')}</p>
      </div>
    {/if}
  </section>

  {#if showLocked}
    <Alert tone="warn" title={t('decrypt.locked.title')}>
      {t('decrypt.locked.text')}
      <div class="alertact"><Button size="sm" variant="primary" onclick={() => onAction('unlock')}>{t('errcard.action.unlock')}</Button></div>
    </Alert>
  {/if}
  {#if startError}<ErrorCard error={startError} onaction={onAction} />{/if}
</div>

<div class="bar" role="region" aria-label={t('decrypt.summary')}>
  <div class="sum">
    {#if done && !pending.length}
      <span>{t('decrypt.allDone', { count: done })}</span>
    {:else}
      <span>{t('decrypt.items', { count: pending.length })}{needsPassphrase(pending) ? ` · ${t('decrypt.needsPass')}` : ''}</span>
    {/if}
  </div>
  {#if done && !pending.length}
    <Button variant="primary" size="lg" onclick={reset}>{t('decrypt.more')}</Button>
  {:else}
    <Button variant="primary" size="lg" disabled={!!blocker} loading={starting} onclick={clicked}>
      {blocker && blocker !== 'decrypt.reason.busy' ? t(blocker) : t('decrypt.unlock', { count: pending.length })}
    </Button>
  {/if}
</div>

{#if running() && !job.open && job.meta?.kind === 'decrypt'}
  <div class="bg" role="status">
    <span>{t('decrypt.bgRunning', { name: job.progress?.name ?? '' })}</span>
    <Button size="sm" onclick={() => (job.open = true)}>{t('encrypt.bgShow')}</Button>
  </div>
{/if}

<DlgPassphrase open={!!ask} {names} error={askError} busy={starting} onsubmit={submitPass} oncancel={cancelPass} />

<ConfirmDialog
  open={confirmOpen}
  title={t('encrypt.confirm.title')}
  confirmLabel={t('encrypt.confirm.go')}
  onconfirm={() => begin(pending.map((i) => i.path))}
  onclose={() => (confirmOpen = false)}
>
  <p class="cp">{t('decrypt.confirmReplace', { count: pending.filter((i) => i.replaces).length })}</p>
</ConfirmDialog>

<style>
  .stack {
    display: flex;
    flex-direction: column;
    gap: 16px;
  }
  .card {
    padding: 22px;
    display: flex;
    flex-direction: column;
    gap: 16px;
  }
  h2 {
    font-size: var(--fs-lg);
    font-weight: 700;
  }
  .drop {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 12px;
    min-height: 78px;
    padding: 12px;
    border-radius: var(--radius-lg);
    border: 2px dashed var(--border-strong);
    color: var(--text-muted);
    font-size: var(--fs-md);
    text-align: center;
  }
  :global(.wails-drop-target-active).drop {
    border-color: var(--accent);
    background: var(--accent-softer);
  }
  .browse {
    border: 0;
    background: transparent;
    padding: 4px 2px;
    font: inherit;
    font-weight: 700;
    color: var(--accent-text);
    text-decoration: underline;
    cursor: pointer;
  }
  .files {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .file {
    display: flex;
    flex-direction: column;
    gap: 12px;
    padding: 12px;
    border-radius: var(--radius-md);
    background: var(--surface-muted);
  }
  .file.bad {
    background: var(--danger-bg);
  }
  .file.ok {
    background: var(--accent-softer);
  }
  .top {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .ic {
    display: inline-flex;
    padding: 8px;
    border-radius: var(--radius);
    background: var(--accent-soft);
    color: var(--accent-text);
  }
  .meta {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
    font-size: var(--fs-md);
  }
  .meta strong {
    overflow-wrap: anywhere;
  }
  .sub {
    font-size: var(--fs-13);
    color: var(--text-muted);
    overflow-wrap: anywhere;
  }
  .sub.warn {
    color: var(--warn-text);
    font-weight: 600;
  }
  .okline {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    color: var(--accent-text);
    font-weight: 600;
  }
  .x {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 36px;
    height: 36px;
    border: 0;
    border-radius: var(--radius);
    background: transparent;
    color: var(--text-muted);
    cursor: pointer;
  }
  .x:hover {
    background: rgba(0, 0, 0, 0.07);
  }
  .facts {
    margin: 0;
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(190px, 1fr));
    gap: 10px 18px;
  }
  .facts div {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }
  dt {
    font-size: var(--fs-sm);
    color: var(--text-muted);
  }
  dd {
    margin: 0;
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
    font-size: var(--fs-md);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  dd.mono {
    font-family: var(--font-mono);
    font-size: var(--fs-13);
    font-weight: 500;
  }
  .note {
    font-size: var(--fs-13);
    color: var(--text-muted);
    line-height: 1.5;
  }
  .preview {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 14px;
    border-radius: var(--radius-md);
    border: 1px solid var(--border);
    background: var(--surface-2);
  }
  .phead {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }
  .ptext {
    margin: 0;
    max-height: 320px;
    overflow: auto;
    padding: 12px;
    border-radius: var(--radius);
    background: var(--surface);
    border: 1px solid var(--border);
    font-family: var(--font-mono);
    font-size: var(--fs-13);
    line-height: 1.55;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .pimg {
    max-width: 100%;
    max-height: 360px;
    align-self: flex-start;
    border-radius: var(--radius);
    border: 1px solid var(--border);
  }
  .opts {
    border-top: 1px solid var(--border);
    padding-top: 6px;
    display: flex;
    flex-direction: column;
  }
  .muted {
    color: var(--text-muted);
  }
  .hint {
    font-size: var(--fs-13);
    color: var(--text-muted);
    line-height: 1.5;
    margin: 4px 0 6px;
  }
  .outrow {
    display: flex;
    align-items: center;
    gap: 10px;
    padding-bottom: 8px;
  }
  .outp {
    flex: 1;
    min-width: 0;
    overflow-wrap: anywhere;
    font-size: var(--fs-13);
  }
  .alertact {
    margin-top: 8px;
  }
  .bar {
    margin-top: 16px;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 14px;
    padding: 18px 20px;
    border-radius: var(--radius-xl);
    background: var(--side-bg);
    color: #e6e8ec;
    font-size: var(--fs-md);
  }
  .bar :global(.btn:disabled) {
    background: var(--side-border);
    color: #d5dae2;
    opacity: 1;
  }
  .sum {
    display: flex;
    align-items: center;
    gap: 14px;
  }
  .bg {
    margin-top: 12px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 12px 16px;
    border-radius: var(--radius-md);
    background: var(--accent-softer);
    border: 1px solid var(--accent-soft);
    font-size: var(--fs-md);
  }
  .cp {
    font-size: var(--fs-md);
    line-height: 1.5;
    color: var(--text-2);
  }
</style>
