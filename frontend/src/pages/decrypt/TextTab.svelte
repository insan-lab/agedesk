<script lang="ts">
  // Decrypt → Text (DecryptText.dc.html): paste a locked message, read it in a
  // read-only area. The message is secret: "Copy" uses the secret clipboard
  // (cleared after the set time), "Hide" and leaving the screen drop it, and
  // it hides itself after two minutes. Nothing is saved unless you choose Save.
  import { onDestroy, onMount } from 'svelte';
  import { devParam } from '../../lib/dev';
  import { api, call, type app } from '../../lib/api';
  import { t } from '../../lib/i18n.svelte';
  import { navigate, session } from '../../lib/session.svelte';
  import { saveFile } from '../../lib/files';
  import { isArmoredText, isCompleteArmor } from '../../lib/decrypt';
  import { toast, toastError } from '../../lib/toasts.svelte';
  import type { ErrorActionId } from '../../lib/errorActions';
  import type { AppError } from '../../lib/errors';
  import Button from '../../components/Button.svelte';
  import Badge from '../../components/Badge.svelte';
  import ErrorCard from '../../components/ErrorCard.svelte';
  import PassphraseInput from '../../components/PassphraseInput.svelte';

  const HIDE_AFTER_MS = 120_000;
  const uid = $props.id();

  let text = $state('');
  let passphrase = $state('');
  let askPass = $state(false);
  let busy = $state(false);
  let error = $state<AppError | null>(null);
  let result = $state<app.DecryptedText | null>(null);
  let timer: ReturnType<typeof setTimeout> | undefined;

  const detected = $derived(isArmoredText(text));
  const wrongPass = $derived(error?.kind === 'wrong-passphrase');

  onMount(() => {
    // Screenshot preset (mock builds only): ?ctext=1 pastes a message.
    if (devParam('ctext')) text = '-----BEGIN AGE ENCRYPTED FILE-----\nYWdlLWVuY3J5cHRpb24ub3JnL3YxCi0+IHNjcnlwdCBQa3R\n-----END AGE ENCRYPTED FILE-----\n';
  });

  async function paste() {
    try {
      text = await navigator.clipboard.readText();
      if (isCompleteArmor(text)) unlock();
    } catch {
      /* the webview may not allow reading the clipboard: the user pastes with Ctrl+V */
    }
  }
  function onpaste() {
    // The textarea's own paste updates `text` after this event.
    setTimeout(() => isCompleteArmor(text) && !result && unlock(), 0);
  }
  function clear() {
    text = '';
    hide();
    error = null;
    askPass = false;
    passphrase = '';
  }
  function hide() {
    clearTimeout(timer);
    result = null;
  }

  async function unlock() {
    if (busy || !text.trim()) return;
    busy = true;
    error = null;
    hide();
    try {
      result = await call(api.Crypto.DecryptText({ text, passphrase } as app.DecryptTextRequest));
      passphrase = '';
      askPass = false;
      timer = setTimeout(hide, HIDE_AFTER_MS);
    } catch (e) {
      const err = e as AppError;
      error = err;
      if (err.kind === 'passphrase-required' || err.kind === 'wrong-passphrase') {
        askPass = true;
        passphrase = '';
      }
    } finally {
      busy = false;
    }
  }

  async function copy() {
    if (!result) return;
    try {
      await call(api.Clipboard.CopySecret(result.text));
      toast('success', 'decrypt.text.copied', { seconds: session.settings?.clipboardClearSeconds ?? 45 });
    } catch (e) {
      toastError(e as AppError);
    }
  }
  async function save() {
    if (!result) return;
    try {
      const p = await saveFile(t('decrypt.text.saveTitle'), 'message.txt', [{ displayName: 'Text', pattern: '*.txt' }]);
      if (!p) return;
      await call(api.Crypto.SavePlainText(result.text, p, false));
      toast('success', 'decrypt.text.saved');
    } catch (e) {
      toastError(e as AppError);
    }
  }

  function onAction(id: ErrorActionId) {
    if (id === 'unlock') navigate('unlock');
    else if (id === 'passphrase') askPass = true;
    else if (id === 'retry') unlock();
  }

  // Gone when the vault locks and when leaving this screen.
  $effect(() => {
    if (!session.vault.unlocked) hide();
  });
  onDestroy(() => {
    clearTimeout(timer);
    result = null;
    passphrase = '';
  });
