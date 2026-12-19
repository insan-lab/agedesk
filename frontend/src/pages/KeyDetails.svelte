<script lang="ts">
  // Advanced key details (AdvKey.dc.html). "In groups" is derived from real
  // group membership (E-32). Reveal shows the secret as an image for 30 s
  // (OQ-27). Key rotation isn't offered yet (OQ-32: after M4).
  import { onMount } from 'svelte';
  import { api, call, type app } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import { formatDate } from '../lib/format';
  import { canPaper, canSOPS, publicFileName } from '../lib/keys';
  import { saveFile } from '../lib/files';
  import { toast, toastError } from '../lib/toasts.svelte';
  import type { AppError } from '../lib/errors';
  import Button from '../components/Button.svelte';
  import KeyText from '../components/KeyText.svelte';
  import DlgReveal from '../dialogs/DlgReveal.svelte';
  import DlgBackupFile from '../dialogs/DlgBackupFile.svelte';
  import DlgExportPlain from '../dialogs/DlgExportPlain.svelte';
  import DlgText from '../dialogs/DlgText.svelte';

  let { keyInfo, onback, onchanged }: { keyInfo: app.KeyDTO; onback: () => void; onchanged: () => void } = $props();
  let groups = $state<string[]>([]);
  let dialog = $state<'' | 'reveal' | 'backup' | 'sops' | 'rename'>('');

  onMount(async () => {
    try {
      const b = await call(api.Contacts.List());
      const mine = new Set(b.contacts.filter((c) => c.recipient.text === keyInfo.public).map((c) => c.id));
      groups = b.groups.filter((g) => g.members.some((m) => mine.has(m))).map((g) => g.name);
    } catch {
      groups = [];
    }
  });

  const typeKey = $derived(
    keyInfo.type === 'pq' ? 'adv.type.pq' : keyInfo.type === 'x25519' ? 'adv.type.x25519' : keyInfo.type.startsWith('ssh') ? 'adv.type.ssh' : 'adv.type.plugin',
  );
  const prefix = $derived(
    keyInfo.type === 'pq'
      ? 'AGE-SECRET-KEY-PQ-1'
      : keyInfo.type === 'x25519'
        ? 'AGE-SECRET-KEY-1'
        : keyInfo.type === 'plugin'
          ? `AGE-PLUGIN-${(keyInfo.plugin ?? '').toUpperCase()}-1`
          : t('adv.opensshKey'),
  );

  async function exportRecipient() {
    try {
      const p = await saveFile(t('share.saveTitle'), publicFileName(keyInfo.label), [{ displayName: 'Text', pattern: '*.txt' }]);
      if (!p) return;
      await call(api.Keys.SavePublic(keyInfo.id, p, false));
      toast('success', 'share.saved', { path: p });
    } catch (e) {
      toastError(e as AppError);
    }
  }
</script>

<button type="button" class="back" onclick={onback}>‹ {t('page.keys.title')}</button>
<header class="titles">
  <h1>{keyInfo.label}</h1>
  <p>{t('adv.subtitle')}</p>
</header>

