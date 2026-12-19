<script lang="ts">
  // First-run wizard (Welcome → VaultPass → Backup → SharePub → SetupDone,
  // D-025). The vault is created at step 2 and the key generated right
  // after (the label from step 1 is the only thing kept until then). The
  // first key is always post-quantum (OQ-26). "I already have a key backup"
  // creates the vault and restores from the backup instead (OQ-45).
  import { onMount } from 'svelte';
  import { api, call, type app } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  import { applySettings, applyVault, navigate, session, setWizard } from '../lib/session.svelte';
  import { devParam } from '../lib/dev';
  import { labelOK, primaryKey } from '../lib/keys';
  import { back as prevStep, next as nextStep, parseStep, stepperIndex, type WizardMode, type WizardStep } from '../lib/wizard';
  import { toastError } from '../lib/toasts.svelte';
  import type { AppError } from '../lib/errors';
  import Stepper from '../components/Stepper.svelte';
  import WelcomeStep from './setup/WelcomeStep.svelte';
  import VaultStep from './setup/VaultStep.svelte';
  import RestoreStep from './setup/RestoreStep.svelte';
  import BackupStep from './setup/BackupStep.svelte';
  import ShareStep from './setup/ShareStep.svelte';
  import DoneStep from './setup/DoneStep.svelte';

  let step = $state<WizardStep>('welcome');
  let mode = $state<WizardMode>('create');
  let label = $state('');
  let key = $state<app.KeyDTO | null>(null);
  let team = $state<app.GroupDTO | null>(null);
  let teamFile = $state('');
  let backupTested = $state(false);

  onMount(() => {
    setWizard(true);
    label = t('wizard.defaultLabel');
    const s = parseStep(devParam('step'));
    if (s !== 'welcome') {
      // Screenshot/dev entry: load whatever exists.
      step = s;
      call(api.Keys.List()).then((ks) => (key = primaryKey(ks) ?? null), () => {});
    }
    return () => setWizard(false);
  });

  function go(s: WizardStep) {
    step = s;
    queueMicrotask(() => document.getElementById('main')?.focus({ preventScroll: true }));
  }

  async function refreshKey() {
    if (!key) return;
    try {
      key = (await call(api.Keys.List())).find((k) => k.id === key!.id) ?? key;
    } catch (e) {
      toastError(e as AppError);
    }
  }

  async function finish() {
    try {
      applySettings(await call(api.Settings.Get()));
      applyVault(await call(api.Vault.Status()));
    } catch {
      /* the next screen reloads anyway */
    }
    setWizard(false);
    navigate('home');
  }
</script>

<div class="screen">
  <Stepper current={stepperIndex(step)} />
  <main id="main" tabindex="-1" class="card-box">
    {#if step === 'welcome'}
      <WelcomeStep
        bind:label
        oncreate={() => {
          mode = 'create';
          if (labelOK(label)) go(nextStep('welcome', 'create'));
        }}
        onrestore={() => {
          mode = 'restore';
          go(nextStep('welcome', 'restore'));
        }}
      />
    {:else if step === 'vault'}
      <VaultStep
        {mode}
        {label}
        exists={session.vault.exists}
        hasKey={!!key}
        onback={() => go('welcome')}
        ondone={(k) => {
          if (k) key = k;
          go(nextStep('vault', mode));
        }}
      />
    {:else if step === 'restore'}
      <RestoreStep
        {label}
        onrestored={(k) => {
          key = k;
          go(nextStep('restore', 'restore'));
        }}
        oncreated={(k) => {
          key = k;
          mode = 'create';
          go('backup');
        }}
      />
    {:else if step === 'backup' && key}
      <BackupStep
        keyInfo={key}
        onback={() => go(prevStep('backup', mode) || 'vault')}
        onlater={() => go('share')}
        ondone={async (tested) => {
          backupTested = tested;
          await refreshKey();
          go('share');
        }}
      />
    {:else if step === 'share' && key}
      <ShareStep
        keyInfo={key}
        {team}
        {teamFile}
        onteam={(g, f) => ((team = g), (teamFile = f))}
        onback={() => go(prevStep('share', mode) || 'backup')}
        onnext={async () => {
          await refreshKey();
          go('done');
        }}
      />
    {:else if step === 'done'}
      <DoneStep keyInfo={key} {team} tested={backupTested} onhome={finish} onlock={async () => (await finish(), navigate('encrypt'))} />
    {:else}
      <p>{t('app.loading')}</p>
    {/if}
  </main>
  {#if step === 'backup'}<p class="foot">{t('wizard.backup.footer')}</p>{/if}
</div>

<style>
  .screen {
    min-height: 100vh;
    box-sizing: border-box;
    padding: 40px 24px;
    background: var(--side-bg);
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 28px;
  }
  .card-box {
    width: 100%;
    max-width: 760px;
    padding: 36px;
    border-radius: var(--radius-3xl);
    background: var(--surface);
    color: var(--text);
    display: flex;
    flex-direction: column;
    gap: 22px;
  }
  :global([data-theme='dark']) .card-box {
    border: 1px solid var(--border);
  }
  .foot {
    font-size: var(--fs-13);
    color: var(--side-muted);
    text-align: center;
  }
  .card-box :global(.wz-head) {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .card-box :global(.wz-head h1) {
    font-size: 28px;
    font-weight: 700;
    letter-spacing: -0.01em;
  }
  .card-box :global(.wz-head p) {
    font-size: var(--fs-15);
    line-height: 1.55;
    color: var(--text-2);
  }
  .card-box :global(.wz-foot) {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
    padding-top: 18px;
    border-top: 1px solid var(--border);
  }
  .card-box :global(.wz-foot .right) {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 16px;
  }
  .card-box :global(.wz-link) {
    min-height: 44px;
    padding: 0;
    border: 0;
    background: transparent;
    color: var(--accent-text);
    font-size: var(--fs-13);
    font-weight: 600;
    text-decoration: underline;
    cursor: pointer;
  }
  .card-box :global(.wz-link.warn) {
    color: var(--warn-text);
  }
  @media (max-width: 640px) {
    .card-box {
      padding: 24px;
    }
  }
</style>
