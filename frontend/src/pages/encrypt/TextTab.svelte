<script lang="ts">
  // Encrypt → Text (EncryptText.dc.html): a message in, armored text out.
  // The ciphertext is public data, so copying it doesn't auto-clear (OQ-31).
  import { onMount } from 'svelte';
  import { devParam } from '../../lib/dev';
  import { api, call, type app } from '../../lib/api';
  import { t } from '../../lib/i18n.svelte';
  import { advanced } from '../../lib/session.svelte';
  import { saveFile } from '../../lib/files';
  import { emptySel, lockBlocker, toRequestSel, type Book, type Sel } from '../../lib/encrypt';
  import type { KeyClass } from '../../lib/mixing';
  import { toast, toastError } from '../../lib/toasts.svelte';
  import type { AppError } from '../../lib/errors';
  import Tabs from '../../components/Tabs.svelte';
  import Button from '../../components/Button.svelte';
  import Alert from '../../components/Alert.svelte';
  import WhoCanOpen from '../../components/WhoCanOpen.svelte';

  interface Props {
    book: Book;
    meClass: KeyClass;
    hasMe: boolean;
  }
  let { book, meClass, hasMe }: Props = $props();
  const uid = $props.id();

  let text = $state('');
  let mode = $state<'people' | 'pass'>('people');
  // svelte-ignore state_referenced_locally
  let sel = $state<Sel>(emptySel(hasMe));
  let passphrase = $state('');
  let passOk = $state(false);
  let workFactor = $state(0);
  let classicAccepted = $state(false);
  let check = $state<app.RecipientsCheck | null>(null);
  let checking = $state(false);
  let busy = $state(false);
  let error = $state<AppError | null>(null);
  let result = $state<app.TextResult | null>(null);

  onMount(() => {
    // Screenshot presets (mock builds only).
    if (devParam('text')) text = devParam('text') ?? '';
    if (devParam('mode') === 'pass') mode = 'pass';
  });

  const blocker = $derived(
    !text
      ? 'encrypt.reason.noText'
      : lockBlocker({
          items: 1, mode, chips: sel.contacts.length + sel.groups.length + sel.keys.length + (sel.me ? 1 : 0),
          checkError: check?.error?.kind ?? '', checking, passphrase, passOk, advanced: advanced(),
          needsClassicConfirm: !!check?.needsClassicConfirm, classicAccepted, busy,
        }),
  );

  // Any change makes the shown result stale.
  $effect(() => {
    void text, mode, sel, passphrase, workFactor;
    result = null;
    error = null;
  });

  async function lock() {
    if (blocker || busy) return;
    busy = true;
    error = null;
    try {
      result = await call(
        api.Crypto.EncryptText({
          text,
          recipients: toRequestSel(mode === 'people' ? sel : emptySel()),
          passphrase: mode === 'pass' ? passphrase : '',
          workFactor: mode === 'pass' ? workFactor : 0,
          acceptClassic: classicAccepted,
        } as app.TextRequest),
      );
    } catch (e) {
      error = e as AppError;
    } finally {
      busy = false;
    }
  }

  async function copy() {
    if (!result) return;
    try {
      await call(api.Clipboard.CopyPublic(result.armored));
      toast('success', 'encrypt.copied');
    } catch (e) {
      toastError(e as AppError);
    }
  }
  async function save() {
    if (!result) return;
    try {
      const p = await saveFile(t('encrypt.saveTitle'), 'message.age', [{ displayName: 'age', pattern: '*.age' }]);
      if (!p) return;
      await call(api.Crypto.SaveText(result.armored, p, false));
      toast('success', 'encrypt.saved');
    } catch (e) {
      toastError(e as AppError);
    }
  }
</script>

