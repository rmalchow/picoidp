import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { type ApiError, Icon, Toggle, apiError } from '@idp/kit';
import { AdminApi, type ClientObj, type LoginTheme, type ThemeImageField, type ThemeText } from './admin-api';
import { Confirm } from './confirm';
import { Dismiss } from './dismiss';
import { BUILT_IN, THEME_TEXTS, type ThemeValues, applied, isHex, normalAccent } from './login-theme';
import { Notices } from './notices';
import { patchOf } from './rules';
import { ThemePreview } from './theme-preview';

const LABEL: Record<ThemeText | ThemeImageField, string> = {
  wordmark: 'Wordmark',
  heading: 'Heading',
  message: 'Message',
  accent: 'Accent',
  logo: 'Logo',
  background: 'Background',
};
const IMAGES: readonly ThemeImageField[] = ['logo', 'background'];
const IMAGE_TYPES = ['image/png', 'image/jpeg', 'image/webp'];
/** The accent picker's presets, two rows (accent-any-colour design Decision 3); any #rrggbb is valid. */
const PRESETS = [
  ['#0b5cad', '#4338ca', '#7e22ce', '#be185d', '#b91c1c', '#c2410c', '#b45309'],
  ['#f59e0b', '#ca8a04', '#4d7c0f', '#15803d', '#0f766e', '#0369a1', '#334155'],
];

type Busy = 'save' | ThemeImageField | null;

function valuesOf(t: LoginTheme | null): ThemeValues {
  return { wordmark: t?.wordmark ?? '', heading: t?.heading ?? '', message: t?.message ?? '', accent: t?.accent ?? '' };
}

/**
 * <idp-theme-editor [client]="crm | null" [editable]="…">: the Theming section (admin-theming-ui design
 * Decisions 5–13). The default theme for `null`, else the client's, inheriting field by field. Texts
 * and accent through Edit/Save; images uploaded and removed at once; the preview below follows the form.
 */
