<script lang="ts" module>
  export type BadgeKind =
    | 'pq' | 'x25519' | 'classic' | 'ssh' | 'plugin' | 'hardware-pq' | 'hardware-classic' | 'passphrase' | 'unknown';

  /** badgeFor maps a key/recipient badge from Go (D-016) to a visual kind. */
  export function badgeFor(b: { short: string; pq: string }): BadgeKind {
    switch (b.short) {
      case 'PQ':
        return 'pq';
      case 'X25519':
        return 'x25519';
      case 'SSH':
        return 'ssh';
      case 'Tag':
        return b.pq === 'yes' ? 'hardware-pq' : 'hardware-classic';
      case 'Plugin':
        return 'plugin';
      default:
        return 'unknown';
    }
  }
</script>

<script lang="ts">
  import { t } from '../lib/i18n.svelte';

  interface Props {
    kind: BadgeKind;
    /** optional more specific text (e.g. "SSH ed25519") */
    label?: string;
  }
  let { kind, label }: Props = $props();

  const keys: Record<BadgeKind, string> = {
    pq: 'badge.pq',
    x25519: 'badge.x25519',
    classic: 'badge.classic',
    ssh: 'badge.ssh',
    plugin: 'badge.plugin',
    'hardware-pq': 'badge.hardwarePq',
    'hardware-classic': 'badge.hardwareClassic',
    passphrase: 'badge.passphrase',
    unknown: 'badge.unknown',
  };
  const tone = $derived(
    kind === 'pq' || kind === 'hardware-pq'
      ? 'good'
      : kind === 'x25519' || kind === 'classic' || kind === 'hardware-classic'
        ? 'warn'
        : 'neutral',
  );
</script>

<span class="badge {tone}">{label ?? t(keys[kind])}</span>

<style>
  .badge {
    display: inline-block;
    padding: 2px 8px;
    border-radius: var(--radius-pill);
    font-size: var(--fs-sm);
    font-weight: 600;
    white-space: nowrap;
  }
  .good {
    background: var(--accent-soft);
    color: var(--accent-text);
  }
  .warn {
    background: var(--warn-bg);
    color: var(--warn-text);
  }
  .neutral {
    background: var(--neutral-bg);
    color: var(--neutral-text);
  }
</style>
