import { ChangeDetectionStrategy, Component, inject, input, output, signal } from '@angular/core';
import { Icon, apiError } from '@idp/kit';
import { AdminApi, type ClientObj, type DirObject, type Principal } from './admin-api';
import { AttrForm } from './attr-form';
import { Chip } from './chip';
import { Confirm } from './confirm';
import { CLIENT_FIELDS } from './fields';
import { Notices } from './notices';
import { Picker } from './picker';
import { can, displayName } from './rules';
import { SecretBox } from './secret-box';

/**
 * A client's Attributes (design Decision 14): identity and protocol in one card, who may sign in (its
 * principals: users, groups and folders, each added or removed as its own operation), secret rotation.
 */
@Component({
  selector: 'idp-client-editor',
  imports: [AttrForm, Chip, Confirm, Icon, Picker, SecretBox],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <section class="kit-section">
      <idp-attr-form title="Identity and protocol" [obj]="obj()" [fields]="fields" [editable]="can(obj(), 'write')" (changed)="changed.emit($event)" />
    </section>
    <section class="card flush">
      <div class="kit-section-head">
        <h2>Who may sign in</h2>
        @if (can(obj(), 'write') && !adding()) {
          <button type="button" (click)="adding.set(true)"><idp-icon name="plus" /> Add</button>
        }
      </div>
      @if (adding()) {
        <div class="inline-form">
          <idp-picker label="Search users, groups, folders…" [kinds]="['user', 'group', 'folder']" [exclude]="ids()" [autofocus]="true" (picked)="add($event)" />
          <div class="kit-form-actions"><button type="button" class="ghost" (click)="adding.set(false)">Cancel</button></div>
        </div>
      }
      @if (error(); as e) { <p class="kit-msg bad card-pad" role="alert">{{ e }}</p> }
      <ul class="rows">
        @for (p of obj().principals; track p.id) {
          <li class="row">
            <idp-chip [obj]="p" [kindWord]="true" />
            @if (p.kind === 'folder') { <span class="below-tag" title="Users in this folder and below"><idp-icon name="corner-down-right" /> below</span> }
            @if (can(obj(), 'write')) {
              <span class="row-actions">
                <idp-confirm [iconOnly]="true" icon="x" label="Remove" confirmLabel="Remove" [busy]="busy()" [question]="question(p)" (confirmed)="remove(p)" />
              </span>
            }
          </li>
        }
      </ul>
      @if (!obj().principals.length) {
        <div class="empty small">
          <span class="big-ico k-client"><idp-icon name="lock" /></span>
          <p>Nobody may sign in to {{ obj().name }} yet.</p>
        </div>
      }
      <p class="muted foot">Members of these groups, users listed here, and users in listed folders (and below) may sign in. An empty list admits nobody.</p>
    </section>
    @if (obj().confidential && can(obj(), 'credentials')) {
      <section class="kit-section">
        <div class="kit-section-head">
          <h2>Secret</h2>
          @if (!secret()) {
            <idp-confirm label="Rotate secret" icon="refresh" [danger]="false" confirmLabel="Rotate" [busy]="busy()" question="Rotate the secret? The current secret stops working at once." (confirmed)="rotate()" />
          }
        </div>
        @if (secretError(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
        @if (secret(); as s) {
          <idp-secret-box [secret]="s" doneLabel="Close" (done)="secret.set(null)" />
        } @else {
          <p class="muted">Rotating replaces the secret at once and shows the new one a single time.</p>
        }
      </section>
    }
  `,
  styles: `.foot { margin: 0; padding: var(--space-3) var(--space-5) var(--space-4); font-size: var(--font-size-s); border-top: 1px solid var(--color-border); }`,
})
export class ClientEditor {
  private readonly api = inject(AdminApi);
  protected readonly notices = inject(Notices);
  readonly obj = input.required<ClientObj>();
  readonly changed = output<DirObject>();
  protected readonly fields = CLIENT_FIELDS;
  protected readonly can = can;
  protected readonly busy = signal(false);
  protected readonly adding = signal(false);
  protected readonly error = signal<string | null>(null);
  protected readonly secretError = signal<string | null>(null);
  /** The rotated secret: in this component's memory only, gone when the view is left. */
  protected readonly secret = signal<string | null>(null);

  protected ids(): string[] {
    return this.obj().principals.map((p) => p.id);
  }

  protected question(p: Principal): string {
    const q = `Remove ${p.kind} ${displayName(p)}?`;
    return this.obj().principals.length === 1 ? `${q} Nobody will be able to sign in to ${this.obj().name}.` : q;
  }

  protected add(p: DirObject): Promise<void> {
    return this.change(() => this.api.addClientPrincipal(this.obj().id, p.id), `${displayName(p)} may now sign in to ${this.obj().name}.`);
  }

  protected remove(p: Principal): Promise<void> {
    return this.change(() => this.api.removeClientPrincipal(this.obj().id, p.id), `Removed ${displayName(p)} from who may sign in to ${this.obj().name}.`);
  }

  /** One add or remove; the client it answers with is shown. */
  private async change(op: () => Promise<ClientObj>, done: string): Promise<void> {
    this.notices.clear();
    this.busy.set(true);
    this.error.set(null);
    try {
      this.changed.emit(await op());
      this.adding.set(false);
      this.notices.say(done);
    } catch (err) {
      this.error.set(apiError(err).message);
    } finally {
      this.busy.set(false);
    }
  }

  protected async rotate(): Promise<void> {
    this.notices.clear();
    this.busy.set(true);
    this.secretError.set(null);
    try {
      this.secret.set(await this.api.rotateSecret(this.obj().id));
      this.notices.say('Rotated the secret. Copy it now.');
    } catch (err) {
      this.secretError.set(apiError(err).message);
    } finally {
      this.busy.set(false);
    }
  }
}
