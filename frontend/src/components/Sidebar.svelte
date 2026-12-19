<script lang="ts">
  // Shared sidebar (design/Sidebar.dc.html): brand + "age v1.4.0 · offline",
  // nav in D-022 order (Tools only in Advanced), vault status with the
  // auto-lock countdown and Lock now (or the "Vault locked · Unlock"
  // variant), Simple/Advanced toggle.
  import { t } from '../lib/i18n.svelte';
  import { navRoutes, type RouteId } from '../lib/routes';
  import { lockCountdown } from '../lib/format';
  import Icon, { type IconName } from './Icon.svelte';

  interface Props {
    active: RouteId;
    advanced: boolean;
    ageVersion: string;
    unlocked: boolean;
    secondsLeft: number;
    autoLockMinutes: number;
    busy?: boolean;
    onlock: () => void;
    onunlock: () => void;
    onmode: (advanced: boolean) => void;
  }
  let { active, advanced, ageVersion, unlocked, secondsLeft, autoLockMinutes, busy = false, onlock, onunlock, onmode }: Props =
    $props();

  const icons: Record<string, IconName> = {
    home: 'home', encrypt: 'lock', decrypt: 'unlock', inspect: 'search', keys: 'key', contacts: 'contacts',
    tools: 'tools', settings: 'settings',
  };
  const items = $derived(navRoutes(advanced));
  const cd = $derived(lockCountdown(secondsLeft));
  const version = $derived(ageVersion.replace(/^v/, ''));
</script>

<nav class="side" aria-label={t('nav.label')}>
  <div class="brand">
    <div class="logo"><Icon name="lock" stroke={2} /></div>
    <div class="brand-text">
      <span class="name">{t('app.name')}</span>
      <span class="ver">{t('app.badge', { version: `v${version}` })}</span>
    </div>
  </div>

  <ul class="items">
    {#each items as r (r.id)}
      <li>
        <a href="#/{r.id}" class="item" class:active={active === r.id} aria-current={active === r.id ? 'page' : undefined}>
          <Icon name={icons[r.id]} />
          <span>{t(`nav.${r.id}`)}</span>
        </a>
      </li>
    {/each}
  </ul>

  <div class="grow"></div>

  <section class="vault" aria-label={unlocked ? t('sidebar.vaultUnlocked') : t('sidebar.vaultLocked')}>
    <div class="state">
      <span class="dot" class:locked={!unlocked}></span>
      {unlocked ? t('sidebar.vaultUnlocked') : t('sidebar.vaultLocked')}
    </div>
    {#if unlocked}
      <span class="sub" aria-live="off">
        {#if autoLockMinutes === 0}
          {t('sidebar.locksOnClose')}
        {:else}
          {t(`sidebar.locksIn.${cd.unit}`, { count: cd.count })}
        {/if}
      </span>
      <button type="button" class="vault-btn" onclick={onlock} disabled={busy}>{t('sidebar.lockNow')}</button>
    {:else}
      <span class="sub">{t('sidebar.lockedHint')}</span>
      <button type="button" class="vault-btn" onclick={onunlock}>{t('sidebar.unlock')}</button>
    {/if}
  </section>

  <div class="mode" role="group" aria-label={t('sidebar.mode')}>
    <button type="button" aria-pressed={!advanced} class:on={!advanced} onclick={() => onmode(false)}>{t('sidebar.simple')}</button>
    <button type="button" aria-pressed={advanced} class:on={advanced} onclick={() => onmode(true)}>{t('sidebar.advanced')}</button>
  </div>
</nav>

<style>
  .side {
    width: var(--sidebar-w);
    flex-shrink: 0;
    min-height: 100vh;
    position: sticky;
    top: 0;
    height: 100vh;
    overflow-y: auto;
    background: var(--side-bg);
    color: var(--side-text);
    display: flex;
    flex-direction: column;
    gap: 24px;
    padding: 22px 14px;
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 0 8px;
  }
  .logo {
    width: 32px;
    height: 32px;
    border-radius: var(--radius);
    background: var(--accent);
    color: #fff;
    display: flex;
    align-items: center;
    justify-content: center;
  }
  .brand-text {
    display: flex;
    flex-direction: column;
  }
  .name {
    font-size: var(--fs-lg);
    font-weight: 700;
    color: var(--side-strong);
  }
  .ver {
    font-size: var(--fs-xs);
    color: var(--side-faint);
  }
  .items {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .item {
    display: flex;
    align-items: center;
    gap: 12px;
    height: 40px;
    padding: 0 12px;
    border-radius: var(--radius);
    font-size: var(--fs-md);
    font-weight: 500;
    text-decoration: none;
    color: var(--side-muted);
  }
  .item:hover {
    color: var(--side-strong);
    background: color-mix(in srgb, var(--side-active) 60%, transparent);
  }
  .item.active {
    background: var(--side-active);
    color: var(--side-strong);
    font-weight: 600;
  }
  .item:focus-visible,
  .vault-btn:focus-visible,
  .mode button:focus-visible {
    outline-color: var(--ok-dot);
  }
  .grow {
    flex-grow: 1;
  }
  .vault {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 14px;
    border-radius: var(--radius-md);
    background: var(--side-card);
  }
  .state {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: var(--fs-13);
    font-weight: 600;
    color: var(--side-strong);
  }
  .dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--ok-dot);
  }
  .dot.locked {
    background: var(--lock-dot);
  }
  .sub {
    font-size: var(--fs-sm);
    color: var(--side-muted);
    line-height: 1.4;
  }
  .vault-btn {
    height: 36px;
    border-radius: var(--radius);
    border: 1px solid var(--side-border);
    background: transparent;
    color: var(--side-text);
    font-size: var(--fs-13);
    font-weight: 600;
    cursor: pointer;
  }
  .vault-btn:hover:not(:disabled) {
    border-color: var(--side-muted);
  }
  .mode {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 4px;
    padding: 4px;
    border-radius: var(--radius-md);
    background: var(--side-card);
  }
  .mode button {
    height: 32px;
    border-radius: var(--radius-sm);
    border: 0;
    font-size: var(--fs-sm);
    font-weight: 600;
    background: transparent;
    color: var(--side-muted);
    cursor: pointer;
  }
  .mode button.on {
    background: var(--side-on);
    color: var(--side-on-text);
  }
</style>
