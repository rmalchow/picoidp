import { PageHead } from './page-head';
import { ChangeDetectionStrategy, Component, computed, effect, inject, input, linkedSignal, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Icon, Pager, Paging, debounced } from '@idp/kit';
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
  imports: [Chip, Icon, PageHead, Pager, RouterLink, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <idp-page-head>
      <nav class="adm-crumbs" [attr.aria-label]="'admin.list.location' | t"><span>{{ 'admin.common.directory' | t }}</span><idp-icon class="sep" name="chevron-right" /><span aria-current="page">{{ title() }}</span></nav>
      <div class="page-title">
        <span class="idp-big-ico" [class]="'big-ico k-' + kind()" aria-hidden="true"><idp-icon [name]="icon()" /></span>
        <h1>{{ title() }}</h1>
        <span class="grow"></span>
        @if (mayCreate()) {
          <a class="kit-btn primary" [routerLink]="['/', plural(), 'new']"><idp-icon name="plus" /> {{ k('new') | t }}</a>
        }
      </div>
      <p class="page-sub" aria-live="polite">{{ countText() }}</p>
    </idp-page-head>
    <section class="kit-card flush">
      <div class="kit-toolbar">
        <div class="kit-search kit-search-field">
          <idp-icon name="search" />
          <input type="search" maxlength="100" autocomplete="off" [attr.aria-label]="k('search') | t" [placeholder]="placeholder()" [value]="text()" (input)="type($event)" />
        </div>
        @if (kind() === 'user') {
          <button type="button" class="idp-toggle-chip" [attr.aria-pressed]="awaiting() === '1'" (click)="setParams({ awaiting: awaiting() === '1' ? null : '1' })">{{ 'admin.list.awaiting' | t }}</button>
          <!-- Awaiting users are inactive: while that filter is on, including the inactive changes nothing. -->
          @if (awaiting() !== '1') {
            <button type="button" class="idp-toggle-chip" [attr.aria-pressed]="inactive() === '1'" (click)="setParams({ inactive: inactive() === '1' ? null : '1' })">{{ 'admin.list.include_inactive' | t }}</button>
          }
        }
        <idp-pager [paging]="paging" />
      </div>
      @if (paging.error(); as e) { <p class="kit-notice bad kit-card-pad" role="alert">{{ e }}</p> }
      @if (paging.items().length) {
        <div class="idp-list-head" [class.users]="kind() === 'user'" aria-hidden="true">
          <span>{{ (kind() === 'user' ? 'admin.list.name_email' : 'admin.common.name') | t }}</span><span>{{ 'admin.kind.folder' | t }}</span><span>{{ 'admin.list.status' | t }}</span>@if (kind() === 'user') { <span>{{ 'admin.list.last_signin' | t }}</span> }<span></span>
        </div>
      }
      <ul class="kit-rows">
        @for (o of paging.items(); track o.id) {
          <li class="kit-row idp-lrow" [class.users]="kind() === 'user'">
            <idp-chip class="idp-c-name" [obj]="o" size="list" [showPath]="false" [showMarks]="false" />
            <span class="idp-c-path">
              @for (f of o.path ?? []; track f.id; let last = $last) {
                <a [routerLink]="['/objects', f.id, 'attributes']">{{ name(f) }}</a>@if (!last) { <span class="sep" aria-hidden="true">›</span> }
              }
            </span>
            <span class="idp-c-state">
              @for (m of marks(o); track m.text) { <span class="kit-pill" [class]="'pill ' + m.tone">@if (m.tone === 'warn') { <idp-icon name="clock" /> }{{ m.text }}</span> }
              @for (p of factorPills(o); track p) { <span class="kit-pill">{{ p }}</span> }
              @if (unverified(o)) { <span class="kit-pill warn" [title]="unverifiedPill.why">{{ unverifiedPill.text }}</span> }
            </span>
            @if (kind() === 'user') {
              <span class="idp-c-seen"><span class="idp-c-label">{{ 'admin.list.last_signin' | t }} </span>@if (lastSignIn(o); as t) { <time [attr.datetime]="t" [title]="localTime(t)">{{ day(t) }}</time> } @else { <em>{{ 'admin.list.never' | t }}</em> }</span>
            }
            <span class="idp-c-act kit-row-actions">
              <a class="kit-btn icon" [routerLink]="['/objects', o.id, 'attributes']" [attr.aria-label]="'admin.list.open' | t: { name: name(o) }" [title]="'admin.list.open_title' | t"><idp-icon name="chevron-right" /></a>
            </span>
          </li>
        }
      </ul>
      @if (!paging.items().length && !paging.loading() && !paging.error()) {
        <div class="kit-empty">
          <span class="idp-big-ico" [class]="'big-ico k-' + kind()"><idp-icon [name]="icon()" /></span>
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
    </section>
  `,
  styles: `
    .kit-toolbar .kit-search-field { flex-basis: 20rem; }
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

  protected setParams(p: Record<string, string | null>): void {
    void this.router.navigate([], { queryParams: p, queryParamsHandling: 'merge', replaceUrl: true });
  }

  protected clear(): void {
    this.text.set('');
    void this.router.navigate([], { queryParams: { inactive: this.inactive() || null, awaiting: this.awaiting() || null }, replaceUrl: true });
  }
}
