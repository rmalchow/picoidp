import { Pipe, type PipeTransform } from '@angular/core';
import { type Params, translator } from '@idp/kit';
import * as access from './messages/access';
import * as common from './messages/common';
import * as objects from './messages/objects';
import * as rules from './messages/rules';
import * as settings from './messages/settings';
import * as shell from './messages/shell';

/**
 * The admin app's words (i18n-admin design.md Decision 1): one catalog per part of the app under
 * messages/, English the source, each German one typed against its English one; keys carry the
 * part's prefix, so the parts never share a key. German says Sie and uses the sign-in pages' terms.
 */
const en = { ...common.en, ...rules.en, ...shell.en, ...objects.en, ...access.en, ...settings.en };
const de = { ...common.de, ...rules.de, ...shell.de, ...objects.de, ...access.de, ...settings.de };

export type Key = keyof typeof en;

/** The admin app's t: a key in the current language. */
export const t = translator({ en, de });

/** {{ 'key' | t }}, {{ 'key' | t: { name: … } }}: t as a pipe (impure: it follows the language). */
@Pipe({ name: 't', pure: false })
export class T implements PipeTransform {
  transform(key: Key, params?: Params): string {
    return t(key, params);
  }
}
