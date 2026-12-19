<script lang="ts">
  // Hardware key / plugin prompts (DlgPlugin.dc.html), driven by the
  // plugin:prompt event: a PIN or other secret, a plain value, a yes/no
  // question, or "touch your key" with Cancel. Answers go back through
  // Plugins.Respond / Cancel and are not kept. The text comes from the
  // plugin and is shown as plain text.
  import { t } from '../lib/i18n.svelte';
  import { cancelPrompt, cancelWaiting, currentPrompt, respond } from '../lib/prompts.svelte';
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import PassphraseInput from '../components/PassphraseInput.svelte';
  import TextField from '../components/TextField.svelte';

  const p = $derived(currentPrompt());
  let value = $state('');
  const uid = $props.id();

  // Every question starts with an empty field.
  $effect(() => {
    void p?.id;
    value = '';
  });

  function submit(e: Event) {
    e.preventDefault();
    if (!p) return;
    const v = value;
    value = '';
    respond(p.id, { value: v });
  }
  function close() {
    if (!p) return;
    if (p.kind === 'waiting') cancelWaiting();
    else cancelPrompt(p.id);
  }
  const title = $derived(
    !p ? '' : p.kind === 'waiting' ? t('plugin.waiting.title') : p.kind === 'secret' ? t('plugin.secret.title') : p.kind === 'confirm' ? t('plugin.confirm.title') : t('plugin.public.title'),
  );
</script>

<Dialog open={!!p} {title} description={p ? t('plugin.from', { plugin: p.plugin }) : undefined} onclose={close}>
  {#if p}
    {#if p.kind === 'waiting'}
      <div class="wait" role="status">
        <span class="spin" aria-hidden="true"></span>
        <span>{t('plugin.waiting.text')}</span>
      </div>
    {:else if p.kind === 'confirm'}
      <p class="q">{p.text}</p>
    {:else}
      <form id="{uid}-form" onsubmit={submit}>
        <p class="q" id="{uid}-q">{p.text}</p>
        {#if p.kind === 'secret'}
          <PassphraseInput bind:value label={t('plugin.secret.label')} autocomplete="off" autofocus describedby="{uid}-q" />
        {:else}
          <TextField bind:value label={t('plugin.public.label')} autofocus />
        {/if}
        <p class="hint">{t('plugin.hint')}</p>
      </form>
    {/if}
  {/if}
  {#snippet footer()}
    {#if p?.kind === 'confirm'}
      {#if p.no}<Button onclick={() => respond(p.id, { yes: false })}>{p.no}</Button>{/if}
      <Button variant="primary" onclick={() => respond(p.id, { yes: true })}>{p.yes || t('plugin.confirm.yes')}</Button>
    {:else if p?.kind === 'waiting'}
      <Button onclick={close}>{t('dialog.cancel')}</Button>
    {:else}
      <Button onclick={close}>{t('dialog.cancel')}</Button>
      <Button variant="primary" type="submit" form="{uid}-form" disabled={!value}>{t('plugin.continue')}</Button>
    {/if}
  {/snippet}
</Dialog>

<style>
  form {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .q {
    font-size: var(--fs-md);
    line-height: 1.5;
    color: var(--text);
    overflow-wrap: anywhere;
  }
  .hint {
    font-size: var(--fs-13);
    color: var(--text-muted);
  }
  .wait {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 14px 16px;
    border-radius: var(--radius-md);
    background: var(--surface-2);
    font-size: var(--fs-md);
  }
  .spin {
    width: 18px;
    height: 18px;
    border-radius: 50%;
    border: 2.5px solid var(--border-strong, var(--border));
    border-top-color: var(--accent);
    animation: spin 0.9s linear infinite;
    flex: none;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .spin {
      animation: none;
    }
  }
</style>
