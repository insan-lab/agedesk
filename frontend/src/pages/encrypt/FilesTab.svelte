<script lang="ts">
  // Encrypt → Files & folders (Encrypt.dc.html, AdvEncrypt.dc.html): what to
  // lock, who can open it, a summary bar whose button says why it's disabled.
  // Output names come from Go (Plan); the job runs in Go and reports through
  // lib/jobs.svelte.ts (progress dialog, toasts).
  import { onMount } from 'svelte';
  import { devParam } from '../../lib/dev';
  import { api, call, events, on, type app } from '../../lib/api';
  import { t } from '../../lib/i18n.svelte';
  import { advanced, session } from '../../lib/session.svelte';
  import { takeIncoming } from '../../lib/incoming.svelte';
  import { formatBytes } from '../../lib/format';
  import { ageCommand, shellFor } from '../../lib/command';
  import { safeFileName } from '../../lib/keys';
  import {
    deleteOriginalAllowed, emptySel, lockBlocker, toRequestSel, totals, type Book, type Sel,
  } from '../../lib/encrypt';
  import type { KeyClass } from '../../lib/mixing';
  import { job, running, startTracking, type JobMeta } from '../../lib/jobs.svelte';
  import { toast, toastError } from '../../lib/toasts.svelte';
  import type { AppError } from '../../lib/errors';
  import Tabs from '../../components/Tabs.svelte';
  import Icon from '../../components/Icon.svelte';
  import Button from '../../components/Button.svelte';
  import Checkbox from '../../components/Checkbox.svelte';
  import Alert from '../../components/Alert.svelte';
  import Badge from '../../components/Badge.svelte';
  import ConfirmDialog from '../../components/ConfirmDialog.svelte';
  import WhoCanOpen from '../../components/WhoCanOpen.svelte';
  import DlgTrustPlugin from '../../dialogs/DlgTrustPlugin.svelte';

  interface Props {
    book: Book;
    meClass: KeyClass;
    hasMe: boolean;
    onbook: () => void;
  }
  let { book, meClass, hasMe, onbook }: Props = $props();
  const uid = $props.id();

  let paths = $state<string[]>([]);
  let items = $state<app.PlanItem[]>([]);
  let planError = $state<AppError | null>(null);
  let armor = $state(session.settings?.armorFiles ?? false);
  let nextTo = $state(true);
  let outDir = $state('');
  let deleteOriginal = $state(false);
  let pack = $state<'tar' | 'zip'>('tar');
  let overwrite = $state(false);
  let mode = $state<'people' | 'pass'>('people');
  // svelte-ignore state_referenced_locally
  let sel = $state<Sel>(emptySel(hasMe));
  let passphrase = $state('');
  let passOk = $state(false);
  let workFactor = $state(0);
  let classicAccepted = $state(false);
  let check = $state<app.RecipientsCheck | null>(null);
  let checking = $state(false);
  let starting = $state(false);
  let startError = $state<AppError | null>(null);
  let confirmOpen = $state(false);
  let trust = $state<app.PluginDTO[]>([]);
  let myJob = '';
  let finishedOK = false;

  const adv = $derived(advanced());
  const usable = $derived(items.filter((i) => !i.error));
  const tot = $derived(totals(usable));
  const canDelete = $derived(deleteOriginalAllowed(mode, sel.me));
  const chipCount = $derived(sel.contacts.length + sel.groups.length + sel.keys.length + (sel.me ? 1 : 0));
  const busy = $derived(starting || running());
  const blocker = $derived(
    lockBlocker({
      items: usable.length, mode, chips: chipCount, checkError: check?.error?.kind ?? '', checking, passphrase, passOk,
      advanced: adv, needsClassicConfirm: !!check?.needsClassicConfirm, classicAccepted, busy,
    }),
  );
  const cls = $derived<'pq' | 'classic' | 'pass' | 'other' | 'none'>(
    mode === 'pass' ? (passphrase ? 'pass' : 'none') : check?.error ? 'none' : check?.class === 'pq' ? 'pq' : check?.class === 'classic' ? 'classic' : check?.keys ? 'other' : 'none',
  );

  // ---- adding things ----
  function addPaths(list: string[]) {
    const have = new Set(paths);
    const add = list.filter((p) => p && !have.has(p));
    if (add.length) paths = [...paths, ...add];
  }
  async function browse(dir: boolean) {
    try {
      const dlg = { title: t(dir ? 'encrypt.browseFolderTitle' : 'encrypt.browseTitle') } as app.FileDialog;
      if (dir) {
        const p = await call(api.System.OpenDirDialog(dlg));
        if (p) addPaths([p]);
      } else {
        addPaths((await call(api.System.OpenFilesDialog(dlg))) ?? []);
      }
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
  onMount(() => {
    // Screenshot presets (mock builds only): ?pick=IT team,Nadia &mode=pass &delete=1
    const pick = devParam('pick');
    if (pick) {
      const names = pick.split(',');
      sel = {
        ...sel,
        groups: book.groups.filter((g) => names.includes(g.name)).map((g) => g.id),
        contacts: book.contacts.filter((c) => names.includes(c.name)).map((c) => c.id),
      };
    }
    if (devParam('mode') === 'pass') mode = 'pass';
    if (devParam('delete')) deleteOriginal = true;
    addPaths(takeIncoming());
    takePending();
    return on(events.openPaths, takePending);
  });

  // ---- plan: output names come from Go ----
  let pseq = 0;
  $effect(() => {
    const ps = [...paths];
    const dir = nextTo ? '' : outDir;
    const f = adv ? pack : 'tar';
    const ow = adv && overwrite;
    const n = ++pseq;
    if (ps.length === 0) {
      items = [];
      planError = null;
      return;
    }
    call(api.Crypto.Plan(ps, dir, f, ow))
      .then((r) => {
        if (n !== pseq) return;
        items = r;
        planError = null;
      })
      .catch((e) => n === pseq && (planError = e as AppError));
  });
  $effect(() => {
    if (!canDelete) deleteOriginal = false;
  });
  function removePath(p: string) {
    paths = paths.filter((x) => x !== p);
  }

  // ---- start ----
  const subtitle = $derived<{ key: string; params: Record<string, string | number> }>(
    mode === 'pass'
      ? { key: 'progress.sub.pass', params: {} }
      : { key: cls === 'pq' ? 'progress.sub.pq' : cls === 'classic' ? 'progress.sub.classic' : 'progress.sub.other', params: { count: check?.keys ?? 0 } },
  );

  function request(): app.EncryptRequest {
    return {
      paths: usable.map((i) => i.path),
      recipients: toRequestSel(mode === 'people' ? sel : emptySel()),
      passphrase: mode === 'pass' ? passphrase : '',
      workFactor: mode === 'pass' && adv ? workFactor : 0,
      armor,
      outDir: nextTo ? '' : outDir,
      pack: adv ? pack : 'tar',
      overwrite: adv && overwrite,
      deleteOriginal: deleteOriginal && canDelete,
      acceptClassic: classicAccepted,
    } as app.EncryptRequest;
  }
  const needsConfirm = $derived((deleteOriginal && canDelete) || (adv && overwrite && usable.some((i) => i.replaces)));

  function lockClicked() {
    if (blocker) return;
    if (needsConfirm) confirmOpen = true;
    else start();
  }
  async function start() {
    confirmOpen = false;
    starting = true;
    startError = null;
    const req = request();
    try {
      const id = await call(api.Crypto.StartEncrypt(req));
      myJob = id;
      finishedOK = false;
      const meta: JobMeta = {
        subtitle: subtitle.key,
        params: subtitle.params,
        deleteOriginal: req.deleteOriginal,
        items: usable.map((i) => ({ path: i.path, name: i.name, outName: i.outName })),
      };
      startTracking(id, meta);
    } catch (e) {
      const err = e as AppError;
      if (err.kind === 'plugin-not-trusted' || err.kind === 'plugin-changed') {
        const res = await call(api.Plugins.List()).catch(() => [] as app.PluginDTO[]);
        trust = res.filter((p) => p.name === err.params?.plugin);
        if (trust.length === 0) startError = err;
      } else startError = err;
    } finally {
      starting = false;
    }
  }

  // After the job: drop the files that were locked, forget the passphrase.
  $effect(() => {
    if (myJob && job.done?.id === myJob) {
      finishedOK = true;
      const failed = new Set(job.done.results.filter((r) => r.error).map((r) => r.input));
      paths = paths.filter((p) => failed.has(p));
    }
  });
  $effect(() => {
    if (myJob && finishedOK && job.id === '') {
      myJob = '';
      finishedOK = false;
      passphrase = '';
      deleteOriginal = false;
    }
  });

  // ---- display ----
  const algo = $derived(cls === 'pq' ? t('encrypt.algo.pq') : cls === 'classic' ? t('encrypt.algo.classic') : cls === 'pass' ? t('encrypt.algo.pass') : '');
  const cmdItem = $derived(usable[0]);
  const command = $derived.by(() => {
    if (!cmdItem || !adv) return null;
    const keys = [
      ...sel.keys,
      ...sel.contacts.map((id) => book.contacts.find((c) => c.id === id)?.recipient.text ?? ''),
    ].filter(Boolean);
    const files = sel.groups.flatMap((g) => book.groups.find((x) => x.id === g) ? [`${safeFileName(book.groups.find((x) => x.id === g)!.name)}-recipients.txt`] : []);
    const base = { shell: shellFor(session.info?.os ?? 'linux'), keys, files, passphrase: mode === 'pass', armor, input: cmdItem.name, output: cmdItem.outName, isDir: cmdItem.isDir };
    return { shown: ageCommand({ ...base, short: true }).text, full: ageCommand(base) };
  });
  async function copyCommand() {
    if (!command) return;
    try {
      await call(api.Clipboard.CopyPublic(command.full.text));
      toast('success', command.full.usesFile ? 'encrypt.cmd.copiedFile' : 'encrypt.cmd.copied');
    } catch (e) {
      toastError(e as AppError);
    }
  }
</script>

<div class="grid">
  <section class="card what" aria-labelledby="{uid}-what">
    <h2 id="{uid}-what"><span class="n">1</span> {t('encrypt.what')}</h2>
    <div class="drop drop-target" role="group" aria-label={t('encrypt.dropLabel')}>
      <Icon name="upload" size={22} />
      <span>
        {t('encrypt.drop')}
        <button type="button" class="browse" onclick={() => browse(false)} aria-haspopup="dialog">{t('file.browse')}</button>
        <span class="or">·</span>
        <button type="button" class="browse" onclick={() => browse(true)} aria-haspopup="dialog">{t('encrypt.browseFolder')}</button>
      </span>
    </div>

    {#if planError}<Alert error={planError} />{/if}

    {#if items.length}
      <ul class="files" aria-label={t('encrypt.files')}>
        {#each items as it (it.path)}
          <li class="file" class:bad={!!it.error}>
            <span class="ic"><Icon name={it.isDir ? 'folder' : 'file'} size={20} /></span>
            <span class="meta">
              <strong>{it.isDir ? `${it.name}/` : it.name}</strong>
              {#if it.error}
                <span class="sub err">{t(it.error.message)} {t(it.error.next)}</span>
              {:else if it.isDir}
                <span class="sub">{t('encrypt.folderInfo', { count: it.files ?? 0, size: formatBytes(it.size), out: it.outName })}</span>
              {:else}
                <span class="sub">{formatBytes(it.size)} → {it.outName}</span>
              {/if}
              {#if it.renamed}<span class="sub">{t('encrypt.renamed')}</span>{/if}
              {#if it.replaces}<span class="sub warn">{t('encrypt.replaces')}</span>{/if}
            </span>
            <button type="button" class="x" onclick={() => removePath(it.path)} aria-label={t('encrypt.removeFile', { name: it.name })}>
              <Icon name="close" size={16} stroke={2.2} />
            </button>
          </li>
        {/each}
      </ul>
    {/if}

    <div class="opts">
      <Checkbox bind:checked={armor}>{t('encrypt.armor')} <span class="muted">{t('encrypt.armorFor')}</span></Checkbox>
      <Checkbox bind:checked={nextTo}>{t('encrypt.nextTo')}</Checkbox>
      {#if !nextTo}
        <div class="outrow">
          <span class="muted outp">{outDir || t('encrypt.noOutFolder')}</span>
          <Button size="sm" onclick={chooseOut} aria-haspopup="dialog">{t('encrypt.chooseFolder')}</Button>
        </div>
      {/if}
      <Checkbox bind:checked={deleteOriginal} disabled={!canDelete}>{t('encrypt.delete')}</Checkbox>
      {#if deleteOriginal}
        <p class="hint">{t('encrypt.deleteHint')}</p>
      {:else if !canDelete}
        <p class="hint">{t(mode === 'pass' ? 'encrypt.deleteNeedsPeople' : 'encrypt.deleteNeedsMe')}</p>
      {/if}
    </div>
  </section>

  <section class="card who" aria-labelledby="{uid}-who">
    <div class="wh">
      <h2 id="{uid}-who"><span class="n">2</span> {t('encrypt.who')}</h2>
      <div class="seg">
        <Tabs
          idBase="encmode"
          label={t('encrypt.who')}
          value={mode}
          tabs={[
            { id: 'people', label: t('encrypt.people') },
            { id: 'pass', label: t('encrypt.passphrase') },
          ]}
          onchange={(id) => (mode = id as 'people' | 'pass')}
        />
      </div>
    </div>
    <div id="encmode-panel" role="tabpanel" aria-labelledby="encmode-tab-{mode}">
      <WhoCanOpen
        {mode}
        bind:sel
        {book}
        {meClass}
        bind:passphrase
        bind:passOk
        bind:workFactor
        bind:classicAccepted
        bind:check
        bind:checking
        advanced={adv}
        noun="files"
      />
    </div>
  </section>

  {#if adv}
    <section class="card advopts" aria-labelledby="{uid}-adv">
      <h2 id="{uid}-adv">{t('encrypt.advTitle')}</h2>
      <div class="advgrid">
        <label class="row"><span>{t('encrypt.packAs')}</span>
          <select class="field-input" bind:value={pack}>
            <option value="tar">tar</option>
            <option value="zip">zip</option>
          </select>
        </label>
        <label class="row"><span>{t('encrypt.outName')}</span><input class="field-input mono" readonly value="[name].age" /></label>
        <Checkbox bind:checked={overwrite}>{t('encrypt.overwrite')}</Checkbox>
        <p class="hint">{t('encrypt.pqPolicy', { policy: t(`encrypt.policy.${session.settings?.pqPolicy ?? 'allow-insecure'}`) })}</p>
      </div>
    </section>
    {#if command}
      <section class="card cmd" aria-labelledby="{uid}-cmd">
        <h2 id="{uid}-cmd">{t('encrypt.cmd.title')}</h2>
        <textarea class="code" readonly rows={Math.min(10, command.shown.split('\n').length + 1)} aria-label={t('encrypt.cmd.title')} value={command.shown}></textarea>
        <Button variant="primary" onclick={copyCommand}>{t('encrypt.cmd.copy')}</Button>
        <p class="hint">{command.full.usesFile ? t('encrypt.cmd.long') : t('encrypt.cmd.note')}{sel.groups.length ? ` ${t('encrypt.cmd.groups')}` : ''}</p>
      </section>
    {/if}
  {/if}
</div>

{#if startError}<Alert error={startError} live />{/if}

{#if running() && !job.open}
  <div class="bg" role="status">
    <span>{t('encrypt.bgRunning', { name: job.progress?.name ?? '' })}</span>
    <Button size="sm" onclick={() => (job.open = true)}>{t('encrypt.bgShow')}</Button>
  </div>
{/if}

<div class="bar" role="region" aria-label={t('encrypt.summary')}>
  <div class="sum">
    {#if cls === 'pq'}<Badge kind="pq" />{:else if cls === 'classic'}<Badge kind="classic" />{:else if cls === 'pass'}<Badge kind="passphrase" />{/if}
    <span>{t('encrypt.items', { count: tot.count })} · {formatBytes(tot.bytes)}{algo ? ` · ${algo}` : ''}</span>
  </div>
  <Button variant="primary" size="lg" disabled={!!blocker} loading={starting} onclick={lockClicked}>
    {blocker && blocker !== 'encrypt.reason.busy' ? t(blocker) : t('encrypt.lock', { count: tot.count })}
  </Button>
</div>

<ConfirmDialog
  open={confirmOpen}
  title={t('encrypt.confirm.title')}
  confirmLabel={t('encrypt.confirm.go')}
  onconfirm={start}
  onclose={() => (confirmOpen = false)}
>
  {#if deleteOriginal && canDelete}<p class="cp">{t('encrypt.confirm.delete', { count: tot.count })}</p>{/if}
  {#if adv && overwrite && usable.some((i) => i.replaces)}<p class="cp">{t('encrypt.confirm.replace', { count: usable.filter((i) => i.replaces).length })}</p>{/if}
</ConfirmDialog>

<DlgTrustPlugin
  open={trust.length > 0}
  plugins={trust}
  onclose={(ok) => {
    trust = [];
    onbook();
    if (ok) start();
  }}
/>

<style>
  .grid {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    gap: 20px;
    align-items: start;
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
  .n {
    color: var(--accent-text);
  }
  .wh {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }
  .seg {
    min-width: 210px;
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
  .or {
    margin: 0 4px;
  }
  .files {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .file {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 12px;
    border-radius: var(--radius-md);
    background: var(--surface-muted);
  }
  .file.bad {
    background: var(--danger-bg);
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
  .sub.err {
    color: var(--danger-text);
  }
  .sub.warn {
    color: var(--warn-text);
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
    margin: 0 0 6px;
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
  .advopts,
  .cmd {
    grid-column: span 1;
  }
  .advgrid {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    font-size: var(--fs-md);
  }
  .row .field-input {
    width: 200px;
  }
  .cmd {
    background: var(--side-bg);
    border-color: var(--side-border);
    color: #fff;
  }
  .cmd h2 {
    color: #fff;
  }
  .cmd .hint {
    color: #aeb5c1;
  }
  .code {
    margin: 0;
    padding: 14px;
    max-height: 260px;
    overflow: auto;
    border-radius: var(--radius-md);
    background: #0c0f14;
    color: #c8cfdb;
    font-family: var(--font-mono);
    font-size: var(--fs-sm);
    line-height: 1.6;
    white-space: pre;
    border: 0;
    width: 100%;
    resize: none;
  }
  .bar {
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
  @media (max-width: 980px) {
    .grid {
      grid-template-columns: 1fr;
    }
  }
</style>
