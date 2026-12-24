import { ChangeDetectionStrategy, Component, effect, inject, input, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Icon, Notice, PageHead } from '@pico/pico-uikit';
import { displayName, failure } from './rules';
import { type Kind, type ListObj, ToolsApi } from './tools-api';
import { t } from '../i18n/messages';

const LIMIT = 50;

/** Each kind's word in a result's line. */
const KIND_WORDS = {
  folder: 'admin.chip.kind_folder',
  user: 'admin.chip.kind_user',
  group: 'admin.chip.kind_group',
  client: 'admin.chip.kind_client',
} as const satisfies Record<Kind, string>;

/**
 * /search?q=: the admin API's search over every kind, in its order, one row per object, with its folders above it
 * and its state. Nothing is searched for fewer than two characters; inactive users are included.
 */
@Component({
  selector: 'idp-search',
  imports: [Icon, Notice, PageHead, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kit-page-head>
      <div class="kit-page-heading"><span class="kit-big-ico kit-plain" aria-hidden="true"><kit-icon name="search" /></span><h1>{{ t('admin.common.search') }}</h1></div>
      @if (items(); as list) {
        <p class="kit-page-sub">{{ list.length >= limit ? t('admin.search.first_matches', { q: q() }) : t('admin.search.match_count', { n: list.length, q: q() }) }}</p>
      }
    </kit-page-head>


    @if (q().length < 2) {
      <div class="kit-card kit-empty"><div class="kit-card-body-padded">
        <span class="kit-big-ico kit-k-user" aria-hidden="true"><kit-icon name="search" /></span>
        <p>{{ t('admin.search.type_two_chars') }}</p>
      </div></div>
    } @else {
      @if (error(); as e) { <kit-notice tone="bad"><span class="kit-visually-hidden">{{ t('admin.search.error_prefix') }}</span>{{ e }}</kit-notice> }
      @if (items(); as list) {
        @if (list.length >= limit) { <kit-notice tone="info">{{ t('admin.search.only_first_shown') }}</kit-notice> }
        <section class="kit-card">
          <div class="kit-card-body">
            @if (list.length) {
              <ul class="kit-rows">
                @for (o of list; track o.id) {
                  <li class="kit-row">
                    <a class="result" [routerLink]="['/objects', o.id]">
                      <span class="kit-chip kit-k-{{ o.kind }}">
                        <span class="kit-chip-ico" aria-hidden="true"><kit-icon [name]="icon(o)" /></span>
                        <span class="kit-chip-body">
                          <span class="kit-chip-name">{{ name(o) }}</span>
                          <span class="kit-chip-path">{{ kindWord(o) }}{{ path(o) }}{{ state(o) }}</span>
                        </span>
                      </span>
                    </a>
                  </li>
                }
              </ul>
            } @else {
              <div class="kit-empty"><p>{{ t('admin.search.nothing_matches', { q: q() }) }}</p></div>
            }
          </div>
        </section>
      }
    }
  `,
  styles: `
    .result { color: inherit; text-decoration: none; min-width: 0; }
    .result:hover .kit-chip-name { text-decoration: underline; }
  `,
})
export class Search {
  private readonly api = inject(ToolsApi);
  /** The query parameter `q`. */
  readonly q = input<string>('');
  protected readonly t = t;
  protected readonly limit = LIMIT;
  protected readonly items = signal<ListObj[] | null>(null);
  protected readonly error = signal<string | null>(null);
  protected readonly name = (o: ListObj) => displayName(o);

  constructor() {
    effect(() => {
      const q = (this.q() ?? '').trim();
      this.items.set(null);
      this.error.set(null);
      if (q.length < 2) return;
      this.api.search(q, { inactive: true, limit: LIMIT }).then(
        (p) => this.q().trim() === q && this.items.set(p.items),
        (err) => this.error.set(failure(err).message),
      );
    });
  }

  protected icon(o: ListObj): 'folder' | 'user' | 'users' | 'app' {
    return o.kind === 'folder' ? 'folder' : o.kind === 'user' ? 'user' : o.kind === 'group' ? 'users' : 'app';
  }

  protected kindWord(o: ListObj): string {
    return t(KIND_WORDS[o.kind]);
  }

  /** The folders above the object, root first, as " · Directory / Team". */
  protected path(o: ListObj): string {
    const ids = (o.path ?? []).filter((p) => p.name !== '/').map((p) => p.name);
    return ids.length ? ` · ${ids.join(' / ')}` : '';
  }

  protected state(o: ListObj): string {
    if (o.kind !== 'user') return '';
    if (o.approved_at === null) return ` · ${t('admin.search.awaiting_approval')}`;
    return o.active === false ? ` · ${t('admin.search.inactive')}` : '';
  }
}
