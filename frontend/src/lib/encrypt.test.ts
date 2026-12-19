import { describe, expect, it } from 'vitest';
import {
  altName, chipsFor, deleteOriginalAllowed, emptySel, looksLikeKey, lockBlocker, percent, pickerOptions, plannedName, removeRef,
  selectionClass, toRequestSel, totals, type Book, type LockState,
} from './encrypt';

const book: Book = {
  contacts: [
    { id: 'c1', name: 'Farhana', recipient: { class: 'pq', text: 'age1pq1a' } },
    { id: 'c2', name: 'Nadia', recipient: { class: 'classic', text: 'age1b' } },
    { id: 'c3', name: 'Nasir', recipient: { class: 'pq', text: 'age1pq1c' } },
  ],
  groups: [{ id: 'g1', name: 'IT team', class: 'pq', keys: 8 }],
};

describe('chips and selection', () => {
  const sel = { ...emptySel(true), groups: ['g1'], contacts: ['c2'], keys: ['ssh-ed25519 AAAA'] };
  const chips = chipsFor(sel, book, { 'ssh-ed25519 AAAA': 'classic' }, 'pq');
  it('lists me, groups, contacts, pasted keys with refs matching Go', () => {
    expect(chips.map((c) => c.ref)).toEqual(['me', 'g:g1', 'c:c2', 'k:0']);
    expect(chips[1]).toMatchObject({ name: 'IT team', keys: 8, cls: 'pq' });
  });
  it('class of the selection', () => {
    expect(selectionClass(chips)).toBe('mixed');
    expect(selectionClass(chips.filter((c) => c.cls === 'pq'))).toBe('pq');
    expect(selectionClass([])).toBe('');
  });
  it('request shape and removal', () => {
    expect(toRequestSel(sel)).toEqual({ contacts: ['c2'], groups: ['g1'], keys: ['ssh-ed25519 AAAA'], includeMyself: true });
    const c2 = chips.find((c) => c.ref === 'c:c2')!;
    expect(removeRef(sel, c2).contacts).toEqual([]);
    expect(removeRef(sel, chips[0]).me).toBe(false);
    expect(removeRef(sel, chips[3]).keys).toEqual([]);
    expect(sel.contacts).toEqual(['c2']); // not mutated
  });
  it('unknown ids are ignored', () => {
    expect(chipsFor({ ...emptySel(), contacts: ['zz'] }, book, {}, '')).toEqual([]);
  });
});

describe('picker options', () => {
  it('filters by name, hides picked, prefix matches first', () => {
    expect(pickerOptions('na', book, emptySel(), '').map((o) => o.name)).toEqual(['Nadia', 'Nasir', 'Farhana']);
    expect(pickerOptions('', book, { ...emptySel(), contacts: ['c1'] }, '').map((o) => o.name)).toEqual(['IT team', 'Nadia', 'Nasir']);
    expect(pickerOptions('zzz', book, emptySel(), '')).toEqual([]);
  });
  it('marks entries that would mix with the selection', () => {
    const o = pickerOptions('', book, emptySel(), 'pq');
    expect(Object.fromEntries(o.map((x) => [x.name, x.mixes]))).toEqual({ 'IT team': false, Farhana: false, Nadia: true, Nasir: false });
    expect(pickerOptions('', book, emptySel(), 'mixed').every((x) => x.mixes)).toBe(true);
    expect(pickerOptions('', book, emptySel(), '').some((x) => x.mixes)).toBe(false);
  });
  it('limits the list', () => {
    expect(pickerOptions('', book, emptySel(), '', 2)).toHaveLength(2);
  });
  it('tells a pasted key from a name', () => {
    expect(looksLikeKey('age1pq1qz7mrx4n0wd9k2hx6c8')).toBe(true);
    expect(looksLikeKey('ssh-ed25519 AAAAC3NzaC1lZDI1NTE5')).toBe(true);
    expect(looksLikeKey('Nadia')).toBe(false);
    expect(looksLikeKey('IT team')).toBe(false);
    expect(looksLikeKey('')).toBe(false);
  });
});

describe('lockBlocker', () => {
  const ok: LockState = {
    items: 2, mode: 'people', chips: 2, checkError: '', checking: false, passphrase: '', passOk: false,
    advanced: false, needsClassicConfirm: false, classicAccepted: false, busy: false,
  };
  it('allows a good state', () => expect(lockBlocker(ok)).toBeNull());
  it('explains each blocker, in order', () => {
    expect(lockBlocker({ ...ok, busy: true })).toBe('encrypt.reason.busy');
    expect(lockBlocker({ ...ok, items: 0 })).toBe('encrypt.reason.noFiles');
    expect(lockBlocker({ ...ok, chips: 0 })).toBe('encrypt.reason.noRecipients');
    expect(lockBlocker({ ...ok, checking: true })).toBe('encrypt.reason.checking');
    expect(lockBlocker({ ...ok, checkError: 'mixed-pq-classic' })).toBe('encrypt.reason.fixWarning');
    expect(lockBlocker({ ...ok, checkError: 'contact-not-found' })).toBe('encrypt.reason.fixKeys');
    expect(lockBlocker({ ...ok, needsClassicConfirm: true })).toBe('encrypt.reason.confirmClassic');
    expect(lockBlocker({ ...ok, needsClassicConfirm: true, classicAccepted: true })).toBeNull();
  });
  it('passphrase mode ignores recipients, needs a strong passphrase in Simple mode', () => {
    const p = { ...ok, mode: 'pass' as const, chips: 0 };
    expect(lockBlocker(p)).toBe('encrypt.reason.noPassphrase');
    expect(lockBlocker({ ...p, passphrase: 'abc' })).toBe('encrypt.reason.weakPassphrase');
    expect(lockBlocker({ ...p, passphrase: 'abc', advanced: true })).toBeNull();
    expect(lockBlocker({ ...p, passphrase: 'abc', passOk: true })).toBeNull();
  });
  it('delete originals needs "include myself" in People mode', () => {
    expect(deleteOriginalAllowed('people', true)).toBe(true);
    expect(deleteOriginalAllowed('people', false)).toBe(false);
    expect(deleteOriginalAllowed('pass', true)).toBe(false);
  });
});

describe('names and totals', () => {
  it('output names', () => {
    expect(plannedName('Q4-budget.xlsx', false)).toBe('Q4-budget.xlsx.age');
    expect(plannedName('contracts', true)).toBe('contracts.tar.age');
    expect(plannedName('contracts', true, 'zip')).toBe('contracts.zip.age');
  });
  it('alternative names keep the extension', () => {
    expect(altName('report.pdf.age', 2)).toBe('report (2).pdf.age');
    expect(altName('backup.tar.gz.age', 3)).toBe('backup (3).tar.gz.age');
    expect(altName('.bashrc.age', 2)).toBe('.bashrc (2).age');
    expect(altName('notes.age', 2)).toBe('notes (2).age');
    expect(altName('contracts.tar.age', 2)).toBe('contracts (2).tar.age');
  });
  it('totals and percent', () => {
    expect(totals([{ isDir: false, size: 5 }, { isDir: true, size: 7, files: 2 }])).toEqual({ count: 2, bytes: 12 });
    expect(percent(50, 200)).toBe(25);
    expect(percent(5, 0)).toBe(-1);
    expect(percent(300, 200)).toBe(100);
  });
});
