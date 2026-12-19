<script lang="ts">
  // Create a new key (DlgNewKey.dc.html). Classic X25519 only in Advanced
  // with the "post-quantum is recommended" note (E-17). The hardware option
  // (OQ-26 A+C) is offered only next to an existing post-quantum key and
  // leads to the Hardware import tab: AgeDesk doesn't set up YubiKeys.
  import { api, call, type app } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import { labelOK } from '../lib/keys';
  import { advanced } from '../lib/session.svelte';
  import type { AppError } from '../lib/errors';
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import TextField from '../components/TextField.svelte';
  import ChoiceCard from '../components/ChoiceCard.svelte';
  import Alert from '../components/Alert.svelte';

  interface Props {
    open: boolean;
    hasPQ: boolean;
    onclose: () => void;
    oncreated: (k: app.KeyDTO) => void;
    onhardware: () => void;
  }
  let { open, hasPQ, onclose, oncreated, onhardware }: Props = $props();
  const uid = $props.id();
  let label = $state('');
  let kind = $state('pq');
  let busy = $state(false);
  let error = $state<AppError | null>(null);

  $effect(() => {
    if (open) {
      label = '';
      kind = 'pq';
      error = null;
    }
  });

  async function create(e?: SubmitEvent) {
    e?.preventDefault();
    if (kind === 'hardware') return onhardware();
    if (!labelOK(label)) {
      error = { kind: 'invalid-label', message: 'errors.invalid-label.message', next: 'errors.invalid-label.next' };
      return;
    }
    busy = true;
    error = null;
    try {
      oncreated(await call(api.Keys.Generate(label, kind)));
    } catch (err) {
      error = err as AppError;
    } finally {
      busy = false;
    }
  }
</script>

<Dialog {open} title={t('newKey.title')} description={t('newKey.subtitle')} {busy} {onclose}>
  <form id="{uid}-f" class="stack" onsubmit={create} novalidate>
    {#if kind !== 'hardware'}
      <TextField bind:value={label} label={t('newKey.name')} hint={t('newKey.nameHint')} placeholder={t('newKey.placeholder')} autofocus maxlength={80} />
    {/if}
    <div class="choices" role="radiogroup" aria-label={t('newKey.typeLabel')}>
      <ChoiceCard name="{uid}-k" value="pq" bind:group={kind} title={t('newKey.pq')} text={t('newKey.pqText')}>
        {#snippet badge()}<span class="rec">{t('newKey.recommended')}</span>{/snippet}
      </ChoiceCard>
      {#if advanced()}
        <ChoiceCard name="{uid}-k" value="x25519" bind:group={kind} title={t('newKey.classic')} text={t('newKey.classicText')} />
      {/if}
      {#if hasPQ}
        <ChoiceCard name="{uid}-k" value="hardware" bind:group={kind} title={t('newKey.hardware')} text={t('newKey.hardwareText')} />
      {/if}
    </div>
    {#if kind === 'x25519'}<Alert tone="warn">{t('newKey.classicWarn')}</Alert>{/if}
    {#if error}<Alert {error} />{/if}
  </form>
  {#snippet footer()}
    <Button onclick={onclose} disabled={busy}>{t('dialog.cancel')}</Button>
    <Button variant="primary" type="submit" form="{uid}-f" loading={busy}>{kind === 'hardware' ? t('newKey.hardwareNext') : t('newKey.create')}</Button>
  {/snippet}
</Dialog>

<style>
  .stack,
  .choices {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
  .rec {
    padding: 1px 8px;
    border-radius: var(--radius-pill);
    background: var(--accent);
    color: #fff;
    font-size: var(--fs-xs);
    font-weight: 700;
  }
</style>
