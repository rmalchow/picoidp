import { Pipe, type PipeTransform } from '@angular/core';
import { type Params, translator } from '@idp/shared';
import { catalogs, type en } from './messages.generated';

/**
 * My profile's words: i18n/<language>/profile.json, generated into messages.generated.ts. The kit's
 * words are the kit's.
 */
export type Key = keyof typeof en;

/** My profile's t: a key in the current language. */
export const t = translator(catalogs);

/** {{ 'key' | t }}, {{ 'key' | t: { name: … } }}: t as a pipe (impure: it follows the language). */
@Pipe({ name: 't', pure: false })
export class T implements PipeTransform {
  transform(key: Key, params?: Params): string {
    return t(key, params);
  }
}