<div class="cols">
  <section class="card left" aria-labelledby="{uid}-msg">
    <h2 id="{uid}-msg">{t('encrypt.message')}</h2>
    <textarea class="field-input msg" rows="9" aria-labelledby="{uid}-msg" bind:value={text} placeholder={t('encrypt.messagePlaceholder')}></textarea>
    <div class="with">
      <span id="{uid}-with" class="lbl">{t('encrypt.lockWith')}</span>
      <div class="seg">
        <Tabs
          idBase="txtmode"
          label={t('encrypt.lockWith')}
          value={mode}
          tabs={[
            { id: 'people', label: t('encrypt.people') },
            { id: 'pass', label: t('encrypt.passphrase') },
          ]}
          onchange={(id) => (mode = id as 'people' | 'pass')}
        />
      </div>
    </div>
    <div id="txtmode-panel" role="tabpanel" aria-labelledby="txtmode-tab-{mode}">
      <WhoCanOpen
        {mode}
        bind:sel
        {book}
        {meClass}
        bind:passphrase
        bind:passOk
        bind:workFactor
        bind:classicAccepted
        bind:check
        bind:checking
        advanced={advanced()}
        noun="text"
      />
    </div>
    {#if error}<Alert {error} />{/if}
    <Button variant="primary" size="lg" disabled={!!blocker} loading={busy} onclick={lock}>
      {blocker && blocker !== 'encrypt.reason.busy' ? t(blocker) : t('encrypt.lockText')}
    </Button>
  </section>

  <section class="card out" aria-labelledby="{uid}-out">
    <div class="oh">
      <h2 id="{uid}-out">{t('encrypt.locked')}</h2>
      {#if result}<span class="pill">{t('encrypt.armoredChars', { count: result.chars })}</span>{/if}
    </div>
    {#if result}
      <textarea class="code" readonly rows="10" aria-label={t('encrypt.locked')} value={result.armored}></textarea>
      <div class="acts">
        <Button variant="primary" onclick={copy}>{t('encrypt.copy')}</Button>
        <Button class="ghost-dark" onclick={save}>{t('encrypt.saveAge')}</Button>
      </div>
      <p class="note">{t('encrypt.textNote')}</p>
    {:else}
      <p class="empty">{t('encrypt.lockedEmpty')}</p>
    {/if}
  </section>
</div>

<style>
  .cols {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    gap: 20px;
    align-items: start;
  }
  .left {
    display: flex;
    flex-direction: column;
    gap: 16px;
    padding: 24px;
  }
  h2 {
    font-size: var(--fs-lg);
    font-weight: 700;
  }
  .msg {
    height: auto;
    min-height: 200px;
    resize: vertical;
    font-family: var(--font-sans);
    line-height: 1.5;
    padding: 12px 14px;
  }
  .with {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }
  .lbl {
    font-weight: 600;
    font-size: var(--fs-md);
  }
  .seg {
    min-width: 220px;
  }
  .out {
    background: var(--side-bg);
    border-color: var(--side-border);
    color: #fff;
    padding: 24px;
    display: flex;
    flex-direction: column;
    gap: 16px;
    min-height: 300px;
  }
  .out h2 {
    color: #fff;
  }
  .oh {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 10px;
  }
  .pill {
    padding: 3px 10px;
    border-radius: var(--radius-pill);
    background: rgba(255, 255, 255, 0.12);
    font-size: var(--fs-sm);
    font-weight: 600;
  }
  .code {
    margin: 0;
    padding: 14px;
    max-height: 320px;
    overflow: auto;
    border-radius: var(--radius-md);
    background: #0c0f14;
    color: #c8cfdb;
    font-family: var(--font-mono);
    font-size: var(--fs-sm);
    line-height: 1.55;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    border: 0;
    width: 100%;
    resize: none;
  }
  .acts {
    display: flex;
    gap: 10px;
  }
  .acts :global(.ghost-dark) {
    background: transparent;
    color: #fff;
    border-color: rgba(255, 255, 255, 0.35);
  }
  .note,
  .empty {
    font-size: var(--fs-13);
    color: #aeb5c1;
    line-height: 1.5;
  }
  @media (max-width: 980px) {
    .cols {
      grid-template-columns: 1fr;
    }
  }
</style>
