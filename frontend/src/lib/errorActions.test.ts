import { describe, expect, it } from 'vitest';
import { errorActions } from './errorActions';

const e = (kind: string, params?: Record<string, unknown>) => ({ kind, message: '', next: '', params });

describe('errorActions', () => {
  it('no-match: copy my key, or import an SSH key when the file is locked for one', () => {
    expect(errorActions(e('no-match', { stanzaTypes: ['mlkem768x25519'] }))).toEqual(['copyKey', 'check']);
    expect(errorActions(e('no-match', { stanzaTypes: ['ssh-ed25519'] }))).toEqual(['importKey', 'check']);
    expect(errorActions(e('no-match'))).toEqual(['copyKey', 'check']);
  });
  it('maps the decrypt kinds to one next step', () => {
    expect(errorActions(e('vault-locked'))).toEqual(['unlock']);
    expect(errorActions(e('wrong-passphrase'))).toEqual(['passphrase']);
    expect(errorActions(e('needs-plugin'))).toEqual(['retry', 'plugins']);
    expect(errorActions(e('plugin-not-trusted'))).toEqual(['plugins']);
    expect(errorActions(e('disk-full'))).toEqual(['folder']);
    expect(errorActions(e('truncated'))).toContain('askCopy');
    expect(errorActions(e('tampered-header'))).toEqual(['copyDetails']);
  });
  it('has nothing for kinds that need no button', () => {
    expect(errorActions(e('canceled'))).toEqual([]);
    expect(errorActions(e('unknown'))).toEqual([]);
  });
});
