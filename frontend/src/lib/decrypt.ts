// Pure helpers for the Decrypt screens (unit-tested).
import type { AppError } from './errors';

/** The part of a planned file (app.DecryptItem) these helpers need. */
export interface Row {
  path: string;
  passphrase: boolean;
  canExtract: boolean;
  error?: AppError | null;
}

/** The part of a job result (JobResult) these helpers need. */
export interface Outcome {
  input: string;
  error?: AppError | null;
}

const usable = (rows: Row[]) => rows.filter((r) => !r.error);

/** needsPassphrase: some readable file was locked with a passphrase. */
export const needsPassphrase = (rows: Row[]) => usable(rows).some((r) => r.passphrase);
/** needsKeys: some readable file needs one of my keys (so the vault must be unlocked). */
export const needsKeys = (rows: Row[]) => usable(rows).some((r) => !r.passphrase);
/** hasPacked: "Extract folder" can be offered (OQ-40). */
export const hasPacked = (rows: Row[]) => usable(rows).some((r) => r.canExtract);

export interface BlockerInput {
  rows: Row[];
  unlocked: boolean;
  busy: boolean;
  planning: boolean;
}

/** decryptBlocker is the i18n key saying why "Unlock" is disabled ('' = it can start). */
export function decryptBlocker(i: BlockerInput): string {
  if (i.busy) return 'decrypt.reason.busy';
  if (!i.rows.length) return 'decrypt.reason.noFiles';
  if (i.planning) return 'decrypt.reason.checking';
  if (!usable(i.rows).length) return 'decrypt.reason.unreadable';
  // A passphrase file doesn't need the vault; a key file does, unless every readable file is a passphrase file.
  if (needsKeys(i.rows) && !i.unlocked && !needsPassphrase(i.rows)) return 'decrypt.reason.locked';
  return '';
}

/** retryPaths: the files that failed only because the passphrase was wrong. */
export function retryPaths(results: Outcome[]): string[] {
  return results.filter((r) => r.error?.kind === 'wrong-passphrase').map((r) => r.input);
}

/** failedKinds lists the distinct error kinds of a job. */
export function failedKinds(results: Outcome[]): string[] {
  return [...new Set(results.filter((r) => r.error).map((r) => r.error!.kind))];
}

export type PreviewKind = 'image' | 'text' | 'none';

const IMAGE = /\.(png|jpe?g|gif|webp)$/i;
const NEVER = /\.(tar|zip|pdf|svg|exe|dll|bin|iso|7z|gz|xz|docx?|xlsx?|pptx?)$/i;

/** previewKind guesses from the decrypted name (the file name minus ".age") whether Preview is offered. */
export function previewKind(name: string): PreviewKind {
  const base = name.replace(/\.age$/i, '');
  if (IMAGE.test(base)) return 'image';
  if (NEVER.test(base)) return 'none';
  return 'text';
}

/** isArmoredText: pasted text that is (or starts like) an armored age message. */
export function isArmoredText(s: string): boolean {
  return s.trimStart().startsWith('-----BEGIN AGE ENCRYPTED FILE-----');
}

/** isCompleteArmor: the pasted message also has its END line, so it's worth trying right away. */
export function isCompleteArmor(s: string): boolean {
  return isArmoredText(s) && s.includes('-----END AGE ENCRYPTED FILE-----');
}

/** baseName of a path with either separator. */
export function baseName(p: string): string {
  return p.split(/[\\/]/).filter(Boolean).pop() ?? p;
}

/** dirName of a path with either separator ("" for a bare name). */
export function dirName(p: string): string {
  const i = Math.max(p.lastIndexOf('/'), p.lastIndexOf('\\'));
  return i <= 0 ? '' : p.slice(0, i);
}
