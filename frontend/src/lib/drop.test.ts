import { describe, expect, it } from 'vitest';
import { dropTarget } from './drop';
import { etaParts, formatBytes } from './format';

describe('drop target', () => {
  it('age files go to Decrypt, others to Encrypt', () => {
    expect(dropTarget([{ path: 'a.age', isAge: true }])).toEqual({ route: 'decrypt', paths: ['a.age'], ignored: 0 });
    expect(dropTarget([{ path: 'a.txt', isAge: false }, { path: 'b', isAge: false }])).toEqual({ route: 'encrypt', paths: ['a.txt', 'b'], ignored: 0 });
  });
  it('a mixed drop locks the plain files and counts what it left out', () => {
    expect(dropTarget([{ path: 'a.age', isAge: true }, { path: 'b.txt', isAge: false }])).toEqual({ route: 'encrypt', paths: ['b.txt'], ignored: 1 });
  });
  it('unreadable paths are skipped; nothing usable gives null', () => {
    expect(dropTarget([{ path: 'x', isAge: false, error: 'not-found' }])).toBeNull();
    expect(dropTarget([])).toBeNull();
    expect(dropTarget([{ path: 'x', isAge: false, error: 'not-found' }, { path: 'a.age', isAge: true }])?.route).toBe('decrypt');
  });
});

describe('sizes and time', () => {
  it('formatBytes', () => {
    expect(formatBytes(0)).toBe('0 B');
    expect(formatBytes(999)).toBe('999 B');
    expect(formatBytes(2_400_000)).toBe('2.4 MB');
    expect(formatBytes(41_600_000)).toBe('41.6 MB');
    expect(formatBytes(4_100_000_000)).toBe('4.1 GB');
    expect(formatBytes(-1)).toBe('–');
  });
  it('etaParts', () => {
    expect(etaParts(0.2)).toEqual({ unit: 'seconds', count: 1 });
    expect(etaParts(4)).toEqual({ unit: 'seconds', count: 4 });
    expect(etaParts(150)).toEqual({ unit: 'minutes', count: 3 });
    expect(etaParts(7300)).toEqual({ unit: 'hours', count: 2 });
    expect(etaParts(-1)).toBeNull();
  });
});
