import { describe, expect, it } from 'vitest';
import { back, next, parseStep, stepperIndex } from './wizard';

describe('wizard', () => {
  it('create path', () => {
    const seq = ['welcome'];
    let s = 'welcome' as Parameters<typeof next>[0];
    while (s !== 'done') seq.push((s = next(s, 'create')));
    expect(seq).toEqual(['welcome', 'vault', 'backup', 'share', 'done']);
  });
  it('restore path skips the backup step', () => {
    expect(next('vault', 'restore')).toBe('restore');
    expect(next('restore', 'restore')).toBe('share');
    expect(back('share', 'restore')).toBe('restore');
    expect(back('share', 'create')).toBe('backup');
    expect(back('welcome', 'create')).toBe('');
  });
  it('stepper', () => {
    expect(stepperIndex('restore')).toBe(2);
    expect(stepperIndex('done')).toBe(4);
  });
  it('parseStep', () => {
    expect(parseStep('share')).toBe('share');
    expect(parseStep('nope')).toBe('welcome');
    expect(parseStep(null)).toBe('welcome');
  });
});
