<script lang="ts">
  // One consistent error (Errors.dc.html): a title if the kind has one, what
  // happened, what to do next, buttons for the next step, and the exact
  // technical text in a small "for IT" line (D-027). Used for every kind.
  import { api, call } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import { errorParams, type AppError } from '../lib/errors';
  import { errorActions, pageActions, type ErrorActionId } from '../lib/errorActions';
  import { incoming } from '../lib/incoming.svelte';
  import { navigate } from '../lib/session.svelte';
  import { toast, toastError } from '../lib/toasts.svelte';
  import Button from './Button.svelte';
  import DlgTrustPlugin from '../dialogs/DlgTrustPlugin.svelte';
  import Icon from './Icon.svelte';

  interface Props {
    error: AppError;
    /** the file the error is about (for "Check this file") */
    path?: string;
    /** handles the page's own actions (unlock, passphrase, retry, folder); a button shows only if it does */
    onaction?: (id: ErrorActionId) => void;
    compact?: boolean;
  }
  let { error, path, onaction, compact = false }: Props = $props();

  let trustOpen = $state(false);
  const params = $derived(errorParams(error));
  const trustable = $derived((error.kind === 'plugin-not-trusted' || error.kind === 'plugin-changed') && !!error.params?.sha256);
  const titleKey = $derived(`errors.${error.kind}.title`);
  const title = $derived(t(titleKey) !== titleKey ? t(titleKey) : '');
  const ids = $derived(errorActions(error).filter((id) => !pageActions.includes(id) || !!onaction));
  const actions = $derived(ids.filter((id) => id !== 'check' || !!path));

  async function copyKey() {
    try {
      const me = await call(api.Contacts.Me());
      if (!me.length) return navigate('keys');
      await call(api.Clipboard.CopyPublic(me[0].text));
      toast('success', 'errcard.copiedKey');
    } catch (e) {
      toastError(e as AppError);
    }
  }
  async function copyText(key: string, ok: string) {
    try {
      await call(api.Clipboard.CopyPublic(t(key, { file: path?.split(/[\\/]/).pop() ?? '' })));
      toast('success', ok);
    } catch (e) {
      toastError(e as AppError);
    }
  }

  function run(id: ErrorActionId) {
    switch (id) {
      case 'copyKey':
        return copyKey();
      case 'check':
        if (path) incoming.paths = [path];
        return navigate('inspect');
      case 'importKey':
        return navigate('keys');
      case 'plugins':
        return trustable ? (trustOpen = true) : navigate('settings');
      case 'askCopy':
        return copyText('errcard.askCopyText', 'errcard.copiedRequest');
      case 'copyDetails':
        return copyText('errcard.detailsText', 'errcard.copiedDetails').then(() =>
          error.technical ? call(api.Clipboard.CopyPublic(`${error.kind}: ${error.technical}`)) : undefined,
        );
      default:
        onaction?.(id);
    }
  }
</script>

<div class="errcard" class:compact role="alert">
  <span class="ic"><Icon name="alert" size={20} stroke={2.2} /></span>
  <div class="body">
    {#if title}<strong class="title">{title}</strong>{/if}
    <p class="msg" class:strong={!title}>{t(error.message, params)}</p>
    <p class="next">{t(error.next, params)}</p>
    {#if actions.length}
      <div class="actions">
        {#each actions as id, i (id)}
          <Button size="sm" variant={i === 0 ? 'primary' : 'secondary'} onclick={() => run(id)}>{t(`errcard.action.${id}`)}</Button>
        {/each}
      </div>
    {/if}
    {#if error.technical}
      <p class="tech"><span class="tl">{t('errors.technical')}:</span> <code>{error.technical}</code></p>
    {/if}
  </div>
</div>

{#if trustable}
  <DlgTrustPlugin
    open={trustOpen}
    plugins={[{ name: String(params.plugin), path: String(params.path ?? ''), sha256: String(params.sha256), shadowed: [], trust: error.kind === 'plugin-changed' ? 'changed' : 'unknown' }]}
    onclose={(ok) => {
      trustOpen = false;
      if (ok) onaction?.('retry');
    }}
  />
{/if}

<style>
  .errcard {
    display: flex;
    gap: 12px;
    padding: 16px 18px;
    border-radius: var(--radius-md);
    background: var(--danger-bg);
    border: 1px solid var(--danger-border, var(--border));
    color: var(--danger-text);
    min-width: 0;
  }
  .compact {
    padding: 12px 14px;
  }
  .ic {
    display: inline-flex;
    padding-top: 2px;
    color: var(--danger-text);
  }
  .body {
    display: flex;
    flex-direction: column;
    gap: 6px;
    min-width: 0;
  }
  .title {
    font-size: var(--fs-lg);
    color: var(--text);
  }
  .msg,
  .next {
    font-size: var(--fs-md);
    line-height: 1.5;
    color: var(--text-2);
  }
  .msg.strong {
    font-weight: 600;
    color: var(--text);
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-top: 6px;
  }
  .tech {
    margin-top: 4px;
    font-size: var(--fs-sm);
    color: var(--text-muted);
    overflow-wrap: anywhere;
  }
  code {
    font-family: var(--font-mono);
  }
</style>
