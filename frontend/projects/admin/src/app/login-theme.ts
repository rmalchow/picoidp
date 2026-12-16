import type { LoginTheme, ThemeField, ThemeImage, ThemeImageField, ThemeText } from './admin-api';
import { t } from './i18n';

/**
 * The built-in look (admin-theming-ui design Decision 10): backend/internal/web/theme.go's
 * builtinWordmark and builtinHeading, and static/idp.css's light --color-primary. What a field shows
 * when no theme sets it; the built-in look has no message. The heading, like the sign-in page's, is in
 * the current language (a getter: the language changes at run time).
 */
export const BUILT_IN: Readonly<Record<ThemeText, string>> = {
  wordmark: 'PicoIDP',
  get heading() {
    return t('admin.theme.builtin_heading');
  },
  message: '',
  accent: '#0b5cad',
  font: 'roboto-condensed',
  corners: 'medium',
  shadow: 'soft',
  topbar: 'follow',
  logo_plate: 'none',
  background_preset: 'aurora',
};

export const THEME_TEXTS: readonly ThemeText[] = ['wordmark', 'heading', 'message', 'accent', 'font', 'corners', 'shadow', 'topbar', 'logo_plate', 'background_preset'];

/** The choices of theme-looks, in order (directory/theme.go's lists). */
export const BACKGROUND_PRESETS: readonly string[] = ['plain', 'aurora', 'gradient', 'dots', 'grid', 'spectrum', 'deep'];
export const CORNERS: readonly string[] = ['square', 'small', 'medium', 'large', 'round'];
export const SHADOWS: readonly string[] = ['none', 'soft', 'strong'];
/** The top bar's styles and the logo plates (topbar-style; directory/theme.go's lists). */
export const TOPBARS: readonly string[] = ['follow', 'dark', 'accent'];
export const LOGO_PLATES: readonly string[] = ['none', 'light'];

/** The fonts a theme may choose (theme-fonts), by value, with their family names in fonts.css. */
export const FONTS: readonly { value: string; family: string }[] = [
  { value: 'roboto-condensed', family: 'Roboto Condensed' },
  { value: 'noto-sans', family: 'Noto Sans' },
];

/**
 * The font stack of /static/fonts/fonts.css with `font` at its head: what the sign-in page draws in
 * (theme-fonts design Decision 1). A value that is no font is Roboto Condensed's stack.
 */
export function fontStack(font: string): string {
  const head = FONTS.find((f) => f.value === font)?.family ?? 'Roboto Condensed';
  return `'${head}', 'Noto Sans Hebrew', system-ui, sans-serif`;
}

/** The theme's values as a form edits them, and as the preview draws them. */
export type ThemeValues = Record<ThemeText, string>;

/** A theme as the sign-in page applies it: every text filled, the images that apply. */
export interface AppliedTheme extends ThemeValues {
  /** The wordmark a theme sets, which the top bar shows as text beside the logo; '' when none does (one-top-bar). */
  wordmarkText: string;
  logo: ThemeImage | null;
  /** The background image shown; null where a preset is (background_preset then names it). */
  background: ThemeImage | null;
}

type Values = Pick<LoginTheme, ThemeText | 'logo' | 'background'>;

/**
 * The theme the default (`def`) and, on a client, the client's (`own`) give: own over default over
 * built-in, per field; a field in `locked` (one the default does not let clients override) takes the
 * default's value even where `own` sets one (theming-follow-default design Decision 9).
 */
export function applied(def: Values, own?: Values | null, locked: readonly ThemeField[] = []): AppliedTheme {
  const lockOf = (k: ThemeText | ThemeImageField): ThemeField => (k === 'background_preset' ? 'background' : k);
  const mine = <K extends ThemeText | ThemeImageField>(k: K): Values[K] | null | undefined => (locked.includes(lockOf(k)) ? null : own?.[k]);
  const text = (k: ThemeText) => mine(k) || def[k] || BUILT_IN[k];
  // The background is one unit, image or preset (theme-looks design Decision 2): the client's, else
  // the default's, else the built-in preset.
  const ownBg = mine('background') ?? null;
  const ownPreset = mine('background_preset') || '';
  const bg = ownBg || ownPreset ? { image: ownBg, preset: ownBg ? '' : ownPreset } : { image: def.background ?? null, preset: def.background ? '' : def.background_preset || BUILT_IN.background_preset };
  return {
    wordmark: text('wordmark'),
    wordmarkText: mine('wordmark') || def.wordmark || '',
    heading: text('heading'),
    message: text('message'),
    accent: text('accent'),
    font: text('font'),
    corners: text('corners'),
    shadow: text('shadow'),
    topbar: text('topbar'),
    logo_plate: text('logo_plate'),
    background_preset: bg.preset,
    logo: mine('logo') ?? def.logo ?? null,
    background: bg.image,
  };
}

/** `#rrggbb`, either case: what the colour input and the preview can take. */
export function isHex(v: string): boolean {
  return /^#[0-9a-fA-F]{6}$/.test(v);
}

/** The accent as sent: trimmed, lower case (the server stores lower case). */
export function normalAccent(v: string): string {
  return v.trim().toLowerCase();
}
