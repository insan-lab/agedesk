<script lang="ts">
  // First run (no vault yet). The wizard (Welcome → VaultPass → Backup →
  // SharePub → SetupDone) is built in M3-B on top of VaultService.Create
  // and KeysService; this placeholder keeps the route and guard in place.
  import { t } from '../lib/i18n.svelte';
  import Icon from '../components/Icon.svelte';
</script>

<div class="screen">
  <main id="main" tabindex="-1" class="card-box">
    <div class="logo"><Icon name="lock" size={24} stroke={2} /></div>
    <h1>{t('page.setup.title')}</h1>
    <p>{t('page.setup.text')}</p>
  </main>
</div>

<style>
  .screen {
    min-height: 100vh;
    padding: 40px 24px;
    background: var(--side-bg);
    display: flex;
    align-items: center;
    justify-content: center;
  }
  .card-box {
    max-width: 480px;
    padding: 32px;
    border-radius: var(--radius-3xl);
    background: var(--surface);
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
  .logo {
    width: 44px;
    height: 44px;
    border-radius: var(--radius-lg);
    background: var(--accent);
    color: #fff;
    display: flex;
    align-items: center;
    justify-content: center;
  }
  h1 {
    font-size: var(--fs-4xl);
    font-weight: 700;
  }
  p {
    color: var(--text-2);
    line-height: 1.5;
  }
</style>
