import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { Notice } from './notice';
import { Notices } from './notices';

/**
 * <idp-page-head>: the head of every page, one layout for all, so that the content below starts at the
 * same height on every page, while loading and whether or not the page has tabs. Five rows: the breadcrumb
 * (`.adm-crumbs`), the title row (everything else, usually `.page-title`), the line below it (`.page-sub`),
 * the tab bar (`.kit-tabs`), whose bottom line is drawn also without tabs, as structure, and the notice slot
 * (`.page-notice`), the in-flow notice of the last action (picogit's page head, picorules ci-ux 4.9). The
 * first four rows are kept when empty; the notice row is hidden when there is no notice.
 */
@Component({
  selector: 'idp-page-head',
  imports: [Notice],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'page-head' },
  template: `
    <div class="ph-crumbs"><ng-content select=".adm-crumbs" /></div>
    <div class="ph-title"><ng-content /></div>
    <div class="ph-sub"><ng-content select=".page-sub" /></div>
    <div class="ph-tabs"><ng-content select=".kit-tabs" /></div>
    <div class="page-notice">
      @if (notices.message(); as n) {
        <idp-notice tone="ok" [dismissible]="true" (dismiss)="notices.clear()"><p>{{ n }}</p></idp-notice>
      }
    </div>
  `,
})
export class PageHead {
  protected readonly notices = inject(Notices);
}
