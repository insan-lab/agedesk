<script lang="ts" module>
  export type ImportTab = 'backup' | 'paste' | 'ssh' | 'paper' | 'hardware';
</script>

<script lang="ts">
  // The tabs of "Import a key" (DlgImport.dc.html) plus a Hardware tab
  // (OQ-26: a YubiKey or other plugin key is added from the identity its
  // plugin printed). Secrets typed or pasted here go to Go in the call and
  // the fields are cleared right after. Files are read by Go (paths only).
  import type { Snippet } from 'svelte';
  import { onMount } from 'svelte';
  import { api, call, type app } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import type { AppError } from '../lib/errors';
  import Tabs from './Tabs.svelte';
  import FilePick from './FilePick.svelte';
  import PassphraseInput from './PassphraseInput.svelte';
  import TextField from './TextField.svelte';
  import Alert from './Alert.svelte';
  import ChoiceCard from './ChoiceCard.svelte';

  interface Props {
    tabs?: ImportTab[];
    initial?: ImportTab;
    footer: Snippet<[() => void, boolean]>;
    onimported: (r: app.ImportResult) => void;
    onbusy?: (busy: boolean) => void;
  }
  let { tabs = ['backup', 'paste', 'ssh', 'paper', 'hardware'], initial, footer, onimported, onbusy }: Props = $props();
  const uid = $props.id();

  let tab = $state<ImportTab>((() => initial ?? tabs[0])());
  let path = $state('');
  let pubPath = $state('');
  let pass = $state('');
  let text = $state('');
  let label = $state('');
  let paperMode = $state<'type' | 'photo'>('type');
  let busy = $state(false);
  let error = $state<AppError | null>(null);
  let plugins = $state<app.PluginDTO[]>([]);

  $effect(() => onbusy?.(busy));
  const encryptedText = $derived(/-----BEGIN AGE ENCRYPTED FILE-----/.test(text));

  onMount(() => {
    if (tabs.includes('hardware')) {
      call(api.Plugins.List()).then((p) => (plugins = p), () => {});
    }
  });

  function select(id: string) {
    tab = id as ImportTab;
    path = '';
    pubPath = '';
    pass = '';
    text = '';
    error = null;
  }

  function need(kind: string): AppError {
    return { kind, message: `errors.${kind}.message`, next: `errors.${kind}.next` };
  }

  async function submit() {
    if (busy) return;
    error = null;
    const opt = {
      filePassphrase: '',
      sshPassphrase: '',
      sshPublicKeyPath: '',
      defaultLabel: label.trim() || t(`import.defaultLabel.${tab}`),
      fromBackup: tab === 'backup' || tab === 'paper',
    } as app.ImportOptions;
    let job: Promise<app.ImportResult>;
    if (tab === 'backup') {
      if (!path) return void (error = need('no-file-chosen'));
      if (!pass) return void (error = need('empty-passphrase'));
      opt.filePassphrase = pass;
      job = api.Keys.ImportFile(path, opt);
    } else if (tab === 'ssh') {
      if (!path) return void (error = need('no-file-chosen'));
      opt.sshPassphrase = pass;
      opt.sshPublicKeyPath = pubPath;
      job = api.Keys.ImportFile(path, opt);
    } else if (tab === 'paper' && paperMode === 'photo') {
      if (!path) return void (error = need('no-file-chosen'));
      job = api.Keys.ImportQRImage(path, opt);
    } else if (tab === 'hardware' && path && !text.trim()) {
      job = api.Keys.ImportFile(path, opt);
    } else {
      if (!text.trim()) return void (error = need('no-keys-found'));
      if (encryptedText) {
        if (!pass) return void (error = need('empty-passphrase'));
        opt.filePassphrase = pass;
      }
      job = api.Keys.ImportText(text, opt);
    }
    busy = true;
    // The secret inputs are handed over; drop our copies now.
    text = '';
    pass = '';
    try {
      const r = await call(job);
      if (r.added.length === 0 && r.duplicates > 0) {
        error = need('duplicate-key');
        return;
      }
      onimported(r);
    } catch (e) {
      error = e as AppError;
    } finally {
      busy = false;
    }
  }
</script>

