import { PageHead } from '@shared-ui';
import { NoticeRow } from './page-head';
import { ChangeDetectionStrategy, Component, effect, inject, input, signal } from '@angular/core';
import { Icon, apiError } from '@idp/shared';
import { AdminApi, type ListObj } from './admin-api';
import { Chip } from './chip';
import { T } from './i18n';

const LIMIT = 50;

/** /admin/search?q=: the admin API's search over every kind, in its order, as chips (design Decision 5). */
@Component({
  selector: 'idp-search',
  imports: [Chip, Icon, PageHead, NoticeRow, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kit-page-head>
      <div class="kit-page-heading"><span class="kit-big-ico plain" aria-hidden="true"><kit-icon name="search" /></span><h1>{{ 'admin.common.search' | t }}</h1></div>
      <p class="kit-page-sub">
        @if (items(); as list) {
          {{ list.length >= limit ? ('admin.search.first' | t: { q: q() ?? '' }) : ('admin.search.matches' | t: { n: list.length, q: q() ?? '' }) }}
        }
      </p>
      <idp-notice-row class="kit-ph-notice" />
    </kit-page-head>
    @if ((q() ?? '').trim().length < 2) {
      <div class="kit-card kit-empty"><div class="kit-card-body-padded"><span class="kit-big-ico kit-k-user"><kit-icon name="search" /></span><p>{{ 'admin.search.too_short' | t }}</p></div></div>
    } @else {
      @if (error(); as e) { <p class="kit-notice bad" role="alert">{{ e }}</p> }
      @if (items(); as list) {
        @if (list.length >= limit) { <p class="kit-notice info">{{ 'admin.search.capped' | t }}</p> }
        <section class="kit-card"><div class="kit-card-body">
          <ul class="kit-rows">
            @for (o of list; track o.id) {
              <li class="kit-row"><idp-chip [obj]="o" size="list" /></li>
            }
          </ul>
          @if (!list.length) { <div class="kit-empty"><p>{{ 'admin.search.nothing' | t: { q: q() ?? '' } }}</p></div> }
        </div></section>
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
