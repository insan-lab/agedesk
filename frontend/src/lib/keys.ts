// Pure helpers for My keys and the wizard (unit-tested).

export interface KeyLike {
  type: string;
  label: string;
  backedUp: boolean;
  backup?: { timeMs: number; kind: string; testedMs: number } | null;
  badge: { short: string; pq: string };
  public: string;
}

export type BackupState = 'backedUp' | 'untested' | 'notBackedUp' | 'onDevice';

/** backupState is the Backup column (Keys.dc.html): hardware/plugin keys live on the device. */
export function backupState(k: KeyLike): BackupState {
  if (k.backedUp) return needsBackupTest(k) ? 'untested' : 'backedUp';
  if (k.type === 'plugin' || k.badge.short === 'Tag') return 'onDevice';
  return 'notBackedUp';
}

/** needsBackupTest: a backup file was saved but no check has passed (M4-A step 0, OQ-59). */
export function needsBackupTest(k: KeyLike): boolean {
  return k.backedUp && k.backup?.kind === 'file' && !k.backup.testedMs;
}

/** canPaper: only one-line native keys fit on a paper backup / Reveal. */
export function canPaper(k: KeyLike): boolean {
  return k.type === 'pq' || k.type === 'x25519';
}

/** canSOPS: SOPS takes age PQ and X25519 keys (D-032). */
export function canSOPS(k: KeyLike): boolean {
  return canPaper(k);
}

/** isSSH reports SSH keys (backed up alone, OQ-37). */
export function isSSH(k: KeyLike): boolean {
  return k.type.startsWith('ssh');
}

/** safeFileName turns a key label into a file-name stem. */
export function safeFileName(label: string): string {
  const s = label
    .normalize('NFKC')
    .replace(/[\\/:*?"<>|\u0000-\u001f]+/g, ' ')
    .replace(/\s+/g, '-')
    .replace(/^[-.]+|[-.]+$/g, '')
    .toLowerCase();
  return s.slice(0, 60) || 'key';
}

export function backupFileName(label: string): string {
  return `${safeFileName(label)}-backup.age`;
}

export function publicFileName(label: string): string {
  return `${safeFileName(label)}-public-key.txt`;
}

/** primaryKey: the first post-quantum key, else the first key (Home, wizard). */
export function primaryKey<T extends KeyLike>(ks: T[]): T | undefined {
  return ks.find((k) => k.badge.pq === 'yes' && k.type === 'pq') ?? ks.find((k) => k.badge.pq === 'yes') ?? ks[0];
}

/** labelOK mirrors the Go label rule: 1–80 characters, one line. */
export function labelOK(s: string): boolean {
  const v = s.trim();
  return v.length > 0 && Array.from(v).length <= 80 && !/[\r\n\u0000]/.test(v);
}

/** backupSummary picks the "Last backup: …" sentence (i18n key + params) for a key. */
export function backupSummary(k: KeyLike, fmt: (ms: number) => string): { key: string; params: Record<string, string> } {
  const b = k.backup;
  if (!k.backedUp) return { key: 'keys.backup.none', params: {} };
  if (!b) return { key: 'keys.backup.marked', params: {} };
  const date = fmt(b.timeMs);
  const tested = b.testedMs ? fmt(b.testedMs) : '';
  switch (b.kind) {
    case 'file':
      return tested ? { key: 'keys.backup.fileTested', params: { date, tested } } : { key: 'keys.backup.file', params: { date } };
    case 'paper':
      return tested ? { key: 'keys.backup.paperTested', params: { date, tested } } : { key: 'keys.backup.paper', params: { date } };
    case 'restored':
      return { key: 'keys.backup.restored', params: { date } };
    default:
      return { key: 'keys.backup.confirmed', params: { date } };
  }
}
