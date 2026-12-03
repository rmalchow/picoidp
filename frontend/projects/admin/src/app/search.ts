import { ChangeDetectionStrategy, Component, effect, inject, input, signal } from '@angular/core';
import { Icon, apiError } from '@idp/kit';
import { AdminApi, type DirObject } from './admin-api';
import { Chip } from './chip';

const LIMIT = 50;

/** /admin/search?q=: the admin API's search over every kind, in its order, as chips (design Decision 5). */
@Component({
  selector: 'idp-search',
  imports: [Chip, Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="page-head">
      <div class="page-title"><h1>Search</h1></div>
      @if (items(); as list) {
        <p class="page-sub">{{ list.length >= limit ? 'The first 50 matches' : list.length + (list.length === 1 ? ' match' : ' matches') }} for “{{ q() }}”</p>
      }
    </div>
    @if ((q() ?? '').trim().length < 2) {
      <div class="card empty"><span class="big-ico k-user"><idp-icon name="search" /></span><p>Type at least 2 characters. Search finds usernames, emails, display names, client ids and names of groups and folders.</p></div>
    } @else {
      @if (error(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
      @if (items(); as list) {
        @if (list.length >= limit) { <p class="kit-msg info">Showing the first 50. Refine the search, or use the lists in the sidebar.</p> }
        <section class="card flush">
          <ul class="rows">
            @for (o of list; track o.id) {
              <li class="row"><idp-chip [obj]="o" size="list" /></li>
            }
          </ul>
          @if (!list.length) { <div class="empty"><p>Nothing found for “{{ q() }}”.</p></div> }
        </section>
      }
    }
  `,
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
        (p) => this.q()?.trim() === q && this.items.set(p.items),
        (err) => this.error.set(apiError(err).message),
      );
    });
  }
}
