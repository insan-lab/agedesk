<script lang="ts">
  import type { Snippet } from 'svelte';
  import Icon, { type IconName } from './Icon.svelte';

  interface Props {
    icon?: IconName;
    title: string;
    text?: string;
    headingId?: string;
    action?: Snippet;
  }
  let { icon = 'file', title, text, headingId, action }: Props = $props();
</script>

<section class="card empty" aria-labelledby={headingId}>
  <div class="tile"><Icon name={icon} size={30} /></div>
  <h2 id={headingId}>{title}</h2>
  {#if text}<p>{text}</p>{/if}
  {#if action}{@render action()}{/if}
</section>

<style>
  .empty {
    align-items: center;
    text-align: center;
    padding: 40px 28px;
  }
  .tile {
    width: 64px;
    height: 64px;
    border-radius: var(--radius-2xl);
    background: var(--accent-softer);
    color: var(--accent-text);
    display: flex;
    align-items: center;
    justify-content: center;
  }
  h2 {
    font-size: var(--fs-xl);
    font-weight: 700;
  }
  p {
    max-width: 380px;
    font-size: var(--fs-md);
    line-height: 1.5;
    color: var(--text-muted);
  }
</style>
