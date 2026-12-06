import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, input, output, signal } from '@angular/core';
import { Icon, apiError, initials } from '@idp/kit';
import { AdminApi, type DirObject, type UserObj } from './admin-api';
import { AttrForm } from './attr-form';
import { Confirm } from './confirm';
import { USER_FIELDS } from './fields';
import { Notices } from './notices';
import { Relations } from './relations';
import { UNVERIFIED, can, factorPills, factorWords } from './rules';

/** A user's Attributes (design Decision 8): identity and account fields (Approve… in their header while awaiting approval), the Sign-in section (email state, password, second factors, Send sign-in; admin-credential-actions), memberships. */
@Component({
  selector: 'idp-user-attrs',
  imports: [AttrForm, Confirm, DatePipe, Icon, Relations],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <section class="kit-section">
      <idp-attr-form #form title="User" [obj]="obj()" [fields]="fields()" [editable]="can(obj(), 'write')" (changed)="changed.emit($event)">
        @if (obj().approved_at === null) {
          <button type="button" class="primary" (click)="approve.emit()"><idp-icon name="check" /> Approve…</button>
        }
        <div lead class="picture">
          @if (obj().avatar_url; as src) {
            <img class="avatar" [src]="src" [alt]="'Picture of ' + obj().name" />
            @if (form.editing()) {
              <idp-confirm label="Remove picture" icon="delete" [busy]="busy()" [question]="'Remove the picture of ' + obj().name + '?'" (confirmed)="removeAvatar()" />
            }
          } @else {
            <span class="avatar initials" aria-hidden="true">{{ initialsOf() }}</span>
          }
        </div>
      </idp-attr-form>
    </section>
    <section class="kit-section">
      <div class="kit-section-head"><h2>Sign-in</h2></div>
      @if (error(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
      <ul class="signin">
        <li>
          <span class="what">Email</span>
          <span class="state">
            {{ obj().email }}
            @if (!obj().email_verified) {
              <span class="pill warn" [title]="unverifiedPill.why">{{ unverifiedPill.text }}</span>
              @if (window(); as w) { <span class="muted">codes until {{ w | date: 'MM-dd' }}</span> }
            }
          </span>
        </li>
        @if (obj().has_password !== undefined) {
          <li>
            <span class="what">Password</span>
            <span class="state">@if (obj().has_password) { <span class="pill ok">set</span> } @else { <em class="muted">none</em> }</span>
            @if (obj().has_password && can(obj(), 'credentials') && !self()) {
              <idp-confirm label="Delete password…" icon="delete" confirmLabel="Delete" [busy]="busy()" [question]="'Delete the password of ' + obj().name + '? Their sessions end and they are told by mail.'" (confirmed)="deletePassword()" />
            }
          </li>
        }
        <li>
          <span class="what">Second factors</span>
          <span class="state">
            @if (obj().second_factor) {
              @for (p of factorPills(obj()); track p) { <span class="pill ok">{{ p }}</span> }
              {{ factorWords(obj()) }}
            } @else {
              <em class="muted">none</em>
            }
          </span>
          @if (can(obj(), 'credentials') && obj().second_factor) {
            <idp-confirm label="Remove…" icon="shield" confirmLabel="Remove" [busy]="busy()" [question]="'Remove all second factors of ' + obj().name + '? Their sessions end and they are told by mail.'" (confirmed)="removeMfa()" />
          }
        </li>
        @if (can(obj(), 'credentials') && obj().has_password === false) {
          <li>
            <span class="what">Send sign-in</span>
            <span class="state muted">"Sign in at …", no code; reopens the 7-day window.</span>
            <button type="button" [disabled]="busy()" (click)="sendSignIn()"><idp-icon name="key" /> Send</button>
          </li>
        }
      </ul>
    </section>
    <idp-relations mode="memberships" [obj]="obj()" />
  `,
  styles: `
    /* One row per credential: label, state, its action at the right; every row a control high, ruled apart. */
    .signin { list-style: none; margin: 0; padding: 0; }
    .signin li {
      display: grid; grid-template-columns: 11rem minmax(0, 1fr) auto; align-items: center; column-gap: var(--space-5);
      min-height: calc(var(--control-height) + 2 * var(--space-2)); padding: var(--space-2) 0;
    }
    .signin li + li { border-top: 1px solid var(--color-border); }
    .what { font-size: var(--font-size-xs); font-weight: 500; letter-spacing: 0.02em; color: var(--color-text-muted); }
    .state { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); min-width: 0; overflow-wrap: anywhere; }
    .signin li > :last-child:not(.state) { justify-self: end; }
    @media (max-width: 40rem) { .signin li { grid-template-columns: minmax(0, 1fr) auto; } .what { grid-column: 1 / -1; } }
    /* The picture in the right third, beside the fields. */
    .picture { display: flex; flex-direction: column; align-items: center; gap: var(--space-3); padding-top: var(--space-4); }
    .avatar { width: 9rem; height: 9rem; border-radius: 50%; object-fit: cover; flex: none; }
    .initials {
      display: inline-flex; align-items: center; justify-content: center;
      font-size: var(--font-size-xl); font-weight: 600;
      color: var(--color-primary-text); background: var(--color-primary-subtle);
    }
  `,
})
export class UserAttrs {
  private readonly api = inject(AdminApi);
  private readonly notices = inject(Notices);
  readonly obj = input.required<UserObj>();
  readonly changed = output<DirObject>();
  /** Approve… chosen: the object pane opens its confirmation (object-actions.ts). */
  readonly approve = output<void>();
  /** Another user's email needs `credentials` on top of `write`: without it the field is shown, not edited. */
  protected readonly fields = computed(() =>
    can(this.obj(), 'credentials') || this.api.session()?.user.id === this.obj().id
      ? USER_FIELDS
      : USER_FIELDS.map((f) => (f.key === 'email' ? { ...f, readonly: true, hint: 'Changing the email needs credentials on the user.' } : f)),
  );
  protected readonly can = can;
  protected readonly factorPills = factorPills;
  protected readonly factorWords = factorWords;
  protected readonly unverifiedPill = UNVERIFIED;
  protected readonly busy = signal(false);
  protected readonly initialsOf = computed(() => initials(this.obj().display_name || this.obj().name));
  /** A failed action's message, in the Sign-in section. */
  protected readonly error = signal<string | null>(null);
  /** The user is the caller: their own password is never deleted here. */
  protected readonly self = computed(() => this.api.session()?.user.id === this.obj().id);
  /** The end of the code window while it is open. */
  protected readonly window = computed(() => {
    const w = this.obj().code_window_until;
    return w && new Date(w).getTime() > Date.now() ? w : null;
  });

  protected sendSignIn(): Promise<void> {
    return this.run(() => this.api.sendSignIn(this.obj().id), `A sign-in mail was sent to ${this.obj().email}.`);
  }

  protected removeMfa(): Promise<void> {
    return this.run(() => this.api.removeMfa(this.obj().id), `Removed the second factors of ${this.obj().name}.`);
  }

  protected deletePassword(): Promise<void> {
    return this.run(() => this.api.deletePassword(this.obj().id), `Deleted the password of ${this.obj().name}.`);
  }

  protected removeAvatar(): Promise<void> {
    return this.run(() => this.api.removeAvatar(this.obj().id), `Removed the picture of ${this.obj().name}.`);
  }

  private async run(fn: () => Promise<void>, done: string): Promise<void> {
    this.notices.clear();
    this.busy.set(true);
    this.error.set(null);
    try {
      await fn();
      this.notices.say(done);
      this.changed.emit(await this.api.object(this.obj().id));
    } catch (err) {
      this.error.set(apiError(err).message);
    } finally {
      this.busy.set(false);
    }
  }
}
