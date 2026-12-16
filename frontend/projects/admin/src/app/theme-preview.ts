import { ChangeDetectionStrategy, Component, computed, inject, input, signal } from '@angular/core';
import { AppLogo, BrandLockup, BrandMark, Theme } from '@idp/kit';
import { T, t } from './i18n';
import { type AppliedTheme, fontStack, isHex } from './login-theme';

/**
 * The background presets (theme-looks design Decision 3) for any box carrying `--accent`, listed after a
 * component's own styles so that they win over its base background: idp.css's
 * rules, light and under .dark dark, with --accent for --color-primary and --p-bg for --color-bg, sizes relative to the box so
 * that the preview and the editor's tiles draw what the page draws. Keep the two in step.
 */
export const PRESET_STYLES = `
  .bg-plain, .bg-aurora, .bg-gradient, .bg-dots, .bg-grid, .bg-spectrum, .bg-deep {
    --pb: var(--p-bg, #f6f7f9); --tint: 1; --spec: 0.75;
    --l-sky: 0.80; --l-glow: 0.62; --l-spec-a: 0.62; --l-spec-b: 0.74; --spec-hi: 0.35;
    --hue-a: color-mix(in oklab, var(--accent) 55%, #14b8a6); --hue-b: color-mix(in oklab, var(--accent) 55%, #8b5cf6); }
  .dark .bg-plain, .dark .bg-aurora, .dark .bg-gradient, .dark .bg-dots, .dark .bg-grid, .dark .bg-spectrum, .dark .bg-deep {
    --tint: 0.55; --spec: 0.05; --l-sky: 0.32; --l-glow: 0.42; --l-spec-a: 0.40; --l-spec-b: 0.46; --spec-hi: 0.06; }
  .bg-plain { background: radial-gradient(40% 45% at 18% 0%, rgb(255 255 255 / var(--spec)), transparent 70%),
    radial-gradient(70% 45% at 50% 0%, color-mix(in srgb, var(--accent) calc(9% * var(--tint)), transparent), transparent 70%),
    linear-gradient(180deg, var(--pb) 30%, color-mix(in srgb, var(--accent) calc(9% * var(--tint)), var(--pb))); }
  .bg-aurora { background:
    radial-gradient(70% 70% at 10% 10%, color-mix(in srgb, var(--accent) 80%, transparent), transparent 70%),
    radial-gradient(70% 70% at 90% 90%, color-mix(in srgb, var(--hue-a) 80%, transparent), transparent 70%),
    color-mix(in srgb, var(--hue-b) 45%, var(--pb)); }
  .bg-spectrum { background: linear-gradient(135deg, color-mix(in srgb, var(--accent) 60%, var(--pb)), color-mix(in srgb, var(--hue-b) 60%, var(--pb))); }
  @supports (color: oklch(from red l c h)) {
    .bg-aurora { background:
      radial-gradient(70% 70% at 10% 10%, oklch(from var(--accent) var(--l-glow) calc(c * 1.1) h / 0.85), transparent 70%),
      radial-gradient(70% 70% at 90% 90%, oklch(from var(--accent) calc(var(--l-glow) + 0.13) calc(c * 1.1) calc(h + 180) / 0.85), transparent 70%),
      oklch(from var(--accent) var(--l-sky) calc(c * 0.75) calc(h + 90)); }
    .bg-spectrum { background:
      radial-gradient(50% 60% at 15% 0%, rgb(255 255 255 / var(--spec-hi)), transparent 70%),
      radial-gradient(80% 90% at 100% 100%, oklch(from var(--accent) var(--l-spec-a) calc(c * 1.1) calc(h + 180) / 0.6), transparent 70%),
      linear-gradient(in oklch longer hue 135deg, oklch(from var(--accent) var(--l-spec-a) calc(c * 1.1) h), oklch(from var(--accent) var(--l-spec-b) c calc(h + 180))); }
  }
  .bg-gradient { background: linear-gradient(135deg, color-mix(in srgb, var(--hue-a) calc(30% * var(--tint)), var(--pb)) 0%,
    color-mix(in srgb, var(--accent) calc(26% * var(--tint)), var(--pb)) 50%, color-mix(in srgb, var(--hue-b) calc(34% * var(--tint)), var(--pb)) 100%); }
  .bg-grid { background: radial-gradient(ellipse 70% 60% at 50% 40%, transparent 30%, var(--pb) 85%),
    linear-gradient(color-mix(in srgb, var(--accent) calc(16% * var(--tint)), transparent) 1px, transparent 1px) 0 0 / 12px 12px,
    linear-gradient(90deg, color-mix(in srgb, var(--accent) calc(16% * var(--tint)), transparent) 1px, transparent 1px) 0 0 / 12px 12px, var(--pb); }
  /* Dots and Grid: idp.css's raised patches, at the box's scale (a 6 px dot grid for the page's 20 px,
     12 px lines for its 2 rem), in their unturned arrangement. */
  .bg-dots, .bg-grid { position: relative; isolation: isolate;
    --patches: radial-gradient(34% 44% at 14% 26%, #000, transparent 100%), radial-gradient(28% 32% at 78% 12%, rgb(0 0 0 / 0.85), transparent 100%), radial-gradient(40% 34% at 62% 86%, #000, transparent 100%), radial-gradient(20% 28% at 96% 58%, rgb(0 0 0 / 0.6), transparent 100%), radial-gradient(24% 28% at 22% 96%, rgb(0 0 0 / 0.5), transparent 100%);
    --patch-cores: radial-gradient(20% 26% at 14% 26%, #000, transparent 100%), radial-gradient(16% 18% at 78% 12%, rgb(0 0 0 / 0.85), transparent 100%), radial-gradient(24% 20% at 62% 86%, #000, transparent 100%), radial-gradient(11% 15% at 96% 58%, rgb(0 0 0 / 0.6), transparent 100%), radial-gradient(13% 15% at 22% 96%, rgb(0 0 0 / 0.5), transparent 100%);
  }
  .bg-dots { background: radial-gradient(circle at 3px 3px, color-mix(in srgb, var(--accent) calc(22% * var(--tint)), transparent) 0.6px, transparent 0.9px) 0 0 / 6px 6px, var(--pb); }
  .bg-dots::before, .bg-dots::after, .bg-grid::before, .bg-grid::after { content: ''; position: absolute; inset: 0; pointer-events: none; border-radius: inherit;
    -webkit-mask-image: var(--patches); mask-image: var(--patches); }
  .bg-dots::before { z-index: -1; background:
    radial-gradient(circle at 3px 3px, color-mix(in srgb, var(--accent) calc(58% * var(--tint)), transparent) 0.9px, transparent 1.2px) 0 0 / 6px 6px,
    radial-gradient(circle at 3.45px 3.6px, rgb(0 0 0 / calc(0.12 / var(--tint))) 0px, rgb(0 0 0 / calc(0.06 / var(--tint))) 0.6px, transparent 1.1px) 0 0 / 6px 6px; }
  .bg-dots::after, .bg-grid::after { z-index: -2; -webkit-mask-image: var(--patch-cores); mask-image: var(--patch-cores); }
  .bg-dots::after { background: radial-gradient(circle at 4.8px 5.25px, rgb(0 0 0 / calc(0.12 / var(--tint))) 0px, rgb(0 0 0 / calc(0.05 / var(--tint))) 0.9px, transparent 1.95px) 0 0 / 6px 6px; }
  .bg-grid::before { z-index: -1; background:
    linear-gradient(color-mix(in srgb, var(--accent) calc(50% * var(--tint)), transparent) 1px, transparent 1px) 0 0 / 12px 12px,
    linear-gradient(90deg, color-mix(in srgb, var(--accent) calc(50% * var(--tint)), transparent) 1px, transparent 1px) 0 0 / 12px 12px,
    linear-gradient(rgb(0 0 0 / calc(0.10 / var(--tint))) 1px, transparent 1px) 0.6px 0.75px / 12px 12px,
    linear-gradient(90deg, rgb(0 0 0 / calc(0.10 / var(--tint))) 1px, transparent 1px) 0.6px 0.75px / 12px 12px; }
  .bg-grid::after { background:
    linear-gradient(rgb(0 0 0 / calc(0.09 / var(--tint))), transparent 2.25px) 1.5px 1.5px / 12px 12px,
    linear-gradient(90deg, rgb(0 0 0 / calc(0.09 / var(--tint))), transparent 2.25px) 1.5px 1.5px / 12px 12px; }
  .bg-deep { background:
    radial-gradient(45% 50% at 20% 0%, rgb(255 255 255 / 0.10), transparent 70%),
    radial-gradient(60% 55% at 50% -5%, color-mix(in srgb, var(--accent) 70%, transparent), transparent 75%),
    radial-gradient(50% 50% at 95% 100%, color-mix(in srgb, var(--hue-b) 45%, transparent), transparent 70%),
    linear-gradient(170deg, color-mix(in srgb, var(--accent) 38%, #0b0f17), #070a10); }
`;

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
      <div [class]="'frame corners-' + theme().corners + ' shadow-' + theme().shadow" [class.dark]="dark()" role="img" [attr.aria-label]="'admin.preview.aria' | t" [style.font-family]="font()" [style.--accent]="theme().accent"
        [style.--accent-on]="shades()?.on" [style.--accent-text]="shades()?.text" [style.--accent-text-dark]="shades()?.textDark">
        <div class="tab"><span class="dot" aria-hidden="true"></span><span class="title">{{ title() }}</span></div>
        <div [class]="pageClass()" [style.background-image]="bg()">
          <div [class]="'top bar-' + theme().topbar" [attr.data-plate]="theme().logo_plate">
            @if (theme().logo; as l) {
              <span class="logo-box"><img class="logo" [src]="l.url" [alt]="theme().wordmark" /></span>
            } @else if (theme().wordmarkText) {
              <idp-brand-mark class="builtin on-baseline" />
            } @else {
              <idp-brand-lockup class="builtin" />
            }
            @if (theme().wordmarkText; as w) { <span class="wordmark">{{ w }}</span> }
          </div>
          <div class="kit-card">
            @if (band(); as b) {
              <p class="band"><idp-app-logo [src]="b.logo" /><span class="name">{{ b.name }}</span></p>
            }
            <p class="heading">{{ theme().heading }}</p>
            @if (theme().message) { <p class="message">{{ theme().message }}</p> }
            <span class="field" aria-hidden="true"></span>
            <span class="button">{{ 'admin.preview.sign_in' | t }}</span>
          </div>
        </div>
      </div>
      <figcaption>
        <span class="kit-seg" role="group" [attr.aria-label]="'admin.preview.scheme' | t">
          <button type="button" [class.is-current]="!dark()" [attr.aria-pressed]="!dark()" (click)="dark.set(false)">{{ 'admin.preview.light' | t }}</button>
          <button type="button" [class.is-current]="dark()" [attr.aria-pressed]="dark()" (click)="dark.set(true)">{{ 'admin.preview.dark' | t }}</button>
        </span>
      </figcaption>
    </figure>
  `,
  styles: [`
    :host { display: block; }
    figure { margin: 0; }
    figcaption { margin-top: var(--space-2); }
    /* The kit's own tokens (one palette, ci-ux 3.1): the frame takes its colour scheme from .dark, and every
       light-dark() token inside it resolves to that scheme, so the preview draws both themes with no copy. */
    .frame {
      color-scheme: light;
      --p-bg: var(--color-bg); --p-surface: var(--color-surface); --p-border: var(--color-border);
      --p-text: var(--color-text); --p-muted: var(--color-text-muted); --p-tab: var(--color-surface-sunken);
      --p-strong: var(--color-border-strong); --p-hover: var(--color-surface-hover); --p-link: var(--color-primary);
    }
    .frame.dark { color-scheme: dark; }
    .frame { border: 1px solid var(--p-border); border-radius: 10px; overflow: hidden; color: var(--p-text); background: var(--p-bg); user-select: none; }
    .tab { display: flex; align-items: center; gap: 0.4rem; height: 1.75rem; padding: 0 0.75rem; background: var(--p-tab); border-bottom: 1px solid var(--p-border); font-size: 0.75rem; }
    .dot { width: 0.6rem; height: 0.6rem; border-radius: 2px; background: var(--p-strong); flex: none; }
    .title { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
    .page { aspect-ratio: 16 / 10; display: flex; flex-direction: column; background: var(--p-bg) center / cover no-repeat; }
    /* Corners and shadow (Decision 4), at the preview's scale: --pr-l the card's, --pr-m the field's and button's. */
    .frame { --pr-l: 8px; --pr-m: 5px; --pshadow: 0 1px 2px rgb(22 26 32 / 0.04), 0 5px 18px rgb(22 26 32 / 0.08); }
    .frame.corners-square { --pr-l: 0; --pr-m: 0; }
    .frame.corners-small { --pr-l: 4px; --pr-m: 3px; }
    .frame.corners-large { --pr-l: 13px; --pr-m: 7px; }
    .frame.corners-round { --pr-l: 18px; --pr-m: 999px; }
    .frame.shadow-none { --pshadow: none; }
    .frame.shadow-strong { --pshadow: 0 2px 4px rgb(22 26 32 / 0.06), 0 14px 40px rgb(22 26 32 / 0.2); }
    .frame.dark:not(.shadow-none) { --pshadow: 0 1px 2px rgb(0 0 0 / 0.3), 0 5px 18px rgb(0 0 0 / 0.35); }
    .frame.dark.shadow-strong { --pshadow: 0 2px 4px rgb(0 0 0 / 0.35), 0 14px 40px rgb(0 0 0 / 0.6); }
    /* Over an image in the dark scheme, idp.css keeps the shadow light. */
    .frame.dark:not(.shadow-none) .page.backdrop { --pshadow: 0 1px 2px rgb(0 0 0 / 0.25), 0 5px 15px rgb(0 0 0 / 0.18); }
    /* The top bar (idp.css .top), opaque over a background too, at 2.75/3.25 of the page's. */
    .top { display: flex; flex-wrap: wrap; align-content: center; align-items: baseline; gap: 0.4rem; height: 2.75rem; padding: 0 0.9rem; flex: none; background: var(--p-surface); border-bottom: 1px solid var(--p-border);
      position: relative; z-index: 1; box-shadow: 0 1px 2px rgb(22 26 32 / 0.05), 0 2px 10px rgb(22 26 32 / 0.06); }
    .frame.dark .top { box-shadow: none; }
    /* The top bar's style and logo plate (topbar-style design.md Decisions 2, 3), as idp.css draws them. */
    .top.bar-dark { background: var(--bar-dark-surface); border-bottom-color: var(--bar-dark-surface); box-shadow: none; --p-text: var(--bar-dark-text); --p-link: var(--color-primary); }
    .top.bar-accent { background: var(--accent, var(--color-primary)); border-bottom-color: var(--accent, var(--color-primary)); box-shadow: none; --p-text: var(--accent-on, var(--color-text-inverse)); --p-link: var(--bar-accent-ink); }
        .top[data-plate='light'].bar-dark .logo, .top[data-plate='light'].bar-accent .logo,
    .frame.dark .top[data-plate='light'].bar-follow .logo { padding: 0.1rem 0.3rem; border-radius: 4px; background: var(--logo-plate); }
    .logo { display: block; max-height: 1.7rem; max-width: 8.5rem; }
    /* The name's baseline as on the sign-in page (builtin-lockup): the logo centred on the capitals. */
    .logo-box { display: block; flex: none; height: 0.65rem; }
    .logo-box .logo { position: relative; top: 50%; transform: translateY(-50%); }
    .wordmark { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 700; font-size: 0.9rem; letter-spacing: -0.02em; line-height: 1.3; }
    /* The built-in logo, the page's 2rem at 1.75/2.5, in the page's link shade. */
    .builtin { color: var(--p-link); }
    .card {
      display: flex; flex-direction: column; gap: 0.45rem; width: min(15rem, 70%); margin: auto; padding: 0.9rem 1rem;
      background: var(--p-surface); border: 1px solid var(--p-border); border-radius: var(--pr-l); box-shadow: var(--pshadow);
    }
    /* The client band (idp.css .client-band): flush with the card's top and sides (minus its padding), a
       line below, the page's 2rem disc at 1.75/2.5; the kit disc's tokens the preview's. */
    .band {
      display: flex; align-items: center; justify-content: flex-start; gap: 0.5rem;
      margin: -0.9rem -1rem 0.25rem; padding: 0.5rem 1rem; border-bottom: 1px solid var(--p-border);
      font-size: 0.75rem; font-weight: 600;
      --app-logo-size: 1.4rem; --color-surface-hover: var(--p-hover); --color-text-muted: var(--p-muted); --color-border: var(--p-border);
    }
    /* Over an image, idp.css's glow under the card: the text colour, fading out, at the preview's scale. */
    .backdrop .card { position: relative; }
    .backdrop .card::before {
      content: ''; position: absolute; inset: -7rem -10rem; z-index: -1; pointer-events: none;
      background: radial-gradient(closest-side, color-mix(in srgb, var(--p-text) 24%, transparent) 25%, color-mix(in srgb, var(--p-text) 10%, transparent) 60%, transparent);
      -webkit-mask-image: radial-gradient(closest-side, #000 35%, transparent); mask-image: radial-gradient(closest-side, #000 35%, transparent);
    }
    .page.backdrop { isolation: isolate; }
    .name { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
    .heading { margin: 0; font-weight: 700; font-size: 1rem; overflow-wrap: anywhere; }
    .message { margin: 0; font-size: 0.75rem; color: var(--p-muted); white-space: pre-line; overflow-wrap: anywhere; }
    .field { display: block; height: 1.5rem; border: 1px solid var(--p-strong); border-radius: var(--pr-m); background: var(--p-surface); }
    .button { display: flex; align-items: center; justify-content: center; height: 1.6rem; border-radius: var(--pr-m); background: var(--accent); color: var(--accent-on, #ffffff); font-size: 0.75rem; font-weight: 600; }
  `, PRESET_STYLES],
})
export class ThemePreview {
  readonly theme = input.required<AppliedTheme>();
  /** The client band, in a client's preview only; null for the default theme's. */
  readonly band = input<PreviewBand | null>(null);
  protected readonly shades = computed(() => accentShades(this.theme().accent));
  /** The scheme shown: the admin app's own at first, then the switch below the preview's. */
  protected readonly dark = signal(inject(Theme).mode() === 'dark');
  /** The page's font stack, the theme's font at its head, as /static/fonts/fonts.css gives the sign-in page (theme-fonts). */
  protected readonly font = computed(() => fontStack(this.theme().font));
  /** The tab title /login has: "Sign in · <wordmark>", in the current language. */
  protected readonly title = computed(() => t('admin.preview.title', { wordmark: this.theme().wordmark }));
  /** The page: a background image, else the preset's class. */
  protected readonly pageClass = computed(() => {
    const t = this.theme();
    return t.background ? 'page backdrop' : `page bg-${t.background_preset}`;
  });
  protected readonly bg = computed(() => {
    const b = this.theme().background;
    return b ? `url("${b.url}")` : null;
  });
}

type RGB = readonly number[];
const WHITE: RGB = [255, 255, 255];
const BLACK: RGB = [0, 0, 0];
const HOVER_ROW: RGB = [0xec, 0xee, 0xf2];
const HOVER_ROW_DARK: RGB = [0x23, 0x29, 0x32];
const DARK_SURFACE: RGB = [0x16, 0x1a, 0x20];

/**
 * The light scheme's --accent-on (white or black text on the accent, whichever has 4.5:1) and
 * --accent-text (the accent darkened in 5 % steps until it has 4.5:1 on a hovered row and on its
 * 10 % tint) and --accent-text-dark (lightened until it has 4.5:1 on the dark hovered row and on its
 * 22 % tint over the dark surface), exactly as backend/internal/web/theme.go's deriveAccent computes them for
 * /theme/{key}.css (accent-any-colour design Decision 2). Null for anything but #rrggbb.
 */
export function accentShades(accent: string): { on: string; text: string; textDark: string } | null {
  if (!isHex(accent)) return null;
  const a = [1, 3, 5].map((i) => parseInt(accent.slice(i, i + 2), 16));
  const on = contrast(WHITE, a) >= 4.5 ? '#ffffff' : '#000000';
  return {
    on,
    text: readable(a, BLACK, HOVER_ROW, mix(a, 10, WHITE)),
    textDark: readable(a, WHITE, HOVER_ROW_DARK, mix(a, 22, DARK_SURFACE)),
  };
}

/** a mixed towards black or white in 5 % steps, the first mix with 4.5:1 on both backgrounds (theme.go readableShade). */
function readable(a: RGB, towards: RGB, bg1: RGB, bg2: RGB): string {
  for (let keep = 100; keep > 0; keep -= 5) {
    const c = mix(a, keep, towards).map(Math.round);
    if (contrast(c, bg1) >= 4.5 && contrast(c, bg2) >= 4.5) return hex(c);
  }
  return hex(towards);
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
