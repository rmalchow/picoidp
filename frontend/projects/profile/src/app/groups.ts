import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, ElementRef, Injector, afterNextRender, computed, effect, inject, input, linkedSignal, signal, untracked } from '@angular/core';
import { Router, RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { Icon, PageHead, Pager, Paging, apiError, debounced } from '@idp/shared';
import { T, t } from './i18n';
import { type AvailableGroup, type GroupRequest, MeApi, type MyGroup } from './me-api';

/** My profile's lists start at 10 a page (the pager offers the admin's sizes). */
export const GROUPS_PAGE = 10;

/** Groups: the page headline, then the list card with its two sub-tabs, Your groups and Available groups, each a routed GroupList. */
@Component({
  selector: 'idp-groups',
  imports: [RouterLink, RouterLinkActive, RouterOutlet, Icon, PageHead, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <kit-page-head><div class="kit-page-heading"><span class="kit-big-ico plain" aria-hidden="true"><kit-icon name="users" /></span><h1>{{ 'profile.nav.groups' | t }}</h1></div></kit-page-head>
    <section class="kit-card"><div class="kit-card-body">
      <nav class="kit-tabs sub" [attr.aria-label]="'profile.nav.groups' | t">
        <a routerLink="mine" routerLinkActive="active" ariaCurrentWhenActive="page">{{ 'profile.groups.mine' | t }}</a>
        <a routerLink="available" routerLinkActive="active" ariaCurrentWhenActive="page">{{ 'profile.groups.available' | t }}</a>
      </nav>
      <router-outlet />
    </div></section>
  `,
  styles: `
    .sub { margin: 0; padding: var(--space-2) var(--space-5) 0; > a { padding: var(--space-2) var(--space-1); margin-inline-end: var(--space-4); } }
    @media (max-width: 48rem) { .sub { padding-inline: var(--space-4); } }
  `,
})
export class Groups {}

type Entry = MyGroup | AvailableGroup;

/**
 * One Groups list (from the route's data): the user's current memberships ("mine": each with its expiry,
 * an extension offered where one expires) or the groups the user reads and may apply to ("available").
 * Searched by the server with the text in the URL (`q`), numbered pages by the cursor. "Request extension"
 * and "Apply" open a row below the group for an optional reason, one at a time; a group with an open
 * request shows it and offers to withdraw it.
 */
@Component({
  selector: 'idp-group-list',
  imports: [DatePipe, Icon, Pager, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="kit-toolbar">
      <div class="kit-bar-start">
      <div class="kit-search kit-search-field">
        <kit-icon name="search" />
        <input type="search" maxlength="100" autocomplete="off" [attr.aria-label]="'profile.groups.search' | t" [placeholder]="'profile.groups.search_placeholder' | t" [value]="text()" (input)="type($event)" />
      </div>
      </div>
      <div class="kit-bar-end"><kit-pager [paging]="paging" /></div>
    </div>
    @if (paging.error(); as e) { <p class="kit-notice bad msg" role="alert">{{ e }}</p> }
    <ul class="kit-rows" [class]="'rows ' + which()">
      @for (g of paging.items(); track g.id) {
        <li class="kit-row">
          <span class="kit-chip kit-chip-list kit-k-group">
            <span class="kit-chip-ico" aria-hidden="true"><kit-icon name="users" /></span>
            <span class="kit-chip-body">
              <span class="kit-chip-l1">
                <span class="kit-chip-name">{{ g.name }}</span>
                @if (expires(g); as x) { <span class="kit-pill warn"><kit-icon name="clock" /> {{ 'profile.groups.expires' | t: { date: (x | date: 'yyyy-MM-dd') ?? '' } }}</span> }
                @if (g.request; as r) { <span class="kit-pill info">{{ (r.kind === 'extend' ? 'profile.groups.extension_requested' : 'profile.groups.requested') | t }}</span> }
              </span>
              @if (g.path.length) {
                <span class="kit-chip-path">
                  @for (f of g.path; track f.id; let last = $last) {
                    <span>{{ folderName(f.name) }}</span>@if (!last) { <span class="sep" aria-hidden="true"> › </span> }
                  }
                </span>
              }
              @if (g.description) { <span class="kit-chip-l3">{{ g.description }}</span> } @else { <span class="kit-chip-l3 none">{{ 'profile.groups.no_description' | t }}</span> }
            </span>
          </span>
          <span class="kit-row-actions acts">
            @if (g.request) {
              <button type="button" class="kit-btn icon danger" [attr.aria-label]="(g.request.kind === 'extend' ? 'profile.groups.withdraw_extension' : 'profile.groups.withdraw') | t" [title]="(g.request.kind === 'extend' ? 'profile.groups.withdraw_extension' : 'profile.groups.withdraw') | t" [disabled]="busy()" (click)="withdraw(g)"><kit-icon name="x" /></button>
            } @else if (which() === 'available' || expires(g)) {
              @if (which() === 'available') {
                <button type="button" class="kit-btn icon go" [attr.aria-label]="'profile.groups.apply' | t" [title]="'profile.groups.apply' | t" [attr.data-ask]="g.id" [attr.aria-expanded]="asking() === g.id" [disabled]="busy()" (click)="open(g)"><kit-icon name="plus" /></button>
              } @else {
                <button type="button" class="kit-btn icon go" [attr.aria-label]="'profile.groups.request_extension' | t" [title]="'profile.groups.request_extension' | t" [attr.data-ask]="g.id" [attr.aria-expanded]="asking() === g.id" [disabled]="busy()" (click)="open(g)"><kit-icon name="refresh" /></button>
              }
            }
          </span>
        </li>
        @if (asking() === g.id) {
          <li class="kit-ask">
            <form (submit)="send($event)" (keydown.escape)="cancel()" [attr.aria-label]="(which() === 'available' ? 'profile.groups.apply_to' : 'profile.groups.extend_of') | t: { name: g.name }">
              <div class="reason">
                <label [for]="'reason-' + g.id">{{ 'profile.groups.reason' | t }}</label>
                <input class="reason-input" [id]="'reason-' + g.id" maxlength="200" autocomplete="off" [value]="reason()" (input)="reason.set($any($event.target).value)" />
              </div>
              <div class="kit-form-actions">
                <button type="submit" class="kit-btn primary" [disabled]="busy()"><kit-icon name="check" /> {{ 'profile.common.send' | t }}</button>
                <button type="button" class="kit-btn ghost" (click)="cancel()">{{ 'profile.common.cancel' | t }}</button>
              </div>
              @if (rowError()?.id === g.id) { <p class="kit-field-error" role="alert">{{ rowError()!.message }}</p> }
            </form>
          </li>
        } @else if (rowError()?.id === g.id) {
          <li class="kit-row-error"><p class="kit-field-error" role="alert">{{ rowError()!.message }}</p></li>
        }
      }
    </ul>
    @if (!paging.items().length && paging.loading()) { <p class="loading">{{ 'profile.common.loading' | t }}</p> }
    @if (!paging.items().length && !paging.loading() && !paging.error()) {
      <div class="kit-empty">
        <span class="kit-big-ico kit-k-group"><kit-icon name="users" /></span>
        @if (q()) {
          <p>{{ 'profile.groups.no_match' | t: { q: q() ?? '' } }}</p>
          <button type="button" (click)="clear()">{{ 'profile.groups.clear' | t }}</button>
        } @else {
          <p>{{ (which() === 'mine' ? 'profile.groups.none_mine' : 'profile.groups.none_available') | t }}</p>
        }
      </div>
    }
    @if (paging.items().length) {
      <div class="kit-list-foot"><span>{{ 'profile.list.range' | t: { from: paging.from(), to: paging.to(), total: paging.total() ?? '' } }}</span></div>
    }
  `,
  styles: `
    .loading { margin: 0; padding: var(--space-3) var(--space-5) var(--space-5); color: var(--color-text-muted); }
    :host { display: block; }
    .kit-toolbar .kit-search-field { flex-basis: 20rem; }
    .msg { margin: var(--space-4) var(--space-5) 0; }
    .kit-row > .kit-chip { flex: 1 1 0; }
    .acts { margin-inline-start: auto; }
    .kit-row:has(+ .kit-ask) .acts { visibility: hidden; }
    .kit-ask { padding: 0 var(--space-5) var(--space-4) calc(var(--space-5) + 2rem + var(--space-3)); }
    .kit-ask form { display: flex; flex-wrap: wrap; align-items: flex-end; gap: var(--space-3); }
    .reason { flex: 1 1 16rem; min-width: 0; }
    .kit-ask .kit-field-error, .kit-row-error .kit-field-error { flex: 1 1 100%; margin: 0; }
    @media (max-width: 48rem) { .kit-ask { padding-left: var(--space-4); padding-right: var(--space-4); } }
  `,
})
export class GroupList {
  private readonly me = inject(MeApi);
  private readonly router = inject(Router);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly injector = inject(Injector);
  /** From the route's data. */
  readonly which = input.required<'mine' | 'available'>();
  /** From the query parameters. */
  readonly q = input<string>();

  protected readonly paging = new Paging<Entry>(GROUPS_PAGE);
  protected readonly text = linkedSignal(() => this.q() ?? '');
  protected readonly busy = signal(false);
  /** The group whose reason row is open. */
  protected readonly asking = signal<string | null>(null);
  protected readonly reason = signal('');
  protected readonly rowError = signal<{ id: string; message: string } | null>(null);
  private readonly kind = computed<GroupRequest['kind']>(() => (this.which() === 'mine' ? 'extend' : 'join'));
  private readonly search = debounced((q: string | null) => this.setQ(q));

  constructor() {
    effect(() => {
      const which = this.which();
      const q = (this.q() ?? '').trim();
      untracked(() => {
        this.asking.set(null);
        this.rowError.set(null);
        void this.paging.load((after, limit) => (which === 'mine' ? this.me.groups(q, after, limit) : this.me.availableGroups(q, after, limit)));
      });
    });
  }

  protected expires(g: Entry): string | null {
    return 'expires_at' in g ? g.expires_at : null;
  }

  /** The root folder's name is "/": the lists call it Directory, as the admin app does. */
  protected folderName(name: string): string {
    return name === '/' ? t('profile.groups.directory') : name;
  }

  protected type(e: Event): void {
    const v = (e.target as HTMLInputElement).value;
    this.text.set(v);
    this.search.call(v.trim() || null);
  }

  protected clear(): void {
    this.text.set('');
    this.setQ(null);
  }

  private setQ(q: string | null): void {
    void this.router.navigate([], { queryParams: { q }, queryParamsHandling: 'merge', replaceUrl: true });
  }

  /** Opens the reason row below g, closing any other, and focuses its field. */
  protected open(g: Entry): void {
    if (this.asking() === g.id) {
      this.cancel();
      return;
    }
    this.asking.set(g.id);
    this.reason.set('');
    this.rowError.set(null);
    afterNextRender(() => this.host.querySelector<HTMLElement>('.reason-input')?.focus(), { injector: this.injector });
  }

  /** Cancel or Escape: closes the row and gives the focus back to the button that opened it. */
  protected cancel(): void {
    const id = this.asking();
    this.asking.set(null);
    this.rowError.set(null);
    if (id) afterNextRender(() => this.host.querySelector<HTMLElement>(`button[data-ask="${id}"]`)?.focus(), { injector: this.injector });
  }

  protected async send(e: Event): Promise<void> {
    e.preventDefault();
    const id = this.asking();
    if (!id) return;
    this.busy.set(true);
    this.rowError.set(null);
    try {
      const request = await this.me.requestGroup(id, this.kind(), this.reason().trim());
      this.asking.set(null);
      this.setRequest(id, request);
    } catch (err) {
      this.rowError.set({ id, message: apiError(err).message });
    } finally {
      this.busy.set(false);
    }
  }

  protected async withdraw(g: Entry): Promise<void> {
    this.busy.set(true);
    this.rowError.set(null);
    try {
      await this.me.withdrawRequest(g.id);
      this.setRequest(g.id, null);
    } catch (err) {
      this.rowError.set({ id: g.id, message: apiError(err).message });
    } finally {
      this.busy.set(false);
    }
  }

  /** Shows the group's request state in place. */
  private setRequest(id: string, request: GroupRequest | null): void {
    this.paging.items.update((l) => l.map((g) => (g.id === id ? { ...g, request } : g)));
  }
}
