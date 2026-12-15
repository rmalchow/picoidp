import { ChangeDetectionStrategy, Component, input } from '@angular/core';

/**
 * <idp-brand-mark />: the built-in logo, decorative, 1.5rem high in the primary colour (a caller's
 * `color` wins). Its shape line is docs/brand/builtin-logo.svg's, verbatim: check.sh.
 */
@Component({
  selector: 'idp-brand-mark',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { 'aria-hidden': 'true' },
  template: `<svg viewBox="0 0 34.704 23.136" fill="currentColor" focusable="false"><path fill-rule="evenodd" d="M3 0H31.704A3 3 0 0 1 34.704 3V20.136A3 3 0 0 1 31.704 23.136H3A3 3 0 0 1 0 20.136V3A3 3 0 0 1 3 0ZM13.014 3.856H21.69A1.446 1.446 0 0 1 21.69 6.748H13.014A1.446 1.446 0 0 1 13.014 3.856Z"/></svg>`,
  styles: `
    :host { display: block; flex: none; height: 1.5rem; aspect-ratio: 3 / 2; color: var(--color-primary); }
    svg { display: block; width: 100%; height: 100%; }
    /* Beside a wordmark: the box ends where the lockup's name has its baseline (y 17.22 of 23.136), the card
       hanging into the margin below, so that the wordmark sits where the name would (Brand). */
    :host(.on-baseline) {
      height: calc(1.5rem * 17.22 / 23.136); margin-bottom: calc(1.5rem * 5.916 / 23.136); aspect-ratio: 34.704 / 17.22;
    }
    :host(.on-baseline) svg { height: 1.5rem; overflow: visible; }
  `,
})
export class BrandMark {}

/**
 * <idp-brand-lockup />: the built-in lockup, the card and the name in one, decorative, 1.5rem high in the
 * primary colour (a caller's `color` wins); shown where no theme sets a wordmark. Its shape lines are
 * docs/brand/builtin-lockup.svg's, verbatim: check.sh.
 */
