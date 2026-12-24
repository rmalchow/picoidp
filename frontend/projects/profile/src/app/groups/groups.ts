import { ChangeDetectionStrategy, Component, ElementRef, Injector, afterNextRender, computed, effect, inject, linkedSignal, signal, untracked } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router, RouterLink, RouterLinkActive } from '@angular/router';
import { Icon, Notice, Pager, Paging, debounced } from '@pico/pico-uikit';
import { map } from 'rxjs';
import { apiError } from '../api-error';
import { t } from '../i18n/messages';
import { type AvailableGroup, type GroupRequest, GroupsApi, type MyGroup } from './groups-api';

/** Groups start at 10 a page. */
const GROUPS_PAGE = 10;

type Entry = MyGroup | AvailableGroup;

/**
 * Groups: the caller's memberships ("mine": each with its expiry, and an extension offered where one expires) or the
 * groups the caller reads and may apply to ("available"). The route's data `which` picks the list; the search text is
 * the query parameter `q`, and the server searches by it. Numbered pages come from the cursor. "Request extension" and
 * "Apply" open a reason row under the group, one at a time; a group with an open request shows it and offers to withdraw.
 *
 * Routes: `groups` with data `{ which: 'mine' }`, and `groups/available` with data `{ which: 'available' }`.
 */
