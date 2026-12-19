<script lang="ts">
  // Step 1 (Welcome.dc.html). "Use a YubiKey" isn't offered: the first key
  // is always post-quantum (OQ-26); a YubiKey can be added later in My keys.
  import { t } from '../../lib/i18n.svelte';
  import { labelOK } from '../../lib/keys';
  import Button from '../../components/Button.svelte';
  import TextField from '../../components/TextField.svelte';
  import Icon from '../../components/Icon.svelte';

  let { label = $bindable(''), oncreate, onrestore }: { label: string; oncreate: () => void; onrestore: () => void } = $props();
  let tried = $state(false);

  function submit(e: SubmitEvent) {
    e.preventDefault();
    tried = true;
    oncreate();
  }
</script>

<form class="stack" onsubmit={submit} novalidate>
  <div class="wz-head">
    <h1>{t('wizard.welcome.title')}</h1>
    <p>
      {t('wizard.welcome.introA')} <strong>{t('wizard.welcome.lock')}</strong> {t('wizard.welcome.introB')}
      <strong>{t('wizard.welcome.key')}</strong> {t('wizard.welcome.introC')}
    </p>
  </div>
  <div class="pair">
    <div class="tile pub">
      <Icon name="lock" size={22} stroke={2} />
      <div><strong>{t('wizard.welcome.pubTitle')}</strong><span>{t('wizard.welcome.pubText')}</span></div>
    </div>
    <div class="tile priv">
      <Icon name="key" size={22} stroke={2} />
      <div><strong>{t('wizard.welcome.privTitle')}</strong><span>{t('wizard.welcome.privText')}</span></div>
    </div>
  </div>
  <TextField
    bind:value={label}
    label={t('wizard.welcome.name')}
    hint={t('wizard.welcome.nameHint')}
    maxlength={80}
    autofocus
    error={tried && !labelOK(label) ? t('errors.invalid-label.message') : undefined}
  />
  <div class="pq">
    <span class="pill">{t('badge.pq')}</span>
    <span>{t('wizard.welcome.pqText')}</span>
  </div>
  <div class="wz-foot">
    <button type="button" class="wz-link" onclick={onrestore}>{t('wizard.welcome.haveBackup')}</button>
    <Button type="submit" variant="primary" size="lg">{t('wizard.welcome.create')}</Button>
  </div>
</form>

<style>
  .stack {
    display: flex;
    flex-direction: column;
    gap: 22px;
  }
  .wz-head strong {
    color: var(--text);
  }
  .pair {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 12px;
  }
  .tile {
    display: flex;
    gap: 12px;
    padding: 16px;
    border-radius: var(--radius-lg);
  }
  .tile div {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .tile strong {
    font-size: var(--fs-md);
  }
  .tile span {
    font-size: var(--fs-13);
    color: var(--text-2);
  }
  .tile :global(svg) {
    flex-shrink: 0;
  }
  .pub {
    background: var(--accent-softer);
    color: var(--accent-text);
  }
  .priv {
    background: var(--danger-bg);
    color: var(--danger);
  }
  :global([data-theme='light']) .priv {
    background: #fdf1f0;
  }
  :global([data-theme='dark']) .priv {
    color: var(--danger-text);
  }
  .tile strong,
  .tile span {
    color: var(--text);
  }
  .tile span {
    color: var(--text-2);
  }
  .pq {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 14px 16px;
    border-radius: var(--radius-lg);
    border: 2px solid var(--accent);
    font-size: var(--fs-md);
    color: var(--text-2);
  }
  .pill {
    flex-shrink: 0;
    padding: 3px 10px;
    border-radius: var(--radius-pill);
    background: var(--accent);
    color: #fff;
    font-size: var(--fs-sm);
    font-weight: 700;
  }
  @media (max-width: 600px) {
    .pair {
      grid-template-columns: 1fr;
    }
  }
</style>
