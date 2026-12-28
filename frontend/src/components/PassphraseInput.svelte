<script lang="ts">
  // Passphrase field with show/hide, Caps Lock hint, optional strength
  // meter (estimated in Go, passgen) and optional word generator (Go,
  // BIP39). The value lives only in this input and the caller's local
  // variable; callers clear it right after the backend call.
  import { onMount } from 'svelte';
  import { api, call } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import { toastError, toast } from '../lib/toasts.svelte';
  import type { AppError } from '../lib/errors';
  import Icon from './Icon.svelte';
  import { ClipboardGetText, ClipboardSetText } from '../lib/wailsjs/runtime/runtime';

  interface Props {
    value: string;
    label: string;
    id?: string;
    /** words for the "New words" generator (0 = no generator) */
    words?: number;
    strength?: boolean;
    autocomplete?: 'current-password' | 'new-password' | 'off';
    invalid?: boolean;
    describedby?: string;
    autofocus?: boolean;
    disabled?: boolean;
    /** reports the strength verdict (score ≥ policy) to the parent */
    onstrength?: (ok: boolean) => void;
    /** "New words" as a button next to the field (Backup.dc.html) */
    inlineGenerator?: boolean;
    /** fill in generated words when the field appears */
    generateOnMount?: boolean;
    /** extra text after the strength label (e.g. the policy tip) */
    tip?: string;
    /** called after "New words" filled the field */
    ongenerate?: () => void;
  }
  const uid = $props.id();
  let {
    value = $bindable(''),
    label,
    id = uid,
    words = 0,
    strength = false,
    autocomplete = 'current-password',
    invalid = false,
    describedby,
    autofocus = false,
    disabled = false,
    onstrength,
    inlineGenerator = false,
    generateOnMount = false,
    tip,
    ongenerate,
  }: Props = $props();

  let input: HTMLInputElement;
  onMount(() => {
    if (autofocus) input.focus();
    if (generateOnMount && words > 0 && !value) generate();
  });

  let shown = $state(false);
  let caps = $state(false);
  let score = $state(-1);
  let feedback = $state<string[]>([]);
  let generated = $state(false);
  let timer: ReturnType<typeof setTimeout> | undefined;
  let seq = 0;

  function onkey(e: KeyboardEvent) {
    if (typeof e.getModifierState === 'function') caps = e.getModifierState('CapsLock');
  }

  $effect(() => {
    const v = value;
    if (!strength) return;
    clearTimeout(timer);
    if (!v) {
      score = -1;
      feedback = [];
      onstrength?.(false);
      return;
    }
    const mine = ++seq;
    timer = setTimeout(async () => {
      try {
        const s = await api.Pass.Estimate(v);
        if (mine !== seq) return;
        score = s.score;
        feedback = s.feedback ?? [];
        onstrength?.(s.ok);
      } catch {
        /* the meter is advisory; the backend enforces the policy */
      }
    }, 120);
  });

  async function generate() {
    try {
      value = await call(api.Pass.Generate(words));
      shown = true;
      generated = true;
      ongenerate?.();
    } catch (e) {
      toastError(e as AppError);
    }
  }

  async function copy() {
    try {
      const r = await call(api.Clipboard.CopySecret(value));
      toast('success', 'passphrase.copied', { count: r.clearsInSeconds });
    } catch (e) {
      toastError(e as AppError);
    }
  }

  // For password managers that cannot autofill a desktop webview: read the
  // clipboard, then clear it so the passphrase does not linger there.
  async function paste() {
    try {
      const text = await ClipboardGetText();
      if (!text) return;
      value = text;
      generated = false;
      await ClipboardSetText('');
      input.focus();
    } catch {
      /* no clipboard access: the user can still press Ctrl+V in the field */
    }
  }

  const hintId = $derived(`${id}-hint`);
  const meterId = $derived(`${id}-meter`);
  const described = $derived([describedby, hintId, strength ? meterId : ''].filter(Boolean).join(' '));
</script>

