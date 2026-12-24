// The kit's words for the apps (pager, menus, footer, API errors), read in the language the page shows.
import { render, language, type Entry, type Values } from './messages';
import { catalogs, en } from './kit.generated';

export type KitKey = keyof typeof en;

/** A kit word in the current language. */
export function kt(key: KitKey, values: Values = {}): string {
  const tag = language();
  return render((catalogs as Readonly<Record<string, Readonly<Record<string, Entry>>>>)[tag]?.[key], tag, values, en[key]);
}
