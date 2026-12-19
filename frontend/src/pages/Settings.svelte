<script lang="ts">
  // Settings (Settings.dc.html) for what exists in M3: auto-lock, clipboard
  // clearing, change vault passphrase, recent activity on/off + clear
  // (OQ-11), theme, language, mode, armor default, SOPS path, plugins with
  // path + SHA-256 + approval (OQ-14), and in Advanced the PQ policy
  // (OQ-09) and decrypted-file permissions (D-039). No "ask before export"
  // checkbox: the passphrase is always required (OQ-28). Explorer/.age
  // association rows arrive with M5.
  import { onMount } from 'svelte';
  import { api, call, type app } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import { advanced, applySettings, applyVault, navigate, session } from '../lib/session.svelte';
  import { devParam } from '../lib/dev';
  import { toast, toastError } from '../lib/toasts.svelte';
  import type { AppError } from '../lib/errors';
  import Button from '../components/Button.svelte';
  import ConfirmDialog from '../components/ConfirmDialog.svelte';
  import DlgChangePass from '../dialogs/DlgChangePass.svelte';
  import DlgTrustPlugin from '../dialogs/DlgTrustPlugin.svelte';

  const lockChoices = [1, 5, 10, 15, 30, 60, 0];
  const clipChoices = [30, 45, 60];
  let plugins = $state<app.PluginDTO[]>([]);
  let sops = $state<app.SOPSInfo | null>(null);
  let dialog = $state<'' | 'pass' | 'clear' | 'trust'>('');
  let trustOne = $state<app.PluginDTO[]>([]);
  let busy = $state(false);
  let error = $state<AppError | null>(null);
  const s = $derived(session.settings);
  const unlocked = $derived(session.vault.unlocked);

  async function loadPlugins() {
    plugins = await call(api.Plugins.List()).catch(() => []);
  }
  onMount(() => {
    loadPlugins();
    call(api.Keys.SOPSPath()).then((x) => (sops = x), () => {});
    const o = devParam('open');
    if (o === 'pass' || o === 'clear') dialog = o;
  });

  async function save(patch: Partial<app.Settings>) {
    if (!s) return;
    try {
      applySettings(await call(api.Settings.Save({ ...s, ...patch } as app.Settings)));
      if ('autoLockMinutes' in patch) applyVault(await call(api.Vault.Status()));
    } catch (e) {
      toastError(e as AppError);
    }
  }
  async function setHistory(on: boolean) {
    try {
      await call(api.Vault.SetHistoryEnabled(on));
      applyVault(await call(api.Vault.Status()));
      toast('success', on ? 'settings.historyOn' : 'settings.historyOff');
    } catch (e) {
      toastError(e as AppError);
    }
  }
  async function clearHistory() {
    busy = true;
    error = null;
    try {
      await call(api.Vault.ClearHistory());
      toast('success', 'settings.historyCleared');
      dialog = '';
    } catch (e) {
      error = e as AppError;
    } finally {
      busy = false;
    }
  }
  async function revoke(p: app.PluginDTO) {
    try {
      await call(api.Plugins.Revoke(p.name));
      toast('success', 'settings.pluginRevoked', { name: p.name });
      loadPlugins();
    } catch (e) {
      toastError(e as AppError);
    }
  }
</script>

