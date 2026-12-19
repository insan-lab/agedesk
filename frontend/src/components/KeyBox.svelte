<script lang="ts">
  // A public key in the grey mono box (SharePub, Keys detail).
  import KeyText from './KeyText.svelte';
  let { value, head = 36, tail = 16, label }: { value: string; head?: number; tail?: number; label?: string } = $props();
</script>

<div class="box"><KeyText {value} {head} {tail} {label} /></div>

<style>
  .box {
    padding: 14px 16px;
    border-radius: var(--radius-md);
    background: var(--surface-2);
    border: 1px solid var(--border);
    line-height: 1.6;
  }
  :global([data-theme='light']) .box {
    background: #f6f7f9;
    border-color: transparent;
  }
</style>
