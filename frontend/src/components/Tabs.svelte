<script lang="ts">
  // Segmented tab list (DlgImport): arrow keys move between tabs (WAI-ARIA
  // tabs pattern, automatic activation). The panel is the caller's.
  interface Props {
    tabs: { id: string; label: string }[];
    value: string;
    label: string;
    idBase: string;
    onchange: (id: string) => void;
  }
  let { tabs, value, label, idBase, onchange }: Props = $props();
  let list: HTMLElement;

  function key(e: KeyboardEvent) {
    const i = tabs.findIndex((x) => x.id === value);
    let j = i;
    if (e.key === 'ArrowRight') j = (i + 1) % tabs.length;
    else if (e.key === 'ArrowLeft') j = (i - 1 + tabs.length) % tabs.length;
    else if (e.key === 'Home') j = 0;
    else if (e.key === 'End') j = tabs.length - 1;
    else return;
    e.preventDefault();
    onchange(tabs[j].id);
    queueMicrotask(() => list.querySelector<HTMLElement>(`#${idBase}-tab-${tabs[j].id}`)?.focus());
  }
</script>

<div class="tabs" role="tablist" aria-label={label} bind:this={list} tabindex="-1" onkeydown={key}>
  {#each tabs as tb (tb.id)}
    <button
      type="button"
      role="tab"
      id="{idBase}-tab-{tb.id}"
      aria-selected={tb.id === value}
      aria-controls="{idBase}-panel"
      tabindex={tb.id === value ? 0 : -1}
      class:on={tb.id === value}
      onclick={() => onchange(tb.id)}>{tb.label}</button
    >
  {/each}
</div>

<style>
  .tabs {
    display: flex;
    gap: 4px;
    padding: 4px;
    border-radius: var(--radius-md);
    background: var(--surface-muted);
  }
  button {
    flex: 1;
    min-height: 36px;
    padding: 0 8px;
    border: 0;
    border-radius: var(--radius);
    background: transparent;
    color: var(--text-muted);
    font-size: var(--fs-13);
    font-weight: 600;
    cursor: pointer;
  }
  button.on {
    background: var(--surface);
    color: var(--text);
    box-shadow: 0 1px 2px rgba(0, 0, 0, 0.08);
  }
</style>
