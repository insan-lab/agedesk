// Pure i18n helpers (no Svelte), unit-tested in i18n-core.test.ts.
export type Dict = Record<string, string>;
export type Params = Record<string, string | number>;

const pluralCache = new Map<string, Intl.PluralRules>();

function plural(lang: string, n: number): string {
  let pr = pluralCache.get(lang);
  if (!pr) {
    pr = new Intl.PluralRules(lang);
    pluralCache.set(lang, pr);
  }
  return pr.select(n);
}

function lookup(dict: Dict, key: string, lang: string, params?: Params): string | undefined {
  const direct = dict[key];
  if (direct) return direct;
  if (params && typeof params.count === 'number') {
    const form = dict[`${key}.${plural(lang, params.count)}`] || dict[`${key}.other`];
    if (form) return form;
  }
  return undefined;
}

/** format resolves key (falling back to English, then to the key itself) and fills {placeholders}. */
export function format(dict: Dict, fallback: Dict, lang: string, key: string, params?: Params): string {
  const s = lookup(dict, key, lang, params) ?? lookup(fallback, key, 'en', params) ?? key;
  if (!params) return s;
  return s.replace(/\{(\w+)\}/g, (m, name: string) => {
    const v = params[name];
    if (v === undefined) return m;
    return typeof v === 'number' ? v.toLocaleString(lang === 'bn' ? 'bn-BD' : 'en-US') : v;
  });
}

/** missingKeys lists keys of a that b lacks (for the en/bn parity check). */
export function missingKeys(a: Dict, b: Dict): string[] {
  return Object.keys(a).filter((k) => !(k in b));
}
