import { ChangeDetectionStrategy, Component, computed, inject, input, output, signal } from '@angular/core';
import { type ApiError, Icon, Toggle, apiError } from '@idp/shared';
import { AdminApi, type DirObject } from './admin-api';
import { type Key, T, t } from './i18n';
import { Notices } from './notices';
import { day, fromDateInput, fromLocalInput, patchOf, toLocalInput } from './rules';

type FormValue = string | boolean | string[];

/**
 * One attribute of an object's JSON as a form control. Its words (label, hint, placeholder, group,
 * toggle texts, option labels, state texts) are catalog keys, translated where shown; the reasons its
 * functions give are already in the current language.
 */
export interface Field {
  key: string;
  label: Key;
  type?: 'text' | 'email' | 'url' | 'toggle' | 'state' | 'datetime' | 'date' | 'lines' | 'select' | 'multi';
  /**
   * A multi's options; `off` gives the reason an option cannot be chosen (shown off and disabled), or
   * null, from the object's values with the form's over them.
   */
  options?: readonly { value: string; label: Key; off?: (form: Record<string, unknown>) => string | null }[];
  /**
   * A toggle whose value something else decides (the server's sign-in setting): shown as `on`,
   * disabled, with the reason both as tooltip and in its accessible name; null: the field's own.
   */
  forced?: (values: Record<string, unknown>) => { on: boolean; why: string } | null;
  /** Shown, never sent. */
  readonly?: boolean;
  hint?: Key;
  placeholder?: Key;
  /** Marked with * and required in forms. */
  required?: boolean;
  /** A URL shown as a link opening in a new tab. */
  link?: boolean;
  /** A whole row of its group to itself. */
  wide?: boolean;
  /** Its label beside its control, in the label column, as the rows of lists and pairs. */
  beside?: boolean;
  /** The heading of the group the field opens (fields after it belong to it until the next one). */
  group?: Key;
  /**
   * A state (type 'state'): a boolean this form never edits, shown as a status pill in both modes. Its
   * text and tone when true and when false; `why` the reason, as a tooltip, when there is one.
   */
  states?: { on: StateKey; off: StateKey; why?: (values: Record<string, unknown>) => string | null };
  /** A toggle's own text beside its switch, and its accessible name when it differs from the label. */
  toggleText?: Key;
  toggleLabel?: Key;
  /** A select shown beside this toggle in its cell, as one setting: the key of that field. */
  pair?: string;
  /** Shown in the cell of the toggle that names it as `pair`, not in a cell of its own. */
  paired?: boolean;
  /** Disabled (still shown, still sent) while this holds for the form. */
  disabled?: (form: Record<string, FormValue>) => boolean;
  /**
   * A state of the field's value this form never edits (an email not verified), shown as a pill beside
   * its label in both modes, with its reason as tooltip; null: none.
   */
  mark?: (values: Record<string, unknown>) => (StateLook & { why: string }) | null;
  /**
   * A toggle kept in the form only, never sent: its value when the form opens, from the object's values
   * (a client's "Use the server's", on while the client stores none of the fields that follow it).
   */
  local?: (values: Record<string, unknown>) => boolean;
  /**
   * The key of a local toggle: while it is on, this field shows `inherited`, faded and not operable,
   * and is sent empty; switching that toggle off starts this field from `inherited`.
   */
  follows?: string;
  /** What a following field shows while it follows (the server's setting). */
  inherited?: (values: Record<string, unknown>) => boolean | string[];
}

/** A status pill's text and tone (the kit-pill tones of styles.css; '' is the neutral one). */
export interface StateLook {
  text: string;
  tone: 'ok' | 'bad' | 'warn' | 'info' | '';
}

/** A state pill as a Field declares it: its text a catalog key. */
export type StateKey = Omit<StateLook, 'text'> & { text: Key };

function toForm(f: Field, v: unknown): FormValue {
  switch (f.type) {
    case 'toggle':
      return !!v;
    case 'datetime':
      return toLocalInput((v as string | null) ?? null);
    case 'date':
      return day(v as string | null);
    case 'lines':
      return [...((v as string[] | undefined) ?? [])];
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
      return (v as string[]).map((x) => x.trim()).filter(Boolean);
    default:
      return v;
  }
}

/**
 * A section of attributes: shown read-only, edited with `write`, saved as a PATCH of only the
 * changed fields (design Decision 7).
 */
