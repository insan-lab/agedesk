<script lang="ts">
  // "This file needs a passphrase" (DlgPassphrase.dc.html). The page owns the
  // passphrase and clears it; a wrong one comes back as `error`.
  import { t } from '../lib/i18n.svelte';
  import type { AppError } from '../lib/errors';
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import PassphraseInput from '../components/PassphraseInput.svelte';
  import Alert from '../components/Alert.svelte';

  interface Props {
    open: boolean;
    /** file names that need it */
    names: string[];
    error?: AppError | null;
    busy?: boolean;
    onsubmit: (passphrase: string) => void;
    oncancel: () => void;
  }
  let { open, names, error = null, busy = false, onsubmit, oncancel }: Props = $props();
  let value = $state('');
  const uid = $props.id();

  // A fresh field every time the dialog opens; nothing is kept.
  $effect(() => {
    if (!open) value = '';
  });

  function submit(e: Event) {
    e.preventDefault();
    if (!value || busy) return;
    const v = value;
    value = '';
    onsubmit(v);
  }
  const wrong = $derived(error?.kind === 'wrong-passphrase');
</script>

<Dialog
  {open}
  title={t('dlgpass.title')}
  description={names.length === 1 ? t('dlgpass.one', { name: names[0] }) : t('dlgpass.many', { count: names.length })}
  {busy}
  onclose={oncancel}
>
  <form id="{uid}-form" onsubmit={submit}>
    <PassphraseInput bind:value label={t('dlgpass.label')} autocomplete="current-password" autofocus invalid={!!error} describedby={error ? `${uid}-err` : undefined} />
    {#if wrong}
      <p id="{uid}-err" class="bad" role="alert">{t('dlgpass.wrong')}</p>
    {:else if error}
      <div id="{uid}-err"><Alert {error} /></div>
    {/if}
    {#if names.length > 1}
      <ul class="names">
        {#each names as n (n)}<li>{n}</li>{/each}
      </ul>
    {/if}
    <p class="hint">{t('dlgpass.hint')}</p>
  </form>
  {#snippet footer()}
    <Button onclick={oncancel} disabled={busy}>{t('dialog.cancel')}</Button>
    <Button variant="primary" type="submit" form="{uid}-form" loading={busy} disabled={!value}>{t('dlgpass.unlock')}</Button>
  {/snippet}
</Dialog>

<style>
  form {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .bad {
    color: var(--danger);
    font-size: var(--fs-13);
    font-weight: 600;
  }
  :global([data-theme='dark']) .bad {
    color: var(--danger-text);
  }
  .names {
    margin: 0;
    padding-left: 18px;
    font-size: var(--fs-13);
    color: var(--text-2);
    overflow-wrap: anywhere;
  }
  .hint {
    font-size: var(--fs-13);
    color: var(--text-muted);
    line-height: 1.5;
  }
</style>
