import { describe, expect, it } from 'vitest';
import {
  baseName, decryptBlocker, dirName, hasPacked, isArmoredText, isCompleteArmor, needsKeys, needsPassphrase, previewKind, retryPaths,
} from './decrypt';

const err = (kind: string) => ({ kind, message: '', next: '' });
const key = { path: '/a/x.age', passphrase: false, canExtract: false };
const pass = { path: '/a/y.age', passphrase: true, canExtract: false };
const tar = { path: '/a/z.tar.age', passphrase: false, canExtract: true };
const bad = { path: '/a/w.age', passphrase: false, canExtract: false, error: err('not-age-file') };
const base = { unlocked: true, busy: false, planning: false };

describe('what the files need', () => {
  it('splits key files from passphrase files, ignoring unreadable ones', () => {
    expect(needsKeys([key])).toBe(true);
    expect(needsKeys([pass, bad])).toBe(false);
    expect(needsPassphrase([key, pass])).toBe(true);
    expect(needsPassphrase([bad])).toBe(false);
    expect(hasPacked([key, tar])).toBe(true);
    expect(hasPacked([key])).toBe(false);
  });
});

describe('decryptBlocker', () => {
  it('explains each reason', () => {
    expect(decryptBlocker({ ...base, rows: [], })).toBe('decrypt.reason.noFiles');
    expect(decryptBlocker({ ...base, rows: [key], busy: true })).toBe('decrypt.reason.busy');
    expect(decryptBlocker({ ...base, rows: [key], planning: true })).toBe('decrypt.reason.checking');
    expect(decryptBlocker({ ...base, rows: [bad] })).toBe('decrypt.reason.unreadable');
    expect(decryptBlocker({ ...base, rows: [key], unlocked: false })).toBe('decrypt.reason.locked');
    expect(decryptBlocker({ ...base, rows: [key] })).toBe('');
  });
  it('lets a passphrase file start with the vault locked', () => {
    expect(decryptBlocker({ ...base, rows: [pass], unlocked: false })).toBe('');
    // a mix still starts: the key file fails by itself with "unlock" in its result
    expect(decryptBlocker({ ...base, rows: [pass, key], unlocked: false })).toBe('');
  });
});

describe('retryPaths', () => {
  it('returns only wrong-passphrase failures', () => {
    expect(
      retryPaths([
        { input: 'a', error: err('wrong-passphrase') },
        { input: 'b', error: err('corrupted') },
        { input: 'c' },
      ]),
    ).toEqual(['a']);
  });
});

describe('previewKind', () => {
  it('offers images and text, never archives or documents', () => {
    expect(previewKind('pic.PNG.age')).toBe('image');
    expect(previewKind('a.jpeg')).toBe('image');
    expect(previewKind('notes.txt.age')).toBe('text');
    expect(previewKind('README')).toBe('text');
    for (const n of ['x.tar.age', 'x.zip', 'x.pdf.age', 'logo.svg', 'x.exe.age']) expect(previewKind(n)).toBe('none');
  });
});

describe('armored text and paths', () => {
  it('detects pasted messages', () => {
    expect(isArmoredText('\n  -----BEGIN AGE ENCRYPTED FILE-----\nabc')).toBe(true);
    expect(isArmoredText('hello')).toBe(false);
    expect(isCompleteArmor('-----BEGIN AGE ENCRYPTED FILE-----\nabc')).toBe(false);
    expect(isCompleteArmor('-----BEGIN AGE ENCRYPTED FILE-----\nabc\n-----END AGE ENCRYPTED FILE-----\n')).toBe(true);
  });
  it('splits Windows and Unix paths', () => {
    expect(baseName('C:\\Users\\a\\x.age')).toBe('x.age');
    expect(baseName('/home/a/x.age')).toBe('x.age');
    expect(dirName('/home/a/x.age')).toBe('/home/a');
    expect(dirName('x.age')).toBe('');
  });
});
