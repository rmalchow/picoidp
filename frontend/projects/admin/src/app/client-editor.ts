import { ChangeDetectionStrategy, Component, inject, input, output, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Icon, apiError } from '@idp/kit';
import { AdminApi, type ClientObj, type DirObject } from './admin-api';
import { AttrForm } from './attr-form';
import { Confirm } from './confirm';
import { CLIENT_IDENTITY, CLIENT_PROTOCOL } from './fields';
import { ObjectActions } from './object-actions';
import { Picker } from './picker';
import { KIND_ICON, can } from './rules';
import { SecretBox } from './secret-box';

/**
 * A client's Attributes: identity, protocol, who may sign in (its principals: users, groups and
 * folders, each added or removed as its own operation), secret rotation (design Decision 8).
 */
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
      <h2>Who may sign in</h2>
      @if (principalError(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
      <ul class="adm-list">
        @for (p of obj().principals; track p.id) {
          <li>
            <a [routerLink]="['/objects', p.id]"><idp-icon [name]="icon[p.kind]" /> {{ p.name }}</a>
            @if (p.path; as path) {
              <span class="muted">{{ pathText(path) }}</span>
            }
            @if (can(obj(), 'write')) {
              <button type="button" class="danger" [disabled]="busy()" (click)="remove(p.id)">Remove</button>
            }
          </li>
        } @empty {
          <li class="muted">Nobody may sign in. Add a user, group or folder.</li>
        }
      </ul>
      @if (can(obj(), 'write')) {
        @if (adding()) {
          <div class="pick">
            <idp-picker label="Add user, group or folder" [kinds]="['user', 'group', 'folder']" (picked)="add($event.id)" />
            <p><button type="button" (click)="adding.set(false)">Cancel</button></p>
          </div>
        } @else {
          <button type="button" (click)="adding.set(true)"><idp-icon name="plus" /> Add</button>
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
  protected readonly icon = KIND_ICON;
  protected readonly can = can;
  protected readonly busy = signal(false);
  protected readonly adding = signal(false);
  protected readonly principalError = signal<string | null>(null);
  protected readonly secretError = signal<string | null>(null);
  /** The rotated secret: in this component's memory only, gone when the view is left. */
  protected readonly secret = signal<string | null>(null);

  /** The readable folders above a principal, as `staff › engineering` (the root folder is `/`). */
  protected pathText(path: { name: string }[]): string {
    return path.map((f) => f.name).join(' › ');
  }

  protected add(principalId: string): Promise<void> {
    return this.change(() => this.api.addClientPrincipal(this.obj().id, principalId));
  }

  protected remove(principalId: string): Promise<void> {
    return this.change(() => this.api.removeClientPrincipal(this.obj().id, principalId));
  }

  /** One add or remove; the client it answers with is shown. */
  private async change(op: () => Promise<ClientObj>): Promise<void> {
    this.busy.set(true);
    this.principalError.set(null);
    try {
      this.changed.emit(await op());
      this.adding.set(false);
    } catch (err) {
      this.principalError.set(apiError(err).message);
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
