import { ChangeDetectionStrategy, Component, InjectionToken, computed, inject, input, type Type } from '@angular/core';
import { NgComponentOutlet } from '@angular/common';

/**
 * The app's own built-in logo (a component), provided by an app; when none is provided the kit draws the
 * neutral placeholder (kit-brand-mark). Each app provides its own logo here.
 */
export const BUILTIN_BRAND = new InjectionToken<{ mark?: Type<unknown> }>('BUILTIN_BRAND');

/**
 * <kit-brand-mark />: the built-in placeholder logo (a 3:2 dashed box, no mark of any product), decorative, 1.5rem high in the primary colour, or in `--brand-ink`
 * where a bar sets one (the top bar's accent bar; a caller's `color` wins).
 */
@Component({
  selector: 'kit-brand-mark',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { 'aria-hidden': 'true', '[class.on-baseline]': 'onBaseline()' },
  template: `<svg viewBox="-5.784 -11.568 46.272 46.272" fill="none" stroke="currentColor" stroke-width="2" stroke-dasharray="4 3" focusable="false"><rect x="1" y="1" width="32.704" height="21.136" rx="3" /></svg>`,
  styles: `
    :host { display: block; flex: none; height: var(--topbar-height); aspect-ratio: 1; color: var(--brand-ink, var(--color-primary)); }
    svg { display: block; width: 100%; height: 100%; }
    /* Beside a wordmark: the box ends where the name beside it has its baseline (y 17.22 of 23.136), the card
       hanging into the margin below, so that the wordmark sits where the name would (Brand). */
    :host(.on-baseline) {
      height: calc(1.5rem * 17.22 / 23.136); margin-bottom: calc(1.5rem * 5.916 / 23.136); aspect-ratio: 34.704 / 17.22;
    }
    :host(.on-baseline) svg { height: 1.5rem; overflow: visible; }
  `,
})
export class BrandMark {
  /** Beside a wordmark: the box ends on the name's baseline (see the styles below). */
  readonly onBaseline = input(false);
}

/**
 * The default theme's brand, as the apps' API carries it: its wordmark ("" unset) and logo URL.
 */
export interface ThemeBrand {
  wordmark: string;
  logo_url: string | null;
  /** The top bar's style: follow the colour scheme, dark in both, or the accent (topbar-style). */
  topbar: 'follow' | 'dark' | 'accent';
}

/**
 * <kit-brand [brand]="…" name="…" />: the brand in the default theme's look, as the sign-in pages' top bar
 * draws it (one-top-bar): always a logo, the theme's (its text alternative the wordmark, else `name`)
 * or else the built-in mark with the theme's wordmark beside it (hidden below 40rem), or, with no wordmark set,
 * the built-in mark with the name as text beside it.
 */
@Component({
  selector: 'kit-brand',
  imports: [NgComponentOutlet],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (brand()?.logo_url; as l) {
      <span class="logo-box"><img [src]="l" [alt]="brand()?.wordmark || name()" /></span>
    } @else {
      <span class="logo-box"><ng-container [ngComponentOutlet]="mark()" [ngComponentOutletInputs]="{ onBaseline: false }" /></span>
    }
    <span class="wordmark">{{ brand()?.wordmark || name() }}</span>
  `,
  styles: `
    /* One baseline for the name (the wordmark, or the name as text) and for text the caller sets beside
       the brand, in any font: the card ends at the name's baseline; an uploaded logo sits in a
       box one cap height tall that ends on the baseline, centred on it, so centred on the capitals. */
    :host { display: inline-flex; align-items: center; gap: var(--space-2); min-width: 0; font-size: var(--font-size-l); }
    /* The logo area: a square the height of the bar, with no spacing of its own. The logo (the mark, or an uploaded image)
       fills it; the spacing round the graphic is inside the svg (the mark's viewBox), so every logo is placed alike. */
    .logo-box { display: block; flex: none; width: var(--topbar-height); height: var(--topbar-height); }
    .logo-box img { object-fit: contain; border-radius: var(--radius-m); }
    .wordmark {
      min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
      font-weight: 700; font-size: var(--font-size-l); letter-spacing: -0.02em; line-height: 1.3; color: var(--color-text);
    }
    @media (max-width: 40rem) { .wordmark { display: none; } }
  `,
})
export class Brand {
  private readonly builtin = inject(BUILTIN_BRAND, { optional: true });
  /** The app's own logo when it provides one (BUILTIN_BRAND), else the kit's placeholder. */
  protected readonly mark = computed<Type<unknown>>(() => this.builtin?.mark ?? BrandMark);

  readonly brand = input<ThemeBrand | null>(null);
  /** The product's name: the text alternative of an uploaded logo when the theme sets no wordmark. */
  readonly name = input('');
}
