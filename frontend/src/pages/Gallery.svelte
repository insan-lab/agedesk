<script lang="ts">
  // Component gallery for development and screenshots (mock builds only,
  // #/gallery). Not reachable in production builds.
  import { t } from '../lib/i18n.svelte';
  import { toast, toastError } from '../lib/toasts.svelte';
  import Button from '../components/Button.svelte';
  import Badge from '../components/Badge.svelte';
  import KeyText from '../components/KeyText.svelte';
  import Dialog from '../components/Dialog.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import PassphraseInput from '../components/PassphraseInput.svelte';

  let open = $state(location.search.includes('dialog=1'));
  let pass = $state('');
  let typed = $state('');
  const pq = 'age1pq1' + 'qz7mrx4n0wd9k2hx6c8yv5lf3jt7'.repeat(70).slice(0, 1952);
</script>

<main id="main" class="page" tabindex="-1">
  <h1>Components</h1>
  <section class="row">
    <Button variant="primary">{t('unlock.submit')}</Button>
    <Button>{t('dialog.cancel')}</Button>
    <Button variant="danger">{t('dialog.ok')}</Button>
    <Button variant="ghost">{t('dialog.close')}</Button>
    <Button variant="primary" loading>{t('unlock.working')}</Button>
    <Button onclick={() => (open = true)}>Dialog</Button>
    <Button onclick={() => toast('success', 'unlock.unlocked')}>Toast</Button>
    <Button onclick={() => toastError({ kind: 'corrupted', message: 'errors.corrupted.message', next: 'errors.corrupted.next', technical: 'failed to decrypt and authenticate payload chunk' })}>Error</Button>
  </section>
  <section class="row">
    <Badge kind="pq" /><Badge kind="x25519" /><Badge kind="ssh" label="SSH ed25519" /><Badge kind="plugin" />
    <Badge kind="hardware-pq" /><Badge kind="hardware-classic" /><Badge kind="passphrase" />
  </section>
  <section class="card"><KeyText value={pq} /><KeyText value="age1zvkyg2lqzraa2lnjvqej32nkuu0ues2s82hzrye869xeexvn73equnujwj" /></section>
  <section class="card narrow">
    <PassphraseInput bind:value={pass} label={t('unlock.passphrase')} words={8} strength autocomplete="new-password" />
  </section>
  <EmptyState headingId="g-empty" title={t('home.emptyTitle')} text={t('home.emptyText')} />
</main>

<Dialog
  {open}
  role="alertdialog"
  title={'Delete "Old key"?'}
  description="This removes the private key from your vault. It can't be undone."
  onclose={() => (open = false)}
>
  <div class="warn"><strong>Files locked only for this key will never open again.</strong></div>
  <label class="f">Type the key's name to confirm<input class="field-input" bind:value={typed} data-autofocus /></label>
  {#snippet footer()}
    <Button onclick={() => (open = false)}>{t('dialog.cancel')}</Button>
    <Button variant="danger" disabled={typed !== 'Old key'}>Delete key</Button>
  {/snippet}
</Dialog>

<style>
  .page {
    flex: 1;
    padding: 36px 44px;
    display: flex;
    flex-direction: column;
    gap: 20px;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
    align-items: center;
  }
  .narrow {
    max-width: 440px;
  }
  .warn {
    padding: 14px 16px;
    border-radius: var(--radius-md);
    background: var(--danger-bg);
    color: var(--danger-text);
  }
  .f {
    display: flex;
    flex-direction: column;
    gap: 8px;
    font-weight: 600;
  }
</style>
