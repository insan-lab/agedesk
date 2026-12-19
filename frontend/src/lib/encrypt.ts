// Pure logic of the Encrypt screens (unit-tested): the recipient picker,
// the mixing warning, why the Lock button is disabled, output names.
import { canJoin, classOfSet, type KeyClass } from './mixing';

/** What the user picked. Pasted keys are kept as text (public data). */
export interface Sel {
  contacts: string[];
  groups: string[];
  keys: string[];
  me: boolean;
}

export const emptySel = (me = false): Sel => ({ contacts: [], groups: [], keys: [], me });

export interface BookContact {
  id: string;
  name: string;
  recipient: { class: string; text: string };
}
export interface BookGroup {
  id: string;
  name: string;
  class: string;
  keys: number;
}
export interface Book {
  contacts: BookContact[];
  groups: BookGroup[];
}

export interface Chip {
  /** same format as Go's CheckItem.ref: c:<id> g:<id> k:<n> me */
  ref: string;
  kind: 'contact' | 'group' | 'key' | 'me';
  id: string;
  name: string;
  cls: KeyClass;
  keys: number;
}

const asClass = (c: string): KeyClass => (c === 'pq' || c === 'classic' || c === 'unknown-plugin' ? c : '');

/** chipsFor lists the picked entries in the order shown. keyClass: class of pasted keys by text. */
export function chipsFor(sel: Sel, book: Book, keyClass: Record<string, KeyClass>, meClass: KeyClass): Chip[] {
  const out: Chip[] = [];
  if (sel.me) out.push({ ref: 'me', kind: 'me', id: '', name: '', cls: meClass, keys: 1 });
  for (const g of sel.groups) {
    const x = book.groups.find((b) => b.id === g);
    if (x) out.push({ ref: `g:${g}`, kind: 'group', id: g, name: x.name, cls: asClass(x.class), keys: x.keys });
  }
  for (const c of sel.contacts) {
    const x = book.contacts.find((b) => b.id === c);
    if (x) out.push({ ref: `c:${c}`, kind: 'contact', id: c, name: x.name, cls: asClass(x.recipient.class), keys: 1 });
  }
  sel.keys.forEach((k, i) => out.push({ ref: `k:${i}`, kind: 'key', id: k, name: k, cls: keyClass[k] ?? '', keys: 1 }));
  return out;
}

export function toRequestSel(sel: Sel) {
  return { contacts: sel.contacts, groups: sel.groups, keys: sel.keys, includeMyself: sel.me };
}

export function removeRef(sel: Sel, chip: Chip): Sel {
  const s = { ...sel, contacts: [...sel.contacts], groups: [...sel.groups], keys: [...sel.keys] };
  if (chip.kind === 'me') s.me = false;
  else if (chip.kind === 'group') s.groups = s.groups.filter((x) => x !== chip.id);
  else if (chip.kind === 'contact') s.contacts = s.contacts.filter((x) => x !== chip.id);
  else s.keys = s.keys.filter((x) => x !== chip.id);
  return s;
}

export function selectionClass(chips: Chip[]): KeyClass | 'mixed' {
  return classOfSet(chips.map((c) => c.cls));
}

export interface Option {
  kind: 'contact' | 'group';
  id: string;
  name: string;
  cls: KeyClass;
  keys: number;
  /** adding it would mix PQ and classic with what's picked */
  mixes: boolean;
}

/** pickerOptions: matches for the search box (contacts and groups not yet picked), best matches first. */
export function pickerOptions(query: string, book: Book, sel: Sel, current: KeyClass | 'mixed', limit = 8): Option[] {
  const q = query.trim().toLowerCase();
  const base: KeyClass = current === 'mixed' ? '' : current;
  const out: Option[] = [];
  const add = (o: Omit<Option, 'mixes'>) => {
    if (q && !o.name.toLowerCase().includes(q)) return;
    out.push({ ...o, mixes: current === 'mixed' || canJoin(base, o.cls) === 'mixed' });
  };
  for (const g of book.groups) if (!sel.groups.includes(g.id)) add({ kind: 'group', id: g.id, name: g.name, cls: asClass(g.class), keys: g.keys });
  for (const c of book.contacts) if (!sel.contacts.includes(c.id)) add({ kind: 'contact', id: c.id, name: c.name, cls: asClass(c.recipient.class), keys: 1 });
  const rank = (o: Option) => (q && o.name.toLowerCase().startsWith(q) ? 0 : 1);
  return out.sort((a, b) => rank(a) - rank(b) || a.name.localeCompare(b.name)).slice(0, limit);
}

