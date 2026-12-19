<script lang="ts">
  // Radio card (DlgNewKey, Backup method): native radio for a11y, styled card.
  import type { Snippet } from 'svelte';

  interface Props {
    name: string;
    value: string;
    group: string;
    title: string;
    text?: string;
    disabled?: boolean;
    radio?: boolean;
    badge?: Snippet;
    onselect?: (v: string) => void;
  }
  let { name, value, group = $bindable(), title, text, disabled = false, radio = true, badge, onselect }: Props = $props();
  const uid = $props.id();
</script>

<label class="choice" class:on={group === value} class:disabled class:noradio={!radio}>
  <input
    type="radio"
    {name}
    {value}
    {disabled}
    class:hidden={!radio}
    checked={group === value}
    aria-describedby={text ? `${uid}-d` : undefined}
    onchange={() => {
      group = value;
      onselect?.(value);
    }}
  />
  <span class="body">
    <span class="title">{title}{#if badge}{@render badge()}{/if}</span>
    {#if text}<span class="text" id="{uid}-d">{text}</span>{/if}
  </span>
</label>

<style>
  .choice {
    display: flex;
    gap: 12px;
    align-items: flex-start;
    padding: 16px;
    border-radius: var(--radius-lg);
    border: 1px solid var(--border-strong);
    background: var(--surface);
    cursor: pointer;
  }
  .choice.on {
    border: 2px solid var(--accent);
    background: var(--accent-softer);
    padding: 15px;
  }
  .choice.disabled {
    opacity: 0.55;
    cursor: not-allowed;
  }
  .choice:focus-within {
    outline: 2px solid var(--focus);
    outline-offset: 2px;
  }
  input {
    margin: 2px 0 0;
    width: 18px;
    height: 18px;
    accent-color: var(--accent);
    flex-shrink: 0;
  }
  input.hidden {
    position: absolute;
    opacity: 0;
    width: 1px;
    height: 1px;
  }
  .body {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .title {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: var(--fs-15);
    font-weight: 700;
  }
  .text {
    font-size: var(--fs-13);
    line-height: 1.4;
    color: var(--text-2);
  }
</style>
