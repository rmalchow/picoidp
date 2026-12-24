// The profile app's texts: a key of i18n/en/app/profile.json, in the language the page shows (see frontend/src/i18n/messages.ts).
import { catalogue } from '@idp/i18n/messages';
import { en } from './profile/en';
import { loaders } from './profile/index';

/** A key of the profile catalogue. The build fails for a key that English does not have. */
export type ProfileKey = keyof typeof en;

const profile = catalogue(en, loaders);

/** The profile app's text for a key, in the current language. */
export const t = profile.t;

/** Shows the language `tag` (English when it is not offered). */
export const useLanguage = profile.use;
