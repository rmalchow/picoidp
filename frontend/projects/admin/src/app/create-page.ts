import { PageHead } from './page-head';
import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Icon, Toggle, apiError } from '@idp/kit';
import { AdminApi, type Created, type DirObject, type Kind } from './admin-api';
import { Chip } from './chip';
import { Notices } from './notices';
import { Picker } from './picker';
import { KIND_ICON, can, displayName } from './rules';
import { SecretBox } from './secret-box';
import { TreeStore } from './tree-store';

/** One field of the create form: text, an email, or a toggle. */
export interface CreateField {
  key: string;
  label: string;
  type?: 'email' | 'toggle';
  required?: boolean;
  /** A toggle's text, beside the switch; its label stays above, as for every field. */
  hint?: string;
}

/**
 * What a new object is created with: what it cannot exist without, and what cannot change later (a
 * client's confidentiality). Everything else is edited on the object's page, which opens on creation.
 */
export const CREATE_FIELDS: Record<Kind, readonly CreateField[]> = {
  user: [
    { key: 'email', label: 'Email', type: 'email', required: true },
    { key: 'username', label: 'Username', required: true },
    { key: 'display_name', label: 'Display name' },
    { key: 'given_name', label: 'Given name' },
    { key: 'family_name', label: 'Family name' },
  ],
  group: [
    { key: 'name', label: 'Name', required: true },
    { key: 'description', label: 'Description' },
  ],
  folder: [{ key: 'name', label: 'Name', required: true }],
  client: [
    { key: 'client_id', label: 'Client id', required: true },
    { key: 'display_name', label: 'Display name' },
    { key: 'confidential', label: 'Confidential', type: 'toggle', hint: 'Has a secret. Cannot be changed later.' },
  ],
};

const DEFAULTS: Partial<Record<Kind, Record<string, unknown>>> = { client: { grant_types: ['authorization_code', 'refresh_token'] } };
const PLURAL: Record<Kind, string> = { user: 'users', group: 'groups', client: 'clients', folder: 'folders' };
const TITLE: Record<Kind, string> = { user: 'Users', group: 'Groups', client: 'Clients', folder: 'Folders' };
const NOUN: Record<Kind, string> = { user: 'user', group: 'group', client: 'client', folder: 'folder' };

export type Values = Record<string, string | boolean>;

/** The user fields guessed from the email address: `a.b@foo` → a.b, a.b, a, b; `aa@foo` → aa, aa, aa, (empty). */
export function guessFromEmail(email: string): Record<'username' | 'display_name' | 'given_name' | 'family_name', string> {
  const local = email.trim().split('@')[0];
  const dot = local.indexOf('.');
  return {
    username: local,
    display_name: local,
    given_name: dot < 0 ? local : local.slice(0, dot),
    family_name: dot < 0 ? '' : local.slice(dot + 1),
  };
}

/** The request body; or the first required field left empty. */
export function bodyOf(kind: Kind, v: Values): { body: Record<string, unknown> } | { missing: CreateField } {
  const body: Record<string, unknown> = { ...DEFAULTS[kind] };
  for (const f of CREATE_FIELDS[kind]) {
    const x = v[f.key];
    if (f.type === 'toggle') body[f.key] = !!x;
    else {
      const t = String(x ?? '').trim();
      if (f.required && !t) return { missing: f };
      body[f.key] = t;
    }
  }
  return { body };
}

/**
 * /users/new, /groups/new, /folders/new, /clients/new: one new object. First the folder, among those the
 * caller holds `create` on (`?folder=` preselects one; the fields stay disabled until one is picked),
 * then the few fields it is created with. Create opens the new object's page; a confidential client's
 * secret is shown here once first, and Continue opens the page.
 */
