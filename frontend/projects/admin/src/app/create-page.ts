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

/** One column of a new object's row: text, an email, a list of words, or a toggle. */
export interface RowField {
  key: string;
  label: string;
  type?: 'email' | 'words' | 'toggle';
  required?: boolean;
}

/** The fields a row creates with; whatever else an object has is edited afterwards. */
export const ROW_FIELDS: Record<Kind, readonly RowField[]> = {
  user: [
    { key: 'username', label: 'Username', required: true },
    { key: 'email', label: 'Email', type: 'email', required: true },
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
    { key: 'redirect_uris', label: 'Redirect URIs (space-separated)', type: 'words' },
    { key: 'confidential', label: 'Confidential', type: 'toggle' },
  ],
};

const DEFAULTS: Partial<Record<Kind, Record<string, unknown>>> = { client: { grant_types: ['authorization_code', 'refresh_token'] } };
const PLURAL: Record<Kind, string> = { user: 'users', group: 'groups', client: 'clients', folder: 'folders' };
const TITLE: Record<Kind, string> = { user: 'Users', group: 'Groups', client: 'Clients', folder: 'Folders' };

export interface Row {
  id: number;
  v: Record<string, string | boolean>;
  error?: string;
  /** The field the error names, marked invalid. */
  field?: string;
}

/** Whether a row holds anything typed (toggles alone do not count). */
export function filled(r: Row): boolean {
  return Object.values(r.v).some((x) => typeof x === 'string' && x.trim() !== '');
}

/** A row's request body; null and a message when a required field is empty. */
export function bodyOf(kind: Kind, r: Row): { body: Record<string, unknown> } | { missing: RowField } {
  const body: Record<string, unknown> = { ...DEFAULTS[kind] };
  for (const f of ROW_FIELDS[kind]) {
    const x = r.v[f.key];
    if (f.type === 'toggle') body[f.key] = !!x;
    else if (f.type === 'words') body[f.key] = String(x ?? '').split(/\s+/).filter(Boolean);
    else {
      const t = String(x ?? '').trim();
      if (f.required && !t) return { missing: f };
      body[f.key] = t;
    }
  }
  return { body };
}

