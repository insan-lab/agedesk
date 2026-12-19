import { describe, expect, it } from 'vitest';
import { backupFileName, backupState, needsBackupTest, backupSummary, canPaper, labelOK, primaryKey, publicFileName, safeFileName } from './keys';

const k = (over: Partial<Parameters<typeof backupState>[0]> = {}) => ({
  type: 'pq', label: 'Work key', backedUp: false, badge: { short: 'PQ', pq: 'yes' }, public: 'age1pq1x', ...over,
});

describe('keys helpers', () => {
  it('backup state', () => {
    expect(backupState(k())).toBe('notBackedUp');
    expect(backupState(k({ backedUp: true }))).toBe('backedUp');
    expect(backupState(k({ type: 'plugin', badge: { short: 'Plugin', pq: 'unknown' } }))).toBe('onDevice');
    expect(backupState(k({ type: 'plugin', backedUp: true }))).toBe('backedUp');
  });
  it('a skipped backup check keeps the key "not tested"', () => {
    const file = (testedMs: number) => k({ backedUp: true, backup: { timeMs: 1, kind: 'file', testedMs } });
    expect(backupState(file(0))).toBe('untested');
    expect(needsBackupTest(file(0))).toBe(true);
    expect(backupState(file(5))).toBe('backedUp');
    expect(needsBackupTest(k({ backedUp: true, backup: { timeMs: 1, kind: 'paper', testedMs: 0 } }))).toBe(false);
    expect(needsBackupTest(k())).toBe(false);
  });
  it('paper only for native keys', () => {
    expect(canPaper(k())).toBe(true);
    expect(canPaper(k({ type: 'x25519' }))).toBe(true);
    expect(canPaper(k({ type: 'ssh-ed25519' }))).toBe(false);
  });
  it('file names', () => {
    expect(safeFileName('Work key')).toBe('work-key');
    expect(safeFileName('a/b:c*?')).toBe('a-b-c');
    expect(safeFileName('...')).toBe('key');
    expect(backupFileName('Work key')).toBe('work-key-backup.age');
    expect(publicFileName('Laptop SSH')).toBe('laptop-ssh-public-key.txt');
  });
  it('primary key prefers PQ', () => {
    const ks = [k({ type: 'x25519', label: 'old', badge: { short: 'X25519', pq: 'no' } }), k({ label: 'pq' })];
    expect(primaryKey(ks)?.label).toBe('pq');
    expect(primaryKey([])).toBeUndefined();
  });
  it('labels', () => {
    expect(labelOK(' x ')).toBe(true);
    expect(labelOK('  ')).toBe(false);
    expect(labelOK('a\nb')).toBe(false);
    expect(labelOK('x'.repeat(80))).toBe(true);
    expect(labelOK('x'.repeat(81))).toBe(false);
  });
});

describe('backupSummary', () => {
  const fmt = (ms: number) => `d${ms}`;
  it('covers every kind', () => {
    expect(backupSummary(k(), fmt).key).toBe('keys.backup.none');
    expect(backupSummary(k({ backedUp: true }), fmt).key).toBe('keys.backup.marked');
    expect(backupSummary(k({ backedUp: true, backup: { timeMs: 1, kind: 'file', testedMs: 0 } }), fmt)).toEqual({
      key: 'keys.backup.file', params: { date: 'd1' },
    });
    expect(backupSummary(k({ backedUp: true, backup: { timeMs: 1, kind: 'file', testedMs: 2 } }), fmt)).toEqual({
      key: 'keys.backup.fileTested', params: { date: 'd1', tested: 'd2' },
    });
    expect(backupSummary(k({ backedUp: true, backup: { timeMs: 1, kind: 'paper', testedMs: 0 } }), fmt).key).toBe('keys.backup.paper');
    expect(backupSummary(k({ backedUp: true, backup: { timeMs: 1, kind: 'restored', testedMs: 0 } }), fmt).key).toBe('keys.backup.restored');
    expect(backupSummary(k({ backedUp: true, backup: { timeMs: 1, kind: 'confirmed', testedMs: 0 } }), fmt).key).toBe('keys.backup.confirmed');
  });
});
