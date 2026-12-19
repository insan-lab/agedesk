import { describe, expect, it } from 'vitest';
import { canJoin, classOfSet, combine } from './mixing';

describe('mixing rule', () => {
  it('canJoin', () => {
    expect(canJoin('', 'pq')).toBe('ok');
    expect(canJoin('pq', 'pq')).toBe('ok');
    expect(canJoin('pq', 'classic')).toBe('mixed');
    expect(canJoin('classic', 'pq')).toBe('mixed');
    expect(canJoin('pq', 'unknown-plugin')).toBe('unknown');
    expect(canJoin('unknown-plugin', 'classic')).toBe('unknown');
  });
  it('combine keeps the known class', () => {
    expect(combine('', 'classic')).toBe('classic');
    expect(combine('unknown-plugin', 'pq')).toBe('pq');
    expect(combine('pq', 'unknown-plugin')).toBe('pq');
  });
  it('classOfSet', () => {
    expect(classOfSet([])).toBe('');
    expect(classOfSet(['pq', 'pq'])).toBe('pq');
    expect(classOfSet(['pq', 'unknown-plugin', 'classic'])).toBe('mixed');
    expect(classOfSet(['unknown-plugin'])).toBe('unknown-plugin');
  });
});
