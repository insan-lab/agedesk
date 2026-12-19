<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { HTMLButtonAttributes } from 'svelte/elements';

  interface Props extends HTMLButtonAttributes {
    variant?: 'primary' | 'secondary' | 'danger' | 'ghost' | 'quiet';
    size?: 'sm' | 'md' | 'lg';
    block?: boolean;
    loading?: boolean;
    children: Snippet;
  }
  let {
    variant = 'secondary',
    size = 'md',
    block = false,
    loading = false,
    type = 'button',
    disabled = false,
    children,
    class: cls = '',
    ...rest
  }: Props = $props();
</script>

<button
  {...rest}
  {type}
  class="btn {variant} {size} {cls}"
  class:block
  disabled={disabled || loading}
  aria-busy={loading || undefined}
>
  {#if loading}<span class="spinner" aria-hidden="true"></span>{/if}
  {@render children()}
</button>

<style>
  .btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 8px;
    height: var(--control-h);
    padding: 0 18px;
    border-radius: var(--radius-md);
    font-family: inherit;
    font-size: var(--fs-md);
    font-weight: 600;
    cursor: pointer;
    white-space: nowrap;
    text-decoration: none;
    border: 1px solid transparent;
    transition: background-color 120ms ease, border-color 120ms ease;
  }
  .btn:disabled {
    cursor: not-allowed;
    opacity: 0.55;
  }
  .block {
    width: 100%;
  }
  .sm {
    height: 36px;
    padding: 0 12px;
    font-size: var(--fs-13);
    border-radius: var(--radius);
  }
  .lg {
    height: 48px;
    font-size: var(--fs-15);
    font-weight: 700;
  }
  .primary {
    background: var(--accent);
    color: var(--on-accent);
  }
  .primary:not(:disabled):hover {
    background: var(--accent-hover);
  }
  .secondary {
    background: var(--surface);
    color: var(--text);
    border-color: var(--border-strong);
  }
  .secondary:not(:disabled):hover {
    border-color: var(--accent);
  }
  .danger {
    background: var(--danger);
    color: #fff;
  }
  .danger:not(:disabled):hover {
    filter: brightness(0.92);
  }
  .ghost {
    background: transparent;
    color: var(--text-muted);
    padding: 0 10px;
  }
  .ghost:not(:disabled):hover {
    background: var(--surface-muted);
    color: var(--text);
  }
  .quiet {
    background: transparent;
    color: inherit;
    border-color: var(--side-border);
  }
  .spinner {
    width: 14px;
    height: 14px;
    border-radius: 50%;
    border: 2px solid currentColor;
    border-right-color: transparent;
    animation: spin 0.8s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
</style>
