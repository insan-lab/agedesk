<script lang="ts">
  // A long public key shortened for display, with the real hidden count
  // (E-01, D-026). Screen readers get length + start/end instead of 2,000
  // characters.
  import { t } from '../lib/i18n.svelte';
  import { shortKey } from '../lib/format';

  interface Props {
    value: string;
    head?: number;
    tail?: number;
    label?: string;
    /** head…tail only, without the "N more characters" text (tables) */
    compact?: boolean;
  }
  let { value, head = 16, tail = 8, label, compact = false }: Props = $props();
  const s = $derived(shortKey(value, head, tail));
  const aria = $derived(
    t('key.aria', {
      label: label ?? t('key.public'),
      length: Array.from(value).length,
      start: s.head,
      end: s.tail || s.head,
    }),
  );
</script>

{#if s.hidden === 0}
  <span class="key mono">{value}</span>
{:else}
  <span class="key mono" role="img" aria-label={aria}>
    {#if compact}
      <span aria-hidden="true">{s.head}…{s.tail}</span>
    {:else}
      <span aria-hidden="true">{s.head}…</span>
      <span class="more" aria-hidden="true">{t('key.more', { count: s.hidden })}</span>
      <span aria-hidden="true">…{s.tail}</span>
    {/if}
  </span>
{/if}

<style>
  .key {
    font-size: var(--fs-13);
    color: var(--text);
    overflow-wrap: anywhere;
  }
  .more {
    font-family: var(--font-sans);
    font-size: var(--fs-sm);
    color: var(--text-muted);
    padding: 0 2px;
  }
</style>
