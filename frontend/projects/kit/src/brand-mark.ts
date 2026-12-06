import { ChangeDetectionStrategy, Component, input } from '@angular/core';

/**
 * <idp-brand-mark />: the built-in logo, decorative, 1.5rem high in the primary colour (a caller's
 * `color` wins). Its shape line is docs/brand/builtin-logo.svg's, verbatim: check.sh.
 */
@Component({
  selector: 'idp-brand-mark',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { 'aria-hidden': 'true' },
  template: `<svg viewBox="12 9.422 23.136 23.136" fill="currentColor" focusable="false"><path fill-rule="evenodd" d="M15 9.422H32.136A3 3 0 0 1 35.136 12.422V29.557A3 3 0 0 1 32.136 32.557H15A3 3 0 0 1 12 29.557V12.422A3 3 0 0 1 15 9.422ZM20.168 13.574H26.968A1.4 1.4 0 0 1 28.368 14.974V14.974A1.4 1.4 0 0 1 26.968 16.374H20.168A1.4 1.4 0 0 1 18.768 14.974V14.974A1.4 1.4 0 0 1 20.168 13.574Z"/></svg>`,
  styles: `
    :host { display: block; flex: none; height: 1.5rem; aspect-ratio: 1; color: var(--color-primary); }
    svg { display: block; width: 100%; height: 100%; }
  `,
})
export class BrandMark {}

/** The default theme's brand, as GET /api/me and GET /api/session carry it: its wordmark ("" unset) and logo URL. */
export interface ThemeBrand {
  wordmark: string;
  logo_url: string | null;
}

/**
 * <idp-brand [brand]="…" />: the apps' brand in the default theme's look, as the sign-in pages' top bar
 * draws it (one-top-bar): always a logo, the theme's (its text alternative the wordmark, else "PicoIDP")
 * or else the built-in mark, and beside it the theme's wordmark when one is set, hidden below 40rem.
 * In dark mode an uploaded logo sits on a light plate (--logo-plate).
 */
@Component({
  selector: 'idp-brand',
  imports: [BrandMark],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (brand()?.logo_url; as l) {
      <img [src]="l" [alt]="brand()?.wordmark || 'PicoIDP'" />
    } @else {
      <idp-brand-mark />
    }
    @if (brand()?.wordmark; as w) {
      <span class="wordmark">{{ w }}</span>
    }
  `,
  styles: `
    :host { display: inline-flex; align-items: center; gap: var(--space-2); min-width: 0; }
    img {
      display: block; flex: none; max-height: var(--topbar-logo-max-height); max-width: var(--topbar-logo-max-width);
      padding: var(--logo-plate-padding); border-radius: var(--radius-m); background: var(--logo-plate);
    }
    .wordmark {
      min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
      font-weight: 700; font-size: var(--font-size-l); letter-spacing: -0.02em; line-height: 1; color: var(--color-text);
    }
    @media (max-width: 40rem) { .wordmark { display: none; } }
  `,
})
export class Brand {
  readonly brand = input<ThemeBrand | null>(null);
}
