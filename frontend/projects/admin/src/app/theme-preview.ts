import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { AppLogo, BrandLockup, BrandMark } from '@idp/kit';
import { T, t } from './i18n';
import { type AppliedTheme, fontStack, isHex } from './login-theme';

/** The client band of a client's preview: the client's stored display name and logo URL. */
export interface PreviewBand {
  name: string;
  logo: string | null;
}

/**
 * <idp-theme-preview [theme]="applied">: a static picture of /login under a theme (admin-theming-ui
 * design Decision 9): the tab title, the top bar (the logo or the built-in mark, and the wordmark a theme
 * sets beside it, as the page's opaque bar draws them; one-top-bar), the card with heading,
 * message, a field and the button in the accent, the background. Drawn from the values, never a frame;
 * nothing in it is focusable. Fixed light colours from static/idp.css's light palette, not the admin
 * app's tokens, which follow the admin's own light or dark mode. The button's text and the built-in
 * logo's shade are derived from the accent as the sign-in page's stylesheet derives them (accentShades).
 * With [band] (a client's preview), the card begins with the client band the sign-in pages show for
 * that client: its logo, or the generic disc, and its name (signin-client-chip design Decision 10).
 */
@Component({
  selector: 'idp-theme-preview',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [AppLogo, BrandLockup, BrandMark, T],
  template: `
    <figure>
      <div class="frame" role="img" [attr.aria-label]="'preview.aria' | t" [style.font-family]="font()" [style.--accent]="theme().accent"
        [style.--accent-on]="shades()?.on" [style.--accent-text]="shades()?.text">
        <div class="tab"><span class="dot" aria-hidden="true"></span><span class="title">{{ title() }}</span></div>
        <div class="page" [class.backdrop]="!!theme().background" [style.background-image]="bg()">
          <div class="top">
            @if (theme().logo; as l) {
              <span class="logo-box"><img class="logo" [src]="l.url" [alt]="theme().wordmark" /></span>
            } @else if (theme().wordmarkText) {
              <idp-brand-mark class="builtin on-baseline" />
            } @else {
              <idp-brand-lockup class="builtin" />
            }
            @if (theme().wordmarkText; as w) { <span class="wordmark">{{ w }}</span> }
          </div>
          <div class="card">
            @if (band(); as b) {
              <p class="band"><idp-app-logo [src]="b.logo" /><span class="name">{{ b.name }}</span></p>
            }
            <p class="heading">{{ theme().heading }}</p>
            @if (theme().message) { <p class="message">{{ theme().message }}</p> }
            <span class="field" aria-hidden="true"></span>
            <span class="button">{{ 'preview.sign_in' | t }}</span>
          </div>
        </div>
      </div>
      <figcaption class="muted">{{ 'preview.caption' | t }}</figcaption>
    </figure>
  `,
  styles: `
    :host { display: block; }
    figure { margin: 0; }
    figcaption { margin-top: var(--space-2); font-size: var(--font-size-xs); }
    /* idp.css, light: page #f6f7f9, card #ffffff, border #dde1e7, text #161a20, muted #525b68. */
    .frame { border: 1px solid #dde1e7; border-radius: 10px; overflow: hidden; color: #161a20; background: #f6f7f9; user-select: none; }
    .tab { display: flex; align-items: center; gap: 0.4rem; height: 1.75rem; padding: 0 0.75rem; background: #e9ecf0; border-bottom: 1px solid #dde1e7; font-size: 0.75rem; }
    .dot { width: 0.6rem; height: 0.6rem; border-radius: 2px; background: #868f9c; flex: none; }
    .title { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
    .page { aspect-ratio: 16 / 10; display: flex; flex-direction: column; background: #f6f7f9 center / cover no-repeat; }
    /* The top bar (idp.css .top), opaque over a background too, at 2.75/3.25 of the page's. */
    .top { display: flex; flex-wrap: wrap; align-content: center; align-items: baseline; gap: 0.4rem; height: 2.75rem; padding: 0 0.9rem; flex: none; background: #ffffff; border-bottom: 1px solid #dde1e7; }
    .logo { display: block; max-height: 1.7rem; max-width: 8.5rem; }
    /* The name's baseline as on the sign-in page (builtin-lockup): the logo centred on the capitals. */
    .logo-box { display: block; flex: none; height: 0.65rem; }
    .logo-box .logo { position: relative; top: 50%; transform: translateY(-50%); }
    .wordmark { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 700; font-size: 0.9rem; letter-spacing: -0.02em; line-height: 1.3; }
    /* The built-in logo, the page's 2rem at 1.75/2.5, in the page's link shade. */
    .builtin { color: var(--accent-text, var(--accent)); }
    .card {
      display: flex; flex-direction: column; gap: 0.45rem; width: min(15rem, 70%); margin: auto; padding: 0.9rem 1rem;
      background: #ffffff; border: 1px solid #dde1e7; border-radius: 8px; box-shadow: 0 1px 3px rgb(0 0 0 / 0.08);
    }
    /* The client band (idp.css .client-band): flush with the card's top and sides (minus its padding), a
       line below, the page's 2rem disc at 1.75/2.5; the kit disc's tokens fixed to the light values. */
    .band {
      display: flex; align-items: center; justify-content: flex-start; gap: 0.5rem;
      margin: -0.9rem -1rem 0.25rem; padding: 0.5rem 1rem; border-bottom: 1px solid #dde1e7;
      font-size: 0.75rem; font-weight: 600;
      --app-logo-size: 1.4rem; --color-surface-hover: #eceef2; --color-text-muted: #525b68; --color-border: #dde1e7;
    }
    .name { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
    .heading { margin: 0; font-weight: 700; font-size: 1rem; overflow-wrap: anywhere; }
    .message { margin: 0; font-size: 0.75rem; color: #525b68; white-space: pre-line; overflow-wrap: anywhere; }
    .field { display: block; height: 1.5rem; border: 1px solid #868f9c; border-radius: 5px; background: #ffffff; }
    .button { display: flex; align-items: center; justify-content: center; height: 1.6rem; border-radius: 5px; background: var(--accent); color: var(--accent-on, #ffffff); font-size: 0.75rem; font-weight: 600; }
  `,
})
export class ThemePreview {
  readonly theme = input.required<AppliedTheme>();
  /** The client band, in a client's preview only; null for the default theme's. */
  readonly band = input<PreviewBand | null>(null);
  protected readonly shades = computed(() => accentShades(this.theme().accent));
  /** The page's font stack, the theme's font at its head, as /static/fonts/fonts.css gives the sign-in page (theme-fonts). */
  protected readonly font = computed(() => fontStack(this.theme().font));
  /** The tab title /login has: "Sign in · <wordmark>", in the current language. */
  protected readonly title = computed(() => t('preview.title', { wordmark: this.theme().wordmark }));
  protected readonly bg = computed(() => {
    const b = this.theme().background;
    return b ? `url("${b.url}")` : null;
  });
}

