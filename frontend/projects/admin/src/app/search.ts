import { ChangeDetectionStrategy, Component, effect, inject, input, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Icon, apiError } from '@idp/kit';
import { AdminApi, type DirObject } from './admin-api';
import { KIND_ICON } from './rules';

const LIMIT = 50;

/** /admin/search?q=: the admin API's search, each result linked to its object (design Decision 11). */
@Component({
  selector: 'idp-search',
  imports: [Icon, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <h1>Search</h1>
    @if ((q() ?? '').trim().length < 2) {
      <p class="muted">Type at least 2 characters. Search finds usernames, emails, client ids and names of groups and folders.</p>
    } @else {
      @if (error(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
      @if (items(); as list) {
        @if (list.length >= limit) { <p class="kit-msg info">Showing the first 50. Refine the search.</p> }
        <ul class="adm-list">
          @for (o of list; track o.id) {
            <li>
              <a [routerLink]="['/objects', o.id, 'attributes']"><idp-icon [name]="icon(o)" /> {{ o.name }}</a>
              <span class="muted">{{ o.kind }}@if (o.kind === 'user') { · {{ o.email }} }@if (o.kind === 'user' && !o.active) { · inactive }</span>
            </li>
          } @empty {
            <li class="muted">Nothing found for “{{ q() }}”.</li>
          }
        </ul>
      }
    }
  `,
  styles: `.adm-list li { display: flex; align-items: center; gap: var(--space-3); flex-wrap: wrap; }`,
})
export class Search {
  private readonly api = inject(AdminApi);
  readonly q = input<string>();
  protected readonly limit = LIMIT;
  protected readonly items = signal<DirObject[] | null>(null);
  protected readonly error = signal<string | null>(null);

  constructor() {
    effect(() => {
      const q = (this.q() ?? '').trim();
      this.items.set(null);
      this.error.set(null);
      if (q.length < 2) return;
      this.api.search(q).then(
        (items) => this.q()?.trim() === q && this.items.set(items),
        (err) => this.error.set(apiError(err).message),
      );
    });
  }

  protected icon(o: DirObject) {
    return KIND_ICON[o.kind];
  }
}
