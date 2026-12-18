import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, input, output } from '@angular/core';
import { Avatar, Icon } from '@idp/shared';
import { AdminApi, type DirObject, type UserObj } from './admin-api';
import { AttrForm } from './attr-form';
import { Confirm } from '@idp/shared';
import type { Field } from './attr-form';
import { USER_FIELDS } from './fields';
import { T, t } from './i18n';
import { Action, Notices } from './notices';
import { Relations } from './relations';
import { UNVERIFIED, can, factorPills, factorWords, localTime } from './rules';

/** A user's Attributes (design Decision 8): identity and account fields (Approve… in their header while awaiting approval), the Sign-in section (email state, password, second factors, Send sign-in; admin-credential-actions), memberships. */
@Component({
  selector: 'idp-user-attrs',
  imports: [AttrForm, Avatar, Confirm, DatePipe, Icon, Relations, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <section class="kit-card"><div class="kit-card-body">
      <idp-attr-form #form [title]="'admin.kind.user' | t" [obj]="obj()" [fields]="fields()" [editable]="can(obj(), 'write')" (changed)="changed.emit($event)">
        @if (obj().approved_at === null) {
          <button type="button" class="kit-btn primary" (click)="approve.emit()"><kit-icon name="check" /> {{ 'admin.user.approve' | t }}</button>
        }
        <div lead class="picture">
          <kit-avatar class="avatar" [name]="obj().display_name || obj().name" [src]="obj().avatar_url" [alt]="'admin.user.picture_of' | t: { name: obj().name }" />
          @if (obj().avatar_url && form.editing()) {
            <kit-confirm [cancelLabel]="'admin.common.cancel' | t" [label]="'admin.user.remove_picture' | t" [confirmLabel]="'admin.confirm.confirm' | t" icon="delete" [busy]="busy()" [question]="'admin.user.remove_picture_q' | t: { name: obj().name }" (confirmed)="removeAvatar()" />
          }
        </div>
      </idp-attr-form>
    </div></section>
    <section class="kit-card">
      <div class="kit-card-head"><h2>{{ 'admin.user.signin' | t }}</h2></div>
      @if (error(); as e) { <p class="kit-notice bad" role="alert">{{ e }}</p> }
      <div class="kit-card-body-padded">
        <ul class="signin">
          <li>
            <span class="what">{{ 'admin.user.last_signin' | t }}</span>
            <span class="state">@if (obj().last_sign_in_at; as t) { <time [attr.datetime]="t">{{ localTime(t) }}</time> } @else { <em class="muted">{{ 'admin.user.never' | t }}</em> }</span>
          </li>
          <li>
            <span class="what">{{ 'admin.field.email' | t }}</span>
            <span class="state">
              {{ obj().email }}
              @if (!obj().email_verified) {
                <span class="kit-pill warn" [title]="unverifiedPill.why">{{ unverifiedPill.text }}</span>
                @if (window(); as w) { <span class="muted">{{ 'admin.user.codes_until' | t: { date: (w | date: 'MM-dd') ?? '' } }}</span> }
              }
            </span>
          </li>
          @if (obj().has_password !== undefined) {
            <li>
              <span class="what">{{ 'admin.user.password' | t }}</span>
              <span class="state">@if (obj().has_password) { <span class="kit-pill ok">{{ 'admin.user.password_set' | t }}</span> } @else { <em class="muted">{{ 'admin.user.no_password' | t }}</em> }</span>
              @if (obj().has_password && can(obj(), 'credentials') && !self()) {
                <kit-confirm [cancelLabel]="'admin.common.cancel' | t" [label]="'admin.user.delete_password' | t" icon="delete" [confirmLabel]="'admin.common.delete' | t" [busy]="busy()" [question]="'admin.user.delete_password_q' | t: { name: obj().name }" (confirmed)="deletePassword()" />
              }
            </li>
          }
          <li>
            <span class="what">{{ 'admin.user.second_factors' | t }}</span>
            <span class="state">
              @if (obj().second_factor) {
                @for (p of factorPills(obj()); track p) { <span class="kit-pill ok">{{ p }}</span> }
                {{ factorWords(obj()) }}
              } @else {
                <em class="muted">{{ 'admin.user.no_factors' | t }}</em>
              }
            </span>
            @if (can(obj(), 'credentials') && obj().second_factor) {
              <kit-confirm [cancelLabel]="'admin.common.cancel' | t" [label]="'admin.user.remove_mfa' | t" icon="shield" [confirmLabel]="'admin.common.remove' | t" [busy]="busy()" [question]="'admin.user.remove_mfa_q' | t: { name: obj().name }" (confirmed)="removeMfa()" />
            }
          </li>
          @if (can(obj(), 'credentials') && obj().has_password === false) {
            <li>
              <span class="what">{{ 'admin.user.send_signin' | t }}</span>
              <span class="state muted">{{ 'admin.user.send_signin_hint' | t }}</span>
              <button type="button" [disabled]="busy()" (click)="sendSignIn()"><kit-icon name="key" /> {{ 'admin.user.send' | t }}</button>
            </li>
          }
        </ul>
      </div>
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
    .avatar { width: 9rem; height: 9rem; font-size: var(--font-size-xl); }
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
      : USER_FIELDS.map((f): Field => (f.key === 'email' ? { ...f, readonly: true, hint: 'admin.user.email_needs_credentials' } : f)),
  );
  protected readonly can = can;
  protected readonly factorPills = factorPills;
  protected readonly factorWords = factorWords;
  protected readonly localTime = localTime;
  protected readonly unverifiedPill = UNVERIFIED;
  private readonly action = new Action();
  protected readonly busy = this.action.busy;
  /** A failed action's message, in the Sign-in section. */
  protected readonly error = this.action.error;
  /** The user is the caller: their own password is never deleted here. */
  protected readonly self = computed(() => this.api.session()?.user.id === this.obj().id);
  /** The end of the code window while it is open. */
  protected readonly window = computed(() => {
    const w = this.obj().code_window_until;
    return w && new Date(w).getTime() > Date.now() ? w : null;
  });

  protected sendSignIn(): Promise<void> {
    return this.run(() => this.api.sendSignIn(this.obj().id), t('admin.user.mail_sent', { email: this.obj().email }));
  }

  protected removeMfa(): Promise<void> {
    return this.run(() => this.api.removeMfa(this.obj().id), t('admin.user.mfa_removed', { name: this.obj().name }));
  }

  protected deletePassword(): Promise<void> {
    return this.run(() => this.api.deletePassword(this.obj().id), t('admin.user.password_deleted', { name: this.obj().name }));
  }

  protected removeAvatar(): Promise<void> {
    return this.run(() => this.api.removeAvatar(this.obj().id), t('admin.user.picture_removed', { name: this.obj().name }));
  }

  private async run(fn: () => Promise<void>, done: string): Promise<void> {
    await this.action.run(async () => {
      await fn();
      this.notices.say(done);
      this.changed.emit(await this.api.object(this.obj().id));
    });
  }
}
