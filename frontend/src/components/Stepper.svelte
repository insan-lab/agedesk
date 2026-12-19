<script lang="ts">
  // Wizard steps (Welcome.dc.html …): done = green check, current = white
  // circle, upcoming = outlined. aria-current marks the current step.
  import { t } from '../lib/i18n.svelte';
  import { stepperSteps } from '../lib/wizard';

  let { current }: { current: number } = $props();
</script>

<ol class="steps" aria-label={t('wizard.steps')}>
  {#each stepperSteps as s, i (s)}
    <li class:done={i < current} class:cur={i === current} aria-current={i === current ? 'step' : undefined}>
      <span class="dot" aria-hidden="true">{i < current ? '✓' : i + 1}</span>
      {t(`wizard.step.${s}`)}
      {#if i < current}<span class="visually-hidden">{t('wizard.stepDone')}</span>{/if}
    </li>
  {/each}
</ol>

<style>
  .steps {
    margin: 0;
    padding: 0;
    list-style: none;
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 8px 22px;
    font-size: var(--fs-13);
    font-weight: 600;
    color: var(--text-faint);
  }
  li {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .dot {
    width: 22px;
    height: 22px;
    border-radius: 50%;
    border: 1px solid #4a5361;
    display: flex;
    align-items: center;
    justify-content: center;
    font-size: var(--fs-sm);
  }
  .done {
    color: var(--side-muted);
  }
  .done .dot {
    border-color: var(--accent);
    background: var(--accent);
    color: #fff;
  }
  .cur {
    color: #fff;
  }
  .cur .dot {
    border-color: #fff;
    background: #fff;
    color: var(--side-bg);
  }
</style>
