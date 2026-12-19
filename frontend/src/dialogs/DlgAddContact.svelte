<script lang="ts">
  // Add a contact (DlgAddContact.dc.html): paste a public key or load it
  // from a file; it's validated live in Go (lenient parsing, secret keys
  // refused and never echoed). Optional group, with groups that would break
  // the mixing rule disabled and explained.
  import { api, call, type app } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import { labelOK } from '../lib/keys';
  import { canJoin, type KeyClass } from '../lib/mixing';
  import { openFile } from '../lib/files';
  import type { AppError } from '../lib/errors';
  import Dialog from '../components/Dialog.svelte';
  import Button from '../components/Button.svelte';
  import TextField from '../components/TextField.svelte';
  import Alert from '../components/Alert.svelte';
  import Icon from '../components/Icon.svelte';

  interface Props {
    open: boolean;
    groups: app.GroupDTO[];
    initialGroup?: string;
    onclose: () => void;
    onadded: (c: app.ContactDTO) => void;
  }
  let { open, groups, initialGroup = '', onclose, onadded }: Props = $props();
  const uid = $props.id();
  let name = $state('');
  let key = $state('');
  let group = $state('');
  let check = $state<app.RecipientCheck | null>(null);
  let busy = $state(false);
  let error = $state<AppError | null>(null);
  let timer: ReturnType<typeof setTimeout> | undefined;
  let seq = 0;

  $effect(() => {
    if (open) {
      name = '';
      key = '';
      group = initialGroup;
      check = null;
      error = null;
    }
  });

  function validate() {
    clearTimeout(timer);
    const v = key;
    if (!v.trim()) {
      check = null;
      return;
    }
    const mine = ++seq;
    timer = setTimeout(async () => {
      const r = await api.Contacts.Validate(v).catch(() => null);
      if (mine === seq) check = r;
    }, 200);
  }

  async function fromFile() {
    try {
      const p = await openFile(t('addContact.pickFile'), [{ displayName: 'Text', pattern: '*.txt;*.pub' }]);
      if (!p) return;
      const r = await call(api.Contacts.ValidateFile(p));
      check = r;
      if (r.valid && r.recipient) {
        key = r.recipient.text;
        if (!name && r.recipient.comment) name = r.recipient.comment;
      }
    } catch (e) {
      error = e as AppError;
    }
  }

  const cls = $derived((check?.recipient?.class ?? '') as KeyClass);
  function blocked(g: app.GroupDTO): boolean {
    return !!cls && canJoin(g.class as KeyClass, cls) === 'mixed';
  }
  const kindLabel = $derived(
    !check?.recipient ? '' : check.recipient.pq ? t('addContact.kind.pq') : check.recipient.class === 'classic' ? t(check.recipient.kind.startsWith('ssh') ? 'addContact.kind.ssh' : 'addContact.kind.classic') : t('addContact.kind.plugin'),
  );

  async function add(e: SubmitEvent) {
    e.preventDefault();
    if (busy) return;
    if (!labelOK(name)) {
      error = { kind: 'invalid-label', message: 'errors.invalid-label.message', next: 'errors.invalid-label.next' };
      return;
    }
    busy = true;
    error = null;
    try {
      const c = await call(api.Contacts.Add(name, key, ''));
      const g = groups.find((x) => x.id === group);
      if (g) {
        try {
          await call(api.Contacts.UpdateGroup(g.id, g.name, [...g.members, c.id]));
        } catch (err) {
          // The contact is saved; tell the user why the group didn't take it.
          error = err as AppError;
          onadded(c);
          return;
        }
      }
      onadded(c);
      onclose();
    } catch (err) {
      error = err as AppError;
    } finally {
      busy = false;
    }
  }
</script>

<Dialog {open} title={t('addContact.title')} description={t('addContact.subtitle')} {busy} {onclose}>
  <form id="{uid}-f" class="stack" onsubmit={add} novalidate>
    <TextField bind:value={name} label={t('addContact.name')} autofocus maxlength={80} />
    <TextField bind:value={key} label={t('addContact.key')} multiline rows={4} mono oninput={validate} placeholder="age1pq1… / ssh-ed25519 …" />
    <button type="button" class="link" onclick={fromFile} aria-haspopup="dialog">{t('addContact.fromFile')}</button>
    {#if check}
      {#if check.valid}
        <div class="status" class:warn={!!check.existingName || check.mine || check.recipient?.class !== 'pq'} role="status">
          <Icon name={check.existingName || check.mine ? 'info' : 'check'} stroke={2.2} />
          <span>
            {kindLabel}
            {#if check.mine}{t('addContact.mine')}{:else if check.existingName}{t('addContact.existing', { name: check.existingName })}{:else}{t('addContact.new')}{/if}
            {#if check.recipient?.fingerprint}<span class="fp">{check.recipient.fingerprint}</span>{/if}
          </span>
        </div>
        {#if check.recipient?.class === 'classic'}<Alert tone="warn">{t('addContact.classicNote')}</Alert>{/if}
      {:else if check.error}
        <Alert error={check.error} />
      {/if}
    {/if}
    {#if groups.length}
      <label class="row">
        {t('addContact.group')}
        <select class="field-select" bind:value={group}>
          <option value="">{t('addContact.noGroup')}</option>
          {#each groups as g (g.id)}
            <option value={g.id} disabled={blocked(g)}>{g.name}{blocked(g) ? ` — ${t('addContact.cantMix')}` : ''}</option>
          {/each}
        </select>
      </label>
    {/if}
    {#if error}<Alert {error} />{/if}
  </form>
  {#snippet footer()}
    <Button onclick={onclose} disabled={busy}>{t('dialog.cancel')}</Button>
    <Button variant="primary" type="submit" form="{uid}-f" loading={busy} disabled={!check?.valid || !!check?.existingName}>{t('addContact.submit')}</Button>
  {/snippet}
</Dialog>

<style>
  .stack {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
  .link {
    align-self: flex-start;
    margin-top: -6px;
    border: 0;
    background: transparent;
    padding: 0;
    color: var(--accent-text);
    font-size: var(--fs-13);
    font-weight: 600;
    text-decoration: underline;
    cursor: pointer;
  }
  .status {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 12px 16px;
    border-radius: var(--radius-md);
    background: var(--accent-softer);
    color: var(--accent-text);
    font-size: var(--fs-md);
    font-weight: 600;
  }
  .status.warn {
    background: var(--warn-bg);
    color: var(--warn-text);
  }
  .fp {
    display: block;
    font-family: var(--font-mono);
    font-size: var(--fs-sm);
    font-weight: 400;
  }
  .row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    font-size: var(--fs-md);
  }
</style>
