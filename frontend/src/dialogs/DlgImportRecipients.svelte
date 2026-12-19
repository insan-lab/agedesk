<script lang="ts">
  // Import a recipients.txt (age -R format, comments allowed): every line is
  // validated in Go; the result lists added keys, keys already in Contacts
  // and skipped lines with the reason (D-033). Optionally saves them all as
  // a group (the mixing rule applies: a mixed file can't become a group).
  import { api, call, type app } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import type { AppError } from '../lib/errors';
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import FilePick from '../components/FilePick.svelte';
  import TextField from '../components/TextField.svelte';
  import Checkbox from '../components/Checkbox.svelte';
  import Alert from '../components/Alert.svelte';

  interface Props {
    open: boolean;
    defaultGroup?: string;
    onclose: () => void;
    ondone: (r: app.FileImport, path: string) => void;
  }
  let { open, defaultGroup = '', onclose, ondone }: Props = $props();
  let path = $state('');
  let makeGroup = $state(true);
  let group = $state('');
  let busy = $state(false);
  let error = $state<AppError | null>(null);
  let result = $state<app.FileImport | null>(null);

  $effect(() => {
    if (open) {
      path = '';
      group = defaultGroup || t('importRec.defaultGroup');
      makeGroup = true;
      error = null;
      result = null;
    }
  });

  async function run() {
    if (!path) return void (error = { kind: 'no-file-chosen', message: 'errors.no-file-chosen.message', next: 'errors.no-file-chosen.next' });
    busy = true;
    error = null;
    try {
      result = await call(api.Contacts.ImportFile(path, t('importRec.prefix'), makeGroup ? group.trim() : ''));
      ondone(result, path);
    } catch (e) {
      error = e as AppError;
    } finally {
      busy = false;
    }
  }
  const fileName = $derived(path.split(/[\\/]/).pop() ?? '');
</script>

<Dialog {open} title={t('importRec.title')} description={t('importRec.text')} {busy} {onclose}>
  {#if !result}
    <FilePick bind:value={path} what="recipients.txt" title={t('importRec.pick')} filters={[{ displayName: 'Text', pattern: '*.txt' }]} />
    <Checkbox bind:checked={makeGroup}>{t('importRec.makeGroup')}</Checkbox>
    {#if makeGroup}<TextField bind:value={group} label={t('importRec.groupName')} maxlength={80} />{/if}
    {#if error}<Alert {error} />{/if}
  {:else}
    <div class="res" aria-live="polite">
      <Alert tone={result.added.length ? 'success' : 'info'} icon title={t('importRec.added', { count: result.added.length, file: fileName })}>
        {#if result.duplicates.length}{t('importRec.dups', { count: result.duplicates.length, names: result.duplicates.join(', ') })}{/if}
      </Alert>
      {#if result.group}
        <p class="line">{t('importRec.groupMade', { name: result.group.name, count: result.group.keys })}</p>
      {/if}
      {#if result.groupError}
        <Alert error={result.groupError} />
      {/if}
      {#if result.skipped.length}
        <h3>{t('importRec.skippedTitle', { count: result.skipped.length })}</h3>
        <ul class="skips">
          {#each result.skipped as s (s.line)}
            <li>
              <strong>{t('importRec.line', { line: s.line })}</strong>
              {t(`errors.${s.kind}.message`)}{#if s.type} ({s.type}){/if}
            </li>
          {/each}
        </ul>
      {/if}
    </div>
  {/if}
  {#snippet footer()}
    {#if result}
      <Button variant="primary" onclick={onclose}>{t('dialog.done')}</Button>
    {:else}
      <Button onclick={onclose} disabled={busy}>{t('dialog.cancel')}</Button>
      <Button variant="primary" loading={busy} onclick={run}>{t('importRec.submit')}</Button>
    {/if}
  {/snippet}
</Dialog>

<style>
  .res {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .line {
    font-size: var(--fs-md);
  }
  h3 {
    font-size: var(--fs-md);
    font-weight: 700;
  }
  .skips {
    margin: 0;
    padding-left: 18px;
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-size: var(--fs-13);
    color: var(--text-2);
    max-height: 200px;
    overflow: auto;
  }
</style>
