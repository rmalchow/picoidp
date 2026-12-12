import { PageHead } from './page-head';
import { ChangeDetectionStrategy, Component, effect, inject, input, signal } from '@angular/core';
import { Icon, apiError } from '@idp/kit';
import { AdminApi, type ListObj } from './admin-api';
import { Chip } from './chip';
import { T } from './i18n';

const LIMIT = 50;

/** /admin/search?q=: the admin API's search over every kind, in its order, as chips (design Decision 5). */
@Component({
  selector: 'idp-search',
  imports: [Chip, Icon, PageHead, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <idp-page-head>
      <div class="page-title"><span class="big-ico plain" aria-hidden="true"><idp-icon name="search" /></span><h1>{{ 'common.search' | t }}</h1></div>
      @if (items(); as list) {
        <p class="page-sub">{{ list.length >= limit ? ('search.first' | t: { q: q() ?? '' }) : ('search.matches' | t: { n: list.length, q: q() ?? '' }) }}</p>
      }
    </idp-page-head>
    @if ((q() ?? '').trim().length < 2) {
      <div class="card empty"><span class="big-ico k-user"><idp-icon name="search" /></span><p>{{ 'search.too_short' | t }}</p></div>
    } @else {
      @if (error(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
      @if (items(); as list) {
        @if (list.length >= limit) { <p class="kit-msg info">{{ 'search.capped' | t }}</p> }
        <section class="card flush">
          <ul class="rows">
            @for (o of list; track o.id) {
              <li class="row"><idp-chip [obj]="o" size="list" /></li>
            }
          </ul>
          @if (!list.length) { <div class="empty"><p>{{ 'search.nothing' | t: { q: q() ?? '' } }}</p></div> }
        </section>
      }
    }
  `,
})
export class Search {
  private readonly api = inject(AdminApi);
  readonly q = input<string>();
  protected readonly limit = LIMIT;
  protected readonly items = signal<ListObj[] | null>(null);
  protected readonly error = signal<string | null>(null);

  constructor() {
    effect(() => {
      const q = (this.q() ?? '').trim();
      this.items.set(null);
      this.error.set(null);
      if (q.length < 2) return;
      this.api.search(q, { inactive: true, limit: LIMIT }).then(
        (p) => this.q()?.trim() === q && this.items.set(p.items),
        (err) => this.error.set(apiError(err).message),
      );
    });
  }
}
