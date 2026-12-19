<script lang="ts">
  // Inspect ("Check a file", design/Inspect.dc.html): reads only the header.
  // Nothing is decrypted and the contents aren't checked (OQ-17), so there is
  // no green "OK". With the vault unlocked it says which of my keys can open
  // the file; SSH and hardware tags give a "probably" (OQ-06).
  import { onMount, untrack } from 'svelte';
  import { api, call, events, on, type app } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import { advanced, navigate, session } from '../lib/session.svelte';
  import { incoming, takeIncoming } from '../lib/incoming.svelte';
  import { openFile } from '../lib/files';
  import { formatBytes } from '../lib/format';
  import { baseName } from '../lib/decrypt';
  import { CLASSIC_STANZA_BYTES, PQ_STANZA_BYTES, anonymous, barSegments, hasClassic, hasPQ } from '../lib/inspect';
  import { toast, toastError } from '../lib/toasts.svelte';
  import type { AppError } from '../lib/errors';
  import Button from '../components/Button.svelte';
  import Badge from '../components/Badge.svelte';
  import Icon from '../components/Icon.svelte';
  import Alert from '../components/Alert.svelte';
  import ErrorCard from '../components/ErrorCard.svelte';

  const uid = $props.id();
  let path = $state('');
  let report = $state<app.InspectResult | null>(null);
  let error = $state<AppError | null>(null);
  let loading = $state(false);
  let showJSON = $state(false);

  async function load(p: string) {
    path = p;
    report = null;
    error = null;
    loading = true;
    try {
      report = await call(api.Crypto.Inspect(p));
    } catch (e) {
      error = e as AppError;
    } finally {
      loading = false;
    }
  }
  async function browse() {
    try {
      const p = await openFile(t('inspect.browseTitle'), [{ displayName: 'age', pattern: '*.age' }, { displayName: t('decrypt.allFiles'), pattern: '*' }]);
      if (p) load(p);
    } catch (e) {
      toastError(e as AppError);
    }
  }
  async function takePending() {
    try {
      const p = takeIncoming()[0] ?? (await call(api.System.TakeOpenPaths()))[0];
      if (p) load(p);
    } catch (e) {
      toastError(e as AppError);
    }
  }
  onMount(() => {
    takePending();
    return on(events.openPaths, takePending);
  });
  // The vault locking or unlocking changes who can be named.
  $effect(() => {
    void session.epoch;
    untrack(() => path && report && load(path));
  });

  function tryUnlock() {
    incoming.paths = [path];
    navigate('decrypt');
  }
  async function copyJSON() {
    if (!report) return;
    try {
      await call(api.Clipboard.CopyPublic(report.json));
      toast('success', 'inspect.jsonCopied');
    } catch (e) {
      toastError(e as AppError);
    }
  }

  const types = $derived(report?.types ?? []);
  const pqKind = $derived(report ? (report.postquantum === 'yes' ? 'pq' : report.postquantum === 'no' ? 'classic' : null) : null);
  const segs = $derived(report ? barSegments(report.sizes) : []);
  const typeName = (ty: string) => {
    const k = `inspect.type.${ty}`;
    return t(k) !== k ? t(k) : ty;
  };
  const pqText = $derived(
    !report ? '' : report.passphrase ? t('inspect.pq.pass') : hasPQ(types) && hasClassic(types) ? t('inspect.pq.mixed') : report.postquantum === 'yes' ? t('inspect.pq.yes') : report.postquantum === 'no' ? t('inspect.pq.no') : t('inspect.pq.unknown'),
  );
  const pqCount = $derived(types.filter((x) => x.postquantum === 'yes').reduce((a, x) => a + x.count, 0));
  const matches = $derived(report?.matches ?? []);
  const sizeOf = (id: string) => segs.find((s) => s.id === id)?.bytes ?? 0;
</script>

