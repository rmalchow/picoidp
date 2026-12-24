// The runtime both apps share: the language the page shows, the plural lookup, and the lookup of one app's catalogue.
// Generated modules (kit.generated.ts, languages.generated.ts and each app's per-language modules) come from
// i18n/ through `npx pico-uikit-i18n`; this file is written by hand and holds no texts.
import { signal } from '@angular/core';

/** One text: a string, or the plural forms of a counted text ({ one, other }). */
export type Entry = string | Readonly<Record<string, string>>;
/** The values a text's {name} placeholders take; {n} is the count a plural form is chosen by. */
export type Values = Readonly<Record<string, string | number>>;

/** The language the page shows: a tag from languages.json. The app's shell sets it from the server's answer. */
export const language = signal('en');

/** The text in a language, with its placeholders filled in. A plural form comes from Intl.PluralRules for values.n. */
export function render(entry: Entry | undefined, tag: string, values: Values, fallback: Entry): string {
  const e = entry ?? fallback;
  const text = typeof e === 'string' ? e : (e[new Intl.PluralRules(tag).select(Number(values['n'] ?? 1))] ?? e['other'] ?? '');
  return text.replace(/\{(\w+)\}/g, (_, name: string) => String(values[name] ?? `{${name}}`));
}

/**
 * The lookup of one app's catalogue: `t(key, values)` in the current language, the English text where the language has none.
 * `loaders` are the per-language modules of the app (its generated index.ts): each is loaded when its language is shown.
 */
export function catalogue<K extends string>(
  en: Readonly<Record<K, Entry>>,
  loaders: Readonly<Record<string, () => Promise<{ messages: Readonly<Record<string, Entry>> }>>>,
) {
  const texts = signal<Readonly<Record<string, Entry>>>(en);
  const t = (key: K, values: Values = {}): string => render(texts()[key], language(), values, en[key]);
  /** Shows the language `tag` (English when it is not offered): loads its texts, then switches the page to them. */
  const use = async (tag: string): Promise<void> => {
    const load = loaders[tag];
    if (!load) return use('en');
    const { messages } = await load();
    texts.set(messages);
    language.set(tag);
  };
  return { t, use };
}
