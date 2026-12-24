import { autoClearNotice, noticeTone } from '../notices';
import { ChangeDetectionStrategy, Component, OnInit, computed, effect, inject, input, signal } from '@angular/core';
import { ColorPicker, Icon, ImageField, Notice } from '@pico/pico-uikit';
import { failure } from './rules';
import { BACKGROUND_PRESETS, type LoginTheme, TOPBARS, type ThemeTextPatch, ToolsApi } from './tools-api';
import { type AdminKey, t } from '../i18n/messages';

type TextField = 'wordmark' | 'accent' | 'topbar';
const TEXT_FIELDS: readonly TextField[] = ['wordmark', 'accent', 'topbar'];
type Values = Record<TextField | 'background_preset', string>;
/** The background is one of two things: a preset (a look drawn by the pages' stylesheet) or the uploaded picture. */
type Background = 'preset' | 'custom';

/** What an empty value shows when neither this theme nor the default theme sets it. */
const DEFAULT_ACCENT = '#0b5cad';

/** The top bar's words, by its value. */
const TOPBAR_KEYS: Record<string, AdminKey> = {
  follow: 'admin.theme_editor.topbar_follow',
  dark: 'admin.theme.topbar.dark',
  accent: 'admin.theme.accent_colour',
};

/** The background presets' names and notes, by their value. */
const PRESET_KEYS: Record<string, AdminKey> = {
  plain: 'admin.theme.preset.plain',
  aurora: 'admin.theme.preset.aurora',
  gradient: 'admin.theme.preset.gradient',
  dots: 'admin.theme.preset.dots',
  grid: 'admin.theme.preset.grid',
  spectrum: 'admin.theme.preset.spectrum',
  deep: 'admin.theme.preset.deep',
};
const PRESET_NOTE_KEYS: Record<string, AdminKey> = {
  plain: 'admin.theme_editor.preset_note_plain',
  aurora: 'admin.theme_editor.preset_note_aurora',
  gradient: 'admin.theme_editor.preset_note_gradient',
  dots: 'admin.theme_editor.preset_note_dots',
  grid: 'admin.theme_editor.preset_note_grid',
  spectrum: 'admin.theme_editor.preset_note_spectrum',
  deep: 'admin.theme_editor.preset_note_deep',
};

const EMPTY: Values = { wordmark: '', accent: '', topbar: '', background_preset: '' };

/**
 * The login theme, in one card: the wordmark, the accent colour, the top bar, the logo and the background (a preset, or a
 * custom picture), then a preview of the sign-in page. Each row is a label on the left and its control on the right; the
 * control is the same in display and in edit, only disabled while display. Without `clientId` it is the default theme;
 * with one it is that client's theme, where `configured` names the fields the server fixes and an empty field inherits
 * the default theme's value, shown in italics. Save sends only the changed fields and images. Writes need write on the
 * root folder (`editable`).
 */
