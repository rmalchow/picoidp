import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, input, output, signal } from '@angular/core';
import { type ApiError, Icon, apiError } from '@idp/kit';
import { AdminApi, type DirObject } from './admin-api';
import { Notices } from './notices';
import { day, fromDateInput, fromLocalInput, lines, numberOrNull, patchOf, toLocalInput } from './rules';

type FormValue = string | boolean | string[];

/** One attribute of an object's JSON as a form control. */
export interface Field {
  key: string;
  label: string;
  type?: 'text' | 'email' | 'url' | 'checkbox' | 'datetime' | 'date' | 'lines' | 'seconds' | 'select' | 'multi';
  options?: readonly { value: string; label: string; hide?: (form: Record<string, FormValue>) => boolean }[];
  /** Shown, never sent. */
  readonly?: boolean;
  hint?: string;
  placeholder?: string;
  /** Marked with * and required in forms. */
  required?: boolean;
  /** Shown only while editing (e.g. the inputs a computed view field stands for). */
  editOnly?: boolean;
  /** Shown only when not editing (a computed value such as a user's state). */
  viewOnly?: boolean;
  /** A URL shown as a link opening in a new tab. */
  link?: boolean;
}

function toForm(f: Field, v: unknown): FormValue {
  switch (f.type) {
    case 'checkbox':
      return !!v;
    case 'datetime':
      return toLocalInput((v as string | null) ?? null);
    case 'date':
      return day(v as string | null);
    case 'lines':
      return ((v as string[] | undefined) ?? []).join('\n');
    case 'seconds':
      return v == null ? '' : String(v);
    case 'multi':
      return [...((v as string[] | undefined) ?? [])];
    default:
      return (v as string | undefined) ?? '';
  }
}

function toApi(f: Field, v: FormValue): unknown {
  switch (f.type) {
    case 'datetime':
      return fromLocalInput(v as string);
    case 'date':
      return fromDateInput(v as string);
    case 'lines':
      return lines(v as string);
    case 'seconds':
      return numberOrNull(v as string);
    default:
      return v;
  }
}

/**
 * A section of attributes: shown read-only, edited with `write`, saved as a PATCH of only the
 * changed fields (design Decision 7). In create mode always editing, and `submit` gets every field.
 */
