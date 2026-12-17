import { Pipe, type PipeTransform, signal } from '@angular/core';
import { LANGUAGES } from './languages.generated';

export { LANGUAGES };

/**
 * The apps' languages (i18n-profile design.md): a runtime catalog per app, English its source, read
 * through a `t` function and pipe; the language is a signal, switched without a reload. The catalogs
 * and LANGUAGES are generated from i18n/ at the repository root (frontend/scripts/i18n.mjs): edit there.
 */

export type Lang = (typeof LANGUAGES)[number]['tag'];

/** A catalog value: a text with {name} placeholders, or for a counted text one per CLDR plural category, `other` always. */
export type Entry = string | ({ other: string } & Partial<Record<Intl.LDMLPluralRule, string>>);

/** The translation of a source catalog T: every key of T and no other, else tsc fails. */
export type Translation<T> = { readonly [K in keyof T]: Entry };

/** A catalog and its translations, one per offered language. */
export type Catalogs<T> = { readonly en: T } & { readonly [L in Exclude<Lang, 'en'>]: Translation<T> };

/** Placeholder values; `n` also picks a counted entry's plural form. Numbers are written the language's way. */
export type Params = Readonly<Record<string, string | number>>;

function isLang(l: string): l is Lang {
  return LANGUAGES.some((x) => x.tag === l);
}

/** The language the server wrote on the root element when it served the app (the browser's pick, else its default). */
function startLang(): Lang {
  const l = typeof document === 'undefined' ? '' : document.documentElement.lang;
  return isLang(l) ? l : 'en';
}

/** The apps' current language. */
export const language = signal<Lang>(startLang());

/** Switches the language at runtime: the signal and the root element's lang and dir. */
export function useLanguage(l: Lang): void {
  language.set(l);
  document.documentElement.lang = l;
  document.documentElement.dir = 'ltr'; // every offered language so far
}

/**
 * Follows the language the server says the app runs in for this browser (`language` of GET /api/me and
 * GET /api/session, language-pick design.md), for an entry page served without it (ng serve in the dev
 * stack): switches when it is offered and not the current one.
 */
export function followLanguage(l: string | undefined): void {
  if (l && isLang(l) && l !== language()) useLanguage(l);
}

const rules = new Map<Lang, Intl.PluralRules>();
const numbers = new Map<Lang, Intl.NumberFormat>();

/** The CLDR plural category of n in the current language. */
export function pluralOf(n: number): Intl.LDMLPluralRule {
  const l = language();
  let r = rules.get(l);
  if (!r) rules.set(l, (r = new Intl.PluralRules(l)));
  return r.select(n);
}

/** n written the current language's way ("1,234" or "1.234"). */
export function formatNumber(n: number): string {
  const l = language();
  let f = numbers.get(l);
  if (!f) numbers.set(l, (f = new Intl.NumberFormat(l)));
  return f.format(n);
}

const lists = new Map<string, Intl.ListFormat>();

/**
 * Items joined the current language's way: with its "and" ("a, b and c", "a, b und c") or "or" by default, and
 * 'unit' for a list of values that is not a sentence ("a, b, c"). Intl.ListFormat, never a ", " in code
 * (i18n/README.md, "Lists").
 */
export function listOf(items: readonly string[], type: 'and' | 'or' | 'unit' = 'and'): string {
  const key = `${language()}:${type}`;
  let f = lists.get(key);
  const kind = type === 'or' ? 'disjunction' : type === 'unit' ? 'unit' : 'conjunction';
  if (!f) lists.set(key, (f = new Intl.ListFormat(language(), { style: 'long', type: kind })));
  return f.format(items);
}

/**
 * A text with one {link} placeholder, cut in two around it: the text before and after the link, which the
 * template puts around its <a> (i18n/README.md, "Links"). A translation may place the link anywhere.
 */
export function aroundLink(text: string): { before: string; after: string } {
  const [before = '', after = ''] = text.split('{link}');
  return { before, after };
}

/** How a date is written: the date ("12 Dec 2026", "12.12.2026"), or the date and time. */
export type DateStyle = 'date' | 'datetime';

/** A timestamp in the current language and the browser's time zone; '' for none. */
export function formatDate(value: string | number | Date | null | undefined, style: DateStyle = 'date'): string {
  if (value === null || value === undefined || value === '') return '';
  const d = value instanceof Date ? value : new Date(value);
  if (Number.isNaN(d.getTime())) return '';
  return d.toLocaleString(language(), style === 'date' ? { dateStyle: 'medium' } : { dateStyle: 'medium', timeStyle: 'short' });
}

/** Fills an entry: the plural form for params.n, then each {name}; an unknown placeholder stays as written. */
function fill(e: Entry, params?: Params): string {
  const text = typeof e === 'string' ? e : (e[pluralOf(Number(params?.['n'] ?? 0))] ?? e.other);
  if (!params) return text;
  return text.replace(/\{([A-Za-z_]+)\}/g, (m, k: string) => {
    const v = params[k];
    return v === undefined ? m : typeof v === 'number' ? formatNumber(v) : v;
  });
}

/**
 * The `t` function of a catalog: a key in the current language, else in English, else the key itself
 * (never reached: tsc holds the keys). Reading the language signal, a template using it follows a switch.
 */
export function translator<T extends Record<string, Entry>>(catalogs: Catalogs<T>): (key: keyof T & string, params?: Params) => string {
  return (key, params) => {
    const l = language();
    const e = (catalogs[l] as Record<string, Entry | undefined>)[key] ?? catalogs.en[key] ?? key;
    return fill(e, params);
  };
}

/** {{ value | when }} or {{ value | when: 'datetime' }}: formatDate as a pipe (impure: it follows the language). */
@Pipe({ name: 'when', pure: false })
export class When implements PipeTransform {
  transform(value: string | number | Date | null | undefined, style: DateStyle = 'date'): string {
    return formatDate(value, style);
  }
}
