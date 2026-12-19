<script lang="ts">
  // Generic confirmation for destructive actions (delete contact/group,
  // clear history, start over). Optional "type this to confirm" field.
  import type { Snippet } from 'svelte';
  import { t } from '../lib/i18n.svelte';
  import type { AppError } from '../lib/errors';
  import Dialog from './Dialog.svelte';
  import Button from './Button.svelte';
  import Alert from './Alert.svelte';

  interface Props {
    open: boolean;
    title: string;
    description?: string;
    confirmLabel: string;
    danger?: boolean;
    busy?: boolean;
    error?: AppError | null;
    children?: Snippet;
    canConfirm?: boolean;
    onconfirm: () => void;
    onclose: () => void;
  }
  let { open, title, description, confirmLabel, danger = true, busy = false, error = null, children, canConfirm = true, onconfirm, onclose }: Props =
    $props();
</script>

<Dialog {open} {title} {description} role="alertdialog" {busy} {onclose}>
  {#if children}{@render children()}{/if}
  {#if error}<Alert {error} />{/if}
  {#snippet footer()}
    <Button onclick={onclose} disabled={busy}>{t('dialog.cancel')}</Button>
    <Button variant={danger ? 'danger' : 'primary'} loading={busy} disabled={!canConfirm} onclick={onconfirm}>{confirmLabel}</Button>
  {/snippet}
</Dialog>
