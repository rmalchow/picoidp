import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { apiError } from '@idp/kit';
import { AdminApi, type Created, type DirObject, type Kind } from './admin-api';
import { AttrForm, type Field } from './attr-form';
import { FOLDER_FIELDS, GROUP_FIELDS, NEW_CLIENT_FIELDS, NEW_USER_FIELDS } from './fields';
import { can } from './rules';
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
 * objects/:id/new/:kind: creates an object in folder :id (design Decision 7). A confidential
 * client's secret is shown here, in this view's memory only, until "Done" (Decision 8).
 */
@Component({
  selector: 'idp-create',
  imports: [AttrForm, RouterLink, SecretBox],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (folder(); as f) {
      <nav class="adm-crumbs" aria-label="Folder"><a [routerLink]="['/objects', f.id]">{{ f.name }}</a></nav>
      @if (secret(); as s) {
        <section class="kit-section">
          <h2>Client {{ created()?.name }} created</h2>
          <idp-secret-box [secret]="s" (done)="finish()" />
        </section>
      } @else if (valid()) {
        <section class="kit-section">
          <idp-attr-form [title]="'New ' + kind()" [obj]="defaults()" [fields]="fields()" [create]="true" [submit]="submit" />
          @if (kind() === 'user') {
            <label class="check"><input type="checkbox" [checked]="sendLink()" (change)="sendLink.set(checked($event))" /> Email a link to set a password</label>
          }
        </section>
      } @else {
        <p class="kit-msg bad">Unknown kind of object.</p>
      }
    } @else if (error(); as e) {
      <p class="kit-msg bad" role="alert">{{ e }}</p>
    }
  `,
  styles: `.check { display: flex; gap: var(--space-2); align-items: center; margin-top: var(--space-4); color: var(--color-text); }`,
})
export class Create {
  private readonly api = inject(AdminApi);
  private readonly store = inject(TreeStore);
  private readonly router = inject(Router);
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

  protected checked(e: Event): boolean {
    return (e.target as HTMLInputElement).checked;
  }

  protected readonly submit = async (body: Record<string, unknown>): Promise<void> => {
    const kind = this.kind() as Kind;
    const { secret, ...obj } = await this.api.create(this.id(), kind, body);
    const created = obj as Created;
    this.created.set(created);
    this.note = null;
    if (created.kind === 'user' && this.sendLink()) {
      if (can(created, 'credentials')) {
        try {
          await this.api.passwordReset(created.id);
          this.note = `A link to set a password was sent to ${created.email}.`;
        } catch (err) {
          this.note = `The set-password email could not be sent: ${apiError(err).message}`;
        }
      } else {
        this.note = 'Ask an administrator with credentials on this user to send the set-password email.';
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
      this.api.notice.set(this.note ?? `Created ${c.name}.`);
      void this.router.navigate(['/objects', c.id, 'attributes']);
    } else {
      const hidden = `Created ${c.name}. You cannot see it here: ask an administrator of ${f.name} for access.`;
      this.api.notice.set(this.note ? `${hidden} ${this.note}` : hidden);
      void this.router.navigate(['/objects', f.id, 'attributes']);
    }
  }
}
