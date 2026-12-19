import { describe, expect, it } from 'vitest';
import { lockCountdown, relativeTime, shortKey } from './format';

describe('shortKey', () => {
  it('computes the hidden count from the real length (E-01)', () => {
    const k = 'age1pq1' + 'q'.repeat(1952); // 1959 chars like a real PQ key
    const s = shortKey(k, 16, 8);
    expect(s.head.length + s.hidden + s.tail.length).toBe(1959);
    expect(s.hidden).toBe(1959 - 24);
  });
  it('shows short keys in full', () => {
    expect(shortKey('age1abc', 16, 8)).toEqual({ head: 'age1abc', hidden: 0, tail: '' });
  });
});

describe('relativeTime', () => {
  const now = new Date(2026, 11, 19, 15, 0).getTime();
  it('classifies like the Home mockup', () => {
    expect(relativeTime(now - 10_000, now).kind).toBe('justNow');
    expect(relativeTime(now - 2 * 60_000, now)).toEqual({ kind: 'minutesAgo', count: 2 });
    expect(relativeTime(new Date(2026, 11, 19, 11, 20).getTime(), now)).toEqual({ kind: 'today', time: '11:20' });
    expect(relativeTime(new Date(2026, 11, 18, 9, 0).getTime(), now).kind).toBe('yesterday');
    expect(relativeTime(new Date(2026, 11, 12, 9, 0).getTime(), now)).toEqual({ kind: 'date', date: '12 Dec' });
  });
});

describe('lockCountdown', () => {
  it('rounds up', () => {
    expect(lockCountdown(540)).toEqual({ unit: 'minutes', count: 9 });
    expect(lockCountdown(541)).toEqual({ unit: 'minutes', count: 10 });
    expect(lockCountdown(42)).toEqual({ unit: 'seconds', count: 42 });
  });
});