<div class="field">
  <label for={id}>{label}</label>
  <div class="row">
    <input
      bind:this={input}
      {id}
      class="field-input"
      class:mono={shown && generated}
      type={shown ? 'text' : 'password'}
      bind:value
      {autocomplete}
      {disabled}
      spellcheck="false"
      autocapitalize="off"
      aria-invalid={invalid || undefined}
      aria-describedby={described}
      data-autofocus={autofocus || undefined}
      onkeydown={onkey}
      onkeyup={onkey}
      oninput={() => (generated = false)}
    />
    {#if inlineGenerator && words > 0}
      <button type="button" class="gen-btn" onclick={generate}>{t('passphrase.newWords')}</button>
    {/if}
    <button
      type="button"
      class="icon-btn"
      aria-label={shown ? t('passphrase.hide') : t('passphrase.show')}
      aria-pressed={shown}
      aria-controls={id}
      onclick={() => (shown = !shown)}
    >
      <Icon name={shown ? 'eyeOff' : 'eye'} />
    </button>
    {#if autocomplete === 'current-password'}
      <button type="button" class="gen-btn" onclick={paste} {disabled}>{t('passphrase.paste')}</button>
    {/if}
  </div>
  <span class="hint" id={hintId} aria-live="polite">{caps ? t('passphrase.capsOn') : t('passphrase.capsOff')}</span>

  {#if strength}
    <div class="meter" id={meterId}>
      <div class="bars" aria-hidden="true">
        {#each [0, 1, 2, 3] as i (i)}
          <span class="bar" class:on={score > i} data-score={score}></span>
        {/each}
      </div>
      <span class="meter-text" class:good={score >= 3} aria-live="polite">
        {score < 0 ? t('passphrase.strengthEmpty') : t('passphrase.strength', { label: t(`passphrase.strength.${score}`) })}
        {#if score >= 0 && score < 3 && feedback.length}
          · {t(`passphrase.feedback.${feedback[0]}`)}
        {:else if score >= 3 && tip}
          {tip}
        {/if}
      </span>
    </div>
  {/if}

  {#if words > 0 && !inlineGenerator}
    <div class="gen">
      <button type="button" class="link-btn" onclick={generate}>
        <Icon name="refresh" size={16} />{t('passphrase.newWords')}
      </button>
      {#if generated && value}
        <button type="button" class="link-btn" onclick={copy}><Icon name="copy" size={16} />{t('passphrase.copy')}</button>
        <span class="note">{t('passphrase.generated', { count: words })}</span>
      {/if}
    </div>
  {/if}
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
  .row {
    display: flex;
    gap: 8px;
  }
  .icon-btn {
    flex-shrink: 0;
    width: var(--input-h);
    height: var(--input-h);
    border-radius: var(--radius-md);
    border: 1px solid var(--border-strong);
    background: var(--surface);
    color: var(--text-2);
    cursor: pointer;
    display: inline-flex;
    align-items: center;
    justify-content: center;
  }
  .hint {
    font-size: var(--fs-sm);
    color: var(--text-muted);
  }
  .meter {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .bars {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    gap: 4px;
  }
  .bar {
    height: 6px;
    border-radius: var(--radius-pill);
    background: var(--surface-muted);
  }
  .bar.on[data-score='1'] {
    background: var(--danger);
  }
  .bar.on[data-score='2'] {
    background: #e3a23b;
  }
  .bar.on[data-score='3'],
  .bar.on[data-score='4'] {
    background: var(--accent);
  }
  .meter-text {
    font-size: var(--fs-sm);
    color: var(--text-muted);
  }
  .gen {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 14px;
  }
  .link-btn {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-height: 32px;
    padding: 0 4px;
    border: 0;
    background: transparent;
    color: var(--accent-text);
    font-weight: 600;
    font-size: var(--fs-13);
    cursor: pointer;
  }
  .meter-text.good {
    color: var(--accent-text);
    font-weight: 600;
  }
  .gen-btn {
    flex-shrink: 0;
    height: var(--input-h);
    padding: 0 14px;
    border-radius: var(--radius-md);
    border: 1px solid var(--border-strong);
    background: var(--surface);
    color: var(--text);
    font-size: var(--fs-13);
    font-weight: 600;
    cursor: pointer;
  }
  .gen-btn:hover {
    border-color: var(--accent);
  }
  .note {
    flex-basis: 100%;
    font-size: var(--fs-sm);
    color: var(--text-muted);
  }
</style>
