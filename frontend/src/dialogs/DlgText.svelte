<script lang="ts">
  // One-field dialog: rename a key or contact, create or rename a group.
  import { t } from '../lib/i18n.svelte';
  import { labelOK } from '../lib/keys';
  import type { AppError } from '../lib/errors';
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import TextField from '../components/TextField.svelte';
  import Alert from '../components/Alert.svelte';

  interface Props {
    open: boolean;
    title: string;
    label: string;
    value: string;
    submitLabel: string;
    hint?: string;
    onclose: () => void;
    onsubmit: (v: string) => Promise<void>;
  }
  let { open, title, label, value: initial, submitLabel, hint, onclose, onsubmit }: Props = $props();
  const uid = $props.id();
  let value = $state('');
  let busy = $state(false);
  let error = $state<AppError | null>(null);
  $effect(() => {
    if (open) {
      value = initial;
      error = null;
    }
  });

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    if (!labelOK(value)) {
      error = { kind: 'invalid-label', message: 'errors.invalid-label.message', next: 'errors.invalid-label.next' };
      return;
    }
    busy = true;
    error = null;
    try {
      await onsubmit(value.trim());
    } catch (err) {
      error = err as AppError;
    } finally {
      busy = false;
    }
  }
</script>

<Dialog {open} {title} {busy} {onclose} width={460}>
  <form id="{uid}-f" class="stack" onsubmit={submit} novalidate>
    <TextField bind:value {label} {hint} autofocus maxlength={80} />
    {#if error}<Alert {error} />{/if}
  </form>
  {#snippet footer()}
    <Button onclick={onclose} disabled={busy}>{t('dialog.cancel')}</Button>
    <Button variant="primary" type="submit" form="{uid}-f" loading={busy}>{submitLabel}</Button>
  {/snippet}
</Dialog>

<style>
  .stack {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
</style>
