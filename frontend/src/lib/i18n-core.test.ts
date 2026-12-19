import { describe, expect, it } from 'vitest';
import { format, missingKeys } from './i18n-core';
import en from '../i18n/en.json';
import bn from '../i18n/bn.json';

describe('format', () => {
  const d = { hi: 'Hello {name}', 'n.one': '{count} key', 'n.other': '{count} keys', empty: '' };
  it('fills placeholders', () => {
    expect(format(d, d, 'en', 'hi', { name: 'Ana' })).toBe('Hello Ana');
  });
  it('picks plural forms and formats numbers', () => {
    expect(format(d, d, 'en', 'n', { count: 1 })).toBe('1 key');
    expect(format(d, d, 'en', 'n', { count: 1908 })).toBe('1,908 keys');
  });
  it('falls back to English, then to the key', () => {
    expect(format({ hi: '' }, d, 'bn', 'hi', { name: 'x' })).toBe('Hello x');
    expect(format({}, {}, 'en', 'nope')).toBe('nope');
  });
  it('keeps unknown placeholders', () => {
    expect(format(d, d, 'en', 'hi')).toBe('Hello {name}');
  });
});

describe('dictionaries', () => {
  it('bn.json has exactly the keys of en.json', () => {
    expect(missingKeys(en, bn)).toEqual([]);
    expect(missingKeys(bn, en)).toEqual([]);
  });
  it('en.json has no empty strings', () => {
    expect(Object.entries(en).filter(([, v]) => !v)).toEqual([]);
  });
});
