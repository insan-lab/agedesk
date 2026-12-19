// "Same thing on the command line" (AdvEncrypt, D-024, E-08): the age
// command for the current choices, written for the user's shell. Long
// post-quantum keys are shortened on screen; the copied text has them in
// full, or uses `-R recipients.txt` when the shell's line limit would be hit.
import { shortKey } from './format';

export type Shell = 'posix' | 'powershell' | 'cmd';

export interface CommandInput {
  shell: Shell;
  keys: string[];
  /** recipients files (-R), e.g. an exported group */
  files?: string[];
  passphrase: boolean;
  armor: boolean;
  input: string;
  output: string;
  isDir: boolean;
  /** shorten keys for display */
  short?: boolean;
}

/** Practical command-line limits (cmd.exe 8191, PowerShell ~32k). */
export const limits: Record<Shell, number> = { posix: 100_000, powershell: 30_000, cmd: 8_000 };

export function shellFor(os: string): Shell {
  return os === 'windows' ? 'powershell' : 'posix';
}

export function quote(shell: Shell, s: string): string {
  if (/^[A-Za-z0-9_@%+=:,./\\-]+$/.test(s)) return s;
  if (shell === 'cmd') return `"${s.replace(/"/g, '""')}"`;
  if (shell === 'powershell') return `'${s.replace(/'/g, "''")}'`;
  return `'${s.replace(/'/g, `'\\''`)}'`;
}

const cont: Record<Shell, string> = { posix: ' \\', powershell: ' `', cmd: ' ^' };

/** ageCommand returns the command text and whether it had to use a recipients file. */
export function ageCommand(c: CommandInput): { text: string; usesFile: boolean } {
  const full = build(c, false);
  const usesFile = !c.short && full.length > limits[c.shell] && c.keys.length > 0;
  return { text: build(c, usesFile), usesFile };
}

function build(c: CommandInput, useFile: boolean): string {
  const q = (s: string) => quote(c.shell, s);
  const parts: string[] = [];
  if (c.isDir) parts.push(`tar -cf - ${q(c.input)} |`);
  parts.push('age');
  if (c.armor) parts.push('-a');
  if (c.passphrase) parts.push('-p');
  else if (useFile) parts.push('-R recipients.txt');
  else {
    for (const k of c.keys) {
      let key = k;
      if (c.short) {
        const s = shortKey(k, 14, 6);
        if (s.hidden) key = `${s.head}…${s.tail}`;
      }
      parts.push(`-r ${q(key)}`);
    }
    for (const f of c.files ?? []) parts.push(`-R ${q(f)}`);
  }
  parts.push(`-o ${q(c.output)}`);
  if (!c.isDir) parts.push(q(c.input));
  // One option per line, like the mockup. `tar … |` stays on the first line.
  const lines: string[] = [];
  for (const p of parts) {
    if (p.endsWith('|') || lines.length === 0) lines.push(p);
    else if (lines.length === 1 && lines[0].endsWith('|')) lines[0] += ' ' + p;
    else lines.push('  ' + p);
  }
  return lines.map((l, i) => (i < lines.length - 1 ? l + cont[c.shell] : l)).join('\n');
}
