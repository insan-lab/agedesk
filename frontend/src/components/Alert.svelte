<script lang="ts">
  // Inline notice (mockup warning/danger/success boxes). For an AppError it
  // shows the message, the next step and the exact technical text (D-027).
  import type { Snippet } from 'svelte';
  import { t } from '../lib/i18n.svelte';
  import { errorParams, type AppError } from '../lib/errors';
  import Icon from './Icon.svelte';

  interface Props {
    tone?: 'info' | 'warn' | 'danger' | 'success' | 'neutral';
    title?: string;
    error?: AppError | null;
    icon?: boolean;
    id?: string;
    /** role="alert" for errors that appear after an action */
    live?: boolean;
    children?: Snippet;
  }
  let { tone = 'info', title, error = null, icon = false, id, live = false, children }: Props = $props();
  const tn = $derived(error ? 'danger' : tone);
</script>

<div class="alert {tn}" {id} role={live || error ? 'alert' : undefined}>
  {#if icon}
    <span class="ic"><Icon name={tn === 'success' ? 'check' : tn === 'danger' || tn === 'warn' ? 'alert' : 'info'} stroke={2.2} /></span>
  {/if}
  <div class="body">
    {#if error}
      <strong>{t(error.message, errorParams(error))}</strong>
      <span>{t(error.next, errorParams(error))}</span>
      {#if error.technical}
        <details>
          <summary>{t('errors.technical')}</summary>
          <code>{error.technical}</code>
        </details>
      {/if}
    {:else}
      {#if title}<strong>{title}</strong>{/if}
      {#if children}<div class="text">{@render children()}</div>{/if}
    {/if}
  </div>
</div>

<style>
  .alert {
    display: flex;
    gap: 10px;
    padding: 14px 16px;
    border-radius: var(--radius-md);
    font-size: var(--fs-13);
    line-height: 1.5;
  }
  .body {
    display: flex;
    flex-direction: column;
    gap: 4px;
    min-width: 0;
  }
  strong {
    font-size: var(--fs-md);
  }
  .text {
    font-size: var(--fs-md);
  }
  .ic {
    display: inline-flex;
    padding-top: 1px;
  }
  .info,
  .neutral {
    background: var(--surface-2);
    color: var(--text-2);
    border: 1px solid var(--border);
  }
  .info strong {
    color: var(--text);
  }
  .warn {
    background: var(--warn-bg);
    color: var(--warn-strong);
    border: 1px solid #f0c36d;
  }
  .danger {
    background: var(--danger-bg);
    color: var(--danger-text);
  }
  .success {
    background: var(--accent-softer);
    color: var(--accent-text);
  }
  .success strong {
    font-size: var(--fs-md);
  }
  details {
    font-size: var(--fs-sm);
  }
  summary {
    cursor: pointer;
  }
  code {
    display: block;
    margin-top: 4px;
    font-family: var(--font-mono);
    overflow-wrap: anywhere;
  }
</style>
