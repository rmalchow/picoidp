import { ChangeDetectionStrategy, Component, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { NgTemplateOutlet } from '@angular/common';
import { MultiValue, Notice, Toggle } from '@pico/pico-uikit';
import { autoClearNotice, noticeTone } from '../notices';
import { AdminApi, type ClientObj, type DirObject, type Kind, failureOf } from './admin-api';
import { ObjectClientLogo } from './object-client-logo';
import { can, day, fromDateInput, patchOf } from './rules';
import { type AdminKey, t } from '../i18n/messages';

type FieldType = 'text' | 'email' | 'textarea' | 'toggle' | 'date' | 'lines' | 'checks' | 'radio' | 'readonly' | 'icon';

/** One choice of a checkbox or radio group. */
interface Choice {
  value: string;
  label: AdminKey;
  hint?: AdminKey;
  /** A sample value in the form's own format, shown on a radio card. */
  example?: string;
}

interface Field {
  key: string;
  label: AdminKey;
  type: FieldType;
  required?: boolean;
  hint?: AdminKey;
  /** Shares its row with the field before it: the two sit side by side as blocks. */
  beside?: boolean;
  /** The choices of a `checks` (several) or `radio` (one) field. */
  options?: readonly Choice[];
}

/** A titled group of fields; a section without a title is shown without a heading. */
interface Section {
  title?: AdminKey;
  fields: readonly Field[];
}

const GRANTS: readonly Choice[] = [
  { value: 'authorization_code', label: 'admin.object_attributes.authorization_code' },
  { value: 'refresh_token', label: 'admin.object_attributes.refresh_token', hint: 'admin.object_attributes.refresh_token_hint' },
  { value: 'client_credentials', label: 'admin.object_attributes.client_credentials', hint: 'admin.object_attributes.client_credentials_hint' },
  { value: 'urn:ietf:params:oauth:grant-type:device_code', label: 'admin.object_attributes.device_code', hint: 'admin.object_attributes.device_code_hint' },
];
const FORMATS: readonly Choice[] = [
  { value: 'name', label: 'admin.object_attributes.names', hint: 'admin.object_attributes.names_hint', example: 'Sales' },
  { value: 'path', label: 'admin.object_attributes.paths', hint: 'admin.object_attributes.paths_hint', example: '/Company/Sales' },
];
const METHODS: readonly Choice[] = [
  { value: 'totp', label: 'admin.field.totp' },
  { value: 'passkey', label: 'admin.field.passkey' },
];

/** The attributes each kind shows and edits, in sections and rows. A readonly field is shown only. */
const SECTIONS: Record<Kind, readonly Section[]> = {
  folder: [
    {
      fields: [
        { key: 'name', label: 'admin.common.name', type: 'text', required: true },
        { key: 'description', label: 'admin.common.description', type: 'textarea' },
      ],
    },
  ],
  user: [
    {
      fields: [
        { key: 'username', label: 'admin.field.username', type: 'text', required: true },
        { key: 'email', label: 'admin.field.email', type: 'email', required: true },
        { key: 'display_name', label: 'admin.field.display_name', type: 'text' },
        { key: 'given_name', label: 'admin.field.given_name', type: 'text' },
        { key: 'family_name', label: 'admin.field.family_name', type: 'text', beside: true },
        { key: 'enabled', label: 'admin.common.enabled', type: 'toggle' },
        { key: 'expires_at', label: 'admin.object_attributes.expires_on', type: 'date', hint: 'admin.object_attributes.expires_hint' },
      ],
    },
  ],
  group: [
    {
      fields: [
        { key: 'name', label: 'admin.common.name', type: 'text', required: true },
        { key: 'description', label: 'admin.common.description', type: 'textarea' },
      ],
    },
  ],
  client: [
    {
      title: 'admin.object_attributes.identity',
      fields: [
        { key: 'client_id', label: 'admin.create_page.client_id', type: 'readonly' },
        { key: 'display_name', label: 'admin.field.display_name', type: 'text', beside: true },
        { key: 'confidential', label: 'admin.object_attributes.client_type', type: 'readonly' },
        { key: 'logo_url', label: 'admin.logo.title', type: 'icon', hint: 'admin.object_client_logo.where' },
      ],
    },
    {
      title: 'admin.object_attributes.urls',
      fields: [
        { key: 'launch_url', label: 'admin.object_attributes.launch_url', type: 'text', hint: 'admin.object_attributes.launch_url_hint' },
        { key: 'redirect_uris', label: 'admin.object_attributes.redirect_uris', type: 'lines', hint: 'admin.object_attributes.redirect_uris_hint' },
        { key: 'post_logout_redirect_uris', label: 'admin.object_attributes.post_logout_redirect_uris', type: 'lines', hint: 'admin.object_attributes.redirect_uris_hint' },
      ],
    },
    {
      title: 'admin.object_attributes.protocol',
      fields: [
        { key: 'grant_types', label: 'admin.field.grant_types', type: 'checks', options: GRANTS },
        { key: 'send_groups', label: 'admin.object_attributes.send_groups', type: 'toggle', hint: 'admin.object_attributes.send_groups_hint' },
        { key: 'groups_format', label: 'admin.object_attributes.groups_format', type: 'radio', options: FORMATS },
        { key: 'ask_every_time', label: 'admin.object_attributes.ask_every_time', type: 'toggle', hint: 'admin.object_attributes.ask_every_time_hint' },
        { key: 'implicit_consent', label: 'admin.object_attributes.implicit_consent', type: 'toggle', hint: 'admin.object_attributes.implicit_consent_hint' },
        { key: 'require_pkce', label: 'admin.field.require_pkce', type: 'toggle', hint: 'admin.object_attributes.require_pkce_hint' },
      ],
    },
    {
      title: 'admin.object_attributes.signin_requirement',
      fields: [
        { key: 'require_second_factor', label: 'admin.field.require_second_factor', type: 'toggle' },
        { key: 'second_factor_methods', label: 'admin.field.methods', type: 'checks', hint: 'admin.object_attributes.methods_hint', options: METHODS },
        { key: 'require_user_verification', label: 'admin.object_attributes.require_user_verification', type: 'toggle' },
        { key: 'refuse_passkey_alone', label: 'admin.object_attributes.refuse_passkey_alone', type: 'toggle' },
        { key: 'refuse_mail_fallback', label: 'admin.object_attributes.refuse_mail_fallback', type: 'toggle' },
      ],
    },
  ],
};

/** The fields of a kind, in order, without their sections. */
function fieldsOf(kind: Kind): readonly Field[] {
  return SECTIONS[kind].flatMap((s) => s.fields);
}

type Values = Record<string, string | boolean | string[]>;

/** The fields as rows: a field marked `beside` joins the row of the field before it. */
function rowsOf(fields: readonly Field[]): Field[][] {
  return fields.reduce<Field[][]>((rows, f) => {
    if (f.beside) rows[rows.length - 1].push(f);
    else rows.push([f]);
    return rows;
  }, []);
}

/** The form's values of an object: text, a date as yyyy-mm-dd, a list as its values, a choice as its value. */
function valuesOf(obj: DirObject, fields: readonly Field[]): Values {
  const raw = obj as unknown as Record<string, unknown>;
  const out: Values = {};
  for (const f of fields) {
    const v = raw[f.key];
    if (f.type === 'toggle') out[f.key] = !!v;
    else if (f.type === 'date') out[f.key] = day(v as string | null);
    else if (f.type === 'lines' || f.type === 'checks') out[f.key] = Array.isArray(v) ? (v as string[]) : [];
    else out[f.key] = String(v ?? '');
  }
  return out;
}

/** The request body of the editable fields, as the API takes it. */
function bodyOf(values: Values, fields: readonly Field[]): Record<string, unknown> {
  const body: Record<string, unknown> = {};
  for (const f of fields) {
    if (f.type === 'readonly' || f.type === 'icon') continue;
    const v = values[f.key];
    if (f.type === 'toggle') body[f.key] = !!v;
    else if (f.type === 'date') body[f.key] = fromDateInput(String(v));
    else if (f.type === 'lines') body[f.key] = (v as string[]).map((s) => s.trim()).filter(Boolean);
    else if (f.type === 'checks') body[f.key] = (f.options ?? []).map((o) => o.value).filter((x) => (v as string[]).includes(x));
    else body[f.key] = String(v).trim();
  }
  return body;
}

/**
 * The attributes of an object: display mode first, read only, with the values where their fields sit; Edit in the
 * card's title bar opens the same rows for editing (USAGE section 9). Only the changed fields are sent.
 */
@Component({
  selector: 'idp-object-attributes',
  imports: [MultiValue, NgTemplateOutlet, Notice, Toggle, ObjectClientLogo],
  changeDetection: ChangeDetectionStrategy.OnPush,
  styles: `
    /* The sections are fieldsets with a heading; their rows are split rows, and two fields sit side by side. */
    .attributes-form { display: flex; flex-direction: column; gap: var(--space-5); }
    .attributes-form > .kit-form-section { margin-top: 0; }
    .attributes-form .kit-fieldset { gap: var(--space-4); }
    .attributes-form input, .attributes-form textarea { width: 100%; }
    .attributes-form .kit-choice > input { width: 1.125rem; }
    /* A checklist or a radio group: its options flow in a row and wrap. */
    .attributes-form .idp-formats { width: max-content; max-width: 100%; }
    /* A single field's row is split like the theme card: a narrow label, the value takes the rest. */
    .attributes-form .kit-form-block.wide .kit-form-row.split { grid-template-columns: minmax(8rem, 1fr) minmax(0, 3fr); }
    /* A missing value: muted and italic, apart from the values. */
    /* A one-line value is as tall as the field that replaces it in edit mode, and its text sits where the input's text does, so the row keeps its height and the label its place. */
    /* A list's lines in display: the kit's own row metrics, so each line is as tall as its row in edit mode. */
    .attributes-form .idp-options { display: flex; flex-direction: row; flex-wrap: wrap; align-items: flex-start; gap: var(--space-2) var(--space-5); }
    .attributes-form .idp-options > .kit-choice { width: auto; }
    .idp-lines { margin: 0; padding: 0; list-style: none; }
    .idp-single { min-height: var(--control-height); display: flex; flex-direction: column; justify-content: center; }
    /* Display mode: a checked box is enabled but locked, an unchecked one is disabled. */
    .attributes-form .kit-choice input:disabled:checked { opacity: 1; }
    /* Below 60rem the two-field pair stacks; at 60rem and wider it sits side by side (the kit joins blocks at 36rem). */
    @container kit-card (max-width: 60rem) {
      .attributes-form .kit-form-block:not(.wide) { flex: 1 1 100%; }
    }
    /* Each label and its value take half of a block, not the kit's quarter and three quarters. Below 30rem the kit stacks them. */
    @container kit-form-block (min-width: 30.01rem) {
      .attributes-form .kit-form-row.split { grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); }
    }
  `,
  template: `
    <section class="kit-card">
      <div class="kit-card-head">
        <div class="kit-bar-start"><h2>{{ t(cardTitle()) }}</h2></div>
        <div class="kit-bar-end">
          @if (!editing()) {
            @if (canWrite()) { <button type="button" class="kit-btn" (click)="startEdit()">{{ t('admin.common.edit') }}</button> }
          } @else {
            @if (dirty()) { <span class="kit-pill warn">{{ t('admin.object_attributes.unsaved') }}</span> }
            <button type="button" class="kit-btn ghost" (click)="cancel()">{{ t('admin.common.cancel') }}</button>
            <button type="button" class="kit-btn primary" [disabled]="!dirty() || busy()" (click)="save()">{{ t('admin.common.save') }}</button>
          }
        </div>
      </div>
      <form class="kit-card-body-padded attributes-form" (submit)="$event.preventDefault(); save()">
        @if (notice(); as n) { <kit-notice tone="ok">{{ n }}</kit-notice> }
        @if (error(); as e) { @if (!field()) { <kit-notice tone="bad">{{ e }}</kit-notice> } }
        @for (sec of sections(); track $index) {
          <fieldset class="kit-fieldset" [class.kit-form-section]="!!sec.title">
            @if (sec.title) { <legend>{{ t(sec.title) }}</legend> }
            @for (row of sec.rows; track $index) {
              <div class="kit-form-blocks">
                @for (f of row; track f.key) {
                  <div class="kit-form-block" [class.wide]="row.length === 1">
                    <div class="kit-form-row split">
                      <ng-template #formatCards let-disabled="disabled">
                        <div class="kit-tiles idp-formats" role="radiogroup" [attr.aria-labelledby]="'attr-' + f.key + '-label'">
                          @for (o of f.options ?? []; track o.value) {
                            <label class="kit-tile">
                              <input type="radio" [attr.name]="'attr-' + f.key" [value]="o.value" [checked]="values()[f.key] === o.value"
                                [disabled]="disabled" (change)="set(f.key, o.value)" />
                              <span class="kit-tile-title">{{ t(o.label) }}</span>
                              @if (o.hint) { <span class="kit-tile-note">{{ t(o.hint) }}</span> }
                              @if (o.example) { <code class="kit-tile-note">{{ o.example }}</code> }
                            </label>
                          }
                        </div>
                      </ng-template>
                      <ng-template #label>
                        @if (editing() && f.type !== 'readonly' && f.type !== 'checks' && f.type !== 'radio' && f.type !== 'icon') {
                          <label class="kit-label" [attr.for]="'attr-' + f.key">{{ t(f.label) }}@if (f.required) { <span class="kit-required" aria-hidden="true">*</span> }</label>
                        } @else {
                          <span class="kit-label" [id]="'attr-' + f.key + '-label'">{{ t(f.label) }}</span>
                        }
                      </ng-template>
                      @if (f.hint) {
                        <div class="kit-form-label">
                          <ng-container *ngTemplateOutlet="label" />
                          <p class="kit-field-hint" [id]="'attr-' + f.key + '-hint'">{{ t(f.hint) }}</p>
                        </div>
                      } @else {
                        <ng-container *ngTemplateOutlet="label" />
                      }
                      @if (f.type === 'icon') {
                        <idp-object-client-logo [obj]="asClient()" [editing]="editing()" [(file)]="iconFile" [(removing)]="iconRemove" />
                      } @else if (!editing() || f.type === 'readonly') {
                        <div [class.idp-single]="f.type !== 'textarea' && f.type !== 'lines' && f.type !== 'checks' && f.type !== 'radio'">
                          @switch (f.type) {
                            @case ('toggle') {
                              <!-- On is locked (readonly), Off is disabled: the same states as the edit form, without the words. -->
                              <kit-toggle [label]="t(f.label)" [checked]="!!values()[f.key]" [readonly]="!!values()[f.key]" [disabled]="!values()[f.key]" />
                            }
                            @case ('radio') {
                              @if (values()['send_groups']) {
                                <ng-container *ngTemplateOutlet="formatCards; context: { disabled: true }" />
                              } @else {
                                <p class="kit-field-hint">{{ t('admin.object_attributes.groups_format_off') }}</p>
                              }
                            }
                            @case ('checks') {
                              <fieldset class="kit-fieldset idp-options" [attr.aria-labelledby]="'attr-' + f.key + '-label'">
                                @for (o of f.options ?? []; track o.value) {
                                  <label class="kit-choice">
                                    <input type="checkbox" [checked]="listOf(f.key).includes(o.value)" [disabled]="true" />
                                    <span>{{ t(o.label) }}@if (o.hint) { <small>{{ t(o.hint) }}</small> }</span>
                                  </label>
                                }
                              </fieldset>
                            }
                            @case ('lines') {
                              @if (displayOf(f).length) {
                                <ul class="kit-multi-rows idp-lines">
                                  @for (line of displayOf(f); track $index) { <li class="kit-multi-row"><span class="kit-multi-text">{{ line }}</span></li> }
                                </ul>
                              } @else {
                                <div class="kit-multi-row"><span class="kit-note">{{ t('admin.object_attributes.none') }}</span></div>
                              }
                            }
                            @default {
                              @for (line of displayOf(f); track $index) { <div>{{ line }}</div> } @empty { <span class="kit-note">{{ t('admin.object_attributes.none') }}</span> }
                            }
                          }
                        </div>
                      } @else {
                        <div>
                          @switch (f.type) {
                            @case ('toggle') {
                              <kit-toggle [checked]="!!values()[f.key]" (changed)="set(f.key, $event)">{{ values()[f.key] ? t('admin.access.on') : t('admin.object_attributes.off') }}</kit-toggle>
                            }
                            @case ('lines') {
                              <kit-multi variant="list" [inputId]="'attr-' + f.key" [values]="listOf(f.key)" (valuesChange)="set(f.key, $event)"
                                [addLabel]="t('admin.object_attributes.add_address')" [removeLabel]="removeLabel" [duplicateText]="duplicateText" />
                            }
                            @case ('checks') {
                              <fieldset class="kit-fieldset idp-options" [attr.aria-labelledby]="'attr-' + f.key + '-label'">
                                @for (o of f.options ?? []; track o.value) {
                                  <label class="kit-choice">
                                    <input type="checkbox" [checked]="listOf(f.key).includes(o.value)" (change)="toggleOption(f.key, o.value, $event)" />
                                    <span>{{ t(o.label) }}@if (o.hint) { <small>{{ t(o.hint) }}</small> }</span>
                                  </label>
                                }
                              </fieldset>
                            }
                            @case ('radio') {
                              <!-- Group format is only used when groups are sent: off, a note replaces the cards. -->
                              @if (values()['send_groups']) {
                                <ng-container *ngTemplateOutlet="formatCards; context: { disabled: false }" />
                              } @else {
                                <p class="kit-field-hint">{{ t('admin.object_attributes.groups_format_off') }}</p>
                              }
                            }
                            @case ('textarea') {
                              <textarea [id]="'attr-' + f.key" rows="3" [attr.aria-describedby]="f.hint ? 'attr-' + f.key + '-hint' : null"
                                [value]="str(f.key)" (input)="set(f.key, value($event))"></textarea>
                            }
                            @default {
                              <input [id]="'attr-' + f.key" [type]="f.type === 'email' ? 'email' : f.type === 'date' ? 'date' : 'text'" [required]="!!f.required"
                                [attr.aria-describedby]="f.hint ? 'attr-' + f.key + '-hint' : null"
                                [value]="str(f.key)" [attr.aria-invalid]="field() === f.key ? true : null" (input)="set(f.key, value($event))" />
                            }
                          }
                          @if (field() === f.key && error(); as e) { <p class="kit-field-error">{{ e }}</p> }
                        </div>
                      }
                    </div>
                  </div>
                }
              </div>
            }
          </fieldset>
        }
      </form>
    </section>
  `,
})
export class ObjectAttributes {
  protected readonly t = t;
  private readonly api = inject(AdminApi);

  /** The object shown, from its page. */
  readonly obj = input.required<DirObject>();
  /** The object as the API answered the change. */
  readonly changed = output<DirObject>();

  protected readonly fields = computed(() => fieldsOf(this.obj().kind));
  /** The object as a client, for its app icon (the icon field is shown for clients only). */
  protected asClient(): ClientObj {
    return this.obj() as ClientObj;
  }
  /** A username is changed by an admin of the object only (access-control): for anyone else it is text. */
  protected readonly sections = computed(() =>
    SECTIONS[this.obj().kind].map((s) => ({
      title: s.title,
      rows: rowsOf(s.fields.map((f) => (f.key === 'username' && !can(this.obj(), 'admin') ? { ...f, type: 'readonly' as const } : f))),
    })),
  );
  /** A client's card is its identity and protocol; the other kinds' is their details. */
  protected readonly cardTitle = computed<AdminKey>(() => (this.obj().kind === 'client' ? 'admin.object_attributes.identity_protocol' : 'admin.audit.details'));
  protected readonly canWrite = computed(() => can(this.obj(), 'write'));
  protected readonly editing = signal(false);
  protected readonly values = signal<Values>({});
  private loaded: Record<string, unknown> = {};
  /** The app icon picked, or to be removed, on Save. */
  protected readonly iconFile = signal<File | null>(null);
  protected readonly iconRemove = signal(false);
  protected readonly dirty = computed(
    () => JSON.stringify(bodyOf(this.values(), this.fields())) !== JSON.stringify(this.loaded) || !!this.iconFile() || this.iconRemove(),
  );
  protected readonly busy = signal(false);
  protected readonly notice = signal<string | null>(null);
  private readonly autoClear = autoClearNotice(this.notice, noticeTone);
  protected readonly error = signal<string | null>(null);
  protected readonly field = signal<string | null>(null);
  protected readonly removeLabel = (text: string) => t('admin.attr.remove_line', { line: text });
  protected readonly duplicateText = () => t('admin.object_attributes.already_listed');

  constructor() {
    effect(() => {
      const o = this.obj();
      untracked(() => {
        this.values.set(valuesOf(o, fieldsOf(o.kind)));
        this.loaded = bodyOf(valuesOf(o, fieldsOf(o.kind)), fieldsOf(o.kind));
        this.editing.set(false);
        this.error.set(null);
      });
    });
  }

  protected str(key: string): string {
    return String(this.values()[key] ?? '');
  }

  /** The values of a list field, as the list control takes them. */
  protected listOf(key: string): string[] {
    return this.values()[key] as string[];
  }

  /** What display mode shows for a field: its lines, its chosen labels, or its text. */
  protected displayOf(f: Field): string[] {
    const v = this.values()[f.key];
    if (f.key === 'confidential') {
      const confidential = (this.obj() as unknown as { confidential?: boolean }).confidential;
      return [t(confidential ? 'admin.object_attributes.confidential' : 'admin.object_attributes.public')];
    }
    if (f.type === 'lines') return v as string[];
    if (f.options) {
      const picked: unknown[] = Array.isArray(v) ? v : [v];
      return f.options.filter((o) => picked.includes(o.value)).map((o) => t(o.label));
    }
    const s = String(v ?? '');
    return s ? [s] : [];
  }

  protected checked(key: string, value: string): boolean {
    return (this.values()[key] as string[]).includes(value);
  }

  protected toggleOption(key: string, value: string, e: Event): void {
    const on = (e.target as HTMLInputElement).checked;
    const current = this.values()[key] as string[];
    this.set(key, on ? [...current, value] : current.filter((x) => x !== value));
  }

  protected value(e: Event): string {
    return (e.target as HTMLInputElement | HTMLTextAreaElement).value;
  }

  protected set(key: string, v: string | boolean | string[]): void {
    this.values.update((x) => ({ ...x, [key]: v }));
    if (this.field() === key) this.field.set(null);
  }

  protected startEdit(): void {
    this.notice.set(null);
    this.editing.set(true);
  }

  protected cancel(): void {
    this.iconFile.set(null);
    this.iconRemove.set(false);
    this.values.set(valuesOf(this.obj(), this.fields()));
    this.editing.set(false);
    this.error.set(null);
    this.field.set(null);
  }

  protected async save(): Promise<void> {
    if (this.busy() || !this.dirty()) return;
    const body = bodyOf(this.values(), this.fields());
    const missing = this.fields().find((f) => f.required && !String(body[f.key] ?? '').trim());
    if (missing) {
      this.error.set(t('admin.attr.required', { label: t(missing.label) }));
      this.field.set(missing.key);
      return;
    }
    const patch = patchOf(this.loaded, body);
    this.busy.set(true);
    this.error.set(null);
    try {
      let updated: DirObject = this.obj();
      if (Object.keys(patch).length) updated = await this.api.patch(this.obj().id, patch);
      const icon = this.iconFile();
      if (icon) updated = await this.api.uploadClientLogo(this.obj().id, icon);
      else if (this.iconRemove()) updated = await this.api.setClientLogo(this.obj().id, '');
      this.iconFile.set(null);
      this.iconRemove.set(false);
      this.changed.emit(updated);
      this.editing.set(false);
      this.notice.set(t('admin.object_pane.saved'));
    } catch (err) {
      const e = failureOf(err);
      this.error.set(t('admin.object_attributes.save_failed'));
      this.field.set(e.field ?? null);
    } finally {
      this.busy.set(false);
    }
  }

}
