import { ChangeDetectionStrategy, Component, inject, input, output, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Icon, apiError } from '@idp/kit';
import { AdminApi, type ClientObj, type DirObject } from './admin-api';
import { AttrForm } from './attr-form';
import { Confirm } from './confirm';
import { CLIENT_ACCESS, CLIENT_IDENTITY, CLIENT_PROTOCOL } from './fields';
import { ObjectActions } from './object-actions';
import { Picker } from './picker';
import { can } from './rules';
import { SecretBox } from './secret-box';

/** A client's Attributes: identity, protocol and access, admitted groups, secret rotation (design Decision 8). */
@Component({
  selector: 'idp-client-editor',
  imports: [AttrForm, Confirm, Icon, ObjectActions, Picker, RouterLink, SecretBox],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <section class="kit-section">
      <idp-attr-form title="Identity" [obj]="obj()" [fields]="identity" [editable]="can(obj(), 'write')" (changed)="changed.emit($event)" />
    </section>
    <section class="kit-section">
      <idp-attr-form title="Protocol" [obj]="obj()" [fields]="protocol" [editable]="can(obj(), 'write')" (changed)="changed.emit($event)" />
    </section>
    <section class="kit-section">
      <idp-attr-form title="Access" [obj]="obj()" [fields]="access" [editable]="can(obj(), 'write')" (changed)="changed.emit($event)" />
      <h3>Admitted groups</h3>
      @if (groupError(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
      <ul class="adm-list">
        @for (g of obj().admitted_groups; track g.id) {
          <li>
            <a [routerLink]="['/objects', g.id]"><idp-icon name="users" /> {{ g.name }}</a>
            @if (can(obj(), 'write')) {
              <button type="button" class="danger" [disabled]="busy()" (click)="setGroup(g.id, false)">Remove</button>
            }
          </li>
        } @empty {
          <li class="muted">No group admitted.</li>
        }
      </ul>
      @if (can(obj(), 'write')) {
        @if (adding()) {
          <div class="pick">
            <idp-picker label="Add group" [kinds]="['group']" (picked)="setGroup($event.id, true)" />
            <p><button type="button" (click)="adding.set(false)">Cancel</button></p>
          </div>
        } @else {
          <button type="button" (click)="adding.set(true)"><idp-icon name="plus" /> Add group</button>
        }
      }
    </section>
    @if (obj().confidential && can(obj(), 'credentials')) {
      <section class="kit-section">
        <h2>Secret</h2>
        @if (secretError(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
        @if (secret(); as s) {
          <idp-secret-box [secret]="s" doneLabel="Close" (done)="secret.set(null)" />
        } @else {
          <idp-confirm label="Rotate secret" icon="refresh" [busy]="busy()" question="Rotate the secret? The current secret stops working at once." (confirmed)="rotate()" />
        }
      </section>
    }
    <idp-object-actions [obj]="obj()" (changed)="changed.emit($event)" (deleted)="deleted.emit()" />
  `,
  styles: `.pick { max-width: 28rem; } .adm-list li { display: flex; align-items: center; gap: var(--space-3); }`,
})
export class ClientEditor {
  private readonly api = inject(AdminApi);
  readonly obj = input.required<ClientObj>();
  readonly changed = output<DirObject>();
  readonly deleted = output<void>();
  protected readonly identity = CLIENT_IDENTITY;
  protected readonly protocol = CLIENT_PROTOCOL;
  protected readonly access = CLIENT_ACCESS;
  protected readonly can = can;
  protected readonly busy = signal(false);
  protected readonly adding = signal(false);
  protected readonly groupError = signal<string | null>(null);
  protected readonly secretError = signal<string | null>(null);
  /** The rotated secret: in this component's memory only, gone when the view is left. */
  protected readonly secret = signal<string | null>(null);

  /** Admits or drops one group, on a fresh read of the client so a concurrent change is kept. */
  protected async setGroup(groupId: string, admit: boolean): Promise<void> {
    this.busy.set(true);
    this.groupError.set(null);
    try {
      const fresh = (await this.api.object(this.obj().id)) as ClientObj;
      const ids = fresh.admitted_groups.map((g) => g.id).filter((id) => id !== groupId);
      if (admit) ids.push(groupId);
      this.changed.emit(await this.api.setClientGroups(fresh.id, ids));
      this.adding.set(false);
    } catch (err) {
      this.groupError.set(apiError(err).message);
    } finally {
      this.busy.set(false);
    }
  }

  protected async rotate(): Promise<void> {
    this.busy.set(true);
    this.secretError.set(null);
    try {
      this.secret.set(await this.api.rotateSecret(this.obj().id));
    } catch (err) {
      this.secretError.set(apiError(err).message);
    } finally {
      this.busy.set(false);
    }
  }
}
