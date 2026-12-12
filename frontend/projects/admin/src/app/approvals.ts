import { ChangeDetectionStrategy, Component, ElementRef, Injector, afterNextRender, inject, signal } from '@angular/core';
import { Icon, Pager, Paging, apiError } from '@idp/kit';
import { AdminApi, type ListObj, type MembershipRequest } from './admin-api';
import { Chip } from './chip';
import { Confirm } from './confirm';
import { Action, Notices } from './notices';
import { T, t } from './i18n';
import { PageHead } from './page-head';
import { can, day, displayName, fromDateInput, localTime } from './rules';

/** The Approve… row of a group request: the expiry as a date input's value, and a join's note. */
interface Form {
  id: string;
  expires: string;
  note: string;
}

/**
 * /admin/approvals (membership-requests design Decision 9): the users awaiting approval the caller holds
 * `write` on (Approve, and Reject where the caller holds `delete`), shown only to whoever may approve
 * sign-ups, and the membership requests the caller may decide (Approve… in an edit row below the request,
 * as Renew; Decline confirmed inline). Every decision is confirmed by a notice and reloads its list and
 * the numbers waiting (AdminApi.pending).
 */
@Component({
  selector: 'idp-approvals',
  imports: [Chip, Confirm, Icon, PageHead, Pager, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <idp-page-head>
      <div class="page-title"><span class="big-ico plain" aria-hidden="true"><idp-icon name="inbox" /></span><h1>{{ 'approvals.title' | t }}</h1></div>
      <p class="page-sub">{{ 'approvals.sub' | t }}</p>
    </idp-page-head>
    <div class="kit-stack">
      @if (approvesSignups() || signups.items().length) {
        <section class="card flush signups">
          <div class="kit-section-head"><h2>{{ 'approvals.signups' | t }}</h2>@if (signups.items().length) { <idp-pager [paging]="signups" /> }</div>
          @if (signups.error() ?? signupAction.error(); as e) { <p class="kit-msg bad card-pad" role="alert">{{ e }}</p> }
          <ul class="rows">
            @for (u of signups.items(); track u.id) {
              <li class="row">
                <idp-chip [obj]="u" />
                <span class="row-meta when">{{ 'approvals.signed_up' | t: { date: day(u.created_at) } }}</span>
                <span class="row-actions">
                  <button type="button" class="icon-btn go" [attr.aria-label]="'approvals.approve' | t" [title]="'approvals.approve' | t" [disabled]="busy()" (click)="approveUser(u)"><idp-icon name="check" /></button>
                  @if (can(u, 'delete')) {
                    <idp-confirm [label]="'approvals.reject' | t" [confirmLabel]="'approvals.reject' | t" icon="x" [iconOnly]="true" [busy]="busy()" [question]="'approvals.reject_q' | t: { name: name(u) }" (confirmed)="reject(u)" />
                  }
                </span>
              </li>
            }
          </ul>
          @if (!signups.items().length && signups.loading()) { <p class="loading">{{ 'common.loading' | t }}</p> }
          @if (!signups.items().length && !signups.loading() && !signups.error()) {
            <div class="empty small"><p>{{ 'approvals.no_signups' | t }}</p></div>
          }
          @if (signups.items().length) {
            <div class="list-foot"><span>{{ 'common.range' | t: { from: signups.from(), to: signups.to(), total: signups.total() ?? '' } }}</span></div>
          }
        </section>
      }
      <section class="card flush requests">
        <div class="kit-section-head"><h2>{{ 'approvals.requests' | t }}</h2>@if (requests.items().length) { <idp-pager [paging]="requests" /> }</div>
        @if (requests.error() ?? requestNote(); as e) { <p class="kit-msg bad card-pad" role="alert">{{ e }}</p> }
        <ul class="rows">
          @for (r of requests.items(); track r.id) {
            <li class="row">
              <div class="request">
                <div class="who">
                  <idp-chip [obj]="r.user" [showPath]="false" [showMarks]="false" />
                  <span class="verb">{{ (r.kind === 'join' ? 'approvals.asks_join' : 'approvals.asks_extend') | t }}</span>
                  <idp-chip [obj]="r.group" [showPath]="false" [showMarks]="false" />
                  @if (r.kind === 'extend' && r.expires_at) { <span class="verb">{{ 'approvals.ends' | t: { date: day(r.expires_at) } }}</span> }
                </div>
                <span class="when" [title]="r.created_at">{{ time(r.created_at) }}</span>
                @if (r.reason) { <p class="reason">“{{ r.reason }}”</p> }
              </div>
              <span class="row-actions">
                <button type="button" class="icon-btn go" [attr.aria-label]="'approvals.approve_more' | t" [title]="'approvals.approve_more' | t" [disabled]="busy()" [attr.data-approve]="r.id" [attr.aria-expanded]="form()?.id === r.id" (click)="open(r)"><idp-icon name="check" /></button>
                <idp-confirm [label]="'approvals.decline' | t" [confirmLabel]="'approvals.decline' | t" icon="x" [iconOnly]="true" [busy]="busy()" [question]="'approvals.decline_q' | t: { label: label(r) }" (confirmed)="decline(r)" />
              </span>
            </li>
            @if (form()?.id === r.id) {
              <li class="renew-edit" (keydown.escape)="cancel()">
                <div class="inline-form" role="group" [attr.aria-label]="'approvals.approve_of' | t: { label: label(r) }">
                  <div class="form-row">
                    <div class="grow"><label [for]="id + '-exp'">{{ 'rel.expires_optional' | t }}</label><input [id]="id + '-exp'" type="date" [value]="form()!.expires" (input)="patch({ expires: value($event) })" /></div>
                    @if (r.kind === 'join') {
                      <div class="grow2"><label [for]="id + '-note'">{{ 'rel.note_optional' | t }}</label><input [id]="id + '-note'" [value]="form()!.note" (input)="patch({ note: value($event) })" /></div>
                    }
                  </div>
                  <div class="form-foot">
                    @if (rowError()?.id === r.id) { <p class="kit-field-error">{{ rowError()!.message }}</p> }
                    <button type="button" class="ghost" (click)="cancel()">{{ 'common.cancel' | t }}</button>
                    <button type="button" class="primary" [disabled]="busy()" (click)="approve(r)"><idp-icon name="check" /> {{ 'approvals.approve' | t }}</button>
                  </div>
                </div>
              </li>
            } @else if (rowError()?.id === r.id) { <li class="row-error kit-field-error">{{ rowError()!.message }}</li> }
          }
        </ul>
        @if (!requests.items().length && requests.loading()) { <p class="loading">{{ 'common.loading' | t }}</p> }
        @if (!requests.items().length && !requests.loading() && !requests.error()) {
          <div class="empty small"><p>{{ 'approvals.no_requests' | t }}</p></div>
        }
        @if (requests.items().length) {
          <div class="list-foot"><span>{{ 'common.range' | t: { from: requests.from(), to: requests.to(), total: requests.total() ?? '' } }}</span></div>
        }
      </section>
    </div>
  `,
  styles: `
    .kit-section-head idp-pager { padding-left: 0; }
    /* A request: who asks what on the left, when on the right, the reason below, under the user's name. */
    .request {
      flex: 1; min-width: 0; display: grid; grid-template-columns: minmax(0, 1fr) auto;
      align-items: center; gap: var(--space-1) var(--space-4);
    }
    .who { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-1) var(--space-2); min-width: 0; }
    .verb { color: var(--color-text-muted); font-size: var(--font-size-s); }
    .row:has(.request) { align-items: flex-start; }
    .row:has(.request) > .row-actions { margin-top: -0.4rem; }
    .when { color: var(--color-text-muted); font-size: var(--font-size-s); white-space: nowrap; }
    .reason {
      grid-column: 1 / -1; margin: 0; padding-left: 2.25rem; color: var(--color-text-muted);
      font-size: var(--font-size-s); font-style: italic; white-space: pre-wrap; overflow-wrap: anywhere;
    }
    .loading { margin: 0; padding: var(--space-3) var(--space-5) var(--space-5); color: var(--color-text-muted); }
    /* Narrow: one column. */
    @media (max-width: 48rem) {
      .row > .request, .row > idp-chip { flex: 1 1 100%; }
      .request { grid-template-columns: minmax(0, 1fr); }
      .request > .when { padding-left: 2.25rem; }
    }
    .grow { flex: 1 1 10rem; } .grow2 { flex: 2 1 12rem; }
    .row:has(+ .renew-edit) .row-actions { opacity: 1; }
    .renew-edit > .inline-form { margin-top: var(--space-1); }
  `,
})
export class Approvals {
  private static seq = 0;
  private readonly api = inject(AdminApi);
  private readonly notices = inject(Notices);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly injector = inject(Injector);
  protected readonly id = `appr-${++Approvals.seq}`;
  protected readonly signups = new Paging<ListObj>();
  protected readonly requests = new Paging<MembershipRequest>();
  /** Whether the caller holds `write` on some user: only then is the Sign-ups card shown. */
  protected readonly approvesSignups = signal(false);
  protected readonly signupAction = new Action();
  private readonly requestAction = new Action();
  protected readonly busy = signal(false);
  /** The request whose Approve… row is open. */
  protected readonly form = signal<Form | null>(null);
  protected readonly rowError = signal<{ id: string; message: string } | null>(null);
  /** A request decided meanwhile, said above the reloaded list. */
  protected readonly requestNote = signal<string | null>(null);
  protected readonly can = can;
  protected readonly day = day;
  protected readonly time = localTime;
  protected readonly name = (o: ListObj) => displayName(o);

  constructor() {
    void this.api.loadPending();
    void this.signups.load((after, limit) => this.api.search('', { kinds: ['user'], awaiting: true, permission: 'write', after, limit }));
    void this.requests.load((after, limit) => this.api.requests({ after, limit }));
    this.api.search('', { kinds: ['user'], permission: 'write', inactive: true, limit: 0 }).then(
      (p) => this.approvesSignups.set(!!p.total),
      () => undefined,
    );
  }

  /** "alice's request for oncall". */
  protected label(r: MembershipRequest): string {
    return t('approvals.request_of', { user: displayName(r.user), group: displayName(r.group) });
  }

  protected value(e: Event): string {
    return (e.target as HTMLInputElement).value;
  }

  protected patch(p: Partial<Form>): void {
    this.form.update((f) => (f ? { ...f, ...p } : f));
  }

  /** Approve…: the row opens below r, closing any other, with the expiry (an extension's suggested day) focused; again, closes it. */
  protected open(r: MembershipRequest): void {
    if (this.form()?.id === r.id) {
      this.cancel();
      return;
    }
    this.notices.clear();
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
    await this.decide(r, () => this.api.approveRequest(r.id, fromDateInput(f.expires), r.kind === 'join' ? f.note : undefined), () => {
      this.form.set(null);
      return t('approvals.approved_in', { user: displayName(r.user), group: displayName(r.group) });
    });
  }

  protected async decline(r: MembershipRequest): Promise<void> {
    await this.decide(r, () => this.api.declineRequest(r.id), () => {
      if (this.form()?.id === r.id) this.form.set(null);
      return t('approvals.declined', { label: this.label(r) });
    });
  }

  /** Runs a decision on r: its notice, or a 404 (decided meanwhile) said above the list, or the error beside the row; then reloads. */
  private async decide(r: MembershipRequest, fn: () => Promise<void>, done: () => string): Promise<void> {
    this.rowError.set(null);
    this.requestNote.set(null);
    this.busy.set(true);
    await this.requestAction.run(
      async () => {
        try {
          await fn();
        } catch (err) {
          if (apiError(err).status !== 404) throw err;
          if (this.form()?.id === r.id) this.form.set(null);
          this.requestNote.set(t('approvals.already', { label: this.label(r) }));
          this.reloadAll(this.requests);
          return;
        }
        this.notices.say(done());
        this.reloadAll(this.requests);
      },
      (message) => this.rowError.set({ id: r.id, message }),
    );
    this.busy.set(false);
  }

  /** Approves a user awaiting approval, as the user page's Approve… does; approved meanwhile: said so. */
  protected async approveUser(u: ListObj): Promise<void> {
    const name = displayName(u);
    this.busy.set(true);
    await this.signupAction.run(async () => {
      try {
        const approved = await this.api.approve(u.id);
        this.notices.say(t(approved.active ? 'approvals.approved_mailed' : 'approvals.approved', { name }));
      } catch (err) {
        if (apiError(err).status !== 409) throw err;
        this.notices.say(t('approvals.no_longer', { name }));
      }
      this.reloadAll(this.signups);
    });
    this.busy.set(false);
  }

  /** Rejects a sign-up: deletes the user. */
  protected async reject(u: ListObj): Promise<void> {
    const name = displayName(u);
    this.busy.set(true);
    await this.signupAction.run(async () => {
      await this.api.remove(u.id);
      this.notices.say(t('approvals.rejected', { name }));
      this.reloadAll(this.signups);
    });
    this.busy.set(false);
  }

  private reloadAll(list: Paging<unknown>): void {
    void list.reload();
    void this.api.loadPending();
  }
}
