import { ChangeDetectionStrategy, Component, HostListener, inject, signal, viewChild } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { fromEvent, map, of, startWith } from 'rxjs';
import { Router } from '@angular/router';
import { Combobox, ComboboxOption, Dismiss, apiError, isSearchKey } from '@idp/shared';
import { Chip } from './chip';
import { AdminApi, type ListObj } from './admin-api';
import { T } from './i18n';

function narrowQuery() {
  if (typeof matchMedia !== 'function') return of(false);
  const mq = matchMedia('(max-width: 30rem)');
  return fromEvent<MediaQueryListEvent>(mq, 'change').pipe(map((e) => e.matches), startWith(mq.matches));
}

/** How many matches the dropdown shows; the rest are on the search page. */
export const SHOWN = 8;

/**
 * The top bar's search (design Decision 11): the shared combobox (kit-combobox, openspec shared-ui "One combobox")
 * lists matches while typing, after 2 characters and 250 ms. Its keys pick a match or the "All results" row;
 * Enter with no row active opens the search page for the text. "/" anywhere focuses the field.
 */
@Component({
  selector: 'idp-live-search',
  imports: [Chip, Combobox, ComboboxOption, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  hostDirectives: [Dismiss],
  template: `
    <kit-combobox
      class="kit-search"
      [label]="'admin.common.search' | t"
      [listLabel]="'admin.search.results' | t"
      [placeholder]="(narrow() ? 'admin.search.placeholder_short' : 'admin.search.placeholder') | t"
      [lookUp]="lookUp"
      [textOf]="textOf"
      [minLength]="2"
      [footer]="'admin.search.all' | t: { q: q().trim() }"
      [noMatch]="'admin.search.nothing_found' | t"
      [errorText]="errorText"
      [(query)]="q"
      (picked)="go($event)"
      (footerPicked)="all()"
      (submitted)="all($event)"
    >
      <kbd class="kit-key" aria-hidden="true">/</kbd>
      <ng-template kitComboboxOption let-o><idp-chip [obj]="o" [link]="false" /></ng-template>
    </kit-combobox>
  `,
  styles: `
    :host { display: block; }
    /* Centred in the top bar's middle column on a wide window (kit top-bar.ts, same breakpoint): no offset. */
  `,
})
export class LiveSearch {
  private readonly api = inject(AdminApi);
  private readonly router = inject(Router);
  private readonly combo = viewChild.required(Combobox);
  protected readonly q = signal('');
  /** Below 30rem the placeholder is short. */
  protected readonly narrow = toSignal(narrowQuery(), { initialValue: false });
  protected readonly lookUp = (q: string) => this.api.search(q, { inactive: true, limit: SHOWN }).then((r) => r.items);
  protected readonly errorText = (e: unknown) => apiError(e).message;
  protected readonly textOf = (o: ListObj) => o.id;

  constructor() {
    inject(Dismiss).dismissed.subscribe(() => this.combo().close());
  }

  /** "/" on the page focuses the field, as the kit's SearchKey does for other fields. */
  @HostListener('document:keydown', ['$event'])
  protected slash(e: KeyboardEvent): void {
    if (!isSearchKey(e)) return;
    e.preventDefault();
    this.combo().focus();
  }

  protected go(o: ListObj): void {
    this.combo().clear();
    void this.router.navigate(['/objects', o.id, 'attributes']);
  }

  protected all(text = this.q().trim()): void {
    this.combo().clear();
    void this.router.navigate(['/search'], { queryParams: { q: text } });
  }
}
