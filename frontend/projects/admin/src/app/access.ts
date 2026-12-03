import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Icon, apiError } from '@idp/kit';
import { type AclEntry, AdminApi, type DirObject, type Effective, type Permission, type Ref } from './admin-api';
import { Confirm } from './confirm';
import { Picker } from './picker';
import { KIND_ICON, PERMISSIONS, grantable, revocable } from './rules';

/** The Access section: ACL entries that apply, grant, revoke, and "check a user" (design Decision 10). */
@Component({
  selector: 'idp-access',
  imports: [Confirm, Icon, Picker, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <section class="kit-section">
      <div class="kit-section-head">
        <h2>Access</h2>
        @if (!granting()) {
          <button type="button" (click)="startGrant()"><idp-icon name="plus" /> Grant</button>
        }
      </div>
      @if (error(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
      @if (granting()) {
        <div class="kit-form grant">
          @if (principal(); as p) {
            <p>Grant to <strong>{{ p.name }}</strong> <button type="button" (click)="principal.set(null)">Change</button></p>
          } @else {
            <idp-picker label="User, group or folder" [kinds]="['user', 'group', 'folder']" (picked)="principal.set($event)" />
          }
          <div>
            <label for="g-perm">Permission</label>
            <select id="g-perm" (change)="permission.set(sel($event))">
              @for (x of choices(); track x.p) { <option [value]="x.p" [selected]="permission() === x.p">{{ x.p }} — {{ x.meaning }}</option> }
            </select>
          </div>
          @if (obj().kind === 'folder') {
            <label class="check"><input type="checkbox" [checked]="recursive()" (change)="recursive.set(checked($event))" /> Also everything below</label>
          }
          @if (grantError(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
          <div class="kit-form-actions">
            <button type="button" class="primary" [disabled]="busy() || !principal()" (click)="grant()"><idp-icon name="check" /> Grant</button>
            <button type="button" (click)="granting.set(false)">Cancel</button>
          </div>
        </div>
      }
      <table class="adm-table">
        <thead><tr><th>Principal</th><th>Permission</th><th>Recursive</th><th>Target</th><th></th></tr></thead>
        <tbody>
          @for (e of entries(); track e.id) {
            <tr>
              <td><a [routerLink]="['/objects', e.principal.id]"><idp-icon [name]="icon(e.principal)" /> {{ e.principal.name }}</a></td>
              <td>{{ e.permission }}</td>
              <td>{{ e.recursive ? 'yes' : '' }}</td>
              <td>
                @if (e.target.id === obj().id) { this object } @else {
                  inherited from <a [routerLink]="['/objects', e.target.id, 'access']">{{ e.target.name }}</a>
                }
              </td>
              <td>
                @if (revocable(obj(), e)) {
                  <idp-confirm label="Revoke" [busy]="busy()" [question]="'Revoke ' + e.permission + ' from ' + e.principal.name + '?'" (confirmed)="revoke(e)" />
                }
                @if (rowError()?.id === e.id) { <div class="kit-field-error">{{ rowError()!.message }}</div> }
              </td>
            </tr>
          } @empty {
            <tr><td colspan="5" class="muted">No entries.</td></tr>
          }
        </tbody>
      </table>
    </section>
    <section class="kit-section">
      <h2>Check a user</h2>
      <div class="kit-form">
        <idp-picker label="User" [kinds]="['user']" (picked)="check($event)" />
      </div>
      @if (checkError(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
      @if (checked_(); as c) {
        <p>
          <strong>{{ c.user.name }}</strong>
          @if (c.result.permissions.length) { holds {{ c.result.permissions.join(', ') }} } @else { holds nothing here }
          @if (c.result.entries.length) { through: }
        </p>
        <ul class="adm-list">
          @for (e of c.result.entries; track e.id) {
            <li>{{ e.permission }}{{ e.recursive ? ', recursive' : '' }}, on {{ e.target.name }}, granted to the {{ e.principal.kind ?? '' }} {{ e.principal.name }}</li>
          }
          @if (c.result.read_from_below) {
            <li>read — because {{ c.user.name }} holds access to objects inside this folder</li>
          }
        </ul>
      }
    </section>
  `,
  styles: `.grant { margin-bottom: var(--space-4); } select { width: 100%; height: var(--control-height); font: inherit; } .check { display: flex; gap: var(--space-2); align-items: center; }`,
})
export class Access {
  private readonly api = inject(AdminApi);
  readonly obj = input.required<DirObject>();
  protected readonly revocable = revocable;
  protected readonly entries = signal<AclEntry[]>([]);
  protected readonly error = signal<string | null>(null);
  protected readonly rowError = signal<{ id: string; message: string } | null>(null);
  protected readonly busy = signal(false);
  protected readonly granting = signal(false);
  protected readonly principal = signal<Ref | null>(null);
  protected readonly permission = signal<Permission>('read');
  protected readonly recursive = signal(false);
  protected readonly grantError = signal<string | null>(null);
  protected readonly choices = computed(() => {
    const ok = grantable(this.obj());
    return PERMISSIONS.filter((x) => ok.includes(x.p));
  });
  protected readonly checked_ = signal<{ user: Ref; result: Effective } | null>(null);
  protected readonly checkError = signal<string | null>(null);

  constructor() {
    effect(() => {
      const id = this.obj().id;
      untracked(() => void this.load(id));
    });
  }

  protected icon(r: Ref) {
    return KIND_ICON[r.kind ?? 'user'];
  }

  protected sel(e: Event): Permission {
    return (e.target as HTMLSelectElement).value as Permission;
  }

  protected checked(e: Event): boolean {
    return (e.target as HTMLInputElement).checked;
  }

  private async load(id: string): Promise<void> {
    try {
      this.error.set(null);
      this.entries.set(await this.api.acl(id));
    } catch (err) {
      this.error.set(apiError(err).message);
    }
  }

  protected startGrant(): void {
    this.principal.set(null);
    this.permission.set(this.choices()[0]?.p ?? 'read');
    this.recursive.set(false);
    this.grantError.set(null);
    this.granting.set(true);
  }

  protected async grant(): Promise<void> {
    const p = this.principal();
    if (!p) return;
    this.busy.set(true);
    this.grantError.set(null);
    try {
      await this.api.grant(this.obj().id, p.id, this.permission(), this.obj().kind === 'folder' && this.recursive());
      this.granting.set(false);
      await this.load(this.obj().id);
    } catch (err) {
      this.grantError.set(apiError(err).message);
    } finally {
      this.busy.set(false);
    }
  }

  protected async revoke(e: AclEntry): Promise<void> {
    this.busy.set(true);
    this.rowError.set(null);
    try {
      await this.api.revoke(this.obj().id, e.id);
      await this.load(this.obj().id);
    } catch (err) {
      this.rowError.set({ id: e.id, message: apiError(err).message });
    } finally {
      this.busy.set(false);
    }
  }

  protected async check(user: DirObject): Promise<void> {
    this.checkError.set(null);
    try {
      this.checked_.set({ user, result: await this.api.effective(this.obj().id, user.id) });
    } catch (err) {
      this.checkError.set(apiError(err).message);
    }
  }
}
