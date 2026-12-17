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

/**
 * An API error's words in the current language. The server sends a code (the status's kind, `error`) and a reason
 * (a machine token that refines it, or nothing when the code alone names the text), never English text, so the
 * words come from the catalogue by name: an invalid field's reason as field.<reason>, else the reason as
 * api.<reason>, else the code as api.<code>, else the generic api.error.
 */
export function apiText(code: string, reason: string | undefined): string {
  const names = [code === 'invalid' && reason ? `field.${reason}` : '', reason ? `api.${reason}` : '', `api.${code}`];
  for (const name of names) if (name && name in en) return kt(name as KitKey);
  return kt('api.error');
}
