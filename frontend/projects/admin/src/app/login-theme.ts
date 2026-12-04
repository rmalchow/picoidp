import type { LoginTheme, ThemeImage, ThemeText } from './admin-api';

/**
 * The built-in look (admin-theming-ui design Decision 10): backend/internal/web/theme.go's
 * builtinWordmark and builtinHeading, and static/idp.css's light --color-primary. What a field shows
 * when no theme sets it; the built-in look has no message.
 */
export const BUILT_IN: Readonly<Record<ThemeText, string>> = { wordmark: 'PicoIDP', heading: 'Sign in', message: '', accent: '#0b5cad' };

export const THEME_TEXTS: readonly ThemeText[] = ['wordmark', 'heading', 'message', 'accent'];

/** The theme's values as a form edits them, and as the preview draws them. */
export type ThemeValues = Record<ThemeText, string>;

/** A theme as the sign-in page applies it: every text filled, the images that apply. */
export interface AppliedTheme extends ThemeValues {
  logo: ThemeImage | null;
  background: ThemeImage | null;
}

export type Source = 'own' | 'default' | 'built-in';

/** The theme the default (`def`) and, on a client, the client's (`own`) give: own over default over built-in, per field. */
export function applied(def: Pick<LoginTheme, ThemeText | 'logo' | 'background'>, own?: Pick<LoginTheme, ThemeText | 'logo' | 'background'> | null): AppliedTheme {
  const text = (k: ThemeText) => own?.[k] || def[k] || BUILT_IN[k];
  return {
    wordmark: text('wordmark'),
    heading: text('heading'),
    message: text('message'),
    accent: text('accent'),
    logo: own?.logo ?? def.logo ?? null,
    background: own?.background ?? def.background ?? null,
  };
}

/** Where field k's applied value comes from: on the default `own` is null and the default is its own. */
export function sourceOf(k: ThemeText | 'logo' | 'background', def: Partial<LoginTheme> | null, own: Partial<LoginTheme> | null): Source {
  if (own?.[k]) return 'own';
  if (def?.[k]) return own ? 'default' : 'own';
  return 'built-in';
}

/** `#rrggbb`, either case: what the colour input and the preview can take. */
export function isHex(v: string): boolean {
  return /^#[0-9a-fA-F]{6}$/.test(v);
}

/** The accent as sent: trimmed, lower case (the server stores lower case). */
export function normalAccent(v: string): string {
  return v.trim().toLowerCase();
}