@Component({
  selector: 'idp-attr-form',
  imports: [DatePipe, Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="kit-section-head">
      <h2>{{ title() }}</h2>
      @if (!create() && editable()) {
        <div class="kit-form-actions">
          @if (editing()) {
            <button type="submit" [attr.form]="formId" class="primary" [disabled]="busy()"><idp-icon name="check" /> Save</button>
            <button type="button" class="ghost" (click)="cancel()" [disabled]="busy()">Cancel</button>
          } @else {
            <button type="button" (click)="edit()"><idp-icon name="edit" /> Edit</button>
          }
        </div>
      }
    </div>
    @if (generalError(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
    <form [id]="formId" class="adm-fields" novalidate (submit)="save($event)">
      @for (f of shownFields(); track f.key) {
        <div [class.wide]="editing() && (f.type === 'lines' || f.type === 'multi')" [class.span2]="!editing() && long(f)">
          @if (editing() && !f.readonly) {
            @switch (f.type) {
              @case ('checkbox') {
                <label class="check"><input type="checkbox" [checked]="form()[f.key]" (change)="setChecked(f.key, $event)" /> {{ f.label }}</label>
              }
              @case ('lines') {
                <label [for]="formId + f.key">{{ f.label }}@if (f.required) {<span class="req" aria-hidden="true">*</span>}</label>
                <textarea [id]="formId + f.key" rows="3" [value]="form()[f.key]" [attr.aria-invalid]="fieldError(f.key) ? true : null" (input)="setText(f.key, $event)"></textarea>
              }
              @case ('select') {
                <label [for]="formId + f.key">{{ f.label }}</label>
                <select [id]="formId + f.key" [value]="form()[f.key]" (change)="setText(f.key, $event)">
                  @for (o of f.options; track o.value) { <option [value]="o.value" [selected]="form()[f.key] === o.value">{{ o.label }}</option> }
                </select>
              }
              @case ('multi') {
                <fieldset>
                  <legend>{{ f.label }}</legend>
                  @for (o of f.options; track o.value) {
                    @if (!o.hide?.(form())) {
                      <label class="check"><input type="checkbox" [checked]="has(f.key, o.value)" (change)="toggle(f.key, o.value, $event)" /> {{ o.label }}</label>
                    }
                  }
                </fieldset>
              }
              @default {
                <label [for]="formId + f.key">{{ f.label }}@if (f.required) {<span class="req" aria-hidden="true">*</span>}</label>
                <input
                  [id]="formId + f.key"
                  [required]="!!f.required"
                  [type]="f.type === 'datetime' ? 'datetime-local' : f.type === 'date' ? 'date' : f.type === 'seconds' ? 'number' : f.type === 'email' ? 'email' : 'text'"
                  [value]="form()[f.key]"
                  [attr.placeholder]="f.placeholder || null"
                  [attr.aria-invalid]="fieldError(f.key) ? true : null"
                  (input)="setText(f.key, $event)"
                />
              }
            }
            @if (fieldError(f.key); as m) { <div class="kit-field-error">{{ m }}</div> }
            @if (f.hint) { <div class="muted hint">{{ f.hint }}</div> }
          } @else {
            <div class="adm-label">{{ f.label }}</div>
            <div class="adm-value">
              @switch (f.type) {
                @case ('checkbox') { {{ value(f) ? 'Yes' : 'No' }} }
                @case ('datetime') { {{ value(f) ? (asString(value(f)) | date: 'medium') : '—' }} }
                @case ('date') { {{ day(asString(value(f))) || '—' }} }
                @case ('lines') { @for (l of asList(value(f)); track $index) { <div>{{ l }}</div> } @empty { — } }
                @case ('multi') { {{ asList(value(f)).join(', ') || '—' }} }
                @case ('seconds') { {{ value(f) == null ? (f.placeholder ?? 'default') : value(f) + ' s' }} }
                @case ('select') { {{ optionLabel(f) }} }
                @default {
                  @if (f.link && value(f)) {
                    <a class="ext" [href]="asString(value(f))" target="_blank" rel="noopener noreferrer">{{ value(f) }} <idp-icon name="external-link" /></a>
                  } @else {
                    {{ value(f) || '—' }}
                  }
                }
              }
            </div>
          }
        </div>
      }
    </form>
    @if (create()) {
      <ng-content />
      <div class="kit-form-actions create">
        <button type="submit" [attr.form]="formId" class="primary" [disabled]="busy()"><idp-icon name="plus" /> {{ createLabel() }}</button>
        <button type="button" class="ghost" (click)="cancelled.emit()">Cancel</button>
      </div>
      <p class="muted hint"><span class="req">*</span> required</p>
    }
  `,
  styles: `
    .check { display: flex; align-items: center; gap: var(--space-2); color: var(--color-text); font-size: var(--font-size-m); }
    textarea, select {
      display: block; width: 100%; font: inherit; color: var(--color-text); background: var(--color-surface);
      border: 1px solid var(--color-border-strong); border-radius: var(--radius-m); padding: var(--space-2) var(--space-3);
    }
    select { height: var(--control-height); padding: 0 var(--space-3); }
    fieldset { border: 0; margin: 0; padding: 0; }
    legend { font-size: var(--font-size-s); font-weight: 500; color: var(--color-text-muted); margin-bottom: var(--space-1); padding: 0; }
    .hint { font-size: var(--font-size-xs); margin-top: var(--space-1); }
    .create { margin-top: var(--space-5); }
    .ext { display: inline-flex; align-items: center; gap: var(--space-1); overflow-wrap: anywhere; }
    .ext idp-icon { width: 0.9em; height: 0.9em; }
  `,
})
export class AttrForm {
  private static seq = 0;
  private readonly api = inject(AdminApi);
  private readonly notices = inject(Notices);
  protected readonly day = day;
  readonly title = input.required<string>();
  /** The object as loaded (create mode: the defaults). */
  readonly obj = input.required<object>();
  private readonly values = computed(() => this.obj() as Record<string, unknown>);
  readonly fields = input.required<readonly Field[]>();
  readonly editable = input(false);
  readonly create = input(false);
  /** Create mode: receives every field's API value; a rejection is shown like a failed save. */
  readonly submit = input<(body: Record<string, unknown>) => Promise<unknown>>();
  readonly changed = output<DirObject>();
  readonly createLabel = input('Create');
  readonly cancelled = output<void>();

  protected readonly formId = `attrs-${++AttrForm.seq}-`;
  private readonly editingNow = signal(false);
  protected readonly editing = computed(() => this.create() || this.editingNow());
  protected readonly busy = signal(false);
  protected readonly error = signal<ApiError | null>(null);
  private readonly draft = signal<Record<string, FormValue> | null>(null);
  protected readonly form = computed(() => this.draft() ?? this.initial());
  protected readonly shownFields = computed(() => this.fields().filter((f) => (this.editing() ? !f.viewOnly : !f.editOnly)));
  private readonly initial = computed(() => {
    const o = this.values();
    return Object.fromEntries(this.fields().map((f) => [f.key, toForm(f, o[f.key])]));
  });
  protected readonly generalError = computed(() => {
    const e = this.error();
    if (!e) return null;
    return e.field && this.fields().some((f) => f.key === e.field && !f.readonly) ? null : e.message;
  });

  protected value(f: Field): unknown {
    return this.values()[f.key];
  }

  /** View mode: lists, links and long text take two columns. */
  protected long(f: Field): boolean {
    const v = this.value(f);
    return f.type === 'lines' || f.type === 'multi' || !!f.link || (typeof v === 'string' && v.length > 40);
  }

  protected asString(v: unknown): string {
    return v as string;
  }

  protected asList(v: unknown): string[] {
    return (v as string[] | null) ?? [];
  }

  protected optionLabel(f: Field): string {
    const v = this.value(f);
    return f.options?.find((o) => o.value === v)?.label ?? String(v ?? '—');
  }

  protected fieldError(key: string): string | null {
    const e = this.error();
    return e?.field === key ? e.message : null;
  }

  protected edit(): void {
    this.error.set(null);
    this.draft.set(null);
    this.editingNow.set(true);
  }

  protected cancel(): void {
    this.error.set(null);
    this.draft.set(null);
    this.editingNow.set(false);
  }

  private set(key: string, v: FormValue): void {
    if (this.error()?.field === key) this.error.set(null);
    this.draft.set({ ...this.form(), [key]: v });
  }

  protected setText(key: string, e: Event): void {
    this.set(key, (e.target as HTMLInputElement).value);
  }

  protected setChecked(key: string, e: Event): void {
    this.set(key, (e.target as HTMLInputElement).checked);
  }

  protected has(key: string, v: string): boolean {
    return (this.form()[key] as string[]).includes(v);
  }

  protected toggle(key: string, v: string, e: Event): void {
    const on = (e.target as HTMLInputElement).checked;
    const list = (this.form()[key] as string[]).filter((x) => x !== v);
    this.set(key, on ? [...list, v] : list);
  }

  private body(form: Record<string, FormValue>): Record<string, unknown> {
    return Object.fromEntries(this.fields().filter((f) => !f.readonly && !f.viewOnly).map((f) => [f.key, toApi(f, form[f.key])]));
  }

  protected async save(e: Event): Promise<void> {
    e.preventDefault();
    if (this.busy()) return;
    this.notices.clear();
    this.error.set(null);
    const missing = this.shownFields().find((f) => f.required && !f.readonly && !String(this.form()[f.key] ?? '').trim());
    if (missing) {
      this.error.set({ status: 0, error: 'required', message: `${missing.label} is required.`, field: missing.key });
      document.getElementById(this.formId + missing.key)?.focus();
      return;
    }
    const submit = this.submit();
    if (this.create() && submit) {
      this.busy.set(true);
      try {
        await submit(this.body(this.form()));
      } catch (err) {
        this.error.set(apiError(err));
      } finally {
        this.busy.set(false);
      }
      return;
    }
    const patch = patchOf(this.body(this.initial()), this.body(this.form()));
    if (Object.keys(patch).length === 0) {
      this.cancel();
      return;
    }
    this.busy.set(true);
    try {
      const o = await this.api.patch(this.values()['id'] as string, patch);
      this.draft.set(null);
      this.editingNow.set(false);
      this.notices.say(`Saved ${this.title().toLowerCase()}.`);
      this.changed.emit(o);
    } catch (err) {
      this.error.set(apiError(err));
    } finally {
      this.busy.set(false);
    }
  }
}
