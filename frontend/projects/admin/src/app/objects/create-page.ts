import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Combobox, Icon, KitFormFoot, type IconName, Notice, PageHead, Toggle } from '@pico/pico-uikit';
import { AdminApi, type Created, type Kind, type ListObj, failureOf } from './admin-api';
import { PLURAL, can, displayName } from './rules';
import { type AdminKey, t } from '../i18n/messages';

/** The icon of each kind of new object. */
const ICONS = { folder: 'folder', user: 'user', group: 'users', client: 'app' } satisfies Record<Kind, IconName>;
/** The text key of each kind's list title and new-object heading. */
const TITLES = { folder: 'admin.title.folder', user: 'admin.title.user', group: 'admin.title.group', client: 'admin.title.client' } satisfies Record<Kind, AdminKey>;
const HEADINGS = {
  folder: 'admin.create.title_folder',
  user: 'admin.create.title_user',
  group: 'admin.create.title_group',
  client: 'admin.create.title_client',
} satisfies Record<Kind, AdminKey>;

/** One field of the create form. */
interface CreateField {
  key: string;
  label: AdminKey;
  type: 'email' | 'text' | 'toggle';
  required?: boolean;
  hint?: AdminKey;
}

/** The few fields an object is created with: what it cannot exist without, and what cannot change later. */
const CREATE_FIELDS: Record<Kind, readonly CreateField[]> = {
  user: [
    { key: 'email', label: 'admin.field.email', type: 'email', required: true },
    { key: 'username', label: 'admin.field.username', type: 'text', required: true },
    { key: 'given_name', label: 'admin.field.given_name', type: 'text' },
    { key: 'family_name', label: 'admin.field.family_name', type: 'text' },
    { key: 'display_name', label: 'admin.field.display_name', type: 'text' },
  ],
  group: [
    { key: 'name', label: 'admin.common.name', type: 'text', required: true },
    { key: 'description', label: 'admin.common.description', type: 'text' },
  ],
  folder: [
    { key: 'name', label: 'admin.common.name', type: 'text', required: true },
    { key: 'description', label: 'admin.common.description', type: 'text' },
  ],
  client: [
    { key: 'client_id', label: 'admin.create_page.client_id', type: 'text', required: true },
    { key: 'display_name', label: 'admin.field.display_name', type: 'text' },
    { key: 'confidential', label: 'admin.create_page.confidential', type: 'toggle', hint: 'admin.create_page.confidential_hint' },
  ],
};

/** Values a new object starts with, beyond what the form sets. */
const DEFAULTS: Partial<Record<Kind, Record<string, unknown>>> = {
  client: { grant_types: ['authorization_code', 'refresh_token'] },
};

/** The user's fields guessed from the email address: a.b@foo gives a.b as the username, a as the given name, b as the family name. */
function guessFromEmail(email: string): Record<'username' | 'given_name' | 'family_name', string> {
  const local = email.trim().split('@')[0];
  const dot = local.indexOf('.');
  return {
    username: local,
    given_name: dot < 0 ? local : local.slice(0, dot),
    family_name: dot < 0 ? '' : local.slice(dot + 1),
  };
}

/** A user's display name: the given name and the family name, separated by a space. */
function displayOf(given: unknown, family: unknown): string {
  return [given, family].map((x) => String(x ?? '').trim()).filter(Boolean).join(' ');
}

/**
 * /folders/new, /users/new, /groups/new, /clients/new (route data `kind`): one new object. First the folder, among
 * those the caller may create in (`?folder=` starts with one); then the few fields it is created with. Create opens
 * the new object's page. A confidential client's secret is shown here once, before the page opens.
 */