{#if tabs.length > 1}
  <Tabs idBase={uid} label={t('import.tabsLabel')} value={tab} onchange={select} tabs={tabs.map((id) => ({ id, label: t(`import.tab.${id}`) }))} />
{/if}

<div class="panel" id="{uid}-panel" role={tabs.length > 1 ? 'tabpanel' : undefined} aria-labelledby={tabs.length > 1 ? `${uid}-tab-${tab}` : undefined}>
  {#if tab === 'backup'}
    <FilePick bind:value={path} what="key-backup.age" title={t('import.pickBackup')} filters={[{ displayName: 'age', pattern: '*.age;*.txt' }]} />
    <PassphraseInput bind:value={pass} label={t('import.backupPass')} autocomplete="off" disabled={busy} />
    <p class="hint">{t('import.backupPassHint')}</p>
  {:else if tab === 'paste'}
    <TextField bind:value={text} label={t('import.pasteLabel')} multiline rows={5} mono hint={t('import.pasteHint')} />
    {#if encryptedText}
      <PassphraseInput bind:value={pass} label={t('import.filePass')} autocomplete="off" disabled={busy} />
    {/if}
    <TextField bind:value={label} label={t('import.name')} hint={t('import.nameHint')} placeholder={t('import.defaultLabel.paste')} />
  {:else if tab === 'ssh'}
    <FilePick bind:value={path} what="id_ed25519" title={t('import.pickSSH')} />
    <div class="sub">
      <span class="sublbl">{t('import.sshPub')}</span>
      <FilePick bind:value={pubPath} what="id_ed25519.pub" title={t('import.pickSSHPub')} filters={[{ displayName: '.pub', pattern: '*.pub' }]} />
    </div>
    <PassphraseInput bind:value={pass} label={t('import.sshPass')} autocomplete="off" disabled={busy} />
    <p class="hint">{t('import.sshPassHint')}</p>
    <TextField bind:value={label} label={t('import.name')} placeholder={t('import.defaultLabel.ssh')} />
  {:else if tab === 'paper'}
    <div class="choices" role="radiogroup" aria-label={t('import.paperHow')}>
      <ChoiceCard name="{uid}-pm" value="type" bind:group={paperMode} title={t('import.paperType')} onselect={() => (path = '')} />
      <ChoiceCard name="{uid}-pm" value="photo" bind:group={paperMode} title={t('import.paperPhoto')} onselect={() => (text = '')} />
    </div>
    {#if paperMode === 'type'}
      <TextField bind:value={text} label={t('import.paperKey')} mono hint={t('import.paperKeyHint')} placeholder="AGE-SECRET-KEY-PQ-1…" />
    {:else}
      <FilePick bind:value={path} what={t('import.qrPicture')} title={t('import.pickQR')} filters={[{ displayName: 'Images', pattern: '*.png;*.jpg;*.jpeg;*.gif;*.webp' }]} />
      <p class="hint">{t('import.qrHint')}</p>
    {/if}
    <TextField bind:value={label} label={t('import.name')} placeholder={t('import.defaultLabel.paper')} />
  {:else}
    <Alert tone="info">{t('import.hwIntro')}</Alert>
    {#if plugins.length}
      <ul class="plugs" aria-label={t('import.hwFound')}>
        {#each plugins as p (p.name)}
          <li><strong>age-plugin-{p.name}</strong> <span class="mono">{p.path}</span> <span class="trust {p.trust}">{t(`plugins.trust.${p.trust}`)}</span></li>
        {/each}
      </ul>
    {:else}
      <p class="hint">{t('import.hwNone')}</p>
    {/if}
    <TextField bind:value={text} label={t('import.hwIdentity')} multiline rows={3} mono hint={t('import.hwIdentityHint')} placeholder="AGE-PLUGIN-YUBIKEY-1…" />
    <div class="sub">
      <span class="sublbl">{t('import.hwFile')}</span>
      <FilePick bind:value={path} what="identity.txt" title={t('import.pickIdentity')} />
    </div>
    <TextField bind:value={label} label={t('import.name')} placeholder={t('import.defaultLabel.hardware')} />
    <Alert tone="warn">{t('import.hwClassic')}</Alert>
  {/if}
  {#if error}<Alert {error} />{/if}
</div>
{@render footer(submit, busy)}

<style>
  .panel {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
  .hint {
    margin-top: -6px;
    font-size: var(--fs-sm);
    color: var(--text-muted);
    line-height: 1.45;
  }
  .sub {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .sublbl {
    font-size: var(--fs-md);
    font-weight: 600;
  }
  .choices {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 10px;
  }
  .plugs {
    margin: 0;
    padding: 0;
    list-style: none;
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-size: var(--fs-13);
  }
  .plugs li {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    align-items: baseline;
  }
  .mono {
    font-family: var(--font-mono);
    font-size: var(--fs-sm);
    color: var(--text-muted);
    overflow-wrap: anywhere;
  }
  .trust {
    font-size: var(--fs-sm);
    font-weight: 600;
  }
  .trust.approved {
    color: var(--accent-text);
  }
  .trust.unknown,
  .trust.changed {
    color: var(--warn-text);
  }
</style>
