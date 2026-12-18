import { PageHead } from '@shared-ui';
import { NoticeRow } from './page-head';
import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Icon, Pager, Paging, Toggle, apiError, debounced } from '@idp/shared';
import { AdminApi, type Kind, type ListObj } from './admin-api';
import { Chip, marksOf } from './chip';
import { type Key, T, t } from './i18n';
import { KIND_ICON, PLURAL, TITLE, UNVERIFIED, day, displayName, factorPills, lastSignIn, localTime, unverified } from './rules';

/**
 * /users, /groups, /clients, /folders (design Decision 4): one list page, the kind from the route's data.
 * Search and filters live in the URL; numbered pages by the search API's cursor; "New …" opens the
 * create page.
 */
@Component({
  selector: 'idp-object-list',
  imports: [Chip, Icon, PageHead, NoticeRow, Pager, RouterLink, T, Toggle],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kit-page-head>
      <nav class="kit-crumbs" [attr.aria-label]="'admin.list.location' | t"><ol><li aria-current="page">{{ 'admin.common.directory' | t }}</li></ol></nav>
      <div class="kit-page-heading">
        <span class="kit-big-ico" [class]="'kit-k-' + kind()" aria-hidden="true"><kit-icon [name]="icon()" /></span>
        <h1>{{ title() }}</h1>
      </div>
      <p class="kit-page-sub" aria-live="polite">{{ countText() }}</p>
      @if (mayCreate()) {
        <a class="kit-ph-actions kit-btn primary" [routerLink]="['/', plural(), 'new']"><kit-icon name="plus" /> {{ k('new') | t }}</a>
      }
      <idp-notice-row class="kit-ph-notice" />
    </kit-page-head>
    <section class="kit-card" [attr.aria-busy]="paging.loading() || null"><div class="kit-card-body">
      <div class="kit-toolbar">
        <div class="kit-bar-start">
        <div class="kit-search kit-search-field">
          <kit-icon name="search" />
          <input type="search" maxlength="100" autocomplete="off" [attr.aria-label]="k('search') | t" [placeholder]="placeholder()" [value]="text()" (input)="type($event)" />
          @if (text()) { <button type="button" class="kit-btn icon ghost idp-clear-x" [attr.aria-label]="'admin.list.clear' | t" [title]="'admin.list.clear' | t" (click)="clear()"><kit-icon name="x" /></button> }
        </div>
        @if (kind() === 'user') {
          <kit-toggle [checked]="awaiting() === '1'" (changed)="setParams({ awaiting: $event ? '1' : null })">{{ 'admin.list.awaiting' | t }}</kit-toggle>
          <!-- Awaiting users are inactive: while that filter is on, the inactive switch stays in its place, disabled (ui.md 4.4.9). -->
          <kit-toggle [checked]="inactive() === '1'" [disabled]="awaiting() === '1'" (changed)="setParams({ inactive: $event ? '1' : null })">{{ 'admin.list.include_inactive' | t }}</kit-toggle>
        }
        </div>
        <div class="kit-bar-end"><kit-pager [paging]="paging" /></div>
      </div>
      @if (paging.error(); as e) { <p class="kit-notice bad kit-card-pad" role="alert">{{ apiError(e).message }}</p> }
      @if (paging.items().length) {
        <div class="kit-list-head" [class.kit-list-users]="kind() === 'user'" aria-hidden="true">
          <span>{{ (kind() === 'user' ? 'admin.list.name_email' : 'admin.common.name') | t }}</span><span>{{ 'admin.kind.folder' | t }}</span><span>{{ 'admin.list.status' | t }}</span>@if (kind() === 'user') { <span>{{ 'admin.list.last_signin' | t }}</span> }<span></span>
        </div>
      }
      <ul class="kit-rows">
        @for (o of paging.items(); track o.id) {
          <li class="kit-row kit-list-row" [class.kit-list-users]="kind() === 'user'">
            <idp-chip class="kit-list-name" [obj]="o" size="list" [showPath]="false" [showMarks]="false" />
            <span class="kit-list-path">
              @for (f of o.path ?? []; track f.id; let last = $last) {
                <a [routerLink]="['/objects', f.id, 'attributes']">{{ name(f) }}</a>@if (!last) { <span class="sep" aria-hidden="true">›</span> }
              }
            </span>
            <span class="kit-list-state">
              @for (m of marks(o); track m.text) { <span class="kit-pill" [class]="'pill ' + m.tone">@if (m.tone === 'warn') { <kit-icon name="clock" /> }{{ m.text }}</span> }
              @for (p of factorPills(o); track p) { <span class="kit-pill">{{ p }}</span> }
              @if (unverified(o)) { <span class="kit-pill warn" [title]="unverifiedPill.why">{{ unverifiedPill.text }}</span> }
            </span>
            @if (kind() === 'user') {
              <span class="kit-list-seen"><span class="kit-list-label">{{ 'admin.list.last_signin' | t }} </span>@if (lastSignIn(o); as t) { <time [attr.datetime]="t" [title]="localTime(t)">{{ day(t) }}</time> } @else { <em>{{ 'admin.list.never' | t }}</em> }</span>
            }
            <span class="kit-list-act kit-row-actions">
              <a class="kit-btn icon" [routerLink]="['/objects', o.id, 'attributes']" [attr.aria-label]="'admin.list.open' | t: { name: name(o) }" [title]="'admin.list.open_title' | t"><kit-icon name="chevron-right" /></a>
            </span>
          </li>
        }
      </ul>
      @if (!paging.items().length && !paging.loading() && !paging.error()) {
        <div class="kit-empty">
          <span class="kit-big-ico" [class]="'kit-k-' + kind()"><kit-icon [name]="icon()" /></span>
          @if (!filtered() && awaiting() === '1' && kind() === 'user') {
            <p>{{ 'admin.list.none_awaiting' | t }}</p>
          } @else if (filtered()) {
            <p>{{ text() ? (k('no_match_q') | t: { q: text() }) : (k('no_match') | t) }}</p>
            <button type="button" (click)="clear()">{{ 'admin.list.clear' | t }}</button>
          } @else {
            <p>{{ k('none_yet') | t }}</p>
          }
        </div>
      }
      @if (paging.items().length) {
        <div class="kit-list-foot">
          <span>{{ 'admin.common.range' | t: { from: paging.from(), to: paging.to(), total: paging.total() ?? '' } }}</span>
        </div>
      }
    </div></section>
  `,
  styles: `
    .kit-toolbar .kit-search-field { flex-basis: 20rem; position: relative; }
    /* The clear x sits inside the field's right end, shown only while it holds text (ui.md 4.4.6). */
    .kit-search-field:has(.idp-clear-x) > input { padding-right: 2.25rem; }
    .idp-clear-x { position: absolute; top: 50%; right: var(--space-1); transform: translateY(-50%); min-height: 1.5rem; height: 1.5rem; width: 1.5rem; }
  `,
})
export class ObjectList {
  protected readonly apiError = apiError;
  private readonly api = inject(AdminApi);
  /** From the route's data. */
  readonly kind = input.required<Kind>();
  /** The filters in force, held here (never in the URL): the search text, and the '1' of each toggle. */
  protected readonly q = signal('');
  protected readonly inactive = signal('');
  protected readonly awaiting = signal('');

  protected readonly paging = new Paging<ListObj>();
  protected readonly text = signal('');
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
  /** The kind's own wording of a text (German nouns differ in gender and plural). */
  protected k(what: 'new' | 'search' | 'no_match' | 'no_match_q' | 'none_yet'): Key {
    return `admin.list.${what}_${this.kind()}` as const;
  }
  protected placeholder(): string {
    return t(`admin.list.placeholder_${this.kind()}`);
  }
  protected readonly icon = computed(() => KIND_ICON[this.kind()]);
  protected readonly filtered = computed(() => !!this.q());
  private readonly debounce = debounced((v: string) => this.setParams({ q: v.trim() || null }));
  protected readonly countText = computed(() => {
    const n = this.paging.total();
    if (n == null) return ' ';
    return t(this.filtered() ? `admin.list.matches_${this.kind()}` : `admin.list.count_${this.kind()}`, { n });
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

  /** Sets filters in place (null clears one); the list reloads from the first page. */
  protected setParams(p: Record<string, string | null>): void {
    if ('q' in p) this.q.set(p['q'] ?? '');
    if ('inactive' in p) this.inactive.set(p['inactive'] ?? '');
    if ('awaiting' in p) this.awaiting.set(p['awaiting'] ?? '');
  }

  protected clear(): void {
    this.text.set('');
    this.q.set('');
  }
}
