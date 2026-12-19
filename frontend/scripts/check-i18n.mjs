// Fails if bn.json and en.json don't have the same keys, if en.json has
// empty strings, or if a t('…') key used in src/ is missing from en.json.
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';

const en = JSON.parse(readFileSync('src/i18n/en.json', 'utf8'));
const bn = JSON.parse(readFileSync('src/i18n/bn.json', 'utf8'));
const problems = [];
for (const k of Object.keys(en)) if (!(k in bn)) problems.push(`bn.json lacks ${k}`);
for (const k of Object.keys(bn)) if (!(k in en)) problems.push(`bn.json has extra ${k}`);
for (const [k, v] of Object.entries(en)) if (!v) problems.push(`en.json: empty ${k}`);

function walk(dir) {
  for (const name of readdirSync(dir)) {
    const p = join(dir, name);
    if (name === 'wailsjs' || name === 'i18n') continue;
    if (statSync(p).isDirectory()) walk(p);
    else if (/\.(svelte|ts)$/.test(name) && !name.endsWith('.test.ts')) {
      const src = readFileSync(p, 'utf8');
      for (const m of src.matchAll(/\bt\(\s*'([a-zA-Z0-9_.-]+)'/g)) {
        const k = m[1];
        if (!(k in en) && !(`${k}.other` in en)) problems.push(`${p}: unknown key ${k}`);
      }
    }
  }
}
walk('src');
if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
console.log(`i18n ok: ${Object.keys(en).length} keys`);