@Component({
  selector: 'idp-groups',
  imports: [Icon, Notice, Pager, RouterLink, RouterLinkActive],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <h1 class="kit-page-title">{{ t('profile.nav.groups') }}</h1>
    <section class="kit-card">
      <div class="kit-card-head">
        <div class="kit-bar-start">
          <nav class="kit-seg" [attr.aria-label]="t('profile.nav.groups')">
            <a routerLink="/groups" [routerLinkActiveOptions]="{ exact: true }" routerLinkActive="is-active" ariaCurrentWhenActive="page">{{ t('profile.groups.mine') }}</a>
            <a routerLink="/groups/available" routerLinkActive="is-active" ariaCurrentWhenActive="page">{{ t('profile.groups.available') }}</a>
          </nav>
        </div>
      </div>
      <div class="kit-toolbar">
        <div class="kit-bar-start">
          <div class="kit-search kit-search-field">
            <kit-icon name="search" />
            <input type="search" maxlength="100" autocomplete="off" [attr.aria-label]="t('profile.groups.search')"
              [placeholder]="t('profile.groups.search_placeholder')" [value]="text()" (input)="type($event)" />
            @if (text()) {
              <button type="button" class="kit-clear" [attr.aria-label]="t('profile.groups.clear')" [title]="t('profile.groups.clear')" (click)="clear()"><kit-icon name="x" /></button>
            }
          </div>
        </div>
        <div class="kit-bar-end"><kit-pager [paging]="paging" /></div>
      </div>

      <div class="kit-card-body">
        @if (listError()) { <kit-notice tone="bad"><span class="kit-visually-hidden">{{ t('profile.groups.error_label') }}</span>{{ listError() }}</kit-notice> }
        <ul class="kit-rows">
          @for (g of paging.items(); track g.id) {
            <li class="kit-row group-row">
              <div class="group-main">
                <div class="group-name">
                  <span>{{ g.name }}</span>
                  @if (expires(g); as x) { <span class="kit-pill warn"><kit-icon name="clock" /> {{ t('profile.groups.expires', { date: x }) }}</span> }
                  @if (g.request; as r) { <span class="kit-pill info">{{ t(r.kind === 'extend' ? 'profile.groups.extension_requested' : 'profile.groups.requested') }}</span> }
                </div>
                @if (g.path.length) {
                  <div class="kit-note">
                    @for (f of g.path; track f.id; let last = $last) {
                      <span>{{ folderName(f.name) }}</span>@if (!last) { <span aria-hidden="true"> › </span> }
                    }
                  </div>
                }
                <div class="kit-note">{{ g.description || t('profile.groups.no_description') }}</div>
              </div>
              <span class="kit-row-actions">
                @if (g.request) {
                  <button type="button" class="kit-btn icon danger" [attr.aria-label]="t(g.request.kind === 'extend' ? 'profile.groups.withdraw_extension' : 'profile.groups.withdraw')"
                    [title]="t(g.request.kind === 'extend' ? 'profile.groups.withdraw_extension' : 'profile.groups.withdraw')" [disabled]="busy()" (click)="withdrawRequest(g)"><kit-icon name="x" /></button>
                } @else if (which === 'available') {
                  <button type="button" class="kit-btn icon" [attr.aria-label]="t('profile.groups.apply')" [title]="t('profile.groups.apply')" [attr.data-ask]="g.id"
                    [attr.aria-expanded]="asking() === g.id" [disabled]="busy()" (click)="open(g)"><kit-icon name="plus" /></button>
                } @else if (expires(g)) {
                  <button type="button" class="kit-btn icon" [attr.aria-label]="t('profile.groups.request_extension')" [title]="t('profile.groups.request_extension')" [attr.data-ask]="g.id"
                    [attr.aria-expanded]="asking() === g.id" [disabled]="busy()" (click)="open(g)"><kit-icon name="refresh" /></button>
                }
              </span>
            </li>
            @if (asking() === g.id) {
              <li class="kit-row ask-row">
                <form (submit)="send($event)" (keydown.escape)="cancel()"
                  [attr.aria-label]="which === 'available' ? t('profile.groups.apply_to', { name: g.name }) : t('profile.groups.extend_of', { name: g.name })">
                  <div class="kit-form-row split">
                    <label class="kit-label" [attr.for]="'reason-' + g.id">{{ t('profile.groups.reason') }}</label>
                    <input class="reason-input" [id]="'reason-' + g.id" maxlength="200" autocomplete="off" [value]="reason()" (input)="reason.set($any($event.target).value)" />
                    @if (rowError()?.id === g.id) { <p class="kit-field-error" role="alert">{{ rowError()!.message }}</p> }
                  </div>
                  <div class="ask-actions">
                    <button type="submit" class="kit-btn primary" [disabled]="busy()">{{ t('profile.common.send') }}</button>
                    <button type="button" class="kit-btn ghost" (click)="cancel()">{{ t('profile.common.cancel') }}</button>
                  </div>
                </form>
              </li>
            } @else if (rowError()?.id === g.id) {
              <li class="kit-row"><p class="kit-field-error" role="alert">{{ rowError()!.message }}</p></li>
            }
          }
        </ul>

        @if (!paging.items().length && paging.loading()) { <p class="kit-empty">{{ t('profile.common.loading') }}</p> }
        @if (!paging.items().length && !paging.loading() && !paging.error()) {
          <div class="kit-empty">
            <span class="kit-big-ico kit-plain" aria-hidden="true"><kit-icon name="users" /></span>
            @if (q()) {
              <p>{{ t('profile.groups.no_match', { q: q() }) }}</p>
              <button type="button" class="kit-btn" (click)="clear()">{{ t('profile.groups.clear') }}</button>
            } @else {
              <p>{{ t(which === 'mine' ? 'profile.groups.none_mine' : 'profile.groups.none_available') }}</p>
            }
          </div>
        }
      </div>
      @if (paging.items().length && paging.total() !== null) {
        <div class="kit-list-foot"><span>{{ t('profile.groups.total', { n: paging.total()! }) }}</span></div>
      }
    </section>
  `,
  styles: `
    .group-row { align-items: flex-start; }
    .group-main { flex: 1 1 0; min-width: 0; display: grid; gap: var(--space-1); }
    .group-name { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); font-weight: 600; }
    .ask-row { display: block; }
    .ask-row form { display: grid; gap: var(--space-3); }
    .ask-actions { display: flex; justify-content: flex-end; gap: var(--space-2); }
  `,
})
export class Groups {
  private readonly api = inject(GroupsApi);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly injector = inject(Injector);

  protected readonly t = t;

  /** From the route's data: 'mine' or 'available'. */
  protected readonly which = this.route.snapshot.data['which'] as 'mine' | 'available';

  /** From the query parameter `q`, the search. */
  private readonly q = toSignal(this.route.queryParamMap.pipe(map((m) => (m.get('q') ?? '').trim())), {
    initialValue: (this.route.snapshot.queryParamMap.get('q') ?? '').trim(),
  });

  protected readonly paging = new Paging<Entry>(GROUPS_PAGE);
  /** The search field's text, as typed; follows the query parameter when it changes. */
  protected readonly text = linkedSignal(() => this.q());
  protected readonly busy = signal(false);
  /** The group whose reason row is open. */
  protected readonly asking = signal<string | null>(null);
  protected readonly reason = signal('');
  protected readonly rowError = signal<{ id: string; message: string } | null>(null);
  private readonly kind: GroupRequest['kind'] = this.which === 'mine' ? 'extend' : 'join';
  private readonly searchDebounce = debounced((q: string | null) => this.setQ(q));

  /** The list's read error as a line to show. */
  protected readonly listError = computed(() => {
    const e = this.paging.error();
    return e ? apiError(e).message : null;
  });

  constructor() {
    effect(() => {
      const q = this.q();
      untracked(() => {
        this.asking.set(null);
        this.rowError.set(null);
        void this.paging.load((after, limit) =>
          this.which === 'mine' ? this.api.groups(q, after, limit) : this.api.availableGroups(q, after, limit),
        );
      });
    });
  }

  protected expires(g: Entry): string | null {
    return 'expires_at' in g ? g.expires_at : null;
  }

  /** The root folder's name is "/": the lists call it Directory. */
  protected folderName(name: string): string {
    return name === '/' ? t('profile.groups.directory') : name;
  }

  protected type(e: Event): void {
    const v = (e.target as HTMLInputElement).value;
    this.text.set(v);
    this.searchDebounce.call(v.trim() || null);
  }

  protected clear(): void {
    this.text.set('');
    this.setQ(null);
  }

  private setQ(q: string | null): void {
    void this.router.navigate([], { relativeTo: this.route, queryParams: { q }, queryParamsHandling: 'merge', replaceUrl: true });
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
      const request = await this.api.requestGroup(id, this.kind, this.reason().trim());
      this.asking.set(null);
      this.setRequest(id, request);
    } catch (err) {
      this.rowError.set({ id, message: apiError(err).message });
    } finally {
      this.busy.set(false);
    }
  }

  protected async withdrawRequest(g: Entry): Promise<void> {
    this.busy.set(true);
    this.rowError.set(null);
    try {
      await this.api.withdrawRequest(g.id);
      this.setRequest(g.id, null);
    } catch (err) {
      this.rowError.set({ id: g.id, message: apiError(err).message });
    } finally {
      this.busy.set(false);
    }
  }

  /** Shows the group's request state in place. */
  private setRequest(id: string, request: GroupRequest | null): void {
    this.paging.items.update((list) => list.map((g) => (g.id === id ? { ...g, request } : g)));
  }
}
