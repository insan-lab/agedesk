<script lang="ts">
  // Progress for a lock job (DlgProgress.dc.html): the file in progress with
  // bytes, speed and time left, one row per output file (E-28), Run in
  // background and Cancel. When the job ends it shows what happened to every
  // file, including originals that were kept and why.
  import { t } from '../lib/i18n.svelte';
  import { etaParts, formatBytes } from '../lib/format';
  import { percent } from '../lib/encrypt';
  import { cancelJob, closeJob, job, running } from '../lib/jobs.svelte';
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import Alert from '../components/Alert.svelte';
  import Icon from '../components/Icon.svelte';
  import { currentPrompt } from '../lib/prompts.svelte';

  const p = $derived(job.progress);
  const meta = $derived(job.meta);
  const pct = $derived(p ? percent(p.bytes, p.total) : 0);
  const eta = $derived(p ? etaParts(p.eta) : null);
  const results = $derived(job.done?.results ?? job.error?.results ?? []);
  const finished = $derived(!!job.done || !!job.error);
  const d = $derived(meta?.kind === 'decrypt' ? 'decrypt.' : '');
  const title = $derived.by(() => {
    const n = meta?.items.length ?? 0;
    if (job.done) return t(job.done.failed ? `progress.${d}titleDoneSome` : `progress.${d}titleDone`, { count: job.done.ok, failed: job.done.failed });
    if (job.error) return t(`progress.${d}titleFailed`);
    return t(`progress.${d}title`, { count: n });
  });

  function rowState(i: number): 'done' | 'active' | 'waiting' | 'failed' {
    const m = meta?.items[i];
    const r = m ? results.find((x) => x.input === m.path) : undefined;
    if (r) return r.error ? 'failed' : 'done';
    if (!p) return i === 0 ? 'active' : 'waiting';
    // p.item counts only files that could be read; good enough for the order shown.
    return i + 1 === p.item ? 'active' : i + 1 < p.item ? 'done' : 'waiting';
  }
  const stateText = (s: ReturnType<typeof rowState>) => t(`progress.${d}row.${s}`);
</script>

<Dialog
  open={job.open && !!meta && !currentPrompt()}
  {title}
  description={meta ? t(meta.subtitle, meta.params) : undefined}
  busy={running()}
  onclose={() => (running() ? (job.open = false) : closeJob())}
>
  {#if meta}
    {#if !finished}
      <div class="cur">
        <strong class="nm">{p?.name ?? meta.items[0]?.name ?? ''}</strong>
        <span class="of">{p && p.total > 0 ? t('progress.of', { done: formatBytes(p.bytes), total: formatBytes(p.total) }) : ''}</span>
      </div>
      <div
        class="bar"
        role="progressbar"
        aria-label={t('progress.barLabel')}
        aria-valuemin="0"
        aria-valuemax="100"
        aria-valuenow={pct >= 0 ? pct : undefined}
      >
        <span class="fill" class:indet={pct < 0} style:width={pct >= 0 ? `${pct}%` : undefined}></span>
      </div>
      <div class="stats">
        <span>{p && p.speed > 0 ? t('progress.speed', { speed: formatBytes(p.speed) }) : ''}</span>
        <span aria-live="off">{eta ? t(`progress.eta.${eta.unit}`, { count: eta.count }) : ''}</span>
      </div>
    {/if}

    <ul class="rows">
      {#each meta.items as it, i (it.path)}
        {@const s = rowState(i)}
        {@const r = results.find((x) => x.input === it.path)}
        <li>
          <div class="row">
            <span class="rn">{r?.output ? r.output.split(/[\\/]/).pop() : it.outName}</span>
            <span class="rs {s}">{#if s === 'done'}<Icon name="check" size={14} stroke={2.6} />{/if}{stateText(s)}</span>
          </div>
          {#if r?.error}<Alert error={r.error} />{/if}
          {#if r?.deleted}<p class="sub">{t('progress.deleted')}</p>{/if}
          {#if r?.deleteError}<Alert tone="warn" error={r.deleteError} />{/if}
        </li>
      {/each}
    </ul>

    {#if job.error && job.error.error?.kind !== 'canceled' && results.length === 0}<Alert error={job.error.error} />{/if}
    {#if job.done && meta.deleteOriginal && job.done.results.some((r) => r.deleted)}
      <p class="note">{t('progress.deleteNote')}</p>
    {/if}
    {#if !finished}<p class="note">{job.cancelling ? t('progress.cancelling') : t(`progress.${d}note`)}</p>{/if}
  {/if}
  {#snippet footer()}
    {#if finished}
      <Button variant="primary" onclick={closeJob}>{t('progress.done')}</Button>
    {:else}
      <Button onclick={() => (job.open = false)}>{t('progress.background')}</Button>
      <Button onclick={cancelJob} disabled={job.cancelling}>{t('dialog.cancel')}</Button>
    {/if}
  {/snippet}
</Dialog>

<style>
  .cur {
    display: flex;
    justify-content: space-between;
    gap: 12px;
    font-size: var(--fs-md);
  }
  .nm {
    overflow-wrap: anywhere;
  }
  .of,
  .stats {
    color: var(--text-muted);
    font-size: var(--fs-13);
  }
  .bar {
    height: 10px;
    border-radius: var(--radius-pill);
    background: var(--surface-muted);
    overflow: hidden;
    margin: 10px 0 8px;
  }
  .fill {
    display: block;
    height: 100%;
    background: var(--accent);
    transition: width 0.2s linear;
  }
  .fill.indet {
    width: 30%;
    animation: slide 1.2s ease-in-out infinite alternate;
  }
  @keyframes slide {
    from {
      margin-left: 0;
    }
    to {
      margin-left: 70%;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .fill,
    .fill.indet {
      transition: none;
      animation: none;
    }
  }
  .stats {
    display: flex;
    justify-content: space-between;
  }
  .rows {
    list-style: none;
    margin: 16px 0 0;
    padding: 12px 14px;
    background: var(--surface-2);
    border-radius: var(--radius-md);
    display: flex;
    flex-direction: column;
    gap: 8px;
    max-height: 240px;
    overflow-y: auto;
  }
  .row {
    display: flex;
    justify-content: space-between;
    gap: 12px;
    font-size: var(--fs-md);
  }
  .rn {
    overflow-wrap: anywhere;
  }
  .rs {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    white-space: nowrap;
    color: var(--text-muted);
  }
  .rs.done {
    color: var(--accent-text);
    font-weight: 600;
  }
  .rs.failed {
    color: var(--danger);
    font-weight: 600;
  }
  :global([data-theme='dark']) .rs.failed {
    color: var(--danger-text);
  }
  .sub {
    margin-top: 4px;
    font-size: var(--fs-13);
    color: var(--text-muted);
  }
  .note {
    margin-top: 14px;
    font-size: var(--fs-13);
    color: var(--text-2);
    line-height: 1.5;
  }
</style>