/** looksLikeKey: a pasted public key rather than a name search. */
export function looksLikeKey(q: string): boolean {
  const s = q.trim();
  return /^(age1|ssh-(ed25519|rsa)\s)/i.test(s) || (s.length > 40 && !/\s{2}/.test(s) && /^[A-Za-z0-9+/=_\-: ]+$/.test(s));
}

export interface LockState {
  items: number;
  mode: 'people' | 'pass';
  chips: number;
  /** error kind of the recipient check ('' = none) */
  checkError: string;
  checking: boolean;
  passphrase: string;
  passOk: boolean;
  advanced: boolean;
  needsClassicConfirm: boolean;
  classicAccepted: boolean;
  busy: boolean;
}

/** lockBlocker: the i18n key explaining why the Lock button is disabled, or null (Encrypt mockup: "Fix the key warning to lock"). */
export function lockBlocker(s: LockState): string | null {
  if (s.busy) return 'encrypt.reason.busy';
  if (s.items === 0) return 'encrypt.reason.noFiles';
  if (s.mode === 'pass') {
    if (!s.passphrase) return 'encrypt.reason.noPassphrase';
    if (!s.advanced && !s.passOk) return 'encrypt.reason.weakPassphrase';
    return null;
  }
  if (s.chips === 0) return 'encrypt.reason.noRecipients';
  if (s.checking) return 'encrypt.reason.checking';
  if (s.checkError === 'mixed-pq-classic') return 'encrypt.reason.fixWarning';
  if (s.checkError) return 'encrypt.reason.fixKeys';
  if (s.needsClassicConfirm && !s.classicAccepted) return 'encrypt.reason.confirmClassic';
  return null;
}

/** deleteOriginalAllowed: only with "include myself" in People mode (OQ-16, D-018). */
export function deleteOriginalAllowed(mode: 'people' | 'pass', me: boolean): boolean {
  return mode === 'people' && me;
}

/** plannedName is the output name the list shows before Go has planned it (mirrors crypt.EncryptedName / pack.ArchiveName). */
export function plannedName(name: string, isDir: boolean, pack: 'tar' | 'zip' = 'tar'): string {
  return isDir ? `${name}.${pack}.age` : `${name}.age`;
}

const compound = ['.tar.gz', '.tar.xz', '.tar.bz2', '.tar.zst'];

/** altName: "report.pdf.age" → "report (2).pdf.age" (OQ-20, mirrors crypt.AlternativeName). */
export function altName(name: string, n: number): string {
  let rest = name;
  let suffix = '';
  if (rest.length > 4 && rest.slice(-4).toLowerCase() === '.age') {
    suffix = rest.slice(-4);
    rest = rest.slice(0, -4);
  }
  const lower = rest.toLowerCase();
  for (const c of compound) {
    if (lower.endsWith(c) && rest.length > c.length) {
      return `${rest.slice(0, -c.length)} (${n})${rest.slice(-c.length)}${suffix}`;
    }
  }
  const dot = rest.lastIndexOf('.');
  if (dot <= 0) return `${rest} (${n})${suffix}`;
  return `${rest.slice(0, dot)} (${n})${rest.slice(dot)}${suffix}`;
}

export interface ItemLike {
  isDir: boolean;
  size: number;
  files?: number;
}

/** totals for the summary bar: item count and bytes. */
export function totals(items: ItemLike[]): { count: number; bytes: number } {
  return { count: items.length, bytes: items.reduce((a, i) => a + i.size, 0) };
}

/** percent of a job (0–100, or -1 when the total is unknown). */
export function percent(bytes: number, total: number): number {
  if (!(total > 0)) return -1;
  return Math.max(0, Math.min(100, Math.floor((bytes / total) * 100)));
}