/**
 * /users/new, /groups/new, /folders/new, /clients/new (design Decision 15): bulk creation. First the
 * folder, among those the caller holds `create` on (`?folder=` preselects one); then one row per new
 * object, an empty row always last to add another; one Create sends each row in turn. A created row
 * leaves the table, a refused one stays with its error. Confidential clients' secrets are shown once.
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
      <div class="page-title"><span class="big-ico" [class]="'big-ico k-' + kind()" aria-hidden="true"><idp-icon [name]="icon()" /></span><h1>New {{ plural() }}</h1></div>
    </idp-page-head>
    <div class="kit-stack">
    @for (s of secrets(); track s.name) {
      <section class="kit-section">
        <h2>Client {{ s.name }} created</h2>
        <idp-secret-box [secret]="s.secret" (done)="dismissSecret(s.name)" />
      </section>
    }
    <section class="card flush rows-card" [class.off]="!folder()">
        <div class="folder">
          <span class="col-label" id="create-folder">Folder<span class="req" aria-hidden="true">*</span></span>
          <div class="folder-pick" aria-labelledby="create-folder">
            @if (folder(); as f) {
              <div class="picked">
                <idp-chip [obj]="f" size="inline" [link]="false" />
                @if (!created().length) {
                  <button type="button" class="icon-btn" aria-label="Select another folder" title="Select another folder" (click)="folder.set(null)"><idp-icon name="x" /></button>
                }
              </div>
            } @else {
              <idp-picker label="Select folder" placeholder="Select folder…" [kinds]="['folder']" need="create"
                refusal="You may not create objects here" emptyText="There is no folder you may create in." (picked)="folder.set($event)" />
            }
            @if (folderError(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
          </div>
        </div>
        @if (created().length) {
          <p class="done">Created: @for (c of created(); track c.id) { <idp-chip size="inline" [obj]="c" /> }</p>
        }
        <div class="grid" role="table" [attr.aria-label]="'New ' + plural()" [style.--cols]="cols()">
          <div class="head" role="row">
            @for (f of fields(); track f.key) { <span role="columnheader">{{ f.label }}@if (f.required) {<span class="req" aria-hidden="true">*</span>}</span> }
            <span></span>
          </div>
          @for (r of rows(); track r.id; let i = $index; let last = $last) {
            <div class="line" role="row" [class.bad]="!!r.error">
              @for (f of fields(); track f.key) {
                <span role="cell">
                  @if (f.type === 'toggle') {
                    <idp-toggle [checked]="!!r.v[f.key]" [disabled]="!folder()" [label]="f.label + ', row ' + (i + 1)" (changed)="set(r, f.key, $event)" />
                  } @else {
                    <input [type]="f.type === 'email' ? 'email' : 'text'" [disabled]="!folder()" [value]="r.v[f.key] ?? ''" [attr.aria-label]="f.label + ', row ' + (i + 1)"
                      [attr.aria-invalid]="r.field === f.key ? true : null" (input)="set(r, f.key, value($event))" />
                  }
                </span>
              }
              <span role="cell">
                @if (!last) {
                  <button type="button" class="icon-btn" [attr.aria-label]="'Remove row ' + (i + 1)" title="Remove row" (click)="remove(r)"><idp-icon name="x" /></button>
                }
              </span>
              @if (r.error) { <p class="kit-field-error err" role="alert">{{ r.error }}</p> }
            </div>
          }
        </div>
        <div class="foot">
          @if (kind() === 'user') {
            <idp-toggle [checked]="sendLink()" [disabled]="!folder()" (changed)="sendLink.set($event)">Email each new user a link to set a password</idp-toggle>
          }
          <span class="grow"></span>
          <div class="form-foot">
            <button type="button" class="ghost" (click)="leave()">Cancel</button>
            <button type="button" class="primary" [disabled]="busy() || !count() || !folder()" (click)="create()">
              <idp-icon name="plus" /> Create{{ count() > 1 ? ' ' + count() : '' }}
            </button>
          </div>
        </div>
      </section>
    </div>
  `,
  styles: `
    .rows-card.off .head > span { opacity: 0.55; }
    .folder { padding: var(--space-5); margin-bottom: var(--space-3); border-bottom: 1px solid var(--color-border); }
    .folder-pick { display: flex; flex-direction: column; gap: var(--space-2); }
    .folder-pick .kit-msg { margin: 0; }
    .folder idp-picker { max-width: 28rem; }
    .picked { display: flex; align-items: center; gap: var(--space-2); height: var(--control-height); }
    .folder-pick { min-height: var(--control-height); }
    .grid { display: grid; grid-template-columns: var(--cols); column-gap: var(--space-2); padding: 0 var(--space-5); }
    .head, .line { display: contents; }
    .col-label { display: block; }
    .head > span, .col-label { padding-bottom: var(--space-1); font-size: var(--font-size-xs); font-weight: 600; letter-spacing: 0.06em; text-transform: uppercase; color: var(--color-text-muted); }
    .line > span { display: flex; align-items: center; padding: var(--space-1) 0; }
    .line input { height: 2rem; }
    .err { grid-column: 1 / -1; margin: 0 0 var(--space-2); }
    .done { padding: 0 var(--space-5) var(--space-3); display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); margin: 0; color: var(--color-text-muted); font-size: var(--font-size-s); }
    .foot { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-3); padding: var(--space-4) var(--space-5); }
    .grow { flex: 1; }
    @media (max-width: 48rem) { .grid { grid-template-columns: 1fr; padding: 0 var(--space-4); } .head { display: none; } }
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
  protected readonly rows = signal<Row[]>([]);
  protected readonly created = signal<Created[]>([]);
  protected readonly secrets = signal<{ name: string; secret: string }[]>([]);
  protected readonly busy = signal(false);
  protected readonly sendLink = signal(true);
  protected readonly fields = computed(() => ROW_FIELDS[this.kind()]);
  protected readonly plural = computed(() => PLURAL[this.kind()]);
  protected readonly title = computed(() => TITLE[this.kind()]);
  protected readonly icon = computed(() => KIND_ICON[this.kind()]);
  protected readonly cols = computed(() => this.fields().map((f) => (f.type === 'toggle' ? 'auto' : 'minmax(8rem, 1fr)')).join(' ') + ' 2rem');
  protected readonly count = computed(() => this.rows().filter(filled).length);
  private seq = 0;

  constructor() {
    effect(() => {
      this.kind();
      untracked(() => this.rows.set([this.blank()]));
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

  private blank(): Row {
    return { id: ++this.seq, v: {} };
  }

  /** The last row stays empty: typing into it adds another. */
  private withTrailing(rows: Row[]): Row[] {
    const last = rows.at(-1);
    return !last || filled(last) ? [...rows, this.blank()] : rows;
  }

  protected value(e: Event): string {
    return (e.target as HTMLInputElement).value;
  }

  protected set(r: Row, key: string, v: string | boolean): void {
    this.rows.update((rows) =>
      this.withTrailing(rows.map((x) => (x.id === r.id ? { ...x, v: { ...x.v, [key]: v }, ...(x.field === key ? { error: undefined, field: undefined } : {}) } : x))),
    );
  }

  protected remove(r: Row): void {
    this.rows.update((rows) => this.withTrailing(rows.filter((x) => x.id !== r.id)));
  }

  protected async create(): Promise<void> {
    const f = this.folder();
    if (!f || this.busy()) return;
    const kind = this.kind();
    this.notices.clear();
    this.busy.set(true);
    const notes: string[] = [];
    for (const r of this.rows().filter(filled)) {
      const b = bodyOf(kind, r);
      if ('missing' in b) {
        this.mark(r, `${b.missing.label} is required.`, b.missing.key);
        continue;
      }
      try {
        const { secret, ...obj } = await this.api.create(f.id, kind, b.body);
        const c = obj as Created;
        this.created.update((cs) => [...cs, c]);
        this.rows.update((rows) => rows.filter((x) => x.id !== r.id));
        if (secret) this.secrets.update((s) => [...s, { name: c.name, secret }]);
        if (c.kind === 'user' && this.sendLink()) notes.push(await this.link(c));
      } catch (err) {
        const e = apiError(err);
        this.mark(r, e.message, e.field);
      }
    }
    this.busy.set(false);
    this.rows.update((rows) => this.withTrailing(rows));
    void this.store.invalidate(f.id);
    const failed = this.rows().some((r) => r.error);
    const made = this.created();
    const hidden = made.filter((c) => !can(c, 'read')).map((c) => c.name);
    const text = [
      made.length ? `Created ${made.map((c) => c.name).join(', ')}.` : '',
      hidden.length ? `You cannot see ${hidden.join(', ')}: ask an administrator of ${displayName(f)} for access.` : '',
      ...notes.filter(Boolean),
    ].filter(Boolean).join(' ');
    if (!failed && !this.secrets().length && made.length) {
      this.notices.carry(text);
      this.leave();
    } else if (text) {
      this.notices.say(text);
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

  private mark(r: Row, error: string, field?: string): void {
    this.rows.update((rows) => rows.map((x) => (x.id === r.id ? { ...x, error, field } : x)));
  }

  protected dismissSecret(name: string): void {
    this.secrets.update((s) => s.filter((x) => x.name !== name));
    if (!this.secrets().length && !this.rows().some((r) => r.error)) this.leave();
  }

  /** Back to the folder it started from (`?folder=`), else to the list. */
  protected leave(): void {
    const id = this.folderId();
    void this.router.navigate(id ? ['/objects', id, 'attributes'] : ['/', this.plural()]);
  }
}
