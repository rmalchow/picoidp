import { ChangeDetectionStrategy, Component, input } from '@angular/core';

/**
 * The PicoIDP logo, the app's own mark for the kit's top bar (provided as BUILTIN_BRAND in app.config.ts).
 * Its shape is docs/brand/builtin-logo.svg, whose shape lines the backend check holds this file to.
 */
@Component({
  selector: 'idp-brand-mark',
  changeDetection: ChangeDetectionStrategy.OnPush,
  styles: `
    /* The same footprint as the kit's placeholder: a square the height of the bar, the mark centred in it at the placeholder's width. */
    :host { display: flex; flex: none; align-items: center; justify-content: center; height: var(--topbar-height); aspect-ratio: 1; color: var(--brand-ink, var(--color-primary)); }
    svg { display: block; width: 71%; height: auto; }
  `,
  template: `
    <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 34.704 23.136" fill="currentColor" aria-hidden="true" focusable="false">
      <path fill-rule="evenodd" d="M3 0H31.704A3 3 0 0 1 34.704 3V20.136A3 3 0 0 1 31.704 23.136H3A3 3 0 0 1 0 20.136V3A3 3 0 0 1 3 0ZM13.014 3.856H21.69A1.446 1.446 0 0 1 21.69 6.748H13.014A1.446 1.446 0 0 1 13.014 3.856Z"/>
    </svg>
  `,
})
export class IdpBrandMark {
  readonly onBaseline = input(false);
}
