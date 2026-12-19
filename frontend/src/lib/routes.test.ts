import { describe, expect, it } from 'vitest';
import { navRoutes, parseHash, resolve } from './routes';

describe('routes', () => {
  it('parses hashes', () => {
    expect(parseHash('#/keys')).toBe('keys');
    expect(parseHash('#keys')).toBe('keys');
    expect(parseHash('#/nope')).toBe('home');
    expect(parseHash('')).toBe('home');
    expect(parseHash('#/settings?x=1')).toBe('settings');
  });
  const open = { exists: true, unlocked: true };
  const locked = { exists: true, unlocked: false };
  const none = { exists: false, unlocked: false };
  it('guards', () => {
    expect(resolve('home', none, false)).toBe('setup');
    expect(resolve('home', locked, false)).toBe('unlock');
    expect(resolve('encrypt', locked, false)).toBe('encrypt');
    expect(resolve('decrypt', locked, false)).toBe('decrypt'); // a passphrase file needs no vault
    expect(resolve('inspect', locked, false)).toBe('inspect');
    expect(resolve('unlock', open, false)).toBe('home');
    expect(resolve('setup', open, false)).toBe('home');
    expect(resolve('setup', locked, false)).toBe('unlock');
    expect(resolve('tools', open, false)).toBe('home');
    expect(resolve('tools', open, true)).toBe('tools');
    expect(resolve('keys', open, false)).toBe('keys');
  });
  it('lists the sidebar in mockup order (D-022)', () => {
    expect(navRoutes(false).map((r) => r.id)).toEqual(['home', 'encrypt', 'decrypt', 'inspect', 'keys', 'contacts', 'settings']);
    expect(navRoutes(true).map((r) => r.id)).toContain('tools');
  });
  it('keeps the wizard on setup once the vault exists', () => {
    expect(resolve('home', { exists: true, unlocked: true }, false, true)).toBe('setup');
    expect(resolve('setup', { exists: true, unlocked: true }, false, false)).toBe('home');
    expect(resolve('keys', { exists: true, unlocked: false }, false, true)).toBe('unlock');
  });
});