@Component({
  selector: 'idp-theme-editor',
  imports: [ColorPicker, Icon, ImageField, Notice],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section class="kit-card" [attr.aria-busy]="busy() || null">
      <div class="kit-card-head">
        <div class="kit-bar-start"><h2>{{ t('admin.theme_editor.title') }}</h2></div>
        <div class="kit-bar-end kit-form-actions">
          @if (editing()) {
            @if (dirty()) { <span class="kit-unsaved">{{ t('admin.theme_editor.unsaved') }}</span> }
            <button type="button" class="kit-btn ghost" [disabled]="busy()" (click)="cancel()">{{ t('admin.common.cancel') }}</button>
            <button type="button" class="kit-btn primary" [disabled]="busy() || !dirty() || !valid()" (click)="save()">{{ t('admin.common.save') }}</button>
          } @else if (editable() && theme()) {
            <button type="button" class="kit-btn" (click)="startEdit()"><kit-icon name="edit" /> {{ t('admin.common.edit') }}</button>
          }
        </div>
      </div>
      <div class="kit-card-body-padded">
        @if (error(); as e) { <kit-notice tone="bad"><span class="kit-visually-hidden">{{ t('admin.theme_editor.error_prefix') }}</span>{{ e }}</kit-notice> }
        @if (notice(); as n) { <kit-notice tone="ok">{{ n }}</kit-notice> }
        @if (theme(); as th) {
          <div class="theme-rows">
            <div class="theme-row">
              <div class="theme-label"><label class="kit-label" for="theme-wordmark">{{ t('admin.theme.field.wordmark') }}</label></div>
              <div class="theme-value">
                <input id="theme-wordmark" type="text" maxlength="64" [disabled]="!editing() || locked(th, 'wordmark')"
                  [placeholder]="view().wordmark" [value]="editing() ? draft().wordmark : view().wordmark" (input)="patch('wordmark', value($event))" />
                @if (inherits('wordmark')) { <em class="theme-inherit">{{ t('admin.theme_editor.inherited') }}</em> }
              </div>
            </div>

            <div class="theme-row">
              <div class="theme-label"><span class="kit-label">{{ t('admin.theme.accent_colour') }}</span></div>
              <div class="theme-value">
                <kit-color-picker [value]="view().accent" (valueChange)="patch('accent', $event)" label="" [pickerLabel]="t('admin.theme_editor.accent_picker')"
                  [invalidText]="t('admin.theme_editor.accent_invalid')" [disabled]="!editing() || locked(th, 'accent')" />
                @if (inherits('accent')) { <em class="theme-inherit">{{ t('admin.theme_editor.inherited') }}</em> }
              </div>
            </div>

            <div class="theme-row">
              <div class="theme-label"><span class="kit-label" id="theme-topbar-label">{{ t('admin.theme.field.topbar') }}</span></div>
              <div class="theme-value">
                <div class="theme-radios" role="radiogroup" aria-labelledby="theme-topbar-label">
                  @for (b of topbars; track b) {
                    <label class="theme-radio">
                      <input type="radio" name="theme-topbar" [value]="b" [checked]="view().topbar === b" [disabled]="!editing() || locked(th, 'topbar')" (change)="patch('topbar', b)" />
                      <span>{{ topbarWord(b) }}</span>
                    </label>
                  }
                </div>
                @if (inherits('topbar')) { <em class="theme-inherit">{{ t('admin.theme_editor.inherited') }}</em> }
              </div>
            </div>

            <div class="theme-row">
              <div class="theme-label"><span class="kit-label">{{ t('admin.theme_editor.logo') }}</span></div>
              <div class="theme-value">
                <kit-image class="theme-picture" [class.is-editing]="editing()" [src]="logoSrc(th)" [alt]="t('admin.theme_editor.logo')" [emptyText]="t('admin.theme_editor.logo_empty')"
                  [editing]="editing() && !locked(th, 'logo')" [(file)]="logoFile" accept="image/png,image/jpeg,image/webp" [maxSize]="2 * 1024 * 1024"
                  [label]="t('admin.theme_editor.logo_drop')" [dropLabel]="t('admin.theme_editor.logo_drop_active')" [hint]="t('admin.theme_editor.logo_hint')"
                  [removePictureLabel]="t('admin.theme_editor.logo_remove')" (removed)="removeLogo.set(true)" [rejectedText]="rejectedText" />
                @if (inheritedLogo()) { <em class="theme-inherit">{{ t('admin.theme_editor.inherited') }}</em> }
                @if (editing() && th.logo && !logoFile() && !removeLogo() && !locked(th, 'logo')) {
                  <button type="button" class="kit-btn ghost" (click)="removeLogo.set(true)">{{ t('admin.theme_editor.logo_remove') }}</button>
                }
                @if (removeLogo()) { <p class="kit-field-hint">{{ t('admin.theme_editor.logo_removed') }}</p> }
              </div>
            </div>

            <div class="theme-row">
              <div class="theme-label"><span class="kit-label" id="theme-bg-label">{{ t('admin.theme.field.background') }}</span></div>
              <div class="theme-value">
                <div class="kit-tiles" role="radiogroup" aria-labelledby="theme-bg-label">
                  @for (p of presets; track p) {
                    <label class="kit-tile">
                      <input type="radio" name="theme-bg" [value]="p" [checked]="shownBackground() === 'preset' && view().preset === p"
                        [disabled]="!editing() || locked(th, 'background_preset')" (change)="choosePreset(p)" />
                      <span class="kit-tile-title">{{ presetWord(p) }}</span>
                      <span class="kit-tile-note">{{ t(presetNote(p)) }}</span>
                    </label>
                  }
                  <label class="kit-tile">
                    <input type="radio" name="theme-bg" value="custom" [checked]="shownBackground() === 'custom'"
                      [disabled]="!editing() || locked(th, 'background')" (change)="chooseCustom()" />
                    <span class="kit-tile-title">{{ t('admin.theme_editor.custom_image') }}</span>
                    <span class="kit-tile-note">{{ t('admin.theme_editor.custom_note') }}</span>
                  </label>
                </div>
                @if (inheritedBackground()) { <em class="theme-inherit">{{ t('admin.theme_editor.inherited') }}</em> }
                <kit-image class="theme-picture" [class.is-editing]="editing()" [src]="shownBackground() === 'custom' ? bgImage() : null" [alt]="t('admin.theme_editor.custom_image')" [emptyText]="shownBackground() === 'custom' ? t('admin.theme_editor.background_empty') : ''"
                  [editing]="editing() && shownBackground() === 'custom' && !locked(th, 'background')" [(file)]="backgroundFile" accept="image/png,image/jpeg,image/webp" [maxSize]="2 * 1024 * 1024"
                  [label]="t('admin.theme_editor.background_drop')" [dropLabel]="t('admin.theme_editor.background_drop_active')" [hint]="t('admin.theme_editor.logo_hint')"
                  [rejectedText]="rejectedText" />
                @if (shownBackground() === 'preset') { <kit-notice tone="info">{{ t('admin.theme_editor.custom_hint') }}</kit-notice> }
              </div>
            </div>

            <div class="theme-row">
              <div class="theme-label"><span class="kit-label">{{ t('admin.theme_editor.preview') }}</span></div>
              <div class="theme-value">
                <div class="theme-preview" [attr.data-look]="previewLook()" [attr.data-topbar]="view().topbar"
                  [style.--accent]="view().accent" [style.background-image]="previewImage()">
                  <div class="theme-preview-bar">
                    @if (logoSrc(th); as src) { <img [src]="src" alt="" /> } @else {<svg class="theme-preview-mark" viewBox="-5.784 -11.568 46.272 46.272" fill="currentColor" aria-hidden="true" focusable="false"><path fill-rule="evenodd" d="M3 0H31.704A3 3 0 0 1 34.704 3V20.136A3 3 0 0 1 31.704 23.136H3A3 3 0 0 1 0 20.136V3A3 3 0 0 1 3 0ZM13.014 3.856H21.69A1.446 1.446 0 0 1 21.69 6.748H13.014A1.446 1.446 0 0 1 13.014 3.856Z"/></svg>}
                    <span>{{ view().wordmark }}</span>
                  </div>
                  <div class="theme-preview-stage">
                    <div class="theme-preview-card">
                      <strong>{{ t('admin.theme_editor.preview_heading') }}</strong>
                      <span class="theme-preview-field" aria-hidden="true"></span>
                      <span class="theme-preview-button" aria-hidden="true">{{ t('admin.theme_editor.preview_button') }}</span>
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </div>
        }
      </div>
    </section>
  `,
  styles: `
    .theme-rows { display: grid; }
    .theme-row { display: grid; grid-template-columns: minmax(8rem, 1fr) minmax(0, 3fr); gap: var(--space-4); align-items: start; padding-block: var(--space-3); border-top: 1px solid var(--color-border); }
    .theme-row:first-child { border-top: 0; }
    .theme-label { display: grid; gap: var(--space-1); }
    .theme-value { display: grid; gap: var(--space-2); justify-items: start; min-width: 0; }
    .theme-value > input { max-width: 100%; }
    .theme-radios { display: grid; gap: var(--space-2); }
    .theme-radio input { accent-color: var(--color-primary); }
    .theme-radio { display: inline-flex; align-items: center; gap: var(--space-2); cursor: pointer; }
    .theme-radio:has(input:disabled) { cursor: default; opacity: 0.7; }
    .theme-value > .kit-tiles { width: 100%; }
    .theme-picture { display: block; width: 100%; box-sizing: border-box; }
    .theme-picture.is-editing { border: 1px solid var(--color-border-strong); border-radius: var(--radius-m); overflow: hidden; }
    .theme-inherit { font-style: italic; color: var(--color-text-muted, inherit); font-size: 0.875rem; }
    @media (max-width: 40rem) { .theme-row { grid-template-columns: minmax(0, 1fr); } }
    .theme-preview { position: relative; overflow: hidden; width: 100%; max-width: 36rem; border-radius: var(--radius-m); border: 1px solid var(--color-border); background: #f4f5f7; color: #1b1f24; background-size: cover; background-position: center; }
    .theme-preview[data-topbar='dark'] .theme-preview-bar { background: #1b1f24; color: #f4f5f7; }
    .theme-preview[data-topbar='accent'] .theme-preview-bar { background: var(--accent); color: #fff; }
    .theme-preview[data-topbar='follow'] .theme-preview-bar { background: #fff; color: #1b1f24; }
    .theme-preview-bar { display: flex; align-items: center; gap: var(--space-2); padding: var(--space-2) var(--space-3); font-weight: 600; border-bottom: 1px solid var(--color-border); }
    .theme-preview-bar img, .theme-preview-mark { height: 1.5rem; width: auto; }
    .theme-preview-stage { min-height: 14rem; display: grid; place-items: center; padding: var(--space-4); }
    .theme-preview-card { display: grid; gap: var(--space-2); width: min(16rem, 100%); padding: var(--space-4); border-radius: var(--radius-m); background: #fff; color: #1b1f24; box-shadow: 0 2px 10px rgb(0 0 0 / 0.15); }
    .theme-preview-field { height: 2rem; border-radius: var(--radius-s); border: 1px solid #c8ccd2; }
    .theme-preview-button { display: grid; place-items: center; height: 2rem; border-radius: var(--radius-s); background: var(--accent); color: #fff; font-weight: 600; }
    .theme-preview[data-look='plain'], .theme-preview[data-look='custom'] { background-color: #f4f5f7; }
    .theme-preview[data-look='aurora'] { background: radial-gradient(60% 50% at 30% 0%, color-mix(in srgb, var(--accent) 45%, #fff), transparent 70%), radial-gradient(50% 50% at 80% 100%, color-mix(in srgb, var(--accent) 25%, #fff), transparent 70%), #eef3f8; }
    .theme-preview[data-look='gradient'] { background: linear-gradient(135deg, var(--accent), color-mix(in srgb, var(--accent) 40%, #fff)); }
    .theme-preview[data-look='dots'] { background: radial-gradient(color-mix(in srgb, var(--accent) 35%, transparent) 1.5px, transparent 1.5px) 0 0 / 12px 12px, #f4f5f7; }
    .theme-preview[data-look='grid'] { background: linear-gradient(color-mix(in srgb, var(--accent) 25%, transparent) 1px, transparent 1px) 0 0 / 16px 16px, linear-gradient(90deg, color-mix(in srgb, var(--accent) 25%, transparent) 1px, transparent 1px) 0 0 / 16px 16px, #f4f5f7; }
    .theme-preview[data-look='spectrum'] { background: conic-gradient(from 0deg, var(--accent), color-mix(in srgb, var(--accent) 30%, #fff), var(--accent)); }
    .theme-preview[data-look='deep'] { background: radial-gradient(60% 40% at 50% 0%, var(--accent), transparent 80%), #12171d; color: #f4f5f7; }
    .theme-preview[data-look='deep'] .theme-preview-card { background: #1b222b; color: #f4f5f7; }
  `,
})
export class ThemeEditor implements OnInit {
  private readonly api = inject(ToolsApi);
  /** Whether the caller may change the default theme (write on the root folder). */
  readonly editable = input(false);
  /** The client whose theme this is; null for the default theme. */
  readonly clientId = input<string | null>(null);
  protected readonly t = t;
  protected readonly topbars = TOPBARS;
  protected readonly presets = BACKGROUND_PRESETS;
  protected readonly theme = signal<LoginTheme | null>(null);
  /** For a client, the default theme: what its empty values inherit. Null for the default theme itself. */
  protected readonly fallback = signal<LoginTheme | null>(null);
  protected readonly editing = signal(false);
  protected readonly draft = signal<Values>({ ...EMPTY });
  private readonly original = signal<Values>({ ...EMPTY });
  protected readonly background = signal<Background>('preset');
  private readonly originalBackground = signal<Background>('preset');
  protected readonly busy = signal(false);
  protected readonly error = signal<string | null>(null);
  protected readonly notice = signal<string | null>(null);
  private readonly autoClear = autoClearNotice(this.notice, noticeTone);
  /** The logo and the background picked in edit mode (uploaded on Save), and whether the saved logo is to be removed. */
  protected readonly logoFile = signal<File | null>(null);
  protected readonly backgroundFile = signal<File | null>(null);
  protected readonly removeLogo = signal(false);
  protected readonly rejectedText = (r: { name: string; reason: 'type' | 'size' }) =>
    t('admin.theme_editor.logo_rejected', {
      name: r.name,
      reason: t(r.reason === 'size' ? 'admin.theme_editor.logo_too_large' : 'admin.theme_editor.logo_not_accepted'),
    });

  /** The values in the draft in edit mode, the saved ones otherwise (empty where inherited). */
  private readonly shown = computed(() => (this.editing() ? this.draft() : this.original()));
  /** The values on screen: an empty value shows the default theme's, else the built-in one. */
  protected readonly view = computed(() => {
    const own = this.shown();
    const fb = this.clientId() ? this.fallback() : null;
    const pick = (f: TextField | 'background_preset', def: string) => own[f] || fb?.[f] || def;
    return {
      wordmark: pick('wordmark', t('admin.theme_editor.preview_product')),
      accent: pick('accent', DEFAULT_ACCENT),
      topbar: pick('topbar', 'follow'),
      preset: pick('background_preset', 'aurora'),
    };
  });
  /** The background as shown: the draft's in edit mode, the saved one otherwise. */
  protected readonly shownBackground = computed(() => (this.editing() ? this.background() : this.originalBackground()));
  /** The inherited state of a value: a client's empty value that the default theme sets. */
  protected readonly inheritedBackground = computed(
    () => !!this.clientId() && !!this.fallback() && !this.theme()?.background && !this.shown().background_preset,
  );
  protected readonly inheritedLogo = computed(() => !!this.clientId() && !!this.fallback()?.logo && (this.removeLogo() || !this.theme()?.logo));
  /** The picture shown for a custom background: this theme's, else the default's when it inherits one. */
  protected readonly bgImage = computed(() => {
    if (this.pickedImage()) return this.pickedImage();
    const th = this.theme();
    if (!th) return null;
    if (th.background) return th.background.url;
    return this.inheritedBackground() ? (this.fallback()?.background?.url ?? null) : null;
  });
  protected readonly previewLook = computed(() => (this.shownBackground() === 'custom' ? 'custom' : this.view().preset));
  protected readonly previewImage = computed(() => {
    const url = this.shownBackground() === 'custom' ? this.bgImage() : null;
    return url ? `url("${url}")` : null;
  });

  /** A text value or the background differs from the saved one, or a logo is picked or removed. */
  protected readonly dirty = computed(() => {
    const d = this.draft();
    const o = this.original();
    const textChanged = TEXT_FIELDS.some((f) => d[f] !== o[f]);
    const backgroundChanged =
      this.background() !== this.originalBackground() ||
      (this.background() === 'preset' && d.background_preset !== o.background_preset) ||
      !!this.backgroundFile();
    return textChanged || backgroundChanged || !!this.logoFile() || this.removeLogo();
  });
  /** A valid accent, and a picture when the background is custom and one is shown. */
  protected readonly valid = computed(() => {
    const accentOk = /^#[0-9a-f]{6}$/i.test(this.draft().accent) || this.draft().accent === '';
    const pictureOk = this.background() !== 'custom' || !!this.backgroundFile() || !!this.bgImage();
    return accentOk && pictureOk;
  });

  /** The picture chosen for the background, as a temporary address for the preview until Save or Cancel. */
  private readonly pickedImage = signal<string | null>(null);
  private pickedUrl: string | null = null;
  /** The logo picked in edit mode, as a temporary address for the preview until Save or Cancel. */
  private readonly pickedLogo = signal<string | null>(null);
  private pickedLogoUrl: string | null = null;

  constructor() {
    effect(() => {
      const file = this.logoFile();
      if (this.pickedLogoUrl) URL.revokeObjectURL(this.pickedLogoUrl);
      this.pickedLogoUrl = file ? URL.createObjectURL(file) : null;
      this.pickedLogo.set(this.pickedLogoUrl);
    });
    effect(() => {
      const file = this.backgroundFile();
      if (this.pickedUrl) URL.revokeObjectURL(this.pickedUrl);
      this.pickedUrl = file ? URL.createObjectURL(file) : null;
      this.pickedImage.set(this.pickedUrl);
    });
  }

  ngOnInit(): void {
    void this.load();
  }

  private async load(): Promise<void> {
    try {
      const id = this.clientId();
      const t0 = id ? await this.api.clientTheme(id) : await this.api.theme();
      this.fallback.set(id ? await this.api.theme() : null);
      this.theme.set(t0);
      this.setSaved(t0);
      this.error.set(null);
    } catch (err) {
      this.error.set(failure(err).message);
    }
  }

  /** Takes a theme as the saved values (its own, empty where inherited), and resets the draft to them. */
  private setSaved(th: LoginTheme): void {
    const values: Values = { wordmark: th.wordmark, accent: th.accent, topbar: th.topbar, background_preset: th.background_preset };
    this.original.set(values);
    this.draft.set({ ...values });
    const inheritsCustom = !th.background && !th.background_preset && !!this.fallback()?.background;
    const bg: Background = th.background || inheritsCustom ? 'custom' : 'preset';
    this.originalBackground.set(bg);
    this.background.set(bg);
  }

  /** Whether a text value is empty here and inherited from the default theme (a client's only). */
  protected inherits(field: TextField): boolean {
    return !!this.clientId() && !!this.fallback() && !this.shown()[field];
  }

  protected locked(th: LoginTheme, field: string): boolean {
    return !!th.configured[field];
  }

  protected topbarWord(b: string): string {
    const k = TOPBAR_KEYS[b];
    return k ? t(k) : b;
  }

  protected presetWord(p: string): string {
    const k = PRESET_KEYS[p];
    return k ? t(k) : p;
  }

  protected presetNote(p: string): AdminKey {
    return PRESET_NOTE_KEYS[p];
  }

  /** The logo to show: this theme's, else the default theme's for a client, else none (the built-in logo). */
  protected logoSrc(th: LoginTheme): string | null {
    if (this.pickedLogo()) return this.pickedLogo();
    if (this.removeLogo()) return this.fallback()?.logo?.url ?? null;
    return th.logo?.url ?? this.fallback()?.logo?.url ?? null;
  }

  protected value(e: Event): string {
    return (e.target as HTMLInputElement).value;
  }

  protected patch(field: TextField, v: string): void {
    this.draft.update((d) => ({ ...d, [field]: v }));
  }

  /** A preset tile: the background becomes that preset; on Save it replaces a saved picture. */
  protected choosePreset(p: string): void {
    this.background.set('preset');
    this.backgroundFile.set(null);
    this.draft.update((d) => ({ ...d, background_preset: p }));
  }

  /** The Custom image tile: the picture is chosen in the row below and uploaded on Save. */
  protected chooseCustom(): void {
    this.background.set('custom');
  }

  protected startEdit(): void {
    this.notice.set(null);
    this.draft.set({ ...this.original() });
    this.background.set(this.originalBackground());
    this.logoFile.set(null);
    this.backgroundFile.set(null);
    this.removeLogo.set(false);
    this.editing.set(true);
  }

  protected cancel(): void {
    this.logoFile.set(null);
    this.backgroundFile.set(null);
    this.removeLogo.set(false);
    this.background.set(this.originalBackground());
    this.editing.set(false);
  }

  protected async save(): Promise<void> {
    const body: Partial<Record<TextField | 'background_preset', string>> = {};
    for (const f of TEXT_FIELDS) if (this.draft()[f] !== this.original()[f]) body[f] = this.draft()[f];
    // A preset replaces a saved picture on the server, so it is sent when the background becomes a preset.
    const ownPicture = !!this.theme()?.background;
    if (this.background() === 'preset' && (ownPicture || this.draft().background_preset !== this.original().background_preset)) {
      body.background_preset = this.draft().background_preset || 'aurora';
    }
    this.busy.set(true);
    this.error.set(null);
    try {
      const id = this.clientId() ?? undefined;
      let th = this.theme()!;
      if (Object.keys(body).length) th = id ? await this.api.patchClientTheme(id, body as ThemeTextPatch) : await this.api.patchTheme(body as ThemeTextPatch);
      const picture = this.backgroundFile();
      if (this.background() === 'custom' && picture) th = await this.api.uploadThemeImage('background', picture, id);
      const file = this.logoFile();
      if (file) th = await this.api.uploadThemeImage('logo', file, id);
      else if (this.removeLogo()) th = await this.api.removeThemeImage('logo', id);
      this.theme.set(th);
      this.setSaved(th);
      this.logoFile.set(null);
      this.backgroundFile.set(null);
      this.removeLogo.set(false);
      this.editing.set(false);
      this.notice.set(t('admin.theme_editor.saved'));
    } catch (err) {
      this.error.set(failure(err).message);
    } finally {
      this.busy.set(false);
    }
  }
}
