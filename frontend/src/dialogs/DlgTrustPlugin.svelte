<script lang="ts">
  // First use of a plugin binary (OQ-14): show its name, full path and
  // SHA-256, then approve exactly that hash. Plugins that aren't installed
  // only get an explanation.
  import { api, call, type app } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import type { AppError } from '../lib/errors';
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import Alert from '../components/Alert.svelte';

  interface Props {
    open: boolean;
    plugins: app.PluginDTO[];
    onclose: (approved: boolean) => void;
  }
  let { open, plugins, onclose }: Props = $props();
  let busy = $state(false);
  let error = $state<AppError | null>(null);
  const installed = $derived(plugins.filter((p) => p.trust !== 'missing'));
  const missing = $derived(plugins.filter((p) => p.trust === 'missing'));

  async function allow() {
    busy = true;
    error = null;
    try {
      for (const p of installed) await call(api.Plugins.Approve(p.name, p.sha256));
      onclose(true);
    } catch (e) {
      error = e as AppError;
    } finally {
      busy = false;
    }
  }
</script>

<Dialog {open} title={t('trust.title')} description={t('trust.text')} role="alertdialog" {busy} onclose={() => onclose(false)}>
  {#each installed as p (p.name)}
    <dl class="plug">
      <div><dt>{t('trust.plugin')}</dt><dd><strong>age-plugin-{p.name}</strong>{#if p.trust === 'changed'} · <span class="warn">{t('trust.changed')}</span>{/if}</dd></div>
      <div><dt>{t('trust.path')}</dt><dd class="mono">{p.path}</dd></div>
      <div><dt>{t('trust.sha')}</dt><dd class="mono">{p.sha256}</dd></div>
    </dl>
  {/each}
  {#if installed.length}
    <Alert tone="warn">{t('trust.warn')}</Alert>
  {/if}
  {#each missing as p (p.name)}
    <Alert tone="info" title={t('trust.missingTitle', { name: p.name })}>{t('trust.missingText', { name: p.name })}</Alert>
  {/each}
  {#if error}<Alert {error} />{/if}
  {#snippet footer()}
    {#if installed.length}
      <Button onclick={() => onclose(false)} disabled={busy}>{t('trust.notNow')}</Button>
      <Button variant="primary" loading={busy} onclick={allow}>{t('trust.allow')}</Button>
    {:else}
      <Button variant="primary" onclick={() => onclose(false)}>{t('dialog.ok')}</Button>
    {/if}
  {/snippet}
</Dialog>

<style>
  .plug {
    margin: 0;
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding: 14px 16px;
    border-radius: var(--radius-md);
    background: var(--surface-2);
    border: 1px solid var(--border);
    font-size: var(--fs-13);
  }
  .plug div {
    display: grid;
    grid-template-columns: 90px 1fr;
    gap: 10px;
  }
  dt {
    color: var(--text-muted);
  }
  dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .mono {
    font-family: var(--font-mono);
    font-size: var(--fs-sm);
  }
  .warn {
    color: var(--warn-text);
    font-weight: 600;
  }
</style>
