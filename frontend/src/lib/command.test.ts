import { describe, expect, it } from 'vitest';
import { ageCommand, quote, shellFor, type CommandInput } from './command';

const base: CommandInput = { shell: 'posix', keys: ['age1pq1abc', 'age1xyz'], passphrase: false, armor: false, input: 'Q4 budget.xlsx', output: 'Q4 budget.xlsx.age', isDir: false };

describe('age command', () => {
  it('posix', () => {
    expect(ageCommand(base).text).toBe("age \\\n  -r age1pq1abc \\\n  -r age1xyz \\\n  -o 'Q4 budget.xlsx.age' \\\n  'Q4 budget.xlsx'");
  });
  it('powershell and cmd use their own continuation and quotes', () => {
    expect(ageCommand({ ...base, shell: 'powershell', keys: ['age1x'] }).text).toBe("age `\n  -r age1x `\n  -o 'Q4 budget.xlsx.age' `\n  'Q4 budget.xlsx'");
    expect(ageCommand({ ...base, shell: 'cmd', keys: ['age1x'], armor: true }).text).toBe('age ^\n  -a ^\n  -r age1x ^\n  -o "Q4 budget.xlsx.age" ^\n  "Q4 budget.xlsx"');
  });
  it('passphrase and folders', () => {
    expect(ageCommand({ ...base, keys: [], passphrase: true, input: 'f', output: 'f.age' }).text).toBe('age \\\n  -p \\\n  -o f.age \\\n  f');
    expect(ageCommand({ ...base, keys: ['age1x'], isDir: true, input: 'contracts', output: 'contracts.tar.age' }).text).toBe(
      'tar -cf - contracts | age \\\n  -r age1x \\\n  -o contracts.tar.age',
    );
  });
  it('long key lists fall back to a recipients file when the shell limit is hit (E-08)', () => {
    const keys = Array.from({ length: 6 }, (_, i) => 'age1pq1' + 'q'.repeat(1952) + i);
    const cmd = ageCommand({ ...base, shell: 'cmd', keys });
    expect(cmd.usesFile).toBe(true);
    expect(cmd.text).toContain('-R recipients.txt');
    expect(cmd.text).not.toContain('age1pq1q');
    expect(ageCommand({ ...base, shell: 'posix', keys }).usesFile).toBe(false);
  });
  it('shortened display keeps keys readable', () => {
    const k = 'age1pq1' + 'q'.repeat(1952);
    const s = ageCommand({ ...base, keys: [k], short: true }).text;
    expect(s.length).toBeLessThan(200);
    expect(s).toContain('…');
  });
  it('recipients files (groups) get -R', () => {
    expect(ageCommand({ ...base, keys: ['age1x'], files: ['it-team-recipients.txt'], input: 'f', output: 'f.age' }).text).toBe(
      'age \\\n  -r age1x \\\n  -R it-team-recipients.txt \\\n  -o f.age \\\n  f',
    );
  });
  it('quoting', () => {
    expect(quote('posix', "it's")).toBe(`'it'\\''s'`);
    expect(quote('powershell', "it's")).toBe("'it''s'");
    expect(quote('cmd', 'a b')).toBe('"a b"');
    expect(quote('posix', 'C:\\IT\\x.txt')).toBe('C:\\IT\\x.txt');
    expect(shellFor('windows')).toBe('powershell');
    expect(shellFor('linux')).toBe('posix');
  });
});