type RGB = readonly number[];
const WHITE: RGB = [255, 255, 255];
const BLACK: RGB = [0, 0, 0];
const HOVER_ROW: RGB = [0xec, 0xee, 0xf2];

/**
 * The light scheme's --accent-on (white or black text on the accent, whichever has 4.5:1) and
 * --accent-text (the accent darkened in 5 % steps until it has 4.5:1 on a hovered row and on its
 * 10 % tint), exactly as backend/internal/web/theme.go's deriveAccent computes them for
 * /theme/{key}.css (accent-any-colour design Decision 2). Null for anything but #rrggbb.
 */
export function accentShades(accent: string): { on: string; text: string } | null {
  if (!isHex(accent)) return null;
  const a = [1, 3, 5].map((i) => parseInt(accent.slice(i, i + 2), 16));
  const on = contrast(WHITE, a) >= 4.5 ? '#ffffff' : '#000000';
  const tint = mix(a, 10, WHITE);
  for (let keep = 100; keep > 0; keep -= 5) {
    const c = mix(a, keep, BLACK).map(Math.round);
    if (contrast(c, HOVER_ROW) >= 4.5 && contrast(c, tint) >= 4.5) return { on, text: hex(c) };
  }
  return { on, text: '#000000' };
}

/** color-mix(in srgb, a keep%, b), unrounded. */
function mix(a: RGB, keep: number, b: RGB): number[] {
  return a.map((v, i) => (v * keep + b[i] * (100 - keep)) / 100);
}

/** WCAG 2's relative luminance and contrast ratio. */
function luminance(c: RGB): number {
  const lin = c.map((v) => (v / 255 <= 0.04045 ? v / 255 / 12.92 : ((v / 255 + 0.055) / 1.055) ** 2.4));
  return 0.2126 * lin[0] + 0.7152 * lin[1] + 0.0722 * lin[2];
}

function contrast(x: RGB, y: RGB): number {
  const [a, b] = [luminance(x), luminance(y)];
  return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
}

function hex(c: RGB): string {
  return '#' + c.map((v) => v.toString(16).padStart(2, '0')).join('');
}
