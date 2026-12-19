<script lang="ts">
  // Labelled text input / textarea with hint and error wiring.
  import { onMount } from 'svelte';

  interface Props {
    value: string;
    label: string;
    hint?: string;
    error?: string;
    multiline?: boolean;
    rows?: number;
    mono?: boolean;
    autofocus?: boolean;
    disabled?: boolean;
    placeholder?: string;
    maxlength?: number;
    describedby?: string;
    required?: boolean;
    oninput?: () => void;
  }
  const uid = $props.id();
  let {
    value = $bindable(''),
    label,
    hint,
    error,
    multiline = false,
    rows = 4,
    mono = false,
    autofocus = false,
    disabled = false,
    placeholder,
    maxlength,
    describedby,
    required = false,
    oninput,
  }: Props = $props();
  let el: HTMLInputElement | HTMLTextAreaElement | undefined = $state();
  onMount(() => {
    if (autofocus) el?.focus();
  });
  const desc = $derived([describedby, hint ? `${uid}-hint` : '', error ? `${uid}-err` : ''].filter(Boolean).join(' ') || undefined);
</script>

<div class="field">
  <label for={uid}>{label}</label>
  {#if multiline}
    <textarea
      bind:this={el}
      id={uid}
      class="area"
      class:mono
      bind:value
      {rows}
      {disabled}
      {placeholder}
      {maxlength}
      {required}
      spellcheck="false"
      autocapitalize="off"
      aria-invalid={error ? true : undefined}
      aria-describedby={desc}
      data-autofocus={autofocus || undefined}
      {oninput}
    ></textarea>
  {:else}
    <input
      bind:this={el}
      id={uid}
      type="text"
      class="field-input"
      class:mono
      bind:value
      {disabled}
      {placeholder}
      {maxlength}
      {required}
      spellcheck="false"
      autocomplete="off"
      aria-invalid={error ? true : undefined}
      aria-describedby={desc}
      data-autofocus={autofocus || undefined}
      {oninput}
    />
  {/if}
  {#if hint}<span class="hint" id="{uid}-hint">{hint}</span>{/if}
  {#if error}<span class="err" id="{uid}-err">{error}</span>{/if}
</div>

<style>
  .field {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  label {
    font-size: var(--fs-md);
    font-weight: 600;
  }
  .hint {
    font-size: var(--fs-sm);
    color: var(--text-muted);
  }
  .err {
    font-size: var(--fs-sm);
    color: var(--danger-text);
    font-weight: 600;
  }
  .area {
    width: 100%;
    min-width: 0;
    padding: 12px 14px;
    font-size: var(--fs-13);
    line-height: 1.5;
    resize: vertical;
    overflow-wrap: anywhere;
  }
  .area:focus-visible {
    outline: none;
    border: 2px solid var(--accent);
    padding: 11px 13px;
  }
  .mono {
    font-family: var(--font-mono);
  }
</style>
