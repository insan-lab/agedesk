<script lang="ts">
  // Placeholder for screens built in M3-B / M4.
  import { t } from '../lib/i18n.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import Button from '../components/Button.svelte';
  import { navigate } from '../lib/session.svelte';
  import type { IconName } from '../components/Icon.svelte';

  interface Props {
    title: string;
    text?: string;
    icon?: IconName;
  }
  let { title, text, icon = 'tools' }: Props = $props();
</script>

<main id="main" class="page" tabindex="-1">
  <h1>{title}</h1>
  <EmptyState headingId="ph-h" {icon} title={title} text={text ?? t('page.placeholder.text')}>
    {#snippet action()}
      <Button onclick={() => navigate('home')}>{t('page.placeholder.back')}</Button>
    {/snippet}
  </EmptyState>
</main>

<style>
  .page {
    flex: 1;
    min-width: 0;
    padding: 36px 44px;
    display: flex;
    flex-direction: column;
    gap: 24px;
  }
  h1 {
    font-size: var(--fs-hero);
    font-weight: 700;
    letter-spacing: -0.01em;
  }
</style>