@Component({
  selector: 'idp-attr-form',
  imports: [Icon, T, Toggle],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="kit-card-head">
      <h2>{{ title() }}</h2>
      @if (editable()) {
        <div class="kit-form-actions">
          @if (editing()) {
            <button type="submit" [attr.form]="formId" class="kit-btn primary" [disabled]="busy()"><kit-icon name="check" /> {{ 'admin.common.save' | t }}</button>
            <button type="button" class="kit-btn ghost" (click)="cancel()" [disabled]="busy()">{{ 'admin.common.cancel' | t }}</button>
          } @else {
            <!-- The owner's extra header actions (a user's Approve…), left of Edit and hidden while editing. -->
            <ng-content />
            <button type="button" (click)="edit()"><kit-icon name="edit" /> {{ 'admin.common.edit' | t }}</button>
          }
        </div>
      }
    </div>
    @if (generalError(); as e) { <p class="kit-notice bad" role="alert">{{ e }}</p> }
    <!-- One layout in both modes: every field keeps its cell, its label and a box of the same height;
         editing swaps the box's content for a control, nothing moves. -->
    <!-- An owner's lead column beside the fields (a user's picture), as My profile lays it out. -->
    <div class="body kit-card-body-padded">
      <div class="lead"><ng-content select="[lead]" /></div>
      <form [id]="formId" novalidate (submit)="save($event)">
        @for (g of groups(); track $index) {
          @if (g.name; as n) { <h3 class="kit-group">{{ n | t }}</h3> }
          <div class="kit-fields">
            @for (f of shownFields(g.fields); track f.key) {
              @let edit = editing() && !f.readonly;
              @let split = f.type === 'lines' || f.type === 'multi' || !!f.link || !!f.pair || !!f.beside;
              <div [class.split]="split" [class.wide]="!!f.wide">
                <label class="kit-label" [attr.for]="edit && f.type !== 'multi' && f.type !== 'lines' ? formId + f.key : null">{{ f.label | t }}@if (f.required && editing()) {<span class="idp-req" aria-hidden="true">*</span>}@if (f.mark?.(values()); as m) { <span [class]="'kit-pill mark ' + m.tone" [attr.title]="m.why">{{ m.text }}</span>}</label>
                <div class="adm-ctl">
                  @if (edit) {
                    @switch (f.type) {
                      @case ('toggle') {
                        <div class="adm-pair">
                          @if (f.forced?.(ctx()); as w) {
                            <div class="kit-box" [attr.title]="w.why"><kit-toggle [checked]="w.on" [disabled]="true" [label]="((f.toggleLabel ?? f.label) | t) + ': ' + w.why">{{ f.toggleText ? (f.toggleText | t) : '' }}</kit-toggle></div>
                          } @else if (following(f)) {
                            <div class="kit-box dim" [title]="'admin.field.server_value' | t"><kit-toggle [checked]="!!inherited(f)" [readonly]="true" [label]="((f.toggleLabel ?? f.label) | t) + ': ' + ('admin.field.server_value' | t)">{{ f.toggleText ? (f.toggleText | t) : '' }}</kit-toggle></div>
                          } @else {
                            <div class="kit-box"><kit-toggle [checked]="!!form()[f.key]" [label]="(f.toggleLabel ?? f.label) | t" (changed)="setFlag(f.key, $event)">{{ f.toggleText ? (f.toggleText | t) : '' }}</kit-toggle></div>
                          }
                          @if (pairOf(f); as c) {
                            <select [id]="formId + c.key" [attr.aria-label]="c.label | t" [value]="form()[c.key]" [disabled]="!!c.disabled?.(form())" (change)="setText(c.key, $event)">
                              @for (o of c.options; track o.value) { <option [value]="o.value" [selected]="form()[c.key] === o.value">{{ o.label | t }}</option> }
                            </select>
                          }
                        </div>
                      }
                      @case ('lines') {
                        @for (l of asList(form()[f.key]); track $index; let i = $index) {
                          <div class="adm-line">
                            <input type="text" [value]="l" [attr.aria-label]="(f.label | t) + ' ' + (i + 1)" (input)="setLine(f.key, i, $event)" />
                            <button type="button" class="kit-btn icon" [attr.aria-label]="'admin.attr.remove_line' | t: { line: l }" [title]="'admin.common.remove' | t" (click)="removeLine(f.key, i)"><kit-icon name="x" /></button>
                          </div>
                        }
                        <div class="adm-line">
                          <input type="text" [id]="formId + f.key" [placeholder]="'admin.attr.add_placeholder' | t" [attr.aria-label]="'admin.attr.add_to' | t: { label: (f.label | t) }" [value]="pending()[f.key] ?? ''"
                            [attr.aria-invalid]="fieldError(f.key) ? true : null" (input)="setPending(f.key, $event)" (keydown.enter)="$event.preventDefault(); addLine(f.key)" />
                          <button type="button" class="kit-btn icon" [attr.aria-label]="'admin.attr.add_to' | t: { label: (f.label | t) }" [title]="'admin.common.add' | t" (click)="addLine(f.key)"><kit-icon name="plus" /></button>
                        </div>
                      }
                      @case ('select') {
                        <select [id]="formId + f.key" [value]="form()[f.key]" [disabled]="!!f.disabled?.(form())" (change)="setText(f.key, $event)">
                          @for (o of f.options; track o.value) { <option [value]="o.value" [selected]="form()[f.key] === o.value">{{ o.label | t }}</option> }
                        </select>
                      }
                      @case ('multi') {
                        <div class="adm-checks" role="group" [attr.aria-label]="f.label | t">
                          @for (o of f.options; track o.value) {
                            @if (o.off?.(ctx()); as why) {
                              <div class="kit-box" [attr.title]="why"><kit-toggle [checked]="has(f.key, o.value)" [disabled]="true" [label]="(o.label | t) + ': ' + why">{{ o.label | t }}</kit-toggle></div>
                            } @else if (following(f)) {
                              <div class="kit-box dim" [title]="'admin.field.server_value' | t"><kit-toggle [checked]="inheritedHas(f, o.value)" [readonly]="true" [label]="(o.label | t) + ': ' + ('admin.field.server_value' | t)">{{ o.label | t }}</kit-toggle></div>
                            } @else {
                              <div class="kit-box"><kit-toggle [checked]="has(f.key, o.value)" (changed)="toggle(f.key, o.value, $event)">{{ o.label | t }}</kit-toggle></div>
                            }
                          }
                        </div>
                      }
                      @default {
                        <input
                          [id]="formId + f.key"
                          [required]="!!f.required"
                          [type]="f.type === 'datetime' ? 'datetime-local' : f.type === 'date' ? 'date' : f.type === 'email' ? 'email' : 'text'"
                          [value]="form()[f.key]"
                          [attr.placeholder]="f.placeholder ? (f.placeholder | t) : null"
                          [attr.aria-invalid]="fieldError(f.key) ? true : null"
                          (input)="setText(f.key, $event)"
                        />
                      }
                    }
                  } @else {
                    @switch (f.type) {
                      @case ('toggle') {
                        <div class="adm-pair">
                          @if (f.forced?.(ctx()); as w) {
                            <div class="kit-box" [attr.title]="w.why"><kit-toggle [checked]="w.on" [disabled]="true" [label]="((f.toggleLabel ?? f.label) | t) + ': ' + w.why">{{ f.toggleText ? (f.toggleText | t) : '' }}</kit-toggle></div>
                          } @else if (following(f)) {
                            <div class="kit-box dim" [title]="'admin.field.server_value' | t"><kit-toggle [checked]="!!inherited(f)" [readonly]="true" [label]="((f.toggleLabel ?? f.label) | t) + ': ' + ('admin.field.server_value' | t)">{{ f.toggleText ? (f.toggleText | t) : '' }}</kit-toggle></div>
                          } @else {
                            <div class="kit-box"><kit-toggle [checked]="!!(f.local ? form()[f.key] : value(f))" [readonly]="true" [label]="(f.toggleLabel ?? f.label) | t">{{ f.toggleText ? (f.toggleText | t) : '' }}</kit-toggle></div>
                          }
                          @if (pairOf(f); as c) {
                            <div class="kit-box out" [class.dim]="!!c.disabled?.(form())" [attr.aria-label]="c.label | t"><span class="kit-text">{{ optionLabel(c) }}</span></div>
                          }
                        </div>
                      }
                      @case ('state') {
                        @let s = state(f);
                        <div class="kit-box"><span [class]="'kit-pill ' + s.tone" [attr.title]="s.why">{{ s.text }}</span></div>
                      }
                      @case ('lines') {
                        @for (l of asList(value(f)); track $index) {
                          <div class="adm-line"><div class="kit-box out" [attr.title]="l"><span class="kit-text">{{ l }}</span></div></div>
                        } @empty {
                          <div class="adm-line"><div class="kit-box out">—</div></div>
                        }
                      }
                      @case ('multi') {
                        <div class="adm-checks" role="group" [attr.aria-label]="f.label | t">
                          @for (o of f.options; track o.value) {
                            @if (o.off?.(ctx()); as why) {
                              <div class="kit-box" [attr.title]="why"><kit-toggle [checked]="asList(value(f)).includes(o.value)" [disabled]="true" [label]="(o.label | t) + ': ' + why">{{ o.label | t }}</kit-toggle></div>
                            } @else if (following(f)) {
                              <div class="kit-box dim" [title]="'admin.field.server_value' | t"><kit-toggle [checked]="inheritedHas(f, o.value)" [readonly]="true" [label]="(o.label | t) + ': ' + ('admin.field.server_value' | t)">{{ o.label | t }}</kit-toggle></div>
                            } @else {
                              <div class="kit-box"><kit-toggle [checked]="asList(value(f)).includes(o.value)" [readonly]="true">{{ o.label | t }}</kit-toggle></div>
                            }
                          }
                        </div>
                      }
                      @default {
                        <div class="kit-box out" [class.dim]="!!f.disabled?.(form())" [attr.title]="text(f)">
                          @if (f.link && value(f)) {
                            <a class="ext kit-text" [href]="asString(value(f))" target="_blank" rel="noopener noreferrer">{{ value(f) }} <kit-icon name="external-link" /></a>
                          } @else {
                            <span class="kit-text">{{ text(f) }}</span>
                          }
                        </div>
                      }
                    }
                  }
                  @if (fieldError(f.key); as m) { <div class="kit-field-error">{{ m }}</div> }
                  @if (pairOf(f); as c) { @if (fieldError(c.key); as m) { <div class="kit-field-error">{{ m }}</div> } }
                  @if (f.hint) { <div class="muted hint">{{ f.hint | t }}</div> }
                </div>
              </div>
            }
          </div>
        }
      </form>
    </div>
  `,
  styles: `
    /* A block, so the card's body inset applies to it (an inline host ignores side margins). */
    :host { display: block; }
    /* Colours, border and the disabled look come from the kit (_forms.scss); here only the width. */
    select { display: block; width: 100%; padding: 0 var(--space-3); }
    .hint { font-size: var(--font-size-xs); margin-top: var(--space-1); }
    /* The hint shows in both modes: an invisible reserved line read as a gap between sections. */
    .adm-box.dim { opacity: 0.5; }
    /* A toggle and the select it governs, one setting in one cell. */
    .adm-pair { display: flex; align-items: center; gap: var(--space-3); }
    .adm-pair > .adm-box:first-child { flex: none; }
    .adm-pair > :nth-child(2) { flex: 1; min-width: 0; }
    form { display: flex; flex-direction: column; gap: var(--space-4); min-width: 0; }
    /* With a lead (a user's picture): the form takes two thirds, the lead the right third. */
    .body { display: grid; grid-template-columns: minmax(0, 2fr) minmax(0, 1fr); gap: var(--space-5); align-items: start; }
    .lead { order: 2; }
    .lead:empty { display: none; }
    .body:has(> .lead:empty) { grid-template-columns: minmax(0, 1fr); }
    @media (max-width: 40rem) { .body { grid-template-columns: minmax(0, 1fr); } .lead { order: 0; } }
    /* Groups read as blocks: a rule and air above each further heading, the heading close to its fields. */
    .adm-group { margin-bottom: calc(-1 * var(--space-2)); }
    .adm-group:not(:first-child) { margin-top: calc(var(--space-2) + var(--space-3)); padding-top: var(--space-3); border-top: 1px solid var(--color-border);
      /* The rule runs edge to edge across the section: out by the section padding, text back in by it. */
      margin-inline: calc(-1 * var(--section-padding, 0px)); padding-inline: var(--section-padding, 0px); }
    .adm-line { display: flex; align-items: center; gap: var(--space-1); }
    .adm-line + .adm-line { margin-top: var(--space-1); }
    .adm-line > :first-child { flex: 1; min-width: 0; }
    /* The row's button sits inside the input, at its right end ("append"): every row has the full width,
       view or edit, so the boxes line up with single-value fields. */
    .adm-line { position: relative; }
    .adm-line > input { padding-right: calc(var(--control-height) + var(--space-1)); }
    .adm-line > .kit-btn.icon { position: absolute; top: 0; bottom: 0; right: 1px; min-height: 0; height: auto; width: calc(var(--control-height) - 2px); margin: 1px 0; }
    /* Grant types: one row of toggles in the control column, the same in both modes; wraps on a narrow
       screen rather than scroll. The row is inset as one box's content is, so its first switch lines up with
       a toggle's switch in the rows below (Groups claim); the toggles themselves carry no inset. */
    .adm-checks { display: flex; flex-direction: row; flex-wrap: wrap; gap: var(--space-2) var(--space-5); padding-inline: var(--space-3); }
    .adm-checks > .adm-box { padding-inline: 0; }
    .ext { display: inline-flex; align-items: center; gap: var(--space-1); overflow-wrap: anywhere; }
    .ext kit-icon { width: 0.9em; height: 0.9em; }
  `,
})
export class AttrForm {
  private static seq = 0;
  private readonly api = inject(AdminApi);
  private readonly notices = inject(Notices);
  protected readonly day = day;
  readonly title = input.required<string>();
  /** The object as loaded. */
  readonly obj = input.required<object>();
  private readonly values = computed(() => this.obj() as Record<string, unknown>);
  readonly fields = input.required<readonly Field[]>();
  readonly editable = input(false);
  readonly changed = output<DirObject>();

  protected readonly formId = `attrs-${++AttrForm.seq}-`;
  /** In edit mode; read by owners whose lead column has edit-only actions (a user's Remove picture). */
  readonly editing = signal(false);
  protected readonly busy = signal(false);
  protected readonly error = signal<ApiError | null>(null);
  private readonly draft = signal<Record<string, FormValue> | null>(null);
  protected readonly form = computed(() => this.draft() ?? this.initial());
  /** The object's values with the form's over them, for the reasons of disabled controls. */
  protected readonly ctx = computed<Record<string, unknown>>(() => ({ ...this.values(), ...this.form() }));
  /** The fields in their groups, in order; fields before the first `group` form an unnamed one. */
  protected readonly groups = computed(() => {
    const out: { name: Key | null; fields: Field[] }[] = [];
    for (const f of this.fields()) {
      if (f.group || !out.length) out.push({ name: f.group ?? null, fields: [] });
      out.at(-1)!.fields.push(f);
    }
    return out;
  });
  private readonly initial = computed(() => {
    const o = this.values();
    return Object.fromEntries(this.fields().map((f) => [f.key, f.local ? f.local(o) : toForm(f, o[f.key])]));
  });
  protected readonly generalError = computed(() => {
    const e = this.error();
    if (!e) return null;
    return e.field && this.fields().some((f) => f.key === e.field && !f.readonly) ? null : e.message;
  });

  /** The fields with a cell of their own: those shown beside a toggle are left out. */
  protected shownFields(fs: readonly Field[]): Field[] {
    return fs.filter((f) => !f.paired);
  }

  /** The select shown beside toggle f, if any. */
  protected pairOf(f: Field): Field | null {
    return f.pair ? (this.fields().find((x) => x.key === f.pair) ?? null) : null;
  }

  /** Whether f follows a local toggle that is on (it shows the inherited value, faded). */
  protected following(f: Field): boolean {
    return !!f.follows && !!this.form()[f.follows];
  }

  protected inherited(f: Field): boolean | string[] {
    return f.inherited?.(this.values()) ?? false;
  }

  protected inheritedHas(f: Field, v: string): boolean {
    const i = this.inherited(f);
    return Array.isArray(i) && i.includes(v);
  }

  /** A state field's pill: text, tone and the reason as tooltip (null: none). */
  protected state(f: Field): StateLook & { why: string | null } {
    const look = this.value(f) ? f.states!.on : f.states!.off;
    return { text: t(look.text), tone: look.tone, why: f.states!.why?.(this.values()) ?? null };
  }

  protected value(f: Field): unknown {
    return this.values()[f.key];
  }

  /** A value as one line of text, in the box an input takes when editing. */
  protected text(f: Field): string {
    const v = this.value(f);
    switch (f.type) {
      case 'datetime':
        return v ? new Date(v as string).toLocaleString() : '—';
      case 'date':
        return day(v as string) || '—';
      case 'select':
        return this.optionLabel(f);
      default:
        return (v as string) || '—';
    }
  }

  protected asString(v: unknown): string {
    return v as string;
  }

  protected asList(v: unknown): string[] {
    return (v as string[] | null) ?? [];
  }

  protected optionLabel(f: Field): string {
    const v = this.value(f);
    const o = f.options?.find((x) => x.value === v);
    return o ? t(o.label) : String(v ?? '—');
  }

  protected fieldError(key: string): string | null {
    const e = this.error();
    return e?.field === key ? e.message : null;
  }

  protected edit(): void {
    this.error.set(null);
    this.draft.set(null);
    this.pending.set({});
    this.editing.set(true);
  }

  protected cancel(): void {
    this.error.set(null);
    this.draft.set(null);
    this.pending.set({});
    this.editing.set(false);
  }

  private set(key: string, v: FormValue): void {
    if (this.error()?.field === key) this.error.set(null);
    this.draft.set({ ...this.form(), [key]: v });
  }

  protected setText(key: string, e: Event): void {
    this.set(key, (e.target as HTMLInputElement).value);
  }

  /** A list's add row, per field, until added (or saved). */
  protected readonly pending = signal<Record<string, string>>({});

  protected setLine(key: string, i: number, e: Event): void {
    const list = [...(this.form()[key] as string[])];
    list[i] = (e.target as HTMLInputElement).value;
    this.set(key, list);
  }

  protected removeLine(key: string, i: number): void {
    this.set(key, (this.form()[key] as string[]).filter((_, j) => j !== i));
  }

  protected setPending(key: string, e: Event): void {
    this.pending.update((p) => ({ ...p, [key]: (e.target as HTMLInputElement).value }));
  }

  protected addLine(key: string): void {
    const v = (this.pending()[key] ?? '').trim();
    if (!v) return;
    this.set(key, [...(this.form()[key] as string[]), v]);
    this.pending.update((p) => ({ ...p, [key]: '' }));
  }

  protected setFlag(key: string, on: boolean): void {
    const followers = this.fields().filter((f) => f.follows === key);
    if (!followers.length) {
      this.set(key, on);
      return;
    }
    // On: the followers are sent empty. Off: they start from what they showed, except a locked one,
    // which the server decides whatever the client stores.
    const next: Record<string, FormValue> = { ...this.form(), [key]: on };
    for (const f of followers) {
      const empty = f.type === 'multi' ? [] : false;
      next[f.key] = on || f.forced?.(this.ctx()) ? empty : (this.inherited(f) as FormValue);
    }
    this.draft.set(next);
  }

  protected has(key: string, v: string): boolean {
    return (this.form()[key] as string[]).includes(v);
  }

  protected toggle(key: string, v: string, on: boolean): void {
    // Only values the field offers: a stored one it cannot name (an unreadable list) goes on a change.
    const known = this.fields().find((f) => f.key === key)?.options?.map((o) => o.value);
    const list = (this.form()[key] as string[]).filter((x) => x !== v && (!known || known.includes(x)));
    this.set(key, on ? [...list, v] : list);
  }

  private body(form: Record<string, FormValue>): Record<string, unknown> {
    return Object.fromEntries(this.fields().filter((f) => !f.readonly && !f.local).map((f) => [f.key, toApi(f, form[f.key])]));
  }

  protected async save(e: Event): Promise<void> {
    e.preventDefault();
    if (this.busy()) return;
    this.notices.clear();
    this.error.set(null);
    // A value typed into a list's add row but not added yet is saved with it.
    for (const key of Object.keys(this.pending())) this.addLine(key);
    const missing = this.fields().find((f) => f.required && !f.readonly && !String(this.form()[f.key] ?? '').trim());
    if (missing) {
      this.error.set({ status: 0, error: 'required', message: t('admin.attr.required', { label: t(missing.label) }), field: missing.key });
      document.getElementById(this.formId + missing.key)?.focus();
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
      this.editing.set(false);
      this.notices.say(t('admin.attr.saved', { what: this.title().toLowerCase(), title: this.title() }));
      this.changed.emit(o);
    } catch (err) {
      this.error.set(apiError(err));
    } finally {
      this.busy.set(false);
    }
  }
}
