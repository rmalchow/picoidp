import { Pipe, type PipeTransform } from '@angular/core';
import { type Params, translator } from '@idp/shared';
import { catalogs, type en } from './messages.generated';

/**
 * The admin app's words: i18n/<language>/admin.json, generated into messages.generated.ts. Keys
 * carry the part of the app as a prefix (i18n-admin design.md Decision 1). German says Sie and uses
 * the sign-in pages' terms.
 */
export type Key = keyof typeof en;

/** The admin app's t: a key in the current language. */
export const t = translator(catalogs);

/** {{ 'key' | t }}, {{ 'key' | t: { name: … } }}: t as a pipe (impure: it follows the language). */
@Pipe({ name: 't', pure: false })
export class T implements PipeTransform {
  transform(key: Key, params?: Params): string {
    return t(key, params);
  }
}
