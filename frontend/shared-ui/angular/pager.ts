import { ChangeDetectionStrategy, Component, inject, input } from '@angular/core';
import { KIT_PAGER_TEXTS } from './pager-texts';
import { PAGE_SIZES, type Paging } from './paging';

/**
 * <kit-pager [paging]="…" />: a list's pager, in the end slot of a bar (usage: `shared-ui/USAGE.md`): page size, previous
 * chevron, next chevron. No page numbers, in every list, whether or not the API returns a total (owner decision,
 * 2026-12-16). Every control keeps its place. Its words come from the app's KIT_PAGER_TEXTS provider, not from inputs.
 */
@Component({
  selector: 'kit-pager',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { role: 'navigation', '[attr.aria-label]': 'label()' },
  template: `
    <select class="size" [attr.aria-label]="sizeLabel()" [title]="sizeLabel()" (change)="resize($event)">
      @for (n of sizes; track n) { <option [value]="n" [selected]="n === paging().size()">{{ n }}</option> }
    </select>
    <button type="button" class="slot nav" [attr.aria-label]="prevLabel()" [title]="prevLabel()" [disabled]="!paging().hasPrev() || paging().loading()" (click)="paging().prev()">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><path d="m15 18-6-6 6-6" /></svg>
    </button>
    <button type="button" class="slot nav" [attr.aria-label]="nextLabel()" [title]="nextLabel()" [disabled]="!paging().hasNext() || paging().loading()" (click)="paging().forward()">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><path d="m9 18 6-6-6-6" /></svg>
    </button>
  `,
  styles: `
    :host { display: inline-flex; align-items: center; gap: var(--space-1); }
    .size { width: 4.25rem; margin-inline-end: var(--space-2); font-size: var(--font-size-s); cursor: pointer; }
    svg { flex: none; width: 1.1em; height: 1.1em; }
    .slot { display: inline-flex; align-items: center; justify-content: center; box-sizing: border-box; flex: none;
      width: var(--control-height); height: var(--control-height); padding: 0; font: inherit; font-size: var(--font-size-s);
      color: var(--color-text); background: none; border: var(--border-width) solid var(--color-border-strong); border-radius: var(--radius-s); cursor: pointer; }
    button.slot:hover { background: var(--color-surface-hover); }
    button.slot:focus-visible { outline: none; box-shadow: var(--focus-ring); }
    button.slot:disabled { color: var(--color-disabled-text); cursor: default; }
  `,
})
export class Pager {
  readonly paging = input.required<Paging<unknown>>();
  private readonly texts = inject(KIT_PAGER_TEXTS, { optional: true });
  protected readonly sizes = PAGE_SIZES;

  private words() {
    if (!this.texts) throw new Error('kit-pager: no KIT_PAGER_TEXTS provider. Provide the pager texts in the app configuration (shared-ui/USAGE.md).');
    return this.texts();
  }
  protected label(): string { return this.words().label; }
  protected sizeLabel(): string { return this.words().size; }
  protected prevLabel(): string { return this.words().prev; }
  protected nextLabel(): string { return this.words().next; }

  protected resize(e: Event): void {
    void this.paging().resize(Number((e.target as HTMLSelectElement).value));
  }
}
