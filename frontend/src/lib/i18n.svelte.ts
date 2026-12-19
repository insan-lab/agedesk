// Tiny i18n: flat JSON dictionaries (src/i18n/<lang>.json), {name}
// placeholders, plural forms via "<key>.one" / "<key>.other" (Intl.PluralRules)
// and English fallback for missing or empty strings. No UI text lives in
// components; every string goes through t().
import en from '../i18n/en.json';
import bn from '../i18n/bn.json';
import { format, type Dict, type Params } from './i18n-core';

export type Lang = 'en' | 'bn';
export const languages: Lang[] = ['en', 'bn'];

const dicts: Record<Lang, Dict> = { en, bn };

const state = $state({ lang: 'en' as Lang });

export function setLang(lang: Lang) {
  state.lang = languages.includes(lang) ? lang : 'en';
  document.documentElement.lang = state.lang;
}

export function lang(): Lang {
  return state.lang;
}

/** t looks up key in the current language (reactive in templates). */
export function t(key: string, params?: Params): string {
  return format(dicts[state.lang], dicts.en, state.lang, key, params);
}
