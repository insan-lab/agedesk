<script lang="ts">
  // Encrypted backup file (Backup.dc.html): a generated 10-word passphrase
  // (OQ-10), strength ≥ policy, different from the vault passphrase (E-23,
  // enforced in Go), then an optional check that the saved backup opens:
  // the user types the words they wrote down (CheckBackup in Go).
  import type { Snippet } from 'svelte';
  import { api, call, type app } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import { saveFile } from '../lib/files';
  import { backupFileName, isSSH } from '../lib/keys';
  import { advanced } from '../lib/session.svelte';
  import type { AppError } from '../lib/errors';
  import PassphraseInput from './PassphraseInput.svelte';
  import Checkbox from './Checkbox.svelte';
  import Alert from './Alert.svelte';

  interface Props {
    keyInfo: app.KeyDTO;
    /** footer(save, busy, phase, skipCheck): the caller renders its buttons */
    footer: Snippet<[() => void, boolean, 'form' | 'verify', () => void]>;
    ondone: (r: { path: string; tested: boolean }) => void;
  }
  let { keyInfo, footer, ondone }: Props = $props();
  const BACKUP_WORDS = 10;

  let pass = $state('');
  let confirm = $state('');
  let generated = $state(false);
  let verify = $state(true);
  let armored = $state(false);
  let busy = $state(false);
  let error = $state<AppError | null>(null);
  let phase = $state<'form' | 'verify'>('form');
  let savedPath = $state('');
  let check = $state('');

  const needConfirm = $derived(!generated && pass.length > 0);

  async function save() {
    if (busy) return;
    error = null;
    if (phase === 'verify') return runCheck();
    if (!pass) {
      error = { kind: 'empty-passphrase', message: 'errors.empty-passphrase.message', next: 'errors.empty-passphrase.next' };
      return;
    }
    const path = await saveFile(t('backup.saveTitle'), backupFileName(keyInfo.label), [{ displayName: 'age', pattern: '*.age' }]).catch(
      (e) => ((error = e as AppError), ''),
    );
    if (!path) return;
    busy = true;
    const p = pass;
    const c = generated ? pass : confirm;
    try {
      await call(api.Keys.ExportBackup([keyInfo.id], p, c, path, armored));
      savedPath = path;
      // Drop the words from memory: the check must use what was written down.
      pass = '';
      confirm = '';
      if (verify) phase = 'verify';
      else ondone({ path, tested: false });
    } catch (e) {
      error = e as AppError;
    } finally {
      busy = false;
    }
  }

  async function runCheck() {
    if (!check) {
      error = { kind: 'empty-passphrase', message: 'errors.empty-passphrase.message', next: 'errors.backup-check.next' };
      return;
    }
    busy = true;
    const p = check;
    check = '';
    try {
      await call(api.Keys.CheckBackup(keyInfo.id, savedPath, p));
      ondone({ path: savedPath, tested: true });
    } catch (e) {
      error = e as AppError;
    } finally {
      busy = false;
    }
  }

  function skipCheck() {
    ondone({ path: savedPath, tested: false });
  }
</script>

{#if phase === 'form'}
  <PassphraseInput
    bind:value={pass}
    label={t('backup.passphrase')}
    words={BACKUP_WORDS}
    strength
    inlineGenerator
    generateOnMount
    autocomplete="new-password"
    tip={generated ? t('backup.writeDown', { count: BACKUP_WORDS }) : t('backup.differs')}
    ongenerate={() => (generated = true)}
  />
  {#if needConfirm}
    <PassphraseInput bind:value={confirm} label={t('backup.confirm')} autocomplete="new-password" />
  {/if}
  {#if isSSH(keyInfo)}
    <Alert tone="info">{t('backup.sshNote')}</Alert>
  {/if}
  <Checkbox bind:checked={verify}>{t('backup.verify')}</Checkbox>
  {#if advanced()}
    <Checkbox bind:checked={armored}>{t('backup.armored')}</Checkbox>
  {/if}
{:else}
  <Alert tone="success" icon title={t('backup.savedTitle')}>{t('backup.savedTo', { path: savedPath })}</Alert>
  <PassphraseInput bind:value={check} label={t('backup.checkLabel')} autocomplete="off" autofocus />
  <p class="hint">{t('backup.checkHint')}</p>
{/if}
{#if error}<Alert {error} />{/if}
{@render footer(save, busy, phase, skipCheck)}

<style>
  .hint {
    font-size: var(--fs-13);
    color: var(--text-muted);
    line-height: 1.5;
  }
</style>
