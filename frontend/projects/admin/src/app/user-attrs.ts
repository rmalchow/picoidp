import { ChangeDetectionStrategy, Component, computed, inject, input, output, signal } from '@angular/core';
import { Avatar, Icon, apiError } from '@idp/kit';
import { AdminApi, type DirObject, type UserObj } from './admin-api';
import { AttrForm } from './attr-form';
import { Confirm } from './confirm';
import { USER_FIELDS } from './fields';
import { ObjectActions } from './object-actions';
import { can } from './rules';

/** A user's Attributes: fields, state, credentials (password reset, second factors), avatar, move and delete. */
@Component({
  selector: 'idp-user-attrs',
  imports: [AttrForm, Avatar, Confirm, Icon, ObjectActions],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <section class="kit-section">
      <idp-attr-form title="User" [obj]="obj()" [fields]="fields" [editable]="can(obj(), 'write')" (changed)="changed.emit($event)" />
    </section>
    <section class="kit-section">
      <h2>Sign-in</h2>
      @if (note(); as n) { <p class="kit-msg ok" role="status">{{ n }}</p> }
      @if (error(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
      <div class="adm-fields">
        <div><div class="adm-label">State</div><div class="adm-value">{{ obj().active ? 'Active' : 'Inactive (disabled or expired)' }}</div></div>
        <div><div class="adm-label">Second factor</div><div class="adm-value">{{ obj().second_factor ? 'Set up' : 'None' }}</div></div>
        <div>
          <div class="adm-label">Picture</div>
          <div class="adm-value"><idp-avatar [name]="obj().display_name || obj().username" [src]="obj().avatar_url" /></div>
        </div>
      </div>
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
    <idp-object-actions [obj]="obj()" (changed)="changed.emit($event)" (deleted)="deleted.emit()" />
  `,
})
export class UserAttrs {
  private readonly api = inject(AdminApi);
  readonly obj = input.required<UserObj>();
  readonly changed = output<DirObject>();
  readonly deleted = output<void>();
  protected readonly fields = USER_FIELDS;
  protected readonly can = can;
  protected readonly busy = signal(false);
  protected readonly note = signal<string | null>(null);
  protected readonly error = signal<string | null>(null);
  protected readonly id = computed(() => this.obj().id);

  protected reset(): Promise<void> {
    return this.run(() => this.api.passwordReset(this.id()), `A password reset link was sent to ${this.obj().email}.`);
  }

  protected removeMfa(): Promise<void> {
    return this.run(() => this.api.removeMfa(this.id()), 'Second factors removed.');
  }

  protected removeAvatar(): Promise<void> {
    return this.run(() => this.api.removeAvatar(this.id()), 'Picture removed.');
  }

  private async run(fn: () => Promise<void>, done: string): Promise<void> {
    this.busy.set(true);
    this.note.set(null);
    this.error.set(null);
    try {
      await fn();
      this.note.set(done);
      this.changed.emit(await this.api.object(this.id()));
    } catch (err) {
      this.error.set(apiError(err).message);
    } finally {
      this.busy.set(false);
    }
  }
}