<main id="main" class="page" tabindex="-1">
  <header class="titles">
    <h1>{t('page.settings.title')}</h1>
    <p>{t('settings.subtitle')}</p>
  </header>

  {#if s}
    <div class="cols">
      <div class="col">
        <section class="card box" aria-labelledby="sec-h">
          <h2 id="sec-h">{t('settings.security')}</h2>
          <label class="row">
            <span>{t('settings.lockAfter')}</span>
            <select class="field-select" value={String(s.autoLockMinutes)} onchange={(e) => save({ autoLockMinutes: Number(e.currentTarget.value) })}>
              {#each lockChoices as m (m)}<option value={String(m)}>{t(`settings.lock.${m}`)}</option>{/each}
            </select>
          </label>
          <label class="row">
            <span>{t('settings.clearAfter')}</span>
            <select class="field-select" value={String(s.clipboardClearSeconds)} onchange={(e) => save({ clipboardClearSeconds: Number(e.currentTarget.value) })}>
              {#each clipChoices as c (c)}<option value={String(c)}>{t('settings.seconds', { count: c })}</option>{/each}
            </select>
          </label>
          <div class="row">
            <span>{t('settings.changePass')}</span>
            {#if unlocked}
              <Button size="sm" onclick={() => (dialog = 'pass')} aria-haspopup="dialog">{t('settings.change')} ›</Button>
            {:else}
              <button type="button" class="linkish" onclick={() => navigate('unlock')}>{t('settings.unlockFirst')}</button>
            {/if}
          </div>
        </section>

        <section class="card box" aria-labelledby="hist-h">
          <h2 id="hist-h">{t('settings.history')}</h2>
          {#if unlocked}
            <label class="row">
              <span>{t('settings.historyKeep')}</span>
              <input type="checkbox" checked={session.vault.historyEnabled} onchange={(e) => setHistory(e.currentTarget.checked)} />
            </label>
            <div class="row">
              <span class="muted">{t('settings.historyNote')}</span>
              <Button size="sm" onclick={() => (dialog = 'clear')} aria-haspopup="dialog">{t('settings.clearHistory')}</Button>
            </div>
          {:else}
            <div class="row"><span class="muted">{t('settings.historyLocked')}</span></div>
          {/if}
        </section>

        <section class="card box" aria-labelledby="def-h">
          <h2 id="def-h">{t('settings.defaults')}</h2>
          <div class="row">
            <span>{t('settings.newKeys')}</span>
            <span class="val">{t('settings.newKeysValue')}</span>
          </div>
          <label class="row">
            <span>{t('settings.armor')}</span>
            <input type="checkbox" checked={s.armorFiles} onchange={(e) => save({ armorFiles: e.currentTarget.checked })} />
          </label>
          <label class="row">
            <span>{t('settings.theme')}</span>
            <select class="field-select" value={s.theme} onchange={(e) => save({ theme: e.currentTarget.value })}>
              <option value="system">{t('settings.theme.system')}</option>
              <option value="light">{t('settings.theme.light')}</option>
              <option value="dark">{t('settings.theme.dark')}</option>
            </select>
          </label>
          <label class="row">
            <span>{t('settings.language')}</span>
            <select class="field-select" value={s.language} onchange={(e) => save({ language: e.currentTarget.value })}>
              <option value="en">English</option>
              <option value="bn" disabled={s.language !== 'bn'}>বাংলা {t('settings.bnSoon')}</option>
            </select>
          </label>
          <label class="row">
            <span>{t('settings.mode')}</span>
            <select class="field-select" value={s.mode} onchange={(e) => save({ mode: e.currentTarget.value })}>
              <option value="simple">{t('sidebar.simple')}</option>
              <option value="advanced">{t('sidebar.advanced')}</option>
            </select>
          </label>
        </section>

        {#if advanced()}
          <section class="card box" aria-labelledby="adv-h">
            <h2 id="adv-h">{t('settings.advanced')}</h2>
            <label class="row">
              <span>{t('settings.pqPolicy')}</span>
              <select class="field-select" value={s.pqPolicy} onchange={(e) => save({ pqPolicy: e.currentTarget.value })}>
                <option value="allow-insecure">{t('settings.pq.allow')}</option>
                <option value="allow-only-decrypt">{t('settings.pq.decryptOnly')}</option>
                <option value="yes">{t('settings.pq.yes')}</option>
              </select>
            </label>
            <p class="note">{t(`settings.pqNote.${s.pqPolicy}`)}</p>
            <label class="row">
              <span>{t('settings.private')}</span>
              <input type="checkbox" checked={s.privateOutput} onchange={(e) => save({ privateOutput: e.currentTarget.checked })} />
            </label>
            <p class="note">{t(session.info?.os === 'windows' ? 'settings.privateNoteWin' : 'settings.privateNote')}</p>
          </section>
        {/if}
      </div>

      <div class="col">
        <section class="card box" aria-labelledby="pc-h">
          <h2 id="pc-h">{t('settings.computer')}</h2>
          <div class="row">
            <span>{t('settings.sops')}</span>
            <code class="mono">{sops?.path ?? '…'}</code>
          </div>
          {#if sops?.fromEnv}<p class="note">{t('settings.sopsEnv')}</p>{/if}
          <div class="row">
            <span>{t('settings.dataDir')}</span>
            <code class="mono">{session.info?.dataDir}</code>
          </div>
        </section>

        <section class="card box" aria-labelledby="pl-h">
          <h2 id="pl-h">{t('settings.plugins')}</h2>
          {#if plugins.length === 0}
            <div class="row"><span class="muted">{t('settings.noPlugins')}</span></div>
          {/if}
          {#each plugins as p (p.name)}
            <div class="plug">
              <div class="prow">
                <strong>age-plugin-{p.name}</strong>
                <span class="trust {p.trust}">{t(`plugins.trust.${p.trust}`)}</span>
              </div>
              <code class="mono small">{p.path}</code>
              <code class="mono small" aria-label={t('settings.shaAria', { sha: p.sha256 })}>SHA-256 {p.sha256}</code>
              <div class="pacts">
                {#if p.trust === 'approved'}
                  <Button size="sm" variant="ghost" onclick={() => revoke(p)}>{t('settings.revoke')}</Button>
                {:else}
                  <Button size="sm" onclick={() => ((trustOne = [p]), (dialog = 'trust'))} aria-haspopup="dialog">{t('settings.review')}</Button>
                {/if}
              </div>
            </div>
          {/each}
          <div class="row"><span>age-plugin-pq</span><span class="muted">{t('settings.pqBuiltIn')}</span></div>
        </section>

        <section class="card box" aria-labelledby="ab-h">
          <h2 id="ab-h">{t('settings.about')}</h2>
          <div class="row">
            <span>{t('settings.version', { version: session.info?.version ?? '', age: (session.info?.ageVersion ?? '').replace(/^v/, '') })}</span>
          </div>
          <div class="row">
            <span>{t('settings.network')}</span>
            <span class="good">{t('settings.networkNone')}</span>
          </div>
        </section>
      </div>
    </div>
  {/if}
</main>

<DlgChangePass open={dialog === 'pass'} onclose={() => (dialog = '')} ondone={() => ((dialog = ''), toast('success', 'changePass.done'))} />
<ConfirmDialog
  open={dialog === 'clear'}
  title={t('settings.clearTitle')}
  description={t('settings.clearText')}
  confirmLabel={t('settings.clearHistory')}
  {busy}
  {error}
  onclose={() => (dialog = '')}
  onconfirm={clearHistory}
/>
<DlgTrustPlugin
  open={dialog === 'trust'}
  plugins={trustOne}
  onclose={(ok) => {
    dialog = '';
    if (ok) toast('success', 'trust.allowed');
    loadPlugins();
  }}
/>

<style>
  .page {
    flex: 1;
    min-width: 0;
    padding: 36px 44px;
    display: flex;
    flex-direction: column;
    gap: 22px;
  }
  .titles {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  h1 {
    font-size: var(--fs-hero);
    font-weight: 700;
    letter-spacing: -0.01em;
  }
  .titles p {
    font-size: var(--fs-15);
    color: var(--text-muted);
  }
  .cols {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 20px;
    align-items: start;
  }
  .col {
    display: flex;
    flex-direction: column;
    gap: 20px;
  }
  .box {
    padding: 0;
    gap: 0;
  }
  h2 {
    padding: 18px 18px 6px;
    font-size: var(--fs-15);
    font-weight: 700;
  }
  .row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    min-height: 52px;
    padding: 6px 18px;
    border-top: 1px solid var(--border);
    font-size: var(--fs-md);
  }
  h2 + .row {
    border-top: 0;
  }
  .row input[type='checkbox'] {
    width: 20px;
    height: 20px;
    accent-color: var(--accent);
    flex-shrink: 0;
  }
  .val,
  .muted {
    color: var(--text-muted);
  }
  .muted {
    font-size: var(--fs-13);
  }
  .good {
    color: var(--accent-text);
    font-weight: 600;
    font-size: var(--fs-13);
  }
  .note {
    padding: 0 18px 12px;
    font-size: var(--fs-sm);
    color: var(--text-muted);
    line-height: 1.45;
  }
  .mono {
    font-family: var(--font-mono);
    font-size: var(--fs-sm);
    color: var(--text-muted);
    overflow-wrap: anywhere;
    text-align: right;
  }
  .small {
    text-align: left;
  }
  .linkish {
    border: 0;
    background: transparent;
    color: var(--accent-text);
    font-weight: 600;
    text-decoration: underline;
    cursor: pointer;
  }
  .plug {
    display: flex;
    flex-direction: column;
    gap: 4px;
    padding: 12px 18px;
    border-top: 1px solid var(--border);
  }
  .prow {
    display: flex;
    justify-content: space-between;
    gap: 10px;
    font-size: var(--fs-md);
  }
  .trust {
    font-size: var(--fs-13);
    font-weight: 600;
  }
  .trust.approved {
    color: var(--accent-text);
  }
  .trust.unknown,
  .trust.changed {
    color: var(--warn-text);
  }
  .pacts {
    display: flex;
    justify-content: flex-end;
  }
  @media (max-width: 1000px) {
    .cols {
      grid-template-columns: 1fr;
    }
    .page {
      padding: 28px 24px;
    }
  }
</style>
