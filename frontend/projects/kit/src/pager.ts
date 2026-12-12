import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { Icon } from './icon';
import { KitT, kt } from './messages';
import { PAGE_SIZES, type Paging } from './paging';

/**
 * A list's pager, right-aligned at the end of its toolbar: page size, previous, the previous page's number,
 * the current one, the next page's number, next. Every slot keeps its place: a missing neighbour page is
 * hidden, not removed, and a page number is two digits wide, so nothing moves while paging below 100.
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
    <button type="button" class="icon-btn" [attr.aria-label]="'pager.prev' | t" [title]="'pager.prev' | t" [disabled]="!p().hasPrev() || p().loading()" (click)="p().prev()">
      <idp-icon name="chevron-left" />
    </button>
    <button type="button" class="num" [class.void]="!p().hasPrev()" [attr.aria-hidden]="p().hasPrev() ? null : 'true'" [attr.tabindex]="p().hasPrev() ? null : -1" [disabled]="!p().hasPrev() || p().loading()"
      [attr.aria-label]="'pager.page' | t: { n: page() - 1 }" (click)="p().prev()">{{ p().hasPrev() ? page() - 1 : '' }}</button>
    <span class="num cur" aria-current="page" [attr.aria-label]="'pager.page' | t: { n: page() }">{{ page() }}</span>
    <button type="button" class="num" [class.void]="!p().hasNext()" [attr.aria-hidden]="p().hasNext() ? null : 'true'" [attr.tabindex]="p().hasNext() ? null : -1" [disabled]="!p().hasNext() || p().loading()"
      [attr.aria-label]="'pager.page' | t: { n: page() + 1 }" (click)="p().forward()">{{ p().hasNext() ? page() + 1 : '' }}</button>
    <button type="button" class="icon-btn" [attr.aria-label]="'pager.next' | t" [title]="'pager.next' | t" [disabled]="!p().hasNext() || p().loading()" (click)="p().forward()">
      <idp-icon name="chevron-right" />
    </button>
  `,
  styles: `
    :host { display: inline-flex; align-items: center; gap: var(--space-1); margin-inline-start: auto; padding-inline-start: var(--space-5); font-variant-numeric: tabular-nums; }
    .size { width: 4.25rem; margin-inline-end: var(--space-2); font-size: var(--font-size-s); cursor: pointer; }
    .num {
      display: inline-flex; align-items: center; justify-content: center;
      min-width: calc(2ch + 2 * var(--space-2) + 2px); min-height: var(--control-height); padding: 0 var(--space-2); font-size: var(--font-size-s);
      border: 1px solid transparent; background: transparent; color: var(--color-text-muted);
    }
    button.num:hover { color: var(--color-text); background: var(--color-surface-hover); }
    .num.void { visibility: hidden; }
    .cur { border-radius: var(--radius-m); font-weight: 600; color: var(--color-primary-text); background: var(--color-primary-subtle); }
  `,
})
export class Pager {
  readonly paging = input.required<Paging<unknown>>();
  protected readonly p = this.paging;
  protected readonly page = computed(() => this.paging().page());
  protected readonly sizes = PAGE_SIZES;
  protected readonly label = () => kt('pager.label');

  protected resize(e: Event): void {
    void this.paging().resize(Number((e.target as HTMLSelectElement).value));
  }
}
