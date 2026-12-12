import { PageHead } from './page-head';
import { ChangeDetectionStrategy, Component, computed, effect, inject, input, linkedSignal, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Icon } from '@idp/kit';
import { AdminApi, type Kind, type ListObj } from './admin-api';
import { debounced } from './debounce';
import { Chip, marksOf } from './chip';
import { Pager } from './pager';
import { Paging } from './paging';
import { KIND_ICON, PLURAL, TITLE, UNVERIFIED, day, displayName, factorPills, lastSignIn, localTime, unverified } from './rules';

const PLACEHOLDER: Record<Kind, string> = {
  user: 'Search by username, email or name…',
  group: 'Search by name or description…',
  client: 'Search by client id or name…',
  folder: 'Search by name…',
};

/**
 * /users, /groups, /clients, /folders (design Decision 4): one list page, the kind from the route's data.
 * Search and filters live in the URL; numbered pages by the search API's cursor; "New …" opens the
 * create page.
 */
@Component({
  selector: 'idp-object-list',
  imports: [Chip, Icon, PageHead, Pager, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <idp-page-head>
      <nav class="adm-crumbs" aria-label="Location"><span>Directory</span><idp-icon class="sep" name="chevron-right" /><span aria-current="page">{{ title() }}</span></nav>
      <div class="page-title">
        <span class="big-ico" [class]="'big-ico k-' + kind()" aria-hidden="true"><idp-icon [name]="icon()" /></span>
        <h1>{{ title() }}</h1>
        <span class="grow"></span>
        @if (mayCreate()) {
          <a class="button primary" [routerLink]="['/', plural(), 'new']"><idp-icon name="plus" /> New {{ kind() }}</a>
        }
      </div>
      <p class="page-sub" aria-live="polite">{{ countText() }}</p>
    </idp-page-head>
    <section class="card flush">
      <div class="toolbar">
        <div class="kit-search search-field">
          <idp-icon name="search" />
          <input type="search" maxlength="100" autocomplete="off" [attr.aria-label]="'Search ' + plural()" [placeholder]="placeholder()" [value]="text()" (input)="type($event)" />
        </div>
        @if (kind() === 'user') {
          <button type="button" class="toggle-chip" [attr.aria-pressed]="awaiting() === '1'" (click)="setParams({ awaiting: awaiting() === '1' ? null : '1' })">Awaiting approval</button>
          <!-- Awaiting users are inactive: while that filter is on, including the inactive changes nothing. -->
          @if (awaiting() !== '1') {
            <button type="button" class="toggle-chip" [attr.aria-pressed]="inactive() === '1'" (click)="setParams({ inactive: inactive() === '1' ? null : '1' })">Include inactive</button>
          }
        }
        <idp-pager [paging]="paging" />
      </div>
      @if (paging.error(); as e) { <p class="kit-msg bad card-pad" role="alert">{{ e }}</p> }
      @if (paging.items().length) {
        <div class="list-head" [class.users]="kind() === 'user'" aria-hidden="true">
          <span>{{ kind() === 'user' ? 'Name and email' : 'Name' }}</span><span>Folder</span><span>Status</span>@if (kind() === 'user') { <span>Last sign-in</span> }<span></span>
        </div>
      }
      <ul class="rows">
        @for (o of paging.items(); track o.id) {
          <li class="row lrow" [class.users]="kind() === 'user'">
            <idp-chip class="c-name" [obj]="o" size="list" [showPath]="false" [showMarks]="false" />
            <span class="c-path">
              @for (f of o.path ?? []; track f.id; let last = $last) {
                <a [routerLink]="['/objects', f.id, 'attributes']">{{ name(f) }}</a>@if (!last) { <span class="sep" aria-hidden="true">›</span> }
              }
            </span>
            <span class="c-state">
              @for (m of marks(o); track m.text) { <span class="pill" [class]="'pill ' + m.tone">@if (m.tone === 'warn') { <idp-icon name="clock" /> }{{ m.text }}</span> }
              @for (p of factorPills(o); track p) { <span class="pill">{{ p }}</span> }
              @if (unverified(o)) { <span class="pill warn" [title]="unverifiedPill.why">{{ unverifiedPill.text }}</span> }
            </span>
            @if (kind() === 'user') {
              <span class="c-seen"><span class="c-label">Last sign-in </span>@if (lastSignIn(o); as t) { <time [attr.datetime]="t" [title]="localTime(t)">{{ day(t) }}</time> } @else { <em>never</em> }</span>
            }
            <span class="c-act row-actions">
              <a class="icon-btn" [routerLink]="['/objects', o.id, 'attributes']" [attr.aria-label]="'Open ' + name(o)" title="Open"><idp-icon name="chevron-right" /></a>
            </span>
          </li>
        }
      </ul>
      @if (!paging.items().length && !paging.loading() && !paging.error()) {
        <div class="empty">
          <span class="big-ico" [class]="'big-ico k-' + kind()"><idp-icon [name]="icon()" /></span>
          @if (!filtered() && awaiting() === '1' && kind() === 'user') {
            <p>No users await approval.</p>
          } @else if (filtered()) {
            <p>No {{ plural() }} match{{ text() ? ' “' + text() + '”' : '' }}.</p>
            <button type="button" (click)="clear()">Clear search</button>
          } @else {
            <p>There are no {{ plural() }} you can see yet.</p>
          }
        </div>
      }
      @if (paging.items().length) {
        <div class="list-foot">
          <span>{{ paging.from() }}–{{ paging.to() }} of {{ paging.total() }}</span>
        </div>
      }
    </section>
  `,
  styles: `
    .toolbar .search-field { flex-basis: 20rem; }
  `,
})
export class ObjectList {
  private readonly api = inject(AdminApi);
  private readonly router = inject(Router);
  /** From the route's data. */
  readonly kind = input.required<Kind>();
  /** From the query parameters. */
  readonly q = input<string>();
  readonly inactive = input<string>();
  readonly awaiting = input<string>();

  protected readonly paging = new Paging<ListObj>();
  protected readonly text = linkedSignal(() => this.q() ?? '');
  /** "New …" only when the caller may create in some folder. */
  protected readonly mayCreate = signal(false);
  protected readonly marks = marksOf;
  protected readonly factorPills = factorPills;
  protected readonly day = day;
  protected readonly lastSignIn = lastSignIn;
  protected readonly localTime = localTime;
  protected readonly unverified = unverified;
  protected readonly unverifiedPill = UNVERIFIED;
  protected readonly title = computed(() => TITLE[this.kind()]);
  protected readonly plural = computed(() => PLURAL[this.kind()]);
  protected readonly placeholder = computed(() => PLACEHOLDER[this.kind()]);
  protected readonly icon = computed(() => KIND_ICON[this.kind()]);
  protected readonly filtered = computed(() => !!this.q());
  private readonly debounce = debounced((v: string) => this.setParams({ q: v.trim() || null }));
  protected readonly countText = computed(() => {
    const n = this.paging.total();
    if (n == null) return ' ';
    const what = n === 1 ? this.kind() : this.plural();
    return this.filtered() ? `${n} ${what} match` : `${n} ${what}`;
  });

  constructor() {
    void this.api.createsAnywhere().then((b) => this.mayCreate.set(b));
    effect(() => {
      const kind = this.kind();
      const q = (this.q() ?? '').trim();
      const inactive = this.inactive() === '1';
      const awaiting = kind === 'user' && this.awaiting() === '1';
      untracked(() => void this.paging.load((after, limit) => this.api.search(q, { kinds: [kind], inactive, awaiting, after, limit })));
    });
  }

  protected name(o: { name: string; kind?: Kind }): string {
    return displayName(o);
  }

  protected type(e: Event): void {
    const v = (e.target as HTMLInputElement).value;
    this.text.set(v);
    this.debounce.call(v);
  }

  protected setParams(p: Record<string, string | null>): void {
    void this.router.navigate([], { queryParams: p, queryParamsHandling: 'merge', replaceUrl: true });
  }

  protected clear(): void {
    this.text.set('');
    void this.router.navigate([], { queryParams: { inactive: this.inactive() || null, awaiting: this.awaiting() || null }, replaceUrl: true });
  }
}
