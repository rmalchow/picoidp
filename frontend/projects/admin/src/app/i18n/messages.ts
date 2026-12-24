// The admin app's texts: a key of i18n/en/app/admin.json, in the language the page shows (see frontend/src/i18n/messages.ts).
import { catalogue } from '@idp/i18n/messages';
import { en } from './admin/en';
import { loaders } from './admin/index';

/** A key of the admin catalogue. The build fails for a key that English does not have. */
export type AdminKey = keyof typeof en;

const admin = catalogue(en, loaders);

/** The admin app's text for a key, in the current language. */
export const t = admin.t;

/** Shows the language `tag` (English when it is not offered). */
export const useLanguage = admin.use;