<main id="main" class="page" tabindex="-1">
  <header class="head">
    <div class="titles">
      <h1>{t('inspect.title')}</h1>
      <p>{t('inspect.subtitle')}</p>
    </div>
  </header>

  {#if !path}
    <div class="drop drop-target" role="group" aria-label={t('inspect.dropLabel')}>
      <Icon name="upload" size={22} />
      <span>
        {t('inspect.drop')}
        <button type="button" class="browse" onclick={browse} aria-haspopup="dialog">{t('file.browse')}</button>
      </span>
    </div>
    <p class="note">{t('inspect.headerOnly')}</p>
  {:else}
    <section class="card top" aria-labelledby="{uid}-file">
      <span class="ic"><Icon name="file" size={22} /></span>
      <div class="fmeta">
        <h2 id="{uid}-file">{baseName(path)}</h2>
        {#if report}<span class="sub">{formatBytes(report.size)} · {report.dir}</span>{/if}
      </div>
      {#if report}
        {#if pqKind}<Badge kind={pqKind} label={pqKind === 'pq' ? t('inspect.quantumSafe') : t('inspect.notQuantum')} />{/if}
      {/if}
      <Button onclick={browse} aria-haspopup="dialog">{t('inspect.another')}</Button>
    </section>

    {#if loading}
      <p class="muted" role="status">{t('app.loading')}</p>
    {:else if error}
      <ErrorCard {error} {path} />
    {:else if report}
      <div class="cols">
        <section class="card" aria-labelledby="{uid}-facts">
          <h2 id="{uid}-facts" class="visually-hidden">{t('inspect.facts')}</h2>
          <dl class="facts">
            <div><dt>{t('inspect.format')}</dt><dd class="mono">{report.version}</dd></div>
            <div><dt>{t('inspect.encoding')}</dt><dd>{report.armor ? t('inspect.armored') : t('inspect.binary')}</dd></div>
            <div><dt>{t('inspect.lockedFor')}</dt><dd>{report.passphrase ? t('inspect.aPassphrase') : t('inspect.recipients', { count: report.recipients })}</dd></div>
            <div>
              <dt>{t('inspect.recipientType')}</dt>
              <dd class="types">
                {#each types as ty (ty.type)}
                  <span class="type"><span class="mono">{typeName(ty.type)}</span> <span class="x">× {ty.count}</span>{#if ty.algorithm} <span class="muted">({ty.algorithm})</span>{/if}</span>
                {/each}
              </dd>
            </div>
            <div><dt>{t('inspect.pq')}</dt><dd>{pqText}</dd></div>
            <div>
              <dt>{t('inspect.passphrase')}</dt>
              <dd>
                {#if report.passphrase}
                  {t('inspect.passYes', { factor: report.workFactor ?? 0 })}
                  {#if report.workFactorTooHigh}<span class="warn">{t('inspect.passTooHigh')}</span>{/if}
                {:else}{t('inspect.no')}{/if}
              </dd>
            </div>
            <div>
              <dt>{t('inspect.who')}</dt>
              <dd class="who">
                {#if matches.length}
                  {#each matches as m (m.index)}
                    <span>{m.confidence === 'probably' ? t('inspect.probably', { name: m.label }) : t('inspect.canOpen', { name: m.label })}</span>
                  {/each}
                {:else if anonymous(types)}
                  {t('inspect.hidden')}
                {:else}
                  {t('inspect.linked')}
                {/if}
                {#if !report.checked}
                  <span class="muted">{t('inspect.lockedVault')}</span>
                {:else if !matches.length && !report.passphrase}
                  <span class="muted">{t('inspect.noMatch')}</span>
                {/if}
              </dd>
            </div>
          </dl>
        </section>

        <section class="card" aria-labelledby="{uid}-size">
          <h2 id="{uid}-size">{t('inspect.size')}</h2>
          <div class="bar" role="img" aria-label={t('inspect.barLabel')}>
            {#each segs as s (s.id)}
              <span class="seg {s.id}" style:width="{s.pct}%"></span>
            {/each}
          </div>
          <ul class="legend">
            <li><span class="dot data"></span><span>{t('inspect.legend.data')}</span><strong>{formatBytes(sizeOf('data'))}</strong></li>
            <li><span class="dot overhead"></span><span>{t('inspect.legend.overhead')}</span><strong>{formatBytes(sizeOf('overhead'))}</strong></li>
            {#if sizeOf('armor')}<li><span class="dot armor"></span><span>{t('inspect.legend.armor')}</span><strong>{formatBytes(sizeOf('armor'))}</strong></li>{/if}
            <li><span class="dot header"></span><span>{t('inspect.legend.header', { count: report.recipients })}</span><strong>{formatBytes(sizeOf('header'))}</strong></li>
          </ul>
          {#if pqCount}
            <p class="note">{t('inspect.pqNote', { pq: formatBytes(PQ_STANZA_BYTES), classic: formatBytes(CLASSIC_STANZA_BYTES) })}</p>
          {/if}
          <p class="note">{t('inspect.notToScale')}</p>
        </section>
      </div>

      <Alert tone="info" icon>{t('inspect.headerOnly')}</Alert>

      {#if advanced()}
        <section class="card" aria-labelledby="{uid}-json">
          <div class="jh">
            <h2 id="{uid}-json">{t('inspect.json')}</h2>
            <span class="row">
              <Button size="sm" onclick={() => (showJSON = !showJSON)} aria-expanded={showJSON}>{showJSON ? t('decrypt.hide') : t('inspect.showJson')}</Button>
              <Button size="sm" onclick={copyJSON}>{t('inspect.copyJson')}</Button>
            </span>
          </div>
          {#if showJSON}<pre class="json">{report.json}</pre>{/if}
          <p class="note">{t('inspect.jsonNote')}</p>
        </section>
      {/if}

      <div class="act">
        <Button variant="primary" size="lg" onclick={tryUnlock}>{t('inspect.tryUnlock')}</Button>
      </div>
    {/if}
  {/if}
</main>

<style>
  .page {
    flex: 1;
    min-width: 0;
    padding: 36px 44px;
    display: flex;
    flex-direction: column;
    gap: 20px;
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
  .drop {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 12px;
    min-height: 120px;
    padding: 16px;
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
  .card {
    padding: 22px;
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
  .top {
    flex-direction: row;
    align-items: center;
    gap: 14px;
    flex-wrap: wrap;
  }
  .ic {
    display: inline-flex;
    padding: 10px;
    border-radius: var(--radius);
    background: var(--accent-soft);
    color: var(--accent-text);
  }
  .fmeta {
    flex: 1;
    min-width: 200px;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  h2 {
    font-size: var(--fs-lg);
    font-weight: 700;
    overflow-wrap: anywhere;
  }
  .sub,
  .muted,
  .note {
    color: var(--text-muted);
    font-size: var(--fs-13);
    line-height: 1.5;
  }
  .cols {
    display: grid;
    grid-template-columns: minmax(0, 1.2fr) minmax(0, 1fr);
    gap: 20px;
    align-items: start;
  }
  .facts {
    margin: 0;
    display: flex;
    flex-direction: column;
  }
  .facts > div {
    display: grid;
    grid-template-columns: 150px minmax(0, 1fr);
    gap: 12px;
    padding: 10px 0;
    border-bottom: 1px solid var(--border);
  }
  .facts > div:last-child {
    border-bottom: 0;
  }
  dt {
    color: var(--text-muted);
    font-size: var(--fs-13);
  }
  dd {
    margin: 0;
    font-size: var(--fs-md);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  dd.types,
  dd.who {
    display: flex;
    flex-direction: column;
    gap: 4px;
    font-weight: 600;
  }
  .x {
    color: var(--text-muted);
    font-weight: 500;
  }
  .warn {
    color: var(--warn-text);
  }
  .bar {
    display: flex;
    height: 14px;
    border-radius: var(--radius-pill);
    overflow: hidden;
    background: var(--surface-muted);
  }
  .seg {
    display: block;
    height: 100%;
  }
  .seg.data,
  .dot.data {
    background: var(--accent);
  }
  .seg.overhead,
  .dot.overhead {
    background: #d99a2b;
  }
  .seg.armor,
  .dot.armor {
    background: #8a94a6;
  }
  .seg.header,
  .dot.header {
    background: #5b6cff;
  }
  .legend {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .legend li {
    display: grid;
    grid-template-columns: 12px minmax(0, 1fr) auto;
    gap: 10px;
    align-items: center;
    font-size: var(--fs-md);
  }
  .dot {
    width: 12px;
    height: 12px;
    border-radius: 3px;
  }
  .jh {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
  }
  .row {
    display: inline-flex;
    gap: 8px;
  }
  .json {
    margin: 0;
    padding: 14px;
    max-height: 320px;
    overflow: auto;
    border-radius: var(--radius-md);
    background: #0c0f14;
    color: #c8cfdb;
    font-family: var(--font-mono);
    font-size: var(--fs-sm);
    line-height: 1.6;
  }
  .act {
    display: flex;
  }
  @media (max-width: 980px) {
    .page {
      padding: 28px 24px;
    }
    .cols {
      grid-template-columns: 1fr;
    }
  }
</style>