</script>

<div class="stack">
  <section class="card" aria-labelledby="{uid}-in">
    <div class="head">
      <h2 id="{uid}-in">{t('decrypt.text.locked')}</h2>
      {#if detected}<span class="tag">{t('decrypt.text.detected')}</span>{/if}
    </div>
    <textarea
      class="field-input msg"
      rows="8"
      aria-labelledby="{uid}-in"
      placeholder={t('decrypt.text.placeholder')}
      bind:value={text}
      {onpaste}
      spellcheck="false"
    ></textarea>
    <div class="row">
      <Button onclick={paste}>{t('decrypt.text.paste')}</Button>
      <Button onclick={clear} disabled={!text && !result}>{t('decrypt.text.clear')}</Button>
      <span class="grow"></span>
      <Button variant="primary" onclick={unlock} loading={busy} disabled={!text.trim()}>{t('decrypt.text.unlock')}</Button>
    </div>
    <p class="hint">{t('decrypt.text.hint')}</p>

    {#if askPass}
      <form
        class="pass"
        onsubmit={(e) => {
          e.preventDefault();
          unlock();
        }}
      >
        <PassphraseInput bind:value={passphrase} label={t('dlgpass.label')} autocomplete="current-password" autofocus invalid={wrongPass} />
        {#if wrongPass}<p class="bad" role="alert">{t('dlgpass.wrong')}</p>{/if}
        <div><Button variant="primary" type="submit" loading={busy} disabled={!passphrase}>{t('dlgpass.unlock')}</Button></div>
      </form>
    {/if}

    {#if error && !(askPass && (error.kind === 'passphrase-required' || wrongPass))}
      <ErrorCard {error} onaction={onAction} />
    {/if}
  </section>

  {#if result}
    <section class="card out" aria-labelledby="{uid}-out">
      <div class="head">
        <h2 id="{uid}-out">{t('decrypt.text.message')}</h2>
        <span class="by">
          {result.passphrase ? t('decrypt.text.withPass') : t('decrypt.text.withKey', { name: result.openedWith ?? '' })}
          {#if result.openedClass === 'yes'}<Badge kind="pq" />{:else if result.openedClass === 'no'}<Badge kind="classic" />{:else if result.passphrase}<Badge kind="passphrase" />{/if}
        </span>
      </div>
      <textarea class="field-input msg plain" rows="8" readonly aria-labelledby="{uid}-out" value={result.text}></textarea>
      <div class="row">
        <Button variant="primary" onclick={copy}>{t('decrypt.text.copy')}</Button>
        <Button onclick={hide}>{t('decrypt.hide')}</Button>
        <Button onclick={save}>{t('decrypt.text.save')}</Button>
      </div>
      <p class="hint">{t('decrypt.text.note')}</p>
    </section>
  {/if}
</div>

<style>
  .stack {
    display: flex;
    flex-direction: column;
    gap: 16px;
    max-width: 860px;
  }
  .card {
    padding: 22px;
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
  h2 {
    font-size: var(--fs-lg);
    font-weight: 700;
  }
  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
  }
  .tag {
    font-size: var(--fs-13);
    font-weight: 600;
    color: var(--accent-text);
    background: var(--accent-soft);
    padding: 3px 10px;
    border-radius: var(--radius-pill);
  }
  .by {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    font-size: var(--fs-13);
    color: var(--text-muted);
  }
  .msg {
    width: 100%;
    min-height: 170px;
    resize: vertical;
    font-family: var(--font-mono);
    font-size: var(--fs-13);
    line-height: 1.55;
  }
  .plain {
    background: var(--surface-2);
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
  }
  .grow {
    flex: 1;
  }
  .hint {
    font-size: var(--fs-13);
    color: var(--text-muted);
    line-height: 1.5;
  }
  .pass {
    display: flex;
    flex-direction: column;
    gap: 10px;
    max-width: 420px;
  }
  .bad {
    color: var(--danger);
    font-size: var(--fs-13);
    font-weight: 600;
  }
  :global([data-theme='dark']) .bad {
    color: var(--danger-text);
  }
</style>
