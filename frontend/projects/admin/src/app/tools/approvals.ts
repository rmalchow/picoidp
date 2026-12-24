import { autoClearNotice, noticeTone } from '../notices';
import { ChangeDetectionStrategy, Component, ElementRef, Injector, OnInit, afterNextRender, inject, signal } from '@angular/core';
import { Confirm, Icon, Notice, Pager, PageHead, Paging, StateView } from '@pico/pico-uikit';
import { day, displayName, failure, fromDay, localTime } from './rules';
import { ApprovalsBadge } from './approvals-badge';
import { type ListObj, type MembershipRequest, ToolsApi } from './tools-api';
import { t } from '../i18n/messages';

/** The Approve… row of a request: the expiry as a date input's value, and a join's note. */
interface Form {
  id: string;
  expires: string;
  note: string;
}

/**
 * Approvals: the sign-ups the caller may approve (when the caller holds write on some user), and the membership
 * requests the caller may decide. Approve… opens an edit row below the request (expiry, and a note for a join);
 * Decline is confirmed inline. Every decision says so in the page's notice and reloads its list and the count.
 */
@Component({
  selector: 'idp-approvals',
  imports: [Confirm, Icon, Notice, Pager, PageHead, StateView],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kit-page-head>
      <div class="kit-page-heading"><span class="kit-big-ico kit-plain" aria-hidden="true"><kit-icon name="inbox" /></span><h1>{{ t('admin.nav.approvals') }}</h1></div>
      <p class="kit-page-sub">{{ t('admin.approvals.sub_decisions') }}</p>
      <div class="kit-ph-notice">
        @if (notice(); as n) {
          <kit-notice [tone]="n.tone" [dismissible]="true" [dismissLabel]="t('admin.common.dismiss')" (dismiss)="notice.set(null)">{{ n.text }}</kit-notice>
        }
      </div>
    </kit-page-head>

    <div class="kit-stack">
      @if (approvesSignups() || signups.items().length) {
        <section class="kit-card" [attr.aria-busy]="signups.loading() || null">
          <div class="kit-card-head">
            <div class="kit-bar-start"><h2>{{ t('admin.approvals.signups_waiting') }}</h2></div>
            <div class="kit-bar-end"><kit-pager [paging]="signups" /></div>
          </div>
          <div class="kit-card-body">
            @if (signups.error(); as e) { <kit-state kind="error" [retryLabel]="t('admin.common.try_again')" (retry)="signups.reload()">{{ text(e) }}</kit-state> }
            <ul class="kit-rows">
              @for (u of signups.items(); track u.id) {
                <li class="kit-row">
                  <div class="who">
                    <span class="kit-chip kit-k-user">
                      <span class="kit-chip-ico" aria-hidden="true"><kit-icon name="user" /></span>
                      <span class="kit-chip-body"><span class="kit-chip-name">{{ name(u) }}</span>@if (u.email) { <span class="kit-chip-path">{{ u.email }}</span> }</span>
                    </span>
                    <span class="when">{{ signedUp(u) }}</span>
                  </div>
                  <span class="kit-row-actions">
                    <button type="button" class="kit-btn icon" [attr.aria-label]="t('admin.approvals.approve')" [title]="t('admin.approvals.approve')" [disabled]="busy()" (click)="approveUser(u)"><kit-icon name="check" /></button>
                    @if (can(u, 'delete')) {
                      <kit-confirm [iconOnly]="true" icon="x" [label]="t('admin.approvals.reject')" [question]="question(u)" [cancelLabel]="t('admin.common.cancel')" [confirmLabel]="t('admin.approvals.reject')" [busy]="busy()" (confirmed)="reject(u)" />
                    }
                  </span>
                </li>
              }
            </ul>
            @if (!signups.items().length && !signups.loading() && !signups.error()) {
              <div class="kit-empty"><p>{{ t('admin.approvals.nobody_waits') }}</p></div>
            }
            @if (signups.items().length) {
              <div class="kit-list-foot"><span>{{ rangeOf(signups.from(), signups.to()) }}@if (signups.total() !== null) { · {{ t('admin.approvals.in_all', { n: signups.total()! }) }} }</span></div>
            }
          </div>
        </section>
      }

      <section class="kit-card" [attr.aria-busy]="requests.loading() || null">
        <div class="kit-card-head">
          <div class="kit-bar-start"><h2>{{ t('admin.approvals.membership_requests') }}</h2></div>
          <div class="kit-bar-end"><kit-pager [paging]="requests" /></div>
        </div>
        <div class="kit-card-body">
          @if (requests.error(); as e) { <kit-state kind="error" [retryLabel]="t('admin.common.try_again')" (retry)="requests.reload()">{{ text(e) }}</kit-state> }
          @if (requestNote(); as n) { <div class="kit-card-pad"><kit-notice tone="info">{{ n }}</kit-notice></div> }
          <ul class="kit-rows">
            @for (r of requests.items(); track r.id) {
              <li class="kit-row request-row">
                <div class="request">
                  <div class="who">
                    <span class="kit-chip kit-k-user"><span class="kit-chip-ico" aria-hidden="true"><kit-icon name="user" /></span><span class="kit-chip-body"><span class="kit-chip-name">{{ name(r.user) }}</span></span></span>
                    <span class="verb">{{ r.kind === 'join' ? t('admin.approvals.asks_join') : t('admin.approvals.asks_extend') }}</span>
                    <span class="kit-chip kit-k-group"><span class="kit-chip-ico" aria-hidden="true"><kit-icon name="users" /></span><span class="kit-chip-body"><span class="kit-chip-name">{{ name(r.group) }}</span></span></span>
                    @if (r.kind === 'extend' && r.expires_at) { <span class="verb">{{ t('admin.approvals.ends_date', { date: day(r.expires_at) }) }}</span> }
                  </div>
                  <span class="when" [title]="r.created_at">{{ time(r.created_at) }}</span>
                  @if (r.reason) { <p class="reason">“{{ r.reason }}”</p> }
                </div>
                <span class="kit-row-actions">
                  <button type="button" class="kit-btn icon" [attr.aria-label]="t('admin.approvals.approve_with_options')" [title]="t('admin.approvals.approve_with_options')" [disabled]="busy()"
                    [attr.data-approve]="r.id" [attr.aria-expanded]="form()?.id === r.id" (click)="open(r)"><kit-icon name="check" /></button>
                  <kit-confirm [iconOnly]="true" icon="x" [label]="t('admin.approvals.decline')" [question]="t('admin.approvals.decline_q', { label: label(r) })" [cancelLabel]="t('admin.common.cancel')"
                    [confirmLabel]="t('admin.approvals.decline')" [busy]="busy()" (confirmed)="decline(r)" />
                </span>
              </li>
              @if (form()?.id === r.id) {
                <li class="edit-row" (keydown.escape)="cancel()">
                  <div class="kit-inline-form" role="group" [attr.aria-label]="t('admin.approvals.approve_of', { label: label(r) })">
                    <div class="kit-form-row split">
                      <label class="kit-label" [attr.for]="id + '-exp'">{{ t('admin.rel.expires_optional') }}</label>
                      <input [id]="id + '-exp'" type="date" [value]="form()!.expires" (input)="patch({ expires: value($event) })" />
                    </div>
                    @if (r.kind === 'join') {
                      <div class="kit-form-row split">
                        <label class="kit-label" [attr.for]="id + '-note'">{{ t('admin.rel.note_optional') }}</label>
                        <input [id]="id + '-note'" [value]="form()!.note" (input)="patch({ note: value($event) })" />
                      </div>
                    }
                    <div class="kit-form-foot">
                      @if (rowError()?.id === r.id) { <p class="kit-field-error">{{ rowError()!.message }}</p> }
                      <button type="button" class="kit-btn ghost" (click)="cancel()">{{ t('admin.common.cancel') }}</button>
                      <button type="button" class="kit-btn primary" [disabled]="busy()" (click)="approve(r)"><kit-icon name="check" /> {{ t('admin.approvals.approve') }}</button>
                    </div>
                  </div>
                </li>
              } @else if (rowError()?.id === r.id) {
                <li class="kit-row-error kit-field-error">{{ rowError()!.message }}</li>
              }
            }
          </ul>
          @if (!requests.items().length && !requests.loading() && !requests.error()) {
            <div class="kit-empty"><p>{{ t('admin.approvals.no_membership_request') }}</p></div>
          }
          @if (requests.items().length) {
            <div class="kit-list-foot"><span>{{ rangeOf(requests.from(), requests.to()) }}@if (requests.total() !== null) { · {{ t('admin.approvals.in_all', { n: requests.total()! }) }} }</span></div>
          }
        </div>
      </section>
    </div>
  `,
  styles: `
    .request { flex: 1; min-width: 0; display: grid; grid-template-columns: minmax(0, 1fr) auto; align-items: center; gap: var(--space-1) var(--space-4); }
    .who { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-1) var(--space-2); min-width: 0; }
    .verb, .when { color: var(--color-text-muted); font-size: var(--font-size-s); }
    .when { white-space: nowrap; }
    .reason { grid-column: 1 / -1; margin: 0; color: var(--color-text-muted); font-size: var(--font-size-s); font-style: italic; white-space: pre-wrap; overflow-wrap: anywhere; }
    .request-row, .kit-row:has(.who) { align-items: flex-start; }
    /* Sign-ups: the name takes the free width, the sign-up date and the buttons sit at the right. */
    .kit-row > .who { flex: 1; min-width: 0; }
    .kit-row > .who > .when { margin-inline-start: auto; }
    .kit-row > .kit-row-actions { margin-inline-start: var(--space-3); }
    .edit-row { padding: var(--space-3) var(--space-5); border-top: 1px solid var(--color-border); }
    @media (max-width: 48rem) { .request { grid-template-columns: minmax(0, 1fr); } }
  `,
})
export class Approvals implements OnInit {
  private static seq = 0;
  private readonly api = inject(ToolsApi);
  private readonly badge = inject(ApprovalsBadge);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly injector = inject(Injector);
  protected readonly t = t;
  protected readonly id = `appr-${++Approvals.seq}`;
  protected readonly signups = new Paging<ListObj>();
  protected readonly requests = new Paging<MembershipRequest>();
  /** Whether the caller holds write on some user: only then is the sign-ups card shown. */
  protected readonly approvesSignups = signal(false);
  protected readonly busy = signal(false);
  protected readonly form = signal<Form | null>(null);
  protected readonly rowError = signal<{ id: string; message: string } | null>(null);
  /** A request decided meanwhile, said above the reloaded list. */
  protected readonly requestNote = signal<string | null>(null);
  protected readonly notice = signal<{ tone: 'ok' | 'bad' | 'info'; text: string } | null>(null);
  private readonly autoClear = autoClearNotice(this.notice, noticeTone);
  protected readonly day = day;
  protected readonly time = localTime;
  protected readonly name = (o: Partial<ListObj> & { id?: string | null }) => displayName(o);

  ngOnInit(): void {
    void this.signups.load((after, limit) => this.api.search('', { kinds: ['user'], awaiting: true, permission: 'write', after, limit }));
    void this.requests.load((after, limit) => this.api.requests({ after, limit }));
    this.api.search('', { kinds: ['user'], permission: 'write', inactive: true, limit: 0 }).then(
      (p) => this.approvesSignups.set(!!p.total),
      () => undefined,
    );
  }

  protected text(e: unknown): string {
    return typeof e === 'string' ? e : failure(e).message;
  }

  /** The count of a page's rows, "from–to": digits and a dash only, no words to translate. */
  protected rangeOf(from: number, to: number): string {
    return `${from}–${to}`;
  }

  protected can(o: { permissions?: string[] }, p: string): boolean {
    return !!o.permissions?.includes(p);
  }

  protected label(r: MembershipRequest): string {
    return t('admin.approvals.request_for_group', { user: displayName(r.user), group: displayName(r.group) });
  }

  protected signedUp(u: ListObj): string {
    return t('admin.approvals.signed_up_date', { date: day(u.created_at) });
  }

  protected question(u: ListObj): string {
    return t('admin.approvals.reject_signup_q', { name: displayName(u) });
  }

  protected value(e: Event): string {
    return (e.target as HTMLInputElement).value;
  }

  protected patch(p: Partial<Form>): void {
    this.form.update((f) => (f ? { ...f, ...p } : f));
  }

  /** Approve… opens the row below r, with the expiry focused (an extension's suggested day); again, closes it. */
  protected open(r: MembershipRequest): void {
    if (this.form()?.id === r.id) {
      this.cancel();
      return;
    }
    this.notice.set(null);
    this.rowError.set(null);
    this.form.set({ id: r.id, expires: r.kind === 'extend' ? day(r.suggested_expires_at) : '', note: '' });
    afterNextRender(() => this.host.querySelector<HTMLElement>(`#${this.id}-exp`)?.focus(), { injector: this.injector });
  }

  /** Cancel or Escape: closes the row and gives the focus back to its Approve… button. */
  protected cancel(): void {
    const id = this.form()?.id;
    this.form.set(null);
    if (id) afterNextRender(() => this.host.querySelector<HTMLElement>(`button[data-approve="${id}"]`)?.focus(), { injector: this.injector });
  }

  protected async approve(r: MembershipRequest): Promise<void> {
    const f = this.form();
    if (f?.id !== r.id) return;
    const expires = fromDay(f.expires);
    await this.decide(
      r,
      () => this.api.approveRequest(r.id, expires, r.kind === 'join' ? f.note : undefined),
      () => {
        this.form.set(null);
        return t('admin.approvals.user_in_group', { user: displayName(r.user), group: displayName(r.group) });
      },
    );
  }

  protected async decline(r: MembershipRequest): Promise<void> {
    await this.decide(
      r,
      () => this.api.declineRequest(r.id),
      () => {
        if (this.form()?.id === r.id) this.form.set(null);
        return t('admin.approvals.declined_label', { label: this.label(r) });
      },
    );
  }

  /** Runs a decision on r: its notice, or a 404 (decided meanwhile) said above the list, or the error beside the row; then reloads. */
  private async decide(r: MembershipRequest, fn: () => Promise<void>, done: () => string): Promise<void> {
    this.rowError.set(null);
    this.requestNote.set(null);
    this.busy.set(true);
    try {
      await fn();
      this.notice.set({ tone: 'ok', text: done() });
    } catch (err) {
      if (failure(err).status === 404) {
        if (this.form()?.id === r.id) this.form.set(null);
        this.requestNote.set(t('admin.approvals.label_decided_meanwhile', { label: this.label(r) }));
      } else {
        this.rowError.set({ id: r.id, message: failure(err).message });
      }
    } finally {
      this.busy.set(false);
      void this.requests.reload();
      void this.badge.refresh();
    }
  }

  /** Approves a user awaiting approval; approved meanwhile (409) is said so. */
  protected async approveUser(u: ListObj): Promise<void> {
    const name = displayName(u);
    this.busy.set(true);
    try {
      const approved = await this.api.approveUser(u.id);
      this.notice.set({
        tone: 'ok',
        text: approved.active ? t('admin.approvals.name_approved_mailed', { name }) : t('admin.approvals.name_approved', { name }),
      });
    } catch (err) {
      if (failure(err).status !== 409) this.notice.set({ tone: 'bad', text: failure(err).message });
      else this.notice.set({ tone: 'info', text: t('admin.approvals.name_decided_meanwhile', { name }) });
    } finally {
      this.busy.set(false);
      void this.signups.reload();
      void this.badge.refresh();
    }
  }

  /** Rejects a sign-up: deletes the user. */
  protected async reject(u: ListObj): Promise<void> {
    const name = displayName(u);
    this.busy.set(true);
    try {
      await this.api.remove(u.id);
      this.notice.set({ tone: 'ok', text: t('admin.approvals.name_rejected_deleted', { name }) });
    } catch (err) {
      this.notice.set({ tone: 'bad', text: failure(err).message });
    } finally {
      this.busy.set(false);
      void this.signups.reload();
      void this.badge.refresh();
    }
  }
}
