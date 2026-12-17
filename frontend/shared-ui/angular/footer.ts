import { ChangeDetectionStrategy, Component, input } from '@angular/core';

/**
 * <kit-footer name="…" version="…" docsHref="…" docsLabel="…" githubHref="…" githubLabel="…" attributionsHref="…"
 * attributionsLabel="…" />: one muted line at the end of an app's content: the product's name and the server's
 * version, then the links the caller gives (documentation, the source repository, the attributions page). Each link
 * is shown only when its href is set. Plain links: each leaves the app. The GitHub mark is Simple Icons' `github` path
 * (CC0), inline in currentColor.
 */
@Component({
  selector: 'kit-footer',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <span class="product">{{ name() }}{{ version() ? ' ' + version() : '' }}</span>
    @if (docsHref()) {
      <span aria-hidden="true">·</span>
      <a [href]="docsHref()">{{ docsLabel() }}</a>
    }
    @if (githubHref()) {
      <span aria-hidden="true">·</span>
      <a [href]="githubHref()" target="_blank" rel="noopener noreferrer">
        <svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true" focusable="false"><path d="M12 .297c-6.63 0-12 5.373-12 12 0 5.303 3.438 9.8 8.205 11.385.6.113.82-.258.82-.577 0-.285-.01-1.04-.015-2.04-3.338.724-4.042-1.61-4.042-1.61C4.422 18.07 3.633 17.7 3.633 17.7c-1.087-.744.084-.729.084-.729 1.205.084 1.838 1.236 1.838 1.236 1.07 1.835 2.809 1.305 3.495.998.108-.776.417-1.305.76-1.605-2.665-.3-5.466-1.332-5.466-5.93 0-1.31.465-2.38 1.235-3.22-.135-.303-.54-1.523.105-3.176 0 0 1.005-.322 3.3 1.23.96-.267 1.98-.399 3-.405 1.02.006 2.04.138 3 .405 2.28-1.552 3.285-1.23 3.285-1.23.645 1.653.24 2.873.12 3.176.765.84 1.23 1.91 1.23 3.22 0 4.61-2.805 5.625-5.475 5.92.42.36.81 1.096.81 2.22 0 1.606-.015 2.896-.015 3.286 0 .315.21.69.825.57C20.565 22.092 24 17.592 24 12.297c0-6.627-5.373-12-12-12" /></svg>{{ githubLabel() }}</a>
    }
    @if (attributionsHref()) {
      <span aria-hidden="true">·</span>
      <a [href]="attributionsHref()">{{ attributionsLabel() }}</a>
    }
  `,
  styles: `
    /* Last in the shells' flex column (sticky footer): margin-top is the least gap above it, never collapsed. */
    :host { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); margin-top: var(--space-6); font-size: var(--font-size-s); color: var(--color-text-muted); }
    a { color: inherit; display: inline-flex; align-items: center; gap: 0.3em; }
    a:hover { color: var(--color-text); }
    svg { width: 1em; height: 1em; flex: none; }
  `,
})
export class Footer {
  /** The product's name, shown first (the caller's; the shared shell names no product). */
  readonly name = input('');
  /** The server's build version ("dev" in development); empty until it is known. */
  readonly version = input('');
  /** The documentation link; empty: none. */
  readonly docsHref = input('');
  readonly docsLabel = input('');
  /** The source repository's link; empty: none. */
  readonly githubHref = input('');
  readonly githubLabel = input('');
  /** The attributions page; empty: none. */
  readonly attributionsHref = input('');
  readonly attributionsLabel = input('');
}
