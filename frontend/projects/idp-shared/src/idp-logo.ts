import { ChangeDetectionStrategy, Component, input } from '@angular/core';

/**
 * picoidp's own logo (the card with its cut-outs), drawn by the picoidp apps. It lives in the picoidp
 * kit project, not in shared-ui: the shared kit draws a neutral placeholder and the apps supply their logo
 * through BUILTIN_BRAND (shared-ui/angular/brand-mark.ts).
 */
@Component({
  selector: 'idp-brand-mark',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { 'aria-hidden': 'true', '[class.on-baseline]': 'onBaseline()' },
  template: `<svg viewBox="-5.784 -11.568 46.272 46.272" fill="currentColor" focusable="false"><path fill-rule="evenodd" d="M3 0H31.704A3 3 0 0 1 34.704 3V20.136A3 3 0 0 1 31.704 23.136H3A3 3 0 0 1 0 20.136V3A3 3 0 0 1 3 0ZM13.014 3.856H21.69A1.446 1.446 0 0 1 21.69 6.748H13.014A1.446 1.446 0 0 1 13.014 3.856Z"/></svg>`,
  styles: `
    :host { display: block; flex: none; height: var(--topbar-height); aspect-ratio: 1; color: var(--brand-ink, var(--color-primary)); }
    svg { display: block; width: 100%; height: 100%; }
    :host(.on-baseline) {
      height: calc(1.5rem * 17.22 / 23.136); margin-bottom: calc(1.5rem * 5.916 / 23.136); aspect-ratio: 34.704 / 17.22;
    }
    :host(.on-baseline) svg { height: 1.5rem; overflow: visible; }
  `,
})
export class IdpBrandMark {
  readonly onBaseline = input(false);
}
