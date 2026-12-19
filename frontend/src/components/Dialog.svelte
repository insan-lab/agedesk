<script lang="ts">
  // Modal dialog (mockups Dlg*.dc.html): focus trap, Esc to close, focus
  // restored on close, the rest of the app inert. role="alertdialog" for
  // destructive confirmations (DlgDelete, DlgExportPlain).
  import type { Snippet } from 'svelte';
  import { modal } from '../lib/focus';
  import { t } from '../lib/i18n.svelte';
  import Icon from './Icon.svelte';

  interface Props {
    open: boolean;
    title: string;
    description?: string;
    role?: 'dialog' | 'alertdialog';
    /** while busy, Esc and × don't close (e.g. during an export) */
    busy?: boolean;
    width?: number;
    onclose: () => void;
    children: Snippet;
    footer?: Snippet;
  }
  let {
    open,
    title,
    description,
    role = 'dialog',
    busy = false,
    width = 540,
    onclose,
    children,
    footer,
  }: Props = $props();

  const uid = $props.id();
  function close() {
    if (!busy) onclose();
  }
</script>

{#if open}
  <div class="overlay" use:modal={{ onEscape: close }}>
    <div
      class="panel"
      {role}
      aria-modal="true"
      aria-labelledby="{uid}-title"
      aria-describedby={description ? `${uid}-desc` : undefined}
      style:max-width="{width}px"
      tabindex="-1"
    >
      <div class="head">
        <div class="titles">
          <h2 id="{uid}-title">{title}</h2>
          {#if description}<p id="{uid}-desc">{description}</p>{/if}
        </div>
        <button type="button" class="x" aria-label={t('dialog.close')} onclick={close} disabled={busy}>
          <Icon name="close" stroke={2} />
        </button>
      </div>
      {@render children()}
      {#if footer}
        <div class="footer">{@render footer()}</div>
      {/if}
    </div>
  </div>
{/if}

<style>
  .overlay {
    position: fixed;
    inset: 0;
    z-index: 100;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 24px;
    background: var(--overlay);
    font-family: var(--font-sans);
    color: var(--text);
  }
  .panel {
    width: 100%;
    max-height: calc(100vh - 48px);
    overflow: auto;
    padding: 28px;
    border-radius: var(--radius-2xl);
    background: var(--surface);
    display: flex;
    flex-direction: column;
    gap: 18px;
    box-shadow: var(--shadow-dialog);
    scrollbar-color: var(--border-strong) transparent;
  }
  .head {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 12px;
  }
  .titles {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  h2 {
    font-size: var(--fs-2xl);
    font-weight: 700;
  }
  p {
    font-size: var(--fs-md);
    line-height: 1.45;
    color: var(--text-muted);
  }
  .x {
    flex-shrink: 0;
    width: 40px;
    height: 40px;
    border-radius: var(--radius);
    border: 0;
    background: transparent;
    color: var(--text-muted);
    cursor: pointer;
    display: inline-flex;
    align-items: center;
    justify-content: center;
  }
  .x:hover {
    background: var(--surface-muted);
    color: var(--text);
  }
  .footer {
    display: flex;
    justify-content: flex-end;
    flex-wrap: wrap;
    gap: 10px;
  }
</style>