<div class="cols">
  <section class="card" aria-labelledby="ak-h">
    <h2 id="ak-h">{t('adv.key')}</h2>
    <dl class="rows">
      <div><dt>{t('adv.typeLabel')}</dt><dd>{t(typeKey, { plugin: keyInfo.plugin ?? '', detail: keyInfo.badge.detail })}</dd></div>
      <div><dt>{t('adv.recipient')}</dt><dd>{#if keyInfo.public}<KeyText value={keyInfo.public} head={30} tail={16} />{:else}{t('keys.noPublic')}{/if}</dd></div>
      <div><dt>{t('adv.shortId')}</dt><dd class="mono">{keyInfo.id}</dd></div>
      {#if keyInfo.sshFingerprint}<div><dt>{t('adv.fingerprint')}</dt><dd class="mono">{keyInfo.sshFingerprint}</dd></div>{/if}
      <div><dt>{t('adv.prefix')}</dt><dd class="mono">{prefix}</dd></div>
      <div><dt>{t('adv.created')}</dt><dd>{formatDate(keyInfo.createdMs)}, {new Date(keyInfo.createdMs).toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' })}</dd></div>
      <div>
        <dt>{t('adv.stored')}</dt>
        <dd>{keyInfo.type.startsWith('ssh') ? t(keyInfo.sshEncrypted ? 'adv.storedSSHEnc' : 'adv.storedSSH') : t('adv.storedVault')}</dd>
      </div>
      <div><dt>{t('adv.groups')}</dt><dd>{groups.length ? groups.join(', ') : t('adv.noGroups')}</dd></div>
    </dl>
    {#if canPaper(keyInfo)}
      <h3>{t('adv.secret')}</h3>
      <div class="secret">
        <span class="mono masked" aria-label={t('adv.maskedAria')}>{prefix} ••••••••••••</span>
        <Button size="sm" onclick={() => (dialog = 'reveal')} aria-haspopup="dialog">{t('adv.reveal')}</Button>
      </div>
      <p class="small">{t('adv.revealNote')}</p>
    {/if}
  </section>

  <section class="card" aria-labelledby="aa-h">
    <h2 id="aa-h">{t('adv.actions')}</h2>
    <Button block class="left" onclick={exportRecipient} disabled={!keyInfo.public}>{t('adv.exportRecipient')}</Button>
    <Button block class="left" onclick={() => (dialog = 'backup')} aria-haspopup="dialog">{t('adv.exportIdentity')}</Button>
    {#if canSOPS(keyInfo)}<Button block class="left" onclick={() => (dialog = 'sops')} aria-haspopup="dialog">{t('keys.addSops')}</Button>{/if}
    <Button block class="left" onclick={() => (dialog = 'rename')} aria-haspopup="dialog">{t('adv.rename')}</Button>
  </section>
</div>

<DlgReveal open={dialog === 'reveal'} {keyInfo} onclose={() => (dialog = '')} />
<DlgBackupFile open={dialog === 'backup'} {keyInfo} onclose={() => (dialog = '')} ondone={() => ((dialog = ''), onchanged())} />
<DlgExportPlain open={dialog === 'sops'} mode="sops" {keyInfo} onclose={() => (dialog = '')} />
<DlgText
  open={dialog === 'rename'}
  title={t('adv.renameTitle')}
  label={t('newKey.name')}
  value={keyInfo.label}
  submitLabel={t('adv.renameSubmit')}
  onclose={() => (dialog = '')}
  onsubmit={async (v) => {
    await call(api.Keys.Rename(keyInfo.id, v));
    dialog = '';
    onchanged();
  }}
/>

<style>
  .back {
    align-self: flex-start;
    border: 0;
    background: transparent;
    padding: 4px 0;
    color: var(--accent-text);
    font-weight: 600;
    cursor: pointer;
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
    grid-template-columns: minmax(0, 1.5fr) minmax(0, 1fr);
    gap: 20px;
    align-items: start;
  }
  h2,
  h3 {
    font-size: var(--fs-15);
    font-weight: 700;
  }
  .rows {
    margin: 0;
    display: flex;
    flex-direction: column;
  }
  .rows div {
    display: flex;
    justify-content: space-between;
    gap: 16px;
    padding: 10px 0;
    border-bottom: 1px solid var(--border);
    font-size: var(--fs-md);
  }
  dt {
    color: var(--text-muted);
    flex-shrink: 0;
  }
  dd {
    margin: 0;
    text-align: right;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .mono {
    font-family: var(--font-mono);
    font-size: var(--fs-sm);
  }
  .secret {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
    padding: 12px 14px;
    border-radius: var(--radius-md);
    background: var(--surface-2);
  }
  .masked {
    color: var(--text-muted);
    letter-spacing: 0.06em;
  }
  .small {
    font-size: var(--fs-sm);
    color: var(--text-muted);
  }
  .card :global(.left) {
    justify-content: flex-start;
  }
  @media (max-width: 1000px) {
    .cols {
      grid-template-columns: 1fr;
    }
  }
</style>
