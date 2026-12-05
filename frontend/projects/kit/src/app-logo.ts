import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { Icon } from './icon';

/**
 * <idp-app-logo [src]="…" />: an application's logo as a round image, or a neutral disc with the
 * application icon when it has none. Decorative: the application's name always goes beside it.
 * Size from --app-logo-size (2.5rem).
 */
@Component({
  selector: 'idp-app-logo',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [Icon],
  host: { 'aria-hidden': 'true', '[class.none]': '!src()' },
  template: `
    @if (src(); as s) {
      <img [src]="s" alt="" />
    } @else {
      <idp-icon name="app" />
    }
  `,
  styles: `
    :host {
      display: inline-flex; align-items: center; justify-content: center; flex: none;
      width: var(--app-logo-size, 2.5rem); height: var(--app-logo-size, 2.5rem);
      border-radius: 50%; overflow: hidden; box-sizing: border-box;
      border: 1px solid var(--color-border);
    }
    :host(.none) { border: none; background: var(--color-surface-hover); color: var(--color-text-muted); }
    img { width: 100%; height: 100%; object-fit: cover; display: block; }
    idp-icon { width: 55%; height: 55%; }
  `,
})
export class AppLogo {
  readonly src = input<string | null | undefined>(null);
}