@Component({
  selector: 'idp-theme-editor',
  imports: [Confirm, Dismiss, Icon, ThemePreview, Toggle],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="kit-section-head">
      <h2>Theming</h2>
      @if (editable() && loaded()) {
        <div class="kit-form-actions">
          @if (editing()) {
            <button type="submit" [attr.form]="uid" class="primary" [disabled]="busy() !== null"><idp-icon name="check" /> Save</button>
            <button type="button" class="ghost" (click)="cancel()" [disabled]="busy() === 'save'">Cancel</button>
          } @else if (!allConfigured()) {
            <button type="button" (click)="edit()" [disabled]="busy() !== null"><idp-icon name="edit" /> Edit</button>
          }
        </div>
      }
    </div>
    @if (loadError(); as e) {
      <p class="kit-msg bad" role="alert">{{ e }}</p>
    } @else if (generalError(); as e) {
      <p class="kit-msg bad" role="alert">{{ e }}</p>
    }
    @if (loaded()) {
      <p class="muted intro">
        @if (client(); as c) { How the sign-in pages look for {{ c.client_id }}. A field not switched to Own follows the default theme. }
        @else { How the sign-in pages look for everyone. Each client can override any field on its Theming tab. }
      </p>
      <form [id]="uid" novalidate (submit)="save($event)">
        <!-- One grid for both groups, so the images' boxes line up with the texts' (design Decision 5). -->
        <div class="adm-rowgrid" [class.plain]="!client()">
          <h3 class="adm-group span">Texts and accent</h3>
          @for (k of texts; track k) {
            @let own = isOwn(k);
            @let conf = configTag(k);
            @let ed = editing() && own && !conf;
            <div class="row">
              <label class="adm-label lbl" [attr.for]="ed ? uid + k : null">{{ label[k] }}</label>
              @if (client()) {
                <div class="sw adm-box">
                  @if (!conf) {
                    <idp-toggle [checked]="own" [readonly]="!editing()" [label]="'Own ' + label[k].toLowerCase()" (changed)="setOwn(k, $event)">Own</idp-toggle>
                  }
                </div>
              }
              <div class="val">
                @if (ed) {
                  @switch (k) {
                    @case ('message') {
                      <textarea [id]="uid + k" rows="4" [value]="form()[k]" [attr.placeholder]="placeholder(k)" [attr.aria-invalid]="fieldError(k) ? true : null"
                        [attr.aria-describedby]="tag(k) ? uid + 'tag-' + k : null" (input)="set(k, $event)"></textarea>
                    }
                    @case ('accent') {
                      <div class="accent" idpDismiss (dismissed)="palette.set(false)">
                        <button type="button" class="swatch" aria-label="Accent colour" aria-haspopup="true" [attr.aria-expanded]="palette()"
                          (click)="palette.set(!palette())"><span [style.background]="swatch()"></span></button>
                        @if (palette()) {
                          <div class="palette" role="group" aria-label="Accent colours">
                            @for (row of presets; track $index) {
                              <div class="presets">
                                @for (c of row; track c) {
                                  <button type="button" class="preset" [attr.aria-label]="c" [attr.title]="c" [attr.aria-pressed]="c === swatch()"
                                    [style.background]="c" (click)="pickPreset(c)"></button>
                                }
                              </div>
                            }
                            <label class="more">More colours…
                              <input type="color" class="visually-hidden" aria-label="More colours" [value]="swatch()" (input)="pickColour($event)" />
                            </label>
                          </div>
                        }
                        <input type="text" [id]="uid + k" aria-label="Accent hex" [value]="form()[k]" [attr.placeholder]="placeholder(k)"
                          [attr.aria-invalid]="fieldError(k) ? true : null" [attr.aria-describedby]="tag(k) ? uid + 'tag-' + k : null" (input)="set(k, $event)" />
                      </div>
                    }
                    @default {
                      <input type="text" [id]="uid + k" [value]="form()[k]" [attr.placeholder]="placeholder(k)" [attr.aria-invalid]="fieldError(k) ? true : null"
                        [attr.aria-describedby]="tag(k) ? uid + 'tag-' + k : null" (input)="set(k, $event)" />
                    }
                  }
                } @else {
                  <div class="adm-box out" [class.msg]="k === 'message'" [attr.aria-describedby]="tag(k) ? uid + 'tag-' + k : null" [attr.title]="k === 'message' ? null : shown(k)">
                    @if (k === 'accent') { <span class="chip-swatch" aria-hidden="true" [style.background]="shown(k)"></span> }
                    <span [class.adm-text]="k !== 'message'">{{ shown(k) || 'None' }}</span>
                  </div>
                }
                @if (fieldError(k); as m) { <div class="kit-field-error">{{ m }}</div> }
              </div>
              <div class="tag">@if (tag(k); as t) { <span class="pill" [id]="uid + 'tag-' + k">@if (conf) { <idp-icon name="lock" class="lock" /> }{{ t }}</span> }</div>
              <div class="act"></div>
            </div>
          }
          <h3 class="adm-group span">Images</h3>
          @if (editable()) { <p class="muted hint span">Uploading or removing an image saves it at once.</p> }
          @for (w of images; track w) {
            @let img = image(w);
            @let conf = configTag(w);
            <div class="row">
              <span class="adm-label lbl">{{ label[w] }}</span>
              @if (client()) { <div class="sw"></div> }
              <div class="val">
                <div class="thumb-box" [attr.aria-describedby]="imageTag(w) ? uid + 'tag-' + w : null">
                  @if (img) {
                    <img [class]="'thumb ' + w" [src]="img.url" [alt]="label[w]" />
                  } @else {
                    <span>{{ w === 'logo' ? 'Built-in mark' : 'None' }}</span>
                  }
                </div>
                @if (imageError()[w]; as m) { <div class="kit-field-error" role="alert">{{ m }}</div> }
              </div>
              <div class="tag">@if (imageTag(w); as t) { <span class="pill" [id]="uid + 'tag-' + w">@if (conf) { <idp-icon name="lock" class="lock" /> }{{ t }}</span> }</div>
              <div class="act">
                @if (editable() && !conf) {
                  <label class="upload" [class.off]="busy() !== null">
                    <idp-icon name="upload" /> {{ busy() === w ? 'Uploading…' : 'Upload' }}
                    <input type="file" class="visually-hidden" accept="image/png,image/jpeg,image/webp" [attr.aria-label]="'Upload ' + w"
                      [disabled]="busy() !== null" (change)="upload(w, $event)" />
                  </label>
                  @if (loaded()?.[w]) {
                    <idp-confirm label="Remove" icon="delete" confirmLabel="Remove" [name]="'Remove ' + w" [question]="'Remove the ' + w + '?'"
                      [busy]="busy() !== null" (confirmed)="remove(w)" />
                  }
                }
              </div>
            </div>
          }
        </div>

        <h3 class="adm-group">Preview</h3>
        <idp-theme-preview [theme]="preview()" />
      </form>
    }
  `,
  styles: `
    form { display: flex; flex-direction: column; gap: var(--space-4); }
    .intro { margin: calc(-1 * var(--space-2)) 0 var(--space-4); font-size: var(--font-size-s); }
    .hint { margin: 0; font-size: var(--font-size-xs); }
    /* Groups read as blocks, as in attr-form: a rule edge to edge across the section above each further heading. */
    .span { grid-column: 1 / -1; }
    .adm-group { margin-bottom: calc(-1 * var(--space-2)); }
    .adm-group:not(:first-child) { margin-top: calc(var(--space-2) + var(--space-3)); padding-top: var(--space-3); border-top: 1px solid var(--color-border);
      margin-inline: calc(-1 * var(--section-pad, 0px)); padding-inline: var(--section-pad, 0px); }
    /* The row grid is the shared .adm-rowgrid (styles.scss). */
    textarea { display: block; width: 100%; box-sizing: border-box; height: calc(4 * 1.5em + 2 * var(--space-2) + 2px); padding: var(--space-2) var(--space-3);
      font: inherit; line-height: 1.5; resize: none; color: var(--color-text); background: var(--color-surface);
      border: 1px solid var(--color-border-strong); border-radius: var(--radius-m); }
    textarea:focus { outline: none; border-color: var(--color-primary); box-shadow: 0 0 0 3px color-mix(in srgb, var(--color-primary) 30%, transparent); }
    /* The message keeps its four lines in view mode too, scrolling when longer. */
    .adm-box.msg { display: block; height: calc(4 * 1.5em + 2 * var(--space-2) + 2px); padding: var(--space-2) var(--space-3); line-height: 1.5;
      overflow-y: auto; overflow-wrap: anywhere; }
    .adm-box.msg > span { white-space: pre-line; }
    .accent { position: relative; display: flex; gap: var(--space-2); }
    /* A configured field: its tag carries the lock (settings-provisioning design Decision 14). */
    .pill idp-icon.lock { width: 0.75rem; height: 0.75rem; margin-right: var(--space-1); vertical-align: -0.1em; }
    .swatch { flex: none; width: var(--control-height); height: var(--control-height); padding: 3px; border: 1px solid var(--color-border-strong); border-radius: var(--radius-m); background: var(--color-surface); cursor: pointer; }
    .swatch > span { display: block; width: 100%; height: 100%; border-radius: 3px; }
    /* The accent picker: presets, one click picks and closes (accent-any-colour design Decision 3). */
    .palette { position: absolute; top: calc(100% + var(--space-1)); left: 0; z-index: 10; display: flex; flex-direction: column; gap: var(--space-2);
      padding: var(--space-3); background: var(--color-surface-raised); border: 1px solid var(--color-border); border-radius: var(--radius-m); box-shadow: var(--shadow-pop); }
    .palette .presets { display: flex; gap: var(--space-2); }
    .preset { width: 1.5rem; height: 1.5rem; min-height: 0; padding: 0; border: 1px solid rgb(0 0 0 / 0.15); border-radius: 4px; cursor: pointer; }
    .preset[aria-pressed=true] { box-shadow: 0 0 0 2px var(--color-surface-raised), 0 0 0 4px var(--color-primary); }
    .more { align-self: flex-start; margin: 0; font-size: var(--font-size-s); color: var(--color-link); cursor: pointer; }
    .more:has(input:focus-visible) { outline: 2px solid var(--color-primary); outline-offset: 2px; }
    .chip-swatch { flex: none; width: 1rem; height: 1rem; margin-right: var(--space-2); border-radius: 4px; border: 1px solid rgb(0 0 0 / 0.15); }
    .thumb-box { display: flex; align-items: center; height: 4rem; padding: 0 var(--space-3); border: 1px solid color-mix(in srgb, var(--color-border) 60%, transparent); border-radius: var(--radius-m); }
    .thumb.logo { display: block; max-height: calc(4rem - 2 * var(--space-2)); max-width: 16rem; }
    .thumb.background { display: block; height: calc(4rem - 2 * var(--space-2)); aspect-ratio: 16 / 10; object-fit: cover; border-radius: 4px; }
    label.upload {
      display: inline-flex; align-items: center; gap: var(--space-2); margin: 0; min-height: var(--control-height); padding: 0 var(--space-3);
      font-size: var(--font-size-m); font-weight: 500; color: var(--color-text); cursor: pointer; white-space: nowrap;
      background: var(--color-surface); border: 1px solid var(--color-border-strong); border-radius: var(--radius-m);
    }
    label.upload:hover { background: var(--color-surface-hover); }
    label.upload:has(input:focus-visible) { box-shadow: 0 0 0 3px color-mix(in srgb, var(--color-primary) 30%, transparent); }
    label.upload.off { color: var(--color-disabled-text); border-color: var(--color-disabled-border); cursor: not-allowed; }
    @media (max-width: 40rem) {
      .adm-group { margin-bottom: 0; }
      .hint { margin: 0; }
      .thumb.logo { max-width: 100%; }
    }
  `,
})
export class ThemeEditor {
  private readonly api = inject(AdminApi);
  private readonly notices = inject(Notices);
  private static seq = 0;
  /** The client whose theme is edited; null: the default theme. */
  readonly client = input<ClientObj | null>(null);
  readonly editable = input(false);
  protected readonly uid = `theme-${++ThemeEditor.seq}-`;
  protected readonly label = LABEL;
  protected readonly texts = THEME_TEXTS;
  protected readonly images = IMAGES;

  /** Loading is keyed on this (design Decision 13): another client's id resets the editor. */
  private readonly id = computed(() => this.client()?.id ?? null);
  /** The theme edited here, as loaded (the default's, or the client's). */
  protected readonly loaded = signal<LoginTheme | null>(null);
  /** On a client, the default theme it inherits from; null on the default itself. */
  private readonly base = signal<LoginTheme | null>(null);
  protected readonly loadError = signal<string | null>(null);
  protected readonly editing = signal(false);
  /** One write at a time per editor: a save, or one image's upload or removal. */
  protected readonly busy = signal<Busy>(null);
  private readonly error = signal<ApiError | null>(null);
  protected readonly imageError = signal<Partial<Record<ThemeImageField, string>>>({});
  /** While editing: the values typed, and on a client which fields are switched to Own. */
  private readonly draft = signal<ThemeValues | null>(null);
  private readonly ownDraft = signal<Record<ThemeText, boolean> | null>(null);
  protected readonly presets = PRESETS;
  /** The accent picker's popover is open. */
  protected readonly palette = signal(false);
  /** The last valid accent of the form, for the swatch and the preview while the hex is half typed. */
  private readonly lastAccent = signal('');

  protected readonly form = computed(() => this.draft() ?? valuesOf(this.loaded()));
  private readonly ownFlags = computed(
    () => this.ownDraft() ?? (Object.fromEntries(THEME_TEXTS.map((k) => [k, !!this.loaded()?.[k]])) as Record<ThemeText, boolean>),
  );
  protected readonly generalError = computed(() => {
    const e = this.error();
    return e && !(THEME_TEXTS as readonly string[]).includes(e.field ?? '') ? e.message : null;
  });

  /** What the theme's own fields would be if saved now: on a client, '' where not switched to Own. */
  private readonly current = computed<ThemeValues>(() => {
    const f = this.form();
    const own = this.ownFlags();
    const out = { ...f, accent: normalAccent(f.accent) };
    if (this.client()) for (const k of THEME_TEXTS) if (!own[k]) out[k] = '';
    const loaded = valuesOf(this.loaded());
    for (const k of THEME_TEXTS) if (this.loaded()?.configured?.[k]) out[k] = loaded[k];
    return out;
  });

  /** The swatch of the colour input: the form's accent when valid, else the last valid, else what applies. */
  protected readonly swatch = computed(() => {
    const a = this.form().accent.trim();
    if (isHex(a)) return a.toLowerCase();
    return this.lastAccent() || this.inherited('accent');
  });

  protected readonly preview = computed(() => {
    const cur = { ...this.current() };
    if (cur.accent && !isHex(cur.accent)) cur.accent = this.lastAccent();
    const own = { ...(this.loaded() as LoginTheme), ...cur };
    return this.client() ? applied(this.base()!, own) : applied(own);
  });

  constructor() {
    effect(() => {
      const id = this.id();
      untracked(() => void this.load(id));
    });
  }

  private async load(id: string | null): Promise<void> {
    this.loaded.set(null);
    this.base.set(null);
    this.loadError.set(null);
    this.reset();
    this.imageError.set({});
    this.busy.set(null);
    try {
      const [def, own] = await Promise.all([this.api.theme(null), id === null ? null : this.api.theme(id)]);
      if (id !== this.id()) return;
      this.base.set(own ? def : null);
      this.loaded.set(own ?? def);
      this.lastAccent.set(this.loaded()!.accent);
    } catch (err) {
      if (id !== this.id()) return;
      this.loadError.set(apiError(err).message);
    }
  }

  private reset(): void {
    this.editing.set(false);
    this.palette.set(false);
    this.draft.set(null);
    this.ownDraft.set(null);
    this.error.set(null);
  }

  /** A configured field's tag, naming its source (settings-provisioning design Decision 14); null when not configured. */
  protected configTag(k: ThemeText | ThemeImageField): string | null {
    const src = this.loaded()?.configured?.[k];
    if (!src) return null;
    return src === 'IDP_SETTINGS_FILE' ? 'Set by the settings file' : `Set by configuration (${src})`;
  }

  /** Every text and the accent configured: nothing to edit (images have no Edit). */
  protected readonly allConfigured = computed(() => THEME_TEXTS.every((k) => !!this.loaded()?.configured?.[k]));

  protected isOwn(k: ThemeText): boolean {
    return this.client() ? this.ownFlags()[k] : true;
  }

  /** The value field k takes from above: the default's on a client, else the built-in one. */
  private inherited(k: ThemeText): string {
    return (this.client() ? this.base()?.[k] : '') || BUILT_IN[k];
  }

  /** The value a box shows when not edited: the own value, or what applies instead. */
  protected shown(k: ThemeText): string {
    const v = this.current()[k];
    return v && this.isOwn(k) ? (k === 'accent' && !isHex(v) ? this.lastAccent() : v) : this.inherited(k);
  }

  /** Where a field's value comes from, when not its own: Default or Built-in. */
  protected tag(k: ThemeText): string | null {
    const conf = this.configTag(k);
    if (conf) return conf;
    if (this.isOwn(k) && this.form()[k].trim() !== '') return null;
    return this.client() && this.base()?.[k] ? 'Default' : 'Built-in';
  }

  protected placeholder(k: ThemeText): string | null {
    return this.inherited(k) || null;
  }

  protected image(w: ThemeImageField) {
    return this.loaded()?.[w] ?? (this.client() ? this.base()?.[w] : null) ?? null;
  }

  protected imageTag(w: ThemeImageField): string | null {
    const conf = this.configTag(w);
    if (conf) return conf;
    if (this.loaded()?.[w]) return null;
    return this.client() && this.base()?.[w] ? 'Default' : 'Built-in';
  }

  protected fieldError(k: ThemeText): string | null {
    const e = this.error();
    return e?.field === k ? e.message : null;
  }

  protected edit(): void {
    this.error.set(null);
    this.draft.set(valuesOf(this.loaded()));
    this.ownDraft.set({ ...this.ownFlags() });
    this.editing.set(true);
  }

  protected cancel(): void {
    this.reset();
    this.lastAccent.set(this.loaded()?.accent ?? '');
  }

  protected set(k: ThemeText, e: Event): void {
    this.setValue(k, (e.target as HTMLInputElement).value);
  }

  private setValue(k: ThemeText, v: string): void {
    if (this.error()?.field === k) this.error.set(null);
    this.draft.set({ ...this.form(), [k]: v });
    if (k === 'accent' && isHex(v.trim())) this.lastAccent.set(v.trim().toLowerCase());
  }

  /** A preset: sets the field and closes the picker. */
  protected pickPreset(c: string): void {
    this.setValue('accent', c);
    this.palette.set(false);
  }

  protected pickColour(e: Event): void {
    this.setValue('accent', (e.target as HTMLInputElement).value.toLowerCase());
  }

  /** On: the own value as loaded, or else what applied until now (design Decision 6). */
  protected setOwn(k: ThemeText, on: boolean): void {
    if (this.error()?.field === k) this.error.set(null);
    this.ownDraft.set({ ...this.ownFlags(), [k]: on });
    if (on && this.form()[k] === '') this.setValue(k, this.inherited(k));
  }

  protected async save(e: Event): Promise<void> {
    e.preventDefault();
    if (this.busy() !== null) return;
    this.notices.clear();
    this.error.set(null);
    const id = this.id();
    const body = patchOf(valuesOf(this.loaded()), this.current());
    if (Object.keys(body).length === 0) {
      this.cancel();
      return;
    }
    this.busy.set('save');
    try {
      const t = await this.api.patchTheme(id, body);
      if (id !== this.id()) return;
      this.loaded.set(t);
      this.cancel();
      this.notices.say(this.client() ? `Saved the theme of ${this.client()!.client_id}.` : 'Saved the default theme.');
    } catch (err) {
      if (id !== this.id()) return;
      this.error.set(apiError(err));
    } finally {
      if (id === this.id()) this.busy.set(null);
    }
  }

  protected upload(w: ThemeImageField, e: Event): void {
    const input = e.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = '';
    if (!file) return;
    if (!IMAGE_TYPES.includes(file.type)) {
      this.imageError.update((m) => ({ ...m, [w]: 'Choose a PNG, JPEG or WebP image.' }));
      return;
    }
    void this.writeImage(w, () => this.api.putThemeImage(this.id(), w, file), 'Uploaded');
  }

  protected remove(w: ThemeImageField): Promise<void> {
    return this.writeImage(w, () => this.api.deleteThemeImage(this.id(), w), 'Removed');
  }

  /** An image write: only the images and updated_at are taken from its answer; the texts' draft stays. */
  private async writeImage(w: ThemeImageField, op: () => Promise<LoginTheme>, done: string): Promise<void> {
    if (this.busy() !== null) return;
    this.notices.clear();
    this.imageError.update((m) => ({ ...m, [w]: undefined }));
    const id = this.id();
    this.busy.set(w);
    try {
      const t = await op();
      if (id !== this.id()) return;
      this.loaded.update((l) => l && { ...l, logo: t.logo, background: t.background, updated_at: t.updated_at, configured: t.configured });
      const c = this.client();
      this.notices.say(c ? `${done} ${c.client_id}'s ${w}.` : `${done} the ${w}.`);
    } catch (err) {
      if (id !== this.id()) return;
      const a = apiError(err);
      const m = a.status === 413 && a.error === 'error' ? 'The image must be at most 2 MiB.' : a.message;
      this.imageError.update((x) => ({ ...x, [w]: m }));
    } finally {
      if (id === this.id()) this.busy.set(null);
    }
  }
}