@Component({
  selector: 'idp-create-page',
  imports: [Chip, Icon, PageHead, Picker, RouterLink, SecretBox, Toggle],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <idp-page-head>
      <nav class="adm-crumbs" aria-label="Location">
        <span>Directory</span><idp-icon class="sep" name="chevron-right" />
        <a [routerLink]="['/', plural()]">{{ title() }}</a><idp-icon class="sep" name="chevron-right" />
        <span aria-current="page">New</span>
      </nav>
      <div class="page-title"><span class="big-ico" [class]="'big-ico k-' + kind()" aria-hidden="true"><idp-icon [name]="icon()" /></span><h1>New {{ noun() }}</h1></div>
    </idp-page-head>
    <div class="kit-stack">
      @if (secret(); as s) {
        <section class="kit-section">
          <h2>Client {{ s.obj.name }} created</h2>
          <idp-secret-box [secret]="s.secret" doneLabel="Continue" (done)="open(s.obj)" />
        </section>
      } @else {
        <section class="card flush" [class.off]="!folder()">
          <div class="folder">
            <span class="col-label" id="create-folder">Folder<span class="req" aria-hidden="true">*</span></span>
            <div class="folder-pick" aria-labelledby="create-folder">
              @if (folder(); as f) {
                <div class="picked">
                  <idp-chip [obj]="f" size="inline" [link]="false" />
                  <button type="button" class="icon-btn" aria-label="Select another folder" title="Select another folder" (click)="folder.set(null)"><idp-icon name="x" /></button>
                </div>
              } @else {
                <idp-picker label="Select folder" placeholder="Select folder…" [kinds]="['folder']" need="create"
                  refusal="You may not create objects here" emptyText="There is no folder you may create in." (picked)="folder.set($event)" />
              }
              @if (folderError(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
            </div>
          </div>
          <form class="fields" (submit)="$event.preventDefault(); create()">
            @for (f of fields(); track f.key) {
              <div class="field" [class.row-start]="f.key === 'given_name'">
                @if (f.type === 'toggle') {
                  <span class="col-label" [id]="'new-' + f.key">{{ f.label }}</span>
                  <div class="toggle-line"><idp-toggle [checked]="!!v()[f.key]" [disabled]="!folder()" [label]="f.label" (changed)="set(f.key, $event)">{{ f.hint }}</idp-toggle></div>
                } @else {
                  <label class="col-label" [for]="'new-' + f.key">{{ f.label }}@if (f.required) {<span class="req" aria-hidden="true">*</span>}</label>
                  <input [id]="'new-' + f.key" [type]="f.type === 'email' ? 'email' : 'text'" [disabled]="!folder()" [value]="v()[f.key] ?? ''"
                    [attr.aria-invalid]="field() === f.key ? true : null" (input)="set(f.key, value($event))" />
                }
              </div>
            }
            <button type="submit" class="visually-hidden" tabindex="-1" aria-hidden="true">Create</button>
          </form>
          <div class="foot">
            @if (kind() === 'user') {
              <idp-toggle [checked]="sendLink()" [disabled]="!folder()" (changed)="sendLink.set($event)">Email the new user a link to set a password</idp-toggle>
            }
            <span class="grow"></span>
            <div class="form-foot">
              @if (error(); as e) { <p class="kit-field-error" role="alert">{{ e }}</p> }
              <button type="button" class="ghost" (click)="leave()">Cancel</button>
              <button type="button" class="primary" [disabled]="busy() || !ready()" (click)="create()"><idp-icon name="plus" /> Create</button>
            </div>
          </div>
        </section>
      }
    </div>
  `,
  styles: `
    .off .fields .col-label { opacity: 0.55; }
    .folder { padding: var(--space-5); border-bottom: 1px solid var(--color-border); }
    .folder-pick { display: flex; flex-direction: column; gap: var(--space-2); min-height: var(--control-height); }
    .folder-pick .kit-msg { margin: 0; }
    .folder idp-picker { max-width: 28rem; }
    .picked { display: flex; align-items: center; gap: var(--space-2); height: var(--control-height); }
    .col-label { display: block; padding-bottom: var(--space-1); font-size: var(--font-size-xs); font-weight: 600; letter-spacing: 0.06em; text-transform: uppercase; color: var(--color-text-muted); }
    .fields { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--space-4) var(--space-5); padding: var(--space-5) var(--space-5) 0; margin: 0; }
    .field { min-width: 0; }
    .toggle-line { display: flex; align-items: center; min-height: var(--control-height); }
    .field.row-start { grid-column-start: 1; }
    .field input { width: 100%; }
    .foot { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-3); padding: var(--space-5); }
    .grow { flex: 1; }
    @media (max-width: 48rem) { .fields { grid-template-columns: 1fr; padding: var(--space-4) var(--space-4) 0; } .folder, .foot { padding: var(--space-4); } }
  `,
})
export class CreatePage {
  private readonly api = inject(AdminApi);
  private readonly router = inject(Router);
  private readonly notices = inject(Notices);
  private readonly store = inject(TreeStore);
  /** From the route's data. */
  readonly kind = input.required<Kind>();
  /** `?folder=`: the folder to start with. */
  readonly folderId = input<string>(undefined, { alias: 'folder' });
  protected readonly folder = signal<DirObject | null>(null);
  protected readonly folderError = signal<string | null>(null);
  protected readonly v = signal<Values>({});
  protected readonly error = signal<string | null>(null);
  /** The field the refusal names, marked invalid. */
  protected readonly field = signal<string | null>(null);
  /** A created confidential client's secret: in this view's memory only. */
  protected readonly secret = signal<{ obj: Created; secret: string } | null>(null);
  protected readonly busy = signal(false);
  protected readonly sendLink = signal(true);
  protected readonly fields = computed(() => CREATE_FIELDS[this.kind()]);
  protected readonly plural = computed(() => PLURAL[this.kind()]);
  protected readonly noun = computed(() => NOUN[this.kind()]);
  protected readonly title = computed(() => TITLE[this.kind()]);
  protected readonly icon = computed(() => KIND_ICON[this.kind()]);
  /** Fields typed into: an email no longer overwrites them with its guess. */
  private readonly touched = new Set<string>();
  protected readonly ready = computed(() => !!this.folder() && this.fields().every((f) => !f.required || String(this.v()[f.key] ?? '').trim() !== ''));

  constructor() {
    effect(() => {
      this.kind();
      untracked(() => {
        this.v.set({});
        this.touched.clear();
      });
    });
    effect(() => {
      const id = this.folderId();
      untracked(() => {
        this.folderError.set(null);
        if (!id) return;
        this.api.object(id).then(
          (f) => {
            if (f.kind === 'folder' && can(f, 'create')) this.folder.set(f);
            else this.folderError.set(`You may not create objects in ${displayName(f)}.`);
          },
          (err) => this.folderError.set(apiError(err).message),
        );
      });
    });
  }

  protected value(e: Event): string {
    return (e.target as HTMLInputElement).value;
  }

  protected set(key: string, x: string | boolean): void {
    this.touched.add(key);
    this.v.update((v) => {
      const next = { ...v, [key]: x };
      if (this.kind() === 'user' && key === 'email') {
        // Fill what the administrator has not typed themselves.
        for (const [k, g] of Object.entries(guessFromEmail(String(x)))) if (!this.touched.has(k)) next[k] = g;
      }
      return next;
    });
    if (this.field() === key) {
      this.field.set(null);
      this.error.set(null);
    }
  }

  protected async create(): Promise<void> {
    const f = this.folder();
    if (!f || this.busy() || !this.ready()) return;
    const b = bodyOf(this.kind(), this.v());
    if ('missing' in b) {
      this.error.set(`${b.missing.label} is required.`);
      this.field.set(b.missing.key);
      return;
    }
    this.notices.clear();
    this.error.set(null);
    this.field.set(null);
    this.busy.set(true);
    try {
      const { secret, ...rest } = await this.api.create(f.id, this.kind(), b.body);
      const obj = rest as Created;
      void this.store.invalidate(f.id);
      const note = obj.kind === 'user' && this.sendLink() ? await this.link(obj) : '';
      if (note) this.notices.carry(note);
      if (secret) this.secret.set({ obj, secret });
      else this.open(obj);
    } catch (err) {
      const e = apiError(err);
      this.error.set(e.message);
      this.field.set(e.field ?? null);
    } finally {
      this.busy.set(false);
    }
  }

  /** The new object's page; the list when the caller cannot see what they created. */
  protected open(obj: Created): void {
    if (can(obj, 'read')) {
      void this.router.navigate(['/objects', obj.id, 'attributes']);
    } else {
      this.notices.carry(`Created ${obj.name}. You cannot see it: ask an administrator of ${displayName(this.folder()!)} for access.`);
      void this.router.navigate(['/', this.plural()]);
    }
  }

  /** The set-password email for a new user, when the caller may send it; what to tell about it. */
  private async link(c: Created): Promise<string> {
    if (c.kind !== 'user') return '';
    if (!can(c, 'credentials')) return `Ask an administrator with credentials on ${c.name} to send the set-password email.`;
    try {
      await this.api.passwordReset(c.id);
      return '';
    } catch (err) {
      return `The set-password email to ${c.email} could not be sent: ${apiError(err).message}`;
    }
  }

  /** Back to the folder it started from (`?folder=`), else to the list. */
  protected leave(): void {
    const id = this.folderId();
    void this.router.navigate(id ? ['/objects', id, 'attributes'] : ['/', this.plural()]);
  }
}
