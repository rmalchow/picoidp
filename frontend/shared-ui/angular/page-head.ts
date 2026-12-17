import { ChangeDetectionStrategy, Component } from '@angular/core';

/**
 * <kit-page-head>: the head of a page, one layout for all, so that the content below starts at about the same height on
 * every page, while loading and whether or not the page has tabs. Pages put its parts as direct children, so each
 * selector matches one level deep. Rows, top down: the breadcrumb (`.kit-crumbs`); the headline (`.kit-page-heading`:
 * icon, title) with the actions on its right (`.kit-ph-actions`, e.g. a "New" button); the line below it
 * (`.kit-page-sub`); the tab bar (`.kit-tabs`), whose bottom line is drawn also without tabs, as structure; and the
 * notice row (`.kit-ph-notice`), which the caller fills (an app's notice of its last action; the shared head holds no
 * notice logic). The first four rows are kept when empty, each at least its minimum height; the notice row is hidden
 * when empty. The rules are in frontend/shared-ui/styles/page.css.
 */
@Component({
  selector: 'kit-page-head',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-page-head' },
  template: `
    <div class="kit-ph-crumbs"><ng-content select=".kit-crumbs" /></div>
    <div class="kit-ph-title"><ng-content /></div>
    <div class="kit-ph-sub"><ng-content select=".kit-page-sub" /></div>
    <div class="kit-ph-tabs"><ng-content select=".kit-tabs" /></div>
    <ng-content select=".kit-ph-notice" />
  `,
})
export class PageHead {}
