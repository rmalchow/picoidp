import { ChangeDetectionStrategy, Component } from '@angular/core';

/**
 * <idp-page-head>: the head of every page, one layout for all, so that the content below starts at the
 * same height on every page, while loading and whether or not the page has tabs. Four rows of fixed
 * height, each kept when empty: the breadcrumb (`.adm-crumbs`), the title row (everything else, usually
 * `.page-title`), the line below it (`.page-sub`), and the tab bar (`.kit-tabs`), whose bottom line is
 * drawn also without tabs, as structure.
 */
@Component({
  selector: 'idp-page-head',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'page-head' },
  template: `
    <div class="ph-crumbs"><ng-content select=".adm-crumbs" /></div>
    <div class="ph-title"><ng-content /></div>
    <div class="ph-sub"><ng-content select=".page-sub" /></div>
    <div class="ph-tabs"><ng-content select=".kit-tabs" /></div>
  `,
})
export class PageHead {}
