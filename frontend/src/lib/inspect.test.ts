import { describe, expect, it } from 'vitest';
import { anonymous, barSegments, hasClassic, hasPQ } from './inspect';

describe('barSegments', () => {
  it('adds up to 100 and keeps small parts visible', () => {
    const segs = barSegments({ header: 3400, armor: 0, overhead: 18700, minPayload: 2_390_000, maxPayload: 2_390_000 });
    expect(segs.map((s) => s.id)).toEqual(['data', 'overhead', 'header']);
    expect(segs.reduce((a, s) => a + s.pct, 0)).toBeCloseTo(100, 6);
    expect(segs.every((s) => s.pct >= 3)).toBe(true);
    expect(segs[0].pct).toBeGreaterThan(90);
  });
  it('shows armor only when there is some, and skips empty parts', () => {
    const segs = barSegments({ header: 200, armor: 800, overhead: 0, minPayload: 1000, maxPayload: 1000 });
    expect(segs.map((s) => s.id)).toEqual(['data', 'armor', 'header']);
    expect(barSegments({ header: 0, armor: 0, overhead: 0, minPayload: 0, maxPayload: 0 })).toEqual([]);
  });
});

describe('recipient kinds', () => {
  const pq = { type: 'mlkem768x25519', count: 3, postquantum: 'yes', linkable: false };
  const ssh = { type: 'ssh-ed25519', count: 1, postquantum: 'no', linkable: true };
  it('knows when the file hides its recipients', () => {
    expect(anonymous([pq])).toBe(true);
    expect(anonymous([pq, ssh])).toBe(false);
    expect(hasPQ([pq, ssh])).toBe(true);
    expect(hasClassic([pq])).toBe(false);
  });
});