@Component({
  selector: 'idp-create-page',
  imports: [Combobox, Icon, KitFormFoot, Notice, PageHead, RouterLink, Toggle],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kit-page-head>
      <nav class="kit-crumbs" [attr.aria-label]="t('admin.list.location')">
        <ol>
          <li><a [routerLink]="['/', plural()]">{{ t(TITLES[kind()]) }}</a></li>
          <li><span aria-current="page">{{ t('admin.create.new') }}</span></li>
        </ol>
      </nav>
      <div class="kit-page-heading">
        <span class="kit-big-ico" [class]="'kit-big-ico kit-k-' + kind()" aria-hidden="true"><kit-icon [name]="icon()" /></span>
        <h1>{{ t(HEADINGS[kind()]) }}</h1>
      </div>
      <div class="kit-ph-notice">
        @if (folderError(); as e) { <kit-notice tone="bad">{{ e }}</kit-notice> }
      </div>
    </kit-page-head>

    @if (done(); as d) {
      <section class="kit-card">
        <div class="kit-card-body-padded">
          @if (d.secret) {
            <p><strong>{{ t('admin.create_page.secret_title') }}</strong></p>
            <p>{{ t('admin.create_page.secret_once') }}</p>
            <p><code>{{ d.secret }}</code></p>
          }
          @if (d.note) { <kit-notice tone="warn">{{ d.note }}</kit-notice> }
          <p><a class="kit-btn primary" [routerLink]="['/objects', d.obj.id, 'attributes']">{{ t('admin.list.open_title') }}</a></p>
        </div>
      </section>
    } @else {
      <section class="kit-card">
        <form class="kit-card-body-padded create-form" (submit)="$event.preventDefault(); create()">
          <fieldset class="kit-fieldset kit-form-section">
            <legend>{{ t('admin.create_page.section_where') }}</legend>
            <div class="kit-form-row split">
              <div class="kit-form-label">
                <label class="kit-label" for="create-folder">{{ t('admin.create_page.folder_label') }} <span class="kit-required" aria-hidden="true">*</span></label>
                <p class="kit-field-hint">{{ t('admin.create_page.folder_hint') }}</p>
              </div>
              <kit-combobox inputId="create-folder" [label]="t('admin.create_page.folder_label')" [placeholder]="t('admin.create_page.folder_placeholder')"
                [listLabel]="t('admin.title.folder')" [noMatch]="t('admin.create_page.folder_none')" [clearLabel]="t('admin.create_page.folder_clear')" [minLength]="0"
                [lookUp]="lookUpFolders" [textOf]="folderText" [(query)]="folderQuery"
                (picked)="pickFolder($event)" (cleared)="folder.set(null)" [required]="true" />
            </div>
          </fieldset>

          <div class="create-sections" [class.pair]="kind() === 'user'">
            @for (g of groups(); track g.title) {
              <fieldset class="kit-fieldset kit-form-section">
                <legend>{{ t(g.title) }}</legend>
                @for (row of g.rows; track $index) {
                  <div class="kit-form-blocks">
                    @for (f of row; track f.key) {
                      <div class="kit-form-block" [class.wide]="row.length === 1">
                        @if (f.type === 'toggle') {
                          <div class="kit-form-row split">
                            <div class="kit-form-label">
                              <span class="kit-label">{{ t(f.label) }}</span>
                              @if (f.hint) { <p class="kit-field-hint">{{ t(f.hint) }}</p> }
                            </div>
                            <kit-toggle [checked]="!!values()[f.key]" [disabled]="!folder()" (changed)="set(f.key, $event)">{{ t(f.label) }}</kit-toggle>
                          </div>
                        } @else {
                          <div class="kit-form-row split">
                            <label class="kit-label" [attr.for]="'new-' + f.key">{{ t(f.label) }}@if (f.required) { <span class="kit-required" aria-hidden="true">*</span> }</label>
                            <div>
                              <input [id]="'new-' + f.key" [type]="f.type" [required]="!!f.required" [disabled]="!folder()"
                                [value]="text(f.key)" [attr.aria-invalid]="field() === f.key ? true : null"
                                [attr.aria-describedby]="field() === f.key ? 'new-' + f.key + '-error' : null" (input)="set(f.key, value($event))" />
                              @if (field() === f.key && error(); as e) { <p class="kit-field-error" [id]="'new-' + f.key + '-error'">{{ e }}</p> }
                            </div>
                          </div>
                        }
                      </div>
                    }
                  </div>
                }
                @if (g.hint) { <p class="kit-field-hint">{{ t(g.hint) }}</p> }
              </fieldset>
            }
          </div>

          @if (error(); as e) { @if (!field()) { <kit-notice tone="bad">{{ e }}</kit-notice> } }
          <kit-form-foot [dirty]="dirty()" [cancelLabel]="t('admin.common.cancel')" [question]="t('admin.create_page.discard_question')"
            [keepLabel]="t('admin.create_page.keep_editing')" [discardLabel]="t('admin.create_page.discard')" [submitLabel]="t('admin.common.create')" (cancelled)="leave()" />
        </form>
      </section>
    }
  `,
  styles: `
    /* One card, no title bar: the sections are the form's headings. The parent folder comes first, then the sections. */
    .create-form { display: flex; flex-direction: column; gap: var(--space-5); }
    .create-form .kit-form-section { margin-top: 0; }
    .create-sections { display: grid; gap: var(--space-5); }
    /* A user's two sections side by side; a narrow viewport stacks them. */
    .create-sections.pair { grid-template-columns: repeat(2, minmax(0, 1fr)); }
    /* Stacks at 60rem: two side-by-side sections need room for a label and a field each. */
    @media (max-width: 60rem) { .create-sections.pair { grid-template-columns: minmax(0, 1fr); } }
    .create-form input { width: 100%; }
    /* The kit gives a combobox a 16rem flex basis for rows; here it would stretch to that height. */
    .create-form kit-combobox { display: block; width: 100%; max-width: none; flex: none; }
  `,
})
export class CreatePage {
  protected readonly t = t;
  protected readonly TITLES = TITLES;
  protected readonly HEADINGS = HEADINGS;
  private readonly api = inject(AdminApi);
  private readonly router = inject(Router);

  /** From the route's data. */
  readonly kind = input.required<Kind>();
  /** `?folder=`: the folder to start with. */
  readonly folderId = input<string>('', { alias: 'folder' });

  protected readonly plural = computed(() => PLURAL[this.kind()]);
  protected readonly icon = computed(() => ICONS[this.kind()]);
  /**
   * The fields in their sections, as rows of blocks: the fields of one row sit side by side, a row of one is full width.
   * A user has an Account section (email, username) and a Name section; the other kinds have one Details section.
   */
  protected readonly groups = computed<{ title: AdminKey; rows: readonly (readonly CreateField[])[]; hint?: AdminKey }[]>(() => {
    const k = this.kind();
    const f = CREATE_FIELDS[k];
    const one = (fs: readonly CreateField[]) => fs.map((x) => [x]);
    if (k === 'user')
      return [
        { title: 'admin.field.account', rows: one(f.slice(0, 2)), hint: 'admin.create_page.sign_in_hint' },
        { title: 'admin.common.name', rows: one(f.slice(2)) },
      ];
    // A client's ID and display name sit side by side; the confidential toggle has a row of its own.
    if (k === 'client') return [{ title: 'admin.audit.details', rows: [f.slice(0, 2), f.slice(2)] }];
    return [{ title: 'admin.audit.details', rows: one(f) }];
  });

  protected readonly folder = signal<ListObj | null>(null);
  protected readonly folderQuery = signal('');
  protected readonly folderError = signal<string | null>(null);
  protected readonly values = signal<Record<string, string | boolean>>({});
  protected readonly error = signal<string | null>(null);
  /** The field the failure names, marked invalid. */
  protected readonly field = signal<string | null>(null);
  protected readonly busy = signal(false);
  protected readonly done = signal<{ obj: Created; secret?: string; note?: string } | null>(null);

  /** Fields typed into: an email no longer overwrites them with its guess. */
  private readonly touched = new Set<string>();
  protected readonly dirty = computed(() => Object.keys(this.values()).length > 0);

  protected readonly lookUpFolders = (q: string) =>
    this.api.search(q, { kinds: ['folder'], permission: 'create', limit: 10 }).then((p) => p.items);

  protected readonly folderText = (o: ListObj): string =>
    [...(o.path ?? []).map((p) => displayName({ name: p.name, kind: 'folder' })), displayName(o)].join(' › ');

  constructor() {
    effect(() => {
      this.kind();
      untracked(() => {
        this.values.set({});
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
            else this.folderError.set(t('admin.create_page.folder_not_allowed', { name: displayName(f) }));
          },
          () => this.folderError.set(t('admin.create_page.create_failed')),
        );
      });
    });
  }

  protected pickFolder(o: ListObj): void {
    this.folder.set(o);
    this.folderError.set(null);
  }

  protected value(e: Event): string {
    return (e.target as HTMLInputElement).value;
  }

  protected text(key: string): string {
    const v = this.values()[key];
    return typeof v === 'string' ? v : '';
  }

  protected set(key: string, x: string | boolean): void {
    this.touched.add(key);
    this.values.update((v) => {
      const next = { ...v, [key]: x };
      if (this.kind() === 'user' && key === 'email') {
        for (const [k, g] of Object.entries(guessFromEmail(String(x)))) if (!this.touched.has(k)) next[k] = g;
      }
      if (this.kind() === 'user' && !this.touched.has('display_name')) next['display_name'] = displayOf(next['given_name'], next['family_name']);
      return next;
    });
    if (this.field() === key) {
      this.field.set(null);
      this.error.set(null);
    }
  }

  /** The body of the request, or the first required field left empty. */
  private body(): { body: Record<string, unknown> } | { missing: CreateField } {
    const body: Record<string, unknown> = { ...DEFAULTS[this.kind()] };
    const v = this.values();
    for (const f of CREATE_FIELDS[this.kind()]) {
      const x = v[f.key];
      if (f.type === 'toggle') {
        body[f.key] = !!x;
      } else {
        const s = String(x ?? '').trim();
        if (f.required && !s) return { missing: f };
        body[f.key] = s;
      }
    }
    return { body };
  }

  protected async create(): Promise<void> {
    if (this.busy()) return;
    const f = this.folder();
    if (!f) {
      this.error.set(t('admin.create_page.folder_required'));
      return;
    }
    const b = this.body();
    if ('missing' in b) {
      this.error.set(t('admin.attr.required', { label: t(b.missing.label) }));
      this.field.set(b.missing.key);
      return;
    }
    this.error.set(null);
    this.field.set(null);
    this.busy.set(true);
    try {
      const { secret, ...rest } = await this.api.create(f.id, this.kind(), b.body);
      const obj = rest as Created;
      let note: string | undefined;
      if (obj.kind === 'user' && can(obj, 'credentials')) {
        try {
          await this.api.sendSignIn(obj.id);
        } catch {
          note = t('admin.create_page.send_link_failed');
        }
      }
      if (secret || note) this.done.set({ obj, secret, note });
      else void this.router.navigate(['/objects', obj.id, 'attributes']);
    } catch (err) {
      const e = failureOf(err);
      this.error.set(t('admin.create_page.create_failed'));
      this.field.set(e.field ?? null);
    } finally {
      this.busy.set(false);
    }
  }

  /** Back to the folder it started from (`?folder=`), else to the list. */
  protected leave(): void {
    const id = this.folderId();
    void this.router.navigate(id ? ['/objects', id, 'attributes'] : ['/', this.plural()]);
  }
}
