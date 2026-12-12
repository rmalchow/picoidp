import { Pipe, type PipeTransform } from '@angular/core';
import { type Params, translator } from './i18n';
import { catalogs, en } from './messages.generated';

/**
 * The kit's own words (top bar, menus, pager, footer, the API's errors): i18n/<language>/kit.json,
 * generated into messages.generated.ts.
 */
export type KitKey = keyof typeof en;

/** The kit's t. */
export const kt = translator(catalogs);

/** The kit's own `t` pipe, for the kit's templates. */
@Pipe({ name: 't', pure: false })
export class KitT implements PipeTransform {
  transform(key: KitKey, params?: Params): string {
    return kt(key, params);
  }
}

/** Server messages whose code has several (validation reasons, conflicts, refusals), by the entry that says them. */
const API_MESSAGES: Readonly<Record<string, KitKey>> = {
  'you may not do this': 'api.forbidden',
  'no such object': 'api.not_found',
  'no such group': 'api.not_found',
  'no such passkey': 'api.not_found',
  'no such request': 'api.not_found',
  'no such allowed app': 'api.not_found',
  'malformed or out of range': 'api.bad_request',
  'malformed JSON body': 'api.bad_request',
  'already exists': 'api.conflict',
  'cross-origin request refused': 'api.cross_origin',
  'only an administrator can change your email': 'api.email_admin_only',
  'you may change only your names': 'api.names_only',
  'the image must be at most 256 KiB': 'api.image_256k',
  'the image must be at most 2 MiB': 'api.image_2m',
  'no such request: decided meanwhile': 'api.request_decided',
  'not an offered language': 'api.not_offered_language',
  'username already exists': 'api.username_taken',
  'email already exists': 'api.email_taken',
  'name already exists': 'api.name_taken',
  required: 'field.required',
  'too short': 'field.too_short',
  'too long': 'field.too_long',
  'contains control or invisible characters': 'field.control',
  'contains compatibility characters (e.g. fullwidth letters)': 'field.compat',
  'contains white space': 'field.white_space',
  'has leading or trailing white space': 'field.trim',
  'contains "@"': 'field.at',
  'must be a bare address such as alice@example.org': 'field.email_bare',
  'must be 1 to 64 characters without control characters': 'field.name',
};

/** Codes whose message varies: translated by message only, else shown as sent. */
const BY_MESSAGE = new Set(['invalid', 'conflict', 'forbidden', 'not_found', 'too_large', 'bad_request']);

/**
 * An API error's words in the current language: by its message where the code has several, else by
 * its code; a message without an entry is shown as the server sent it (English).
 */
export function apiText(code: string, message: string | undefined): string {
  const byMessage = message !== undefined ? API_MESSAGES[message] : undefined;
  if (byMessage) return kt(byMessage);
  if (message !== undefined && BY_MESSAGE.has(code)) return message;
  const key = `api.${code}` as KitKey;
  return key in en ? kt(key) : (message ?? kt('api.error'));
}