@Component({
  selector: 'idp-brand-lockup',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { 'aria-hidden': 'true' },
  template: `<svg viewBox="0 0 79.236 23.136" fill="currentColor" focusable="false"><path fill-rule="evenodd" d="M3 0H31.704A3 3 0 0 1 34.704 3V20.136A3 3 0 0 1 31.704 23.136H3A3 3 0 0 1 0 20.136V3A3 3 0 0 1 3 0ZM13.014 3.856H21.69A1.446 1.446 0 0 1 21.69 6.748H13.014A1.446 1.446 0 0 1 13.014 3.856Z"/><path transform="translate(41.182 11.567) scale(1.414) translate(-43.169 -23.085)" d="m 45.174399,19.097538 h -1.891122 c -0.06835,0 -0.113923,0.04557 -0.113923,0.113923 v 7.758156 c 0,0.06835 0.04557,0.113923 0.113923,0.113923 h 0.581007 c 0.06835,0 0.113923,-0.04557 0.113923,-0.113923 v -3.440475 c 0,-0.02278 0.02278,-0.04557 0.04557,-0.04557 h 1.1848 c 1.082268,0 1.811375,-0.865815 1.811375,-2.175929 0,-1.321507 -0.740499,-2.210106 -1.845552,-2.210106 z m -0.113923,3.725282 h -1.0367 c -0.02278,0 -0.04557,-0.02278 -0.04557,-0.04557 V 19.84943 c 0,-0.02279 0.02278,-0.04557 0.04557,-0.04557 h 1.0367 c 0.69493,0 1.150622,0.5924 1.150622,1.515176 0,0.922777 -0.455692,1.503784 -1.150622,1.503784 z m 3.212629,-2.551875 c 0.364554,0 0.637969,-0.273415 0.637969,-0.637969 0,-0.375946 -0.262023,-0.637969 -0.637969,-0.637969 -0.364554,0 -0.637969,0.262023 -0.637969,0.637969 0,0.364554 0.273415,0.637969 0.637969,0.637969 z m -0.284808,6.812595 h 0.581008 c 0.06835,0 0.113923,-0.04557 0.113923,-0.113923 v -5.536658 c 0,-0.06835 -0.04557,-0.113923 -0.113923,-0.113923 h -0.581008 c -0.06835,0 -0.113923,0.04557 -0.113923,0.113923 v 5.536658 c 0,0.06835 0.04557,0.113923 0.113923,0.113923 z m 3.486039,0.09114 c 1.09366,0 1.788591,-0.69493 1.788591,-1.583529 v -0.125316 c 0,-0.06835 -0.04557,-0.113923 -0.113923,-0.113923 l -0.581008,-0.01139 c -0.06835,0 -0.113923,0.04557 -0.113923,0.113923 v 0.07975 c 0,0.489869 -0.39873,0.934169 -0.979737,0.934169 -0.569615,0 -0.968346,-0.4443 -0.968346,-1.093661 v -2.346814 c 0,-0.649361 0.398731,-1.09366 0.968346,-1.09366 0.581007,0 0.979737,0.444299 0.979737,0.934168 v 0.07975 c 0,0.06835 0.04557,0.113923 0.113923,0.113923 l 0.581008,-0.02278 c 0.06835,0 0.113923,-0.04557 0.113923,-0.113923 v -0.113923 c 0,-0.854423 -0.694931,-1.58353 -1.788591,-1.58353 -1.082269,0 -1.777199,0.729107 -1.777199,1.743022 v 2.460737 c 0,1.048091 0.69493,1.743021 1.777199,1.743021 z m 4.32907,0 c 1.093661,0 1.799984,-0.706322 1.799984,-1.743021 v -2.449345 c 0,-1.025307 -0.706323,-1.754414 -1.799984,-1.754414 -1.09366,0 -1.799983,0.729107 -1.799983,1.754414 v 2.449345 c 0,1.036699 0.706323,1.743021 1.799983,1.743021 z m 0,-0.717715 c -0.581007,0 -0.99113,-0.432907 -0.99113,-1.082268 v -2.346814 c 0,-0.649361 0.410123,-1.09366 0.99113,-1.09366 0.581008,0 0.99113,0.444299 0.99113,1.09366 v 2.346814 c 0,0.649361 -0.410122,1.082268 -0.99113,1.082268 z"/><path transform="translate(41.182 11.567) scale(1.414) translate(-43.169 -23.085)" d="m 58.742622,27.08354 h 0.865815 c 0.06835,0 0.113923,-0.04557 0.113923,-0.113923 v -7.746764 c 0,-0.06835 -0.04557,-0.113923 -0.113923,-0.113923 h -0.865815 c -0.06835,0 -0.113923,0.04557 -0.113923,0.113923 v 7.746764 c 0,0.06835 0.04557,0.113923 0.113923,0.113923 z m 2.267061,0 h 1.868337 c 1.253153,0 2.050614,-0.831638 2.050614,-2.153145 v -3.66832 c 0,-1.321507 -0.797461,-2.153145 -2.050614,-2.153145 h -1.868337 c -0.06835,0 -0.113923,0.04557 -0.113923,0.113923 v 7.746764 c 0,0.06835 0.04557,0.113923 0.113923,0.113923 z m 0.979737,-0.99113 v -5.99235 c 0,-0.02278 0.02278,-0.04557 0.04557,-0.04557 h 0.820245 c 0.603792,0 0.979738,0.489869 0.979738,1.264545 v 3.554398 c -0.01139,0.774676 -0.387338,1.253153 -0.968346,1.253153 l -0.831637,0.01139 c -0.02278,0 -0.04557,-0.02279 -0.04557,-0.04557 z m 6.14044,-6.994872 h -2.039222 c -0.06835,0 -0.113923,0.04557 -0.113923,0.113923 v 7.758156 c 0,0.06835 0.04557,0.113923 0.113923,0.113923 h 0.865815 c 0.06835,0 0.113923,-0.04557 0.113923,-0.113923 V 23.66585 c 0,-0.02278 0.02278,-0.04557 0.04557,-0.04557 h 1.059484 c 1.13923,0 1.902514,-0.8886 1.902514,-2.232891 0,-1.367076 -0.786069,-2.289852 -1.948083,-2.289852 z m -0.170885,3.645536 h -0.84303 c -0.02278,0 -0.04557,-0.02278 -0.04557,-0.04557 v -2.608837 c 0,-0.02278 0.02278,-0.04557 0.04557,-0.04557 h 0.84303 c 0.615184,0 1.025307,0.524046 1.025307,1.367076 0,0.831638 -0.410123,1.332899 -1.025307,1.332899 z"/></svg>`,
  styles: `
    /* The box ends at the name's baseline (y 17.22 of 23.136) and the card hangs into the margin below, so
       that text set beside it on a shared baseline (the top bar's "Administration") lines up with the name. */
    :host {
      display: block; flex: none; height: calc(1.5rem * 17.22 / 23.136); margin-bottom: calc(1.5rem * 5.916 / 23.136);
      aspect-ratio: 79.236 / 17.22; color: var(--color-primary);
    }
    svg { display: block; width: 100%; height: 1.5rem; overflow: visible; }
  `,
})
export class BrandLockup {}

