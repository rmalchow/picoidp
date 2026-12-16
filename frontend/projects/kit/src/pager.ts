import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { Icon } from './icon';
import { KitT, kt } from './messages';
import { PAGE_SIZES, type Paging } from './paging';

/**
 * A list's pager, right-aligned at the end of its toolbar: page size, previous, next (ci-ux 4.5). Cursor
 * paging cannot jump to a page number, so the numbers are not shown. Every slot keeps its place.
 */
@Component({
  selector: 'idp-pager',
  imports: [Icon, KitT],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { role: 'navigation', '[attr.aria-label]': 'label()' },
  template: `
    <select class="size" [attr.aria-label]="'pager.size' | t" [title]="'pager.size' | t" (change)="resize($event)">
      @for (n of sizes; track n) { <option [value]="n" [selected]="n === p().size()">{{ n }}</option> }
    </select>
    <button type="button" class="kit-btn icon" [attr.aria-label]="'pager.prev' | t" [title]="'pager.prev' | t" [disabled]="!p().hasPrev() || p().loading()" (click)="p().prev()">
      <idp-icon name="chevron-left" />
    </button>
    <button type="button" class="kit-btn icon" [attr.aria-label]="'pager.next' | t" [title]="'pager.next' | t" [disabled]="!p().hasNext() || p().loading()" (click)="p().forward()">
      <idp-icon name="chevron-right" />
    </button>
  `,
  styles: `
    :host { display: inline-flex; align-items: center; gap: var(--space-1); margin-inline-start: auto; padding-inline-start: var(--space-5); }
    .size { width: 4.25rem; margin-inline-end: var(--space-2); font-size: var(--font-size-s); cursor: pointer; }
  `,
})
export class Pager {
  readonly paging = input.required<Paging<unknown>>();
  protected readonly p = this.paging;
  protected readonly sizes = PAGE_SIZES;
  protected readonly label = () => kt('pager.label');

  protected resize(e: Event): void {
    void this.paging().resize(Number((e.target as HTMLSelectElement).value));
  }
}
