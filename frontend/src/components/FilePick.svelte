<script lang="ts">
  // Drop zone + "browse" (DlgImport.dc.html). Files dropped on the window
  // arrive as app:open-paths (Wails file drop); while this is shown the
  // first dropped path is taken. Only the path reaches JS, never content.
  import { onMount } from 'svelte';
  import { events, on } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import { openFile } from '../lib/files';
  import { toastError } from '../lib/toasts.svelte';
  import type { AppError } from '../lib/errors';
  import Icon from './Icon.svelte';

  interface Props {
    value: string;
    /** what to drop, e.g. "key-backup.age" */
    what: string;
    title: string;
    filters?: { displayName: string; pattern: string }[];
    onpick?: (path: string) => void;
  }
  let { value = $bindable(''), what, title, filters, onpick }: Props = $props();
  const name = $derived(value.split(/[\\/]/).pop() ?? value);

  onMount(() =>
    on<string[]>(events.openPaths, (paths) => {
      if (paths?.length) {
        value = paths[0];
        onpick?.(value);
      }
    }),
  );

  async function browse(e?: Event) {
    e?.preventDefault();
    try {
      const p = await openFile(title, filters);
      if (p) {
        value = p;
        onpick?.(p);
      }
    } catch (err) {
      toastError(err as AppError);
    }
  }
</script>

{#if value}
  <div class="chosen">
    <Icon name="file" size={20} />
    <span class="name" title={value}>{name}</span>
    <button type="button" class="change" onclick={browse} aria-label={t('file.changeAria', { name })}>{t('file.change')}</button>
  </div>
{:else}
  <div class="drop drop-target">
    <Icon name="upload" size={22} />
    <span>
      {t('file.dropA')} <strong>{what}</strong> {t('file.dropB')}
      <button type="button" class="browse" onclick={browse} aria-haspopup="dialog">{t('file.browse')}</button>
    </span>
  </div>
{/if}

<style>
  .drop {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 10px;
    min-height: 122px;
    padding: 20px;
    border-radius: var(--radius-lg);
    border: 2px dashed var(--border-strong);
    color: var(--text-muted);
    font-size: var(--fs-md);
    text-align: center;
  }
  .drop strong {
    color: var(--text);
  }
  :global(.wails-drop-target-active).drop {
    border-color: var(--accent);
    background: var(--accent-softer);
  }
  .browse,
  .change {
    border: 0;
    background: transparent;
    padding: 0;
    color: var(--accent-text);
    font-weight: 600;
    text-decoration: underline;
    cursor: pointer;
  }
  .chosen {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 14px 16px;
    border-radius: var(--radius-md);
    background: var(--accent-softer);
    color: var(--accent-text);
  }
  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-weight: 600;
    color: var(--text);
  }
  .change {
    flex-shrink: 0;
  }
</style>
