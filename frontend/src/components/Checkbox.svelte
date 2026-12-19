<script lang="ts">
  import type { Snippet } from 'svelte';
  interface Props {
    checked: boolean;
    disabled?: boolean;
    children: Snippet;
    onchange?: (v: boolean) => void;
  }
  let { checked = $bindable(false), disabled = false, children, onchange }: Props = $props();
</script>

<label class="cb" class:disabled>
  <input type="checkbox" bind:checked {disabled} onchange={() => onchange?.(checked)} />
  <span>{@render children()}</span>
</label>

<style>
  .cb {
    display: flex;
    align-items: center;
    gap: 12px;
    min-height: 44px;
    font-size: var(--fs-md);
    cursor: pointer;
  }
  .disabled {
    opacity: 0.55;
    cursor: not-allowed;
  }
  input {
    width: 18px;
    height: 18px;
    margin: 0 0 0 4px;
    accent-color: var(--accent);
    flex-shrink: 0;
  }
</style>
