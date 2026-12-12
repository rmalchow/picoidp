import { DatePipe, NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, DestroyRef, ElementRef, Injector, afterNextRender, inject, signal } from '@angular/core';
import { Icon, apiError } from '@idp/kit';
import { type AvailableGroup, type GroupRequest, MeApi, type MyGroup } from './me-api';

/** Available groups load this many at a time. */
export const GROUPS_PAGE = 25;

/** The search reloads this long after the last keystroke, in ms. */
const TYPE_DELAY = 300;

/**
 * Groups: the user's current memberships ("Your groups", each with its expiry, an extension offered where
 * one expires) and the groups the user reads and may apply to ("Available groups", searched by the server,
 * 25 at a time, "Show more" appending). "Request extension" and "Apply" open a row below the group for an
 * optional reason, one at a time; a group with an open request shows it and offers to withdraw it.
 */
@Component({
  selector: 'idp-groups',
  imports: [DatePipe, Icon, NgTemplateOutlet],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <ng-template #entry let-g let-kind="kind">
      <li>
        <div class="what">
          <strong>{{ g.name }}</strong>
          @if (g.description) { <div class="muted small">{{ g.description }}</div> }
        </div>
        @if (g.expires_at) { <span class="muted small until">until {{ g.expires_at | date: 'yyyy-MM-dd' }}</span> }
        <span class="acts">
          @if (g.request; as r) {
            <span class="tag">{{ r.kind === 'extend' ? 'Extension requested' : 'Requested' }}</span>
            <button type="button" [disabled]="busy()" (click)="withdraw(g)"><idp-icon name="x" /> Withdraw</button>
          } @else if (kind === 'join' || g.expires_at) {
            <button type="button" [attr.data-ask]="g.id" [attr.aria-expanded]="asking()?.id === g.id" [disabled]="busy()" (click)="open(g, kind)">
              @if (kind === 'join') { <idp-icon name="plus" /> Apply } @else { <idp-icon name="refresh" /> Request extension }
            </button>
          }
        </span>
      </li>
      @if (asking()?.id === g.id) {
        <li class="ask">
          <form (submit)="send($event)" (keydown.escape)="cancel()" [attr.aria-label]="(kind === 'join' ? 'Apply to ' : 'Request extension of ') + g.name">
            <div class="reason">
              <label [for]="'reason-' + g.id">Reason (optional)</label>
              <input class="reason-input" [id]="'reason-' + g.id" maxlength="200" autocomplete="off" [value]="reason()" (input)="reason.set($any($event.target).value)" />
            </div>
            <div class="kit-form-actions">
              <button type="submit" class="primary" [disabled]="busy()"><idp-icon name="check" /> Send</button>
              <button type="button" class="ghost" (click)="cancel()">Cancel</button>
            </div>
            @if (rowError()?.id === g.id) { <p class="kit-field-error" role="alert">{{ rowError()!.message }}</p> }
          </form>
        </li>
      } @else if (rowError()?.id === g.id) {
        <li class="row-error"><p class="kit-field-error" role="alert">{{ rowError()!.message }}</p></li>
      }
    </ng-template>

    <section class="kit-section">
      <div class="kit-section-head"><h2>Your groups</h2></div>
      @if (mineError(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
      @if (mine(); as list) {
        @if (list.length) {
          <ul class="groups mine">
            @for (g of list; track g.id) { <ng-container *ngTemplateOutlet="entry; context: { $implicit: g, kind: 'extend' }" /> }
          </ul>
        } @else {
          <p class="muted">You are not a member of any group.</p>
        }
      }
    </section>

    <section class="kit-section">
      <div class="kit-section-head">
        <h2>Available groups</h2>
        <div class="kit-search search">
          <idp-icon name="search" />
          <input type="search" maxlength="100" autocomplete="off" aria-label="Search groups" placeholder="Search groups" [value]="q()" (input)="type($event)" />
        </div>
      </div>
      @if (availableError(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
      @if (available(); as list) {
        @if (list.length) {
          <ul class="groups available">
            @for (g of list; track g.id) { <ng-container *ngTemplateOutlet="entry; context: { $implicit: g, kind: 'join' }" /> }
          </ul>
          @if (next()) {
            <div class="more"><button type="button" [disabled]="loading()" (click)="more()">Show more</button></div>
          }
        } @else if (!loading()) {
          <p class="muted">{{ q().trim() ? 'No group matches.' : 'No groups are available to you.' }}</p>
        }
      }
    </section>
  `,
  styles: `
    .groups { list-style: none; margin: 0; padding: 0; }
    .groups > li:not(.row-error) {
      display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2) var(--space-3);
      padding: var(--space-3) 0; border-bottom: 1px solid var(--color-border);
    }
    .groups > li:last-child { border-bottom: 0; }
    .what { flex: 1 1 12rem; min-width: 0; overflow-wrap: anywhere; }
    .until { white-space: nowrap; }
    .acts { display: inline-flex; align-items: center; gap: var(--space-2); }
    .ask form { display: flex; flex-wrap: wrap; align-items: flex-end; gap: var(--space-3); width: 100%; }
    .reason { flex: 1 1 16rem; min-width: 0; }
    .ask .kit-field-error, .row-error .kit-field-error { flex: 1 1 100%; margin: 0; }
    .row-error { padding: 0 0 var(--space-3); }
    .search { flex: 0 1 16rem; min-width: 10rem; }
    .search input { height: 2.25rem; }
    .more { display: flex; justify-content: center; padding-top: var(--space-3); }
    .small { font-size: var(--font-size-s); }
    .tag {
      padding: 0 var(--space-2); font-size: var(--font-size-xs); white-space: nowrap;
      color: var(--color-primary-text); background: var(--color-primary-subtle); border-radius: var(--radius-s);
    }
  `,
})
export class Groups {
  private readonly me = inject(MeApi);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly injector = inject(Injector);
  protected readonly mine = signal<MyGroup[] | null>(null);
  protected readonly mineError = signal<string | null>(null);
  protected readonly available = signal<AvailableGroup[] | null>(null);
  protected readonly availableError = signal<string | null>(null);
  /** The cursor of the next page of available groups; null at the end. */
  protected readonly next = signal<string | null>(null);
  protected readonly loading = signal(false);
  protected readonly q = signal('');
  protected readonly busy = signal(false);
  /** The group whose reason row is open, and what is asked. */
  protected readonly asking = signal<{ id: string; kind: GroupRequest['kind'] } | null>(null);
  protected readonly reason = signal('');
  protected readonly rowError = signal<{ id: string; message: string } | null>(null);
  private seq = 0;
  private timer: ReturnType<typeof setTimeout> | undefined;

  constructor() {
    inject(DestroyRef).onDestroy(() => clearTimeout(this.timer));
    this.me.groups().then(
      (list) => this.mine.set(list),
      (err) => this.mineError.set(apiError(err).message),
    );
    void this.load(false);
  }

  protected type(e: Event): void {
    this.q.set((e.target as HTMLInputElement).value);
    clearTimeout(this.timer);
    this.timer = setTimeout(() => void this.load(false), TYPE_DELAY);
  }

  protected more(): Promise<void> {
    return this.load(true);
  }

  /** Loads the first page of available groups (an answer to an earlier search is dropped), or appends the next. */
  private async load(append: boolean): Promise<void> {
    const seq = ++this.seq;
    const after = append ? this.next() : null;
    this.loading.set(true);
    try {
      const page = await this.me.availableGroups(this.q().trim(), after, GROUPS_PAGE);
      if (seq !== this.seq) return;
      this.available.set(append ? [...(this.available() ?? []), ...page.items] : page.items);
      this.next.set(page.next);
      this.availableError.set(null);
    } catch (err) {
      if (seq === this.seq) this.availableError.set(apiError(err).message);
    } finally {
      if (seq === this.seq) this.loading.set(false);
    }
  }

  /** Opens the reason row below g, closing any other, and focuses its field. */
  protected open(g: { id: string }, kind: GroupRequest['kind']): void {
    if (this.asking()?.id === g.id) {
      this.cancel();
      return;
    }
    this.asking.set({ id: g.id, kind });
    this.reason.set('');
    this.rowError.set(null);
    afterNextRender(() => this.host.querySelector<HTMLElement>('.reason-input')?.focus(), { injector: this.injector });
  }

  /** Cancel or Escape: closes the row and gives the focus back to the button that opened it. */
  protected cancel(): void {
    const id = this.asking()?.id;
    this.asking.set(null);
    this.rowError.set(null);
    if (id) afterNextRender(() => this.host.querySelector<HTMLElement>(`button[data-ask="${id}"]`)?.focus(), { injector: this.injector });
  }

  protected async send(e: Event): Promise<void> {
    e.preventDefault();
    const a = this.asking();
    if (!a) return;
    this.busy.set(true);
    this.rowError.set(null);
    try {
      const request = await this.me.requestGroup(a.id, a.kind, this.reason().trim());
      this.asking.set(null);
      this.setRequest(a.id, request);
    } catch (err) {
      this.rowError.set({ id: a.id, message: apiError(err).message });
    } finally {
      this.busy.set(false);
    }
  }

  protected async withdraw(g: { id: string }): Promise<void> {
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

  /** Shows the group's request state in place, in whichever list holds it. */
  private setRequest(id: string, request: GroupRequest | null): void {
    this.mine.update((l) => l && l.map((g) => (g.id === id ? { ...g, request } : g)));
    this.available.update((l) => l && l.map((g) => (g.id === id ? { ...g, request } : g)));
  }
}
