import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Location } from '@angular/common';
import { Router, RouterLink } from '@angular/router';
import { Icon, apiError } from '@idp/kit';
import { AdminApi, type Created, type DirObject, type Kind } from './admin-api';
import { AttrForm, type Field } from './attr-form';
import { FOLDER_FIELDS, GROUP_FIELDS, NEW_CLIENT_FIELDS, NEW_USER_FIELDS } from './fields';
import { Notices } from './notices';
import { KIND_ICON, can, displayName } from './rules';
import { SecretBox } from './secret-box';
import { TreeStore } from './tree-store';

const FIELDS: Record<Kind, readonly Field[]> = {
  folder: FOLDER_FIELDS,
  user: NEW_USER_FIELDS,
  group: GROUP_FIELDS,
  client: NEW_CLIENT_FIELDS,
};

const DEFAULTS: Record<Kind, object> = {
  folder: {},
  user: {},
  group: {},
  client: { confidential: false, grant_types: ['authorization_code', 'refresh_token'] },
};

/**
 * objects/:id/new/:kind: creates an object in folder :id (design Decision 15). A confidential client's
 * secret is shown here, in this view's memory only, until "Done" (admin-ui "Client editor").
 */
@Component({
  selector: 'idp-create',
  imports: [AttrForm, Icon, RouterLink, SecretBox],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (folder(); as f) {
      <div class="page-head">
        <nav class="adm-crumbs" aria-label="Location">
          @for (p of f.path ?? []; track p.id) {
            <a [routerLink]="['/objects', p.id, 'attributes']">{{ name(p) }}</a><idp-icon class="sep" name="chevron-right" />
          }
          <a [routerLink]="['/objects', f.id, 'attributes']">{{ name(f) }}</a><idp-icon class="sep" name="chevron-right" />
          <span aria-current="page">New {{ kind() }}</span>
        </nav>
        @if (valid()) {
          <div class="page-title">
            <span class="big-ico" [class]="'big-ico k-' + kind()"><idp-icon [name]="icon()" /></span>
            <h1>New {{ kind() }}</h1>
          </div>
          <p class="page-sub">In {{ name(f) }}</p>
        }
      </div>
      @if (secret(); as s) {
        <section class="kit-section">
          <h2>Client {{ created()?.name }} created</h2>
          <idp-secret-box [secret]="s" (done)="finish()" />
        </section>
      } @else if (valid()) {
        <section class="kit-section form">
          <idp-attr-form [title]="'Details'" [obj]="defaults()" [fields]="fields()" [create]="true" [submit]="submit" [createLabel]="'Create ' + kind()" (cancelled)="cancel()">
            @if (kind() === 'user') {
              <label class="check send"><input type="checkbox" [checked]="sendLink()" (change)="sendLink.set(checked($event))" /> Email a link to set a password</label>
            }
          </idp-attr-form>
        </section>
      } @else {
        <p class="kit-msg bad">Unknown kind of object.</p>
      }
    } @else if (error(); as e) {
      <p class="kit-msg bad" role="alert">{{ e }}</p>
    }
  `,
  styles: `.form { max-width: 48rem; } .send { margin-top: var(--space-5); font-size: var(--font-size-m); }`,
})
export class Create {
  private readonly api = inject(AdminApi);
  private readonly store = inject(TreeStore);
  private readonly router = inject(Router);
  private readonly location = inject(Location);
  private readonly notices = inject(Notices);
  readonly id = input.required<string>();
  readonly kind = input.required<string>();
  protected readonly folder = signal<DirObject | null>(null);
  protected readonly error = signal<string | null>(null);
  protected readonly sendLink = signal(true);
  protected readonly created = signal<Created | null>(null);
  protected readonly secret = signal<string | null>(null);
  private note: string | null = null;
  protected readonly valid = computed(() => this.kind() in FIELDS);
  protected readonly fields = computed(() => FIELDS[this.kind() as Kind] ?? []);
  protected readonly defaults = computed(() => DEFAULTS[this.kind() as Kind] ?? {});
  protected readonly icon = computed(() => KIND_ICON[this.kind() as Kind] ?? 'folder');

  constructor() {
    effect(() => {
      const id = this.id();
      untracked(() =>
        this.api.object(id).then(
          (f) => this.folder.set(f),
          (err) => this.error.set(apiError(err).status === 404 ? 'This object does not exist, or you cannot see it.' : apiError(err).message),
        ),
      );
    });
  }

  protected name(o: { name?: string }): string {
    return displayName({ name: o.name, kind: 'folder' });
  }

  protected checked(e: Event): boolean {
    return (e.target as HTMLInputElement).checked;
  }

  /** Back where the administrator came from (a list or the folder). */
  protected cancel(): void {
    if (history.length > 1) this.location.back();
    else void this.router.navigate(['/objects', this.id(), 'attributes']);
  }

  protected readonly submit = async (body: Record<string, unknown>): Promise<void> => {
    const kind = this.kind() as Kind;
    this.notices.clear();
    const { secret, ...obj } = await this.api.create(this.id(), kind, body);
    const created = obj as Created;
    this.created.set(created);
    this.note = null;
    if (created.kind === 'user' && this.sendLink()) {
      if (can(created, 'credentials')) {
        try {
          await this.api.passwordReset(created.id);
          this.note = `Created ${created.name}. A link to set a password was sent to ${created.email}.`;
        } catch (err) {
          this.note = `Created ${created.name}. The set-password email could not be sent: ${apiError(err).message}`;
        }
      } else {
        this.note = `Created ${created.name}. Ask an administrator with credentials on this user to send the set-password email.`;
      }
    }
    if (secret) this.secret.set(secret);
    else this.finish();
  };

  /** Opens the new object when readable, else stays in the folder and says why it is not shown. */
  protected finish(): void {
    const c = this.created();
    const f = this.folder();
    if (!c || !f) return;
    this.secret.set(null);
    void this.store.invalidate(f.id);
    if (can(c, 'read')) {
      this.notices.carry(this.note ?? `Created ${c.name}.`);
      void this.router.navigate(['/objects', c.id, 'attributes']);
    } else {
      const hidden = `Created ${c.name}. You cannot see it here: ask an administrator of ${this.name(f)} for access.`;
      this.notices.carry(this.note ? `${hidden} ${this.note}` : hidden);
      void this.router.navigate(['/objects', f.id, 'attributes']);
    }
  }
}
