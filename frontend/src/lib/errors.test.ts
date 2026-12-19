import { describe, expect, it } from 'vitest';
import { errorParams, toAppError } from './errors';

describe('toAppError', () => {
  const e = { kind: 'no-vault', message: 'errors.no-vault.message', next: 'errors.no-vault.next' };
  it('passes objects through', () => expect(toAppError(e)).toBe(e));
  it('parses JSON strings', () => expect(toAppError(JSON.stringify(e)).kind).toBe('no-vault'));
  it('wraps other strings as unknown', () => {
    const u = toAppError('boom');
    expect(u.kind).toBe('unknown');
    expect(u.technical).toBe('boom');
  });
  it('wraps Error objects', () => expect(toAppError(new Error('x')).technical).toBe('x'));
  it('parses Error(JSON) from the Wails runtime', () => expect(toAppError(new Error(JSON.stringify(e))).kind).toBe('no-vault'));
  it('keeps only simple params', () =>
    expect(errorParams({ ...e, params: { plugin: 'yubikey', line: 3, list: ['a'] } })).toEqual({ plugin: 'yubikey', line: 3 }));
});
