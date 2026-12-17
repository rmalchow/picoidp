import { ChangeDetectionStrategy, Component, input } from '@angular/core';

/**
 * <kit-app-logo [src]="…" />: an application's logo as a round image, or a neutral disc with a plug (the application
 * icon, lucide's `plug`, ISC) when it has none. Decorative: the application's name always goes beside it.
 * Size from --app-logo-size (2.5rem).
 */
@Component({
  selector: 'kit-app-logo',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { 'aria-hidden': 'true', '[class.none]': '!src()' },
  template: `
    @if (src(); as s) {
      <img [src]="s" alt="" />
    } @else {
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false">
        <path d="M12 22v-5" /><path d="M15 8V2" /><path d="M17 8a1 1 0 0 1 1 1v4a4 4 0 0 1-4 4h-4a4 4 0 0 1-4-4V9a1 1 0 0 1 1-1z" /><path d="M9 8V2" />
      </svg>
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
    svg { width: 55%; height: 55%; }
  `,
})
export class AppLogo {
  readonly src = input<string | null | undefined>(null);
}
