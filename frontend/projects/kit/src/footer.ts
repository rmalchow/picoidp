import { ChangeDetectionStrategy, Component } from '@angular/core';

/**
 * <idp-footer />: one muted line at the end of an app's content, linking the public attributions
 * page (third-party-notices design Decision 9). A plain link: the page is server-rendered, outside
 * the app.
 */
@Component({
  selector: 'idp-footer',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `<a href="/attributions">Attributions</a>`,
  styles: `
    :host { display: block; margin-top: var(--space-6); font-size: var(--font-size-s); color: var(--color-text-muted); }
    a { color: inherit; }
    a:hover { color: var(--color-text); }
  `,
})
export class Footer {}
