import { ChangeDetectionStrategy, Component, computed, inject, input, output, signal } from '@angular/core';
import { Icon, apiError } from '@idp/kit';
import { AdminApi, type DirObject, type UserObj } from './admin-api';
import { AttrForm } from './attr-form';
import { Confirm } from './confirm';
import { USER_FIELDS } from './fields';
import { Notices } from './notices';
import { Relations } from './relations';
import { can, userState } from './rules';

/** A user's Attributes (design Decision 8): fields with the state in words, memberships, sign-in actions. */
@Component({
  selector: 'idp-user-attrs',
  imports: [AttrForm, Confirm, Icon, Relations],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <section class="kit-section">
      <idp-attr-form title="User" [obj]="shown()" [fields]="fields" [editable]="can(obj(), 'write')" (changed)="changed.emit($event)" />
    </section>
    <idp-relations mode="memberships" [obj]="obj()" />
    @if (can(obj(), 'credentials') || (can(obj(), 'write') && obj().avatar_url)) {
      <section class="kit-section">
        <div class="kit-section-head"><h2>Sign-in</h2></div>
        @if (error(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
        <div class="kit-form-actions">
          @if (can(obj(), 'credentials')) {
            <button type="button" [disabled]="busy()" (click)="reset()"><idp-icon name="key" /> Send password reset</button>
            @if (obj().second_factor) {
              <idp-confirm label="Remove second factors" icon="shield" [busy]="busy()" [question]="'Remove all second factors of ' + obj().name + '? They sign in with the password alone until they set one up again.'" (confirmed)="removeMfa()" />
            }
          }
          @if (can(obj(), 'write') && obj().avatar_url) {
            <idp-confirm label="Remove picture" icon="delete" [busy]="busy()" [question]="'Remove the picture of ' + obj().name + '?'" (confirmed)="removeAvatar()" />
          }
        </div>
      </section>
    }
  `,
})
export class UserAttrs {
  private readonly api = inject(AdminApi);
  private readonly notices = inject(Notices);
  readonly obj = input.required<UserObj>();
  readonly changed = output<DirObject>();
  protected readonly fields = USER_FIELDS;
  protected readonly can = can;
  protected readonly busy = signal(false);
  protected readonly error = signal<string | null>(null);
  /** The object with its state in words, for the State field. */
  protected readonly shown = computed(() => ({ ...this.obj(), state: userState(this.obj()) }));

  protected reset(): Promise<void> {
    return this.run(() => this.api.passwordReset(this.obj().id), `A password reset link was sent to ${this.obj().email}.`);
  }

  protected removeMfa(): Promise<void> {
    return this.run(() => this.api.removeMfa(this.obj().id), `Removed the second factors of ${this.obj().name}.`);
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