/**
 * The default theme's brand, as GET /api/me and GET /api/session carry it: its wordmark ("" unset), logo URL, and
 * the top bar's style (follow, dark or accent) and logo plate (none or light).
 */
export interface ThemeBrand {
  wordmark: string;
  logo_url: string | null;
  topbar: 'follow' | 'dark' | 'accent';
  logo_plate: 'none' | 'light';
}

/**
 * <idp-brand [brand]="…" />: the apps' brand in the default theme's look, as the sign-in pages' top bar
 * draws it (one-top-bar): always a logo, the theme's (its text alternative the wordmark, else "PicoIDP")
 * or else the built-in mark with the theme's wordmark beside it (hidden below 40rem), or, with no wordmark set,
 * the built-in lockup (card and name in one).
 * An uploaded logo sits on a light plate where the top bar's style and the logo plate call for one (the bar's
 * classes and the rules in styles/_base.scss, topbar-style design.md Decision 3).
 */
@Component({
  selector: 'idp-brand',
  imports: [BrandMark, BrandLockup],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (brand()?.logo_url; as l) {
      <span class="logo"><img [src]="l" [alt]="brand()?.wordmark || 'PicoIDP'" /></span>
    } @else if (brand()?.wordmark) {
      <idp-brand-mark class="on-baseline" />
    } @else {
      <idp-brand-lockup />
    }
    @if (brand()?.wordmark; as w) {
      <span class="wordmark">{{ w }}</span>
    }
  `,
  styles: `
    /* One baseline for the name ("PicoIDP" in the lockup, or the wordmark) and for text the caller sets beside
       the brand, in any font: the card and the lockup end at the name's baseline; an uploaded logo sits in a
       box one cap height tall that ends on the baseline, centred on it, so centred on the capitals. */
    :host { display: inline-flex; align-items: baseline; gap: var(--space-2); min-width: 0; font-size: var(--font-size-l); }
    .logo { display: block; flex: none; height: 0.72em; }
    .logo img { position: relative; top: 50%; transform: translateY(-50%); }
    img {
      display: block; flex: none; max-height: var(--topbar-logo-max-height); max-width: var(--topbar-logo-max-width);
      border-radius: var(--radius-m);
    }
    .wordmark {
      min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
      font-weight: 700; font-size: var(--font-size-l); letter-spacing: -0.02em; line-height: 1.3; color: var(--color-text);
    }
    @media (max-width: 40rem) { .wordmark { display: none; } }
  `,
})
export class Brand {
  readonly brand = input<ThemeBrand | null>(null);
}
