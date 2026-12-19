<script lang="ts">
  // Toasts in two aria-live regions: polite (info/success) and assertive
  // (errors). Error toasts show the plain message, the next step and the
  // exact technical text (D-027).
  import { t } from '../lib/i18n.svelte';
  import { errorParams } from '../lib/errors';
  import { dismiss, toasts } from '../lib/toasts.svelte';
  import Icon from './Icon.svelte';

  const polite = $derived(toasts.filter((x) => x.kind !== 'error'));
  const urgent = $derived(toasts.filter((x) => x.kind === 'error'));
</script>

{#snippet item(x: (typeof toasts)[number])}
  <div class="toast {x.kind}">
    <Icon name={x.kind === 'error' ? 'alert' : x.kind === 'success' ? 'check' : 'info'} />
    <div class="body">
      {#if x.error}
        <strong>{t(x.error.message, errorParams(x.error))}</strong>
        <span>{t(x.error.next, errorParams(x.error))}</span>
        {#if x.error.technical}<code class="tech">{x.error.technical}</code>{/if}
      {:else if x.key}
        <span>{t(x.key, x.params)}</span>
      {/if}
    </div>
    <button type="button" class="x" aria-label={t('toast.dismiss')} onclick={() => dismiss(x.id)}>
      <Icon name="close" size={16} stroke={2} />
    </button>
  </div>
{/snippet}

<div class="stack" role="region" aria-label={t('toast.region')}>
  <div role="status" aria-live="polite" aria-atomic="false">
    {#each polite as x (x.id)}{@render item(x)}{/each}
  </div>
  <div role="alert" aria-live="assertive" aria-atomic="false">
    {#each urgent as x (x.id)}{@render item(x)}{/each}
  </div>
</div>

<style>
  .stack {
    position: fixed;
    right: 20px;
    bottom: 20px;
    z-index: 200;
    display: flex;
    flex-direction: column;
    gap: 10px;
    width: min(420px, calc(100vw - 40px));
    pointer-events: none;
  }
  .stack > div {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .toast {
    pointer-events: auto;
    display: flex;
    align-items: flex-start;
    gap: 10px;
    padding: 12px 12px 12px 14px;
    border-radius: var(--radius-lg);
    background: var(--surface);
    border: 1px solid var(--border);
    box-shadow: var(--shadow-toast);
    font-size: var(--fs-md);
    color: var(--text);
  }
  .toast :global(svg) {
    flex-shrink: 0;
    margin-top: 1px;
  }
  .success :global(svg:first-child) {
    color: var(--accent-text);
  }
  .error {
    border-color: var(--danger);
  }
  .error :global(svg:first-child) {
    color: var(--danger);
  }
  .body {
    flex: 1;
    display: flex;
    flex-direction: column;
    gap: 4px;
    line-height: 1.45;
  }
  .tech {
    font-family: var(--font-mono);
    font-size: var(--fs-xs);
    color: var(--text-muted);
    overflow-wrap: anywhere;
  }
  .x {
    border: 0;
    background: transparent;
    color: var(--text-muted);
    width: 28px;
    height: 28px;
    border-radius: var(--radius);
    cursor: pointer;
    display: inline-flex;
    align-items: center;
    justify-content: center;
  }
  .x:hover {
    background: var(--surface-muted);
  }
</style>
