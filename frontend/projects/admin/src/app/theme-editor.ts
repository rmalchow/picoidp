import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { type ApiError, Dismiss, Icon, Toggle, apiError, listOf } from '@idp/kit';
import { AdminApi, type ClientObj, type LoginTheme, type ThemeField, type ThemeImage, type ThemeImageField, type ThemeText, type ThemeValuesOf } from './admin-api';
import { T, type Key, t } from './i18n';
import { BACKGROUND_PRESETS, BUILT_IN, CORNERS, FONTS, LOGO_PLATES, SHADOWS, THEME_TEXTS, TOPBARS, fontStack, type ThemeValues, applied, isHex, normalAccent } from './login-theme';
import { Notices } from './notices';
import { patchOf } from './rules';
import { PRESET_STYLES, ThemePreview } from './theme-preview';

/** A field's label, and its name in running text ("heading"; in German the label). */
const LABEL = (k: ThemeField): Key => `admin.theme.field.${k}`;
const NAME = (k: ThemeField): Key => `admin.theme.name.${k}`;
const FIELDS: readonly ThemeField[] = ['wordmark', 'heading', 'message', 'accent', 'font', 'corners', 'shadow', 'topbar', 'logo_plate', 'logo', 'background'];
/** The rows of the string fields: the background preset is part of the background's row (theme-looks). */
const TEXT_ROWS = THEME_TEXTS.filter((k): k is Exclude<ThemeText, 'background_preset'> => k !== 'background_preset');
/** The choices' levels, in order (theme-looks design Decision 4). */
const LEVELS: Partial<Record<ThemeText, readonly string[]>> = { corners: CORNERS, shadow: SHADOWS, topbar: TOPBARS, logo_plate: LOGO_PLATES };
const IMAGES: readonly ThemeImageField[] = ['logo', 'background'];
const IMAGE_TYPES = ['image/png', 'image/jpeg', 'image/webp'];
/** The image endpoints' body limit (admin-api "Theme administration"), checked when a file is picked. */
const MAX_IMAGE_BYTES = 2 << 20;
/** The accent picker's presets, two rows (accent-any-colour design Decision 3); any #rrggbb is valid. */
const PRESETS = [
  ['#0b5cad', '#4338ca', '#7e22ce', '#be185d', '#b91c1c', '#c2410c', '#b45309'],
  ['#f59e0b', '#ca8a04', '#4d7c0f', '#15803d', '#0f766e', '#0369a1', '#334155'],
];

/** An image change held in the browser until Save (theming-follow-default design Decision 5). */
type Staged = { file: File; url: string } | 'remove';

function valuesOf(t: LoginTheme | null): ThemeValues {
  return {
    wordmark: t?.wordmark ?? '', heading: t?.heading ?? '', message: t?.message ?? '', accent: t?.accent ?? '', font: t?.font ?? '',
    corners: t?.corners ?? '', shadow: t?.shadow ?? '', topbar: t?.topbar ?? '', logo_plate: t?.logo_plate ?? '', background_preset: t?.background_preset ?? '',
  };
}

/** Same members, any order. */
function sameSet(a: readonly string[], b: readonly string[]): boolean {
  return a.length === b.length && a.every((x) => b.includes(x));
}

/**
 * <idp-theme-editor [client]="crm | null" [editable]="…">: the Theming section (admin-theming-ui design
 * Decisions 5–13, theming-follow-default design Decisions 5, 7–9). The default theme for `null`, else the
 * client's, inheriting field by field: a field without an own value shows the default's value in the
 * inherited look (dashed, muted; theming-panel-tweaks), typing into it makes it own, a reset button (or
 * leaving the field empty) makes it inherit again, a lock marks a field the default does not let clients
 * override. On the default a "Clients may override" column. Every change, images included, through Edit/Save, nothing editable while
 * a save runs; the preview, a row of the grid, follows the form.
 */
@Component({
  selector: 'idp-theme-editor',
  imports: [Dismiss, Icon, NgTemplateOutlet, T, ThemePreview, Toggle],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="kit-card-head">
      <h2>{{ 'admin.theme.title' | t }}</h2>
      @if (editable() && loaded()) {
        <div class="kit-form-actions">
          @if (editing()) {
            <button type="submit" [attr.form]="uid" class="kit-btn primary" [disabled]="busy()"><idp-icon name="check" /> {{ 'admin.common.save' | t }}</button>
            <button type="button" class="kit-btn ghost" (click)="cancel()" [disabled]="busy()">{{ 'admin.common.cancel' | t }}</button>
          } @else if (!allConfigured()) {
            <button type="button" (click)="edit()" [disabled]="busy()"><idp-icon name="edit" /> {{ 'admin.common.edit' | t }}</button>
          }
        </div>
      }
    </div>
    @if (loadError(); as e) {
      <p class="kit-notice bad" role="alert">{{ e }}</p>
    } @else if (generalError(); as e) {
      <p class="kit-notice bad" role="alert">{{ e }}</p>
    }
    @if (loaded()) {
      <p class="muted intro">
        @if (client(); as c) { {{ 'admin.theme.intro_client' | t: { client: c.client_id } }} }
        @else { {{ 'admin.theme.intro_default' | t }} }
      </p>
      <form [id]="uid" novalidate (submit)="save($event)">
        <!-- One grid: label | value | right column (a client's reset or lock, the default's override toggle), so that
             every row, images included, keeps its place in both modes (design Decisions 7, 8). -->
        <div class="grid" [class.def]="!client()">
          @if (!client()) {
            <div class="kit-row colhead" aria-hidden="true">
              <span></span><span></span>
              <span class="ch">{{ 'admin.theme.col_override' | t }} @if (configTag('overridable'); as t) { <span class="kit-pill"><idp-icon name="lock" class="lock" />{{ t }}</span> }</span>
            </div>
          }
          @for (k of texts; track k) {
            @let lock = locked(k);
            @let conf = lock ? null : configTag(k);
            @let off = lock || !!conf;
            @let inh = inherits(k);
            @let desc = inh ? ('admin.theme.follows' | t) : null;
            <div class="kit-row">
              <div class="lbl">
                <label class="adm-label" [attr.for]="uid + k">{{ label(k) | t }}</label>
                @if (conf) { <span><span class="kit-pill" [id]="uid + 'tag-' + k"><idp-icon name="lock" class="lock" />{{ conf }}</span></span> }
              </div>
              <div class="val">
                @switch (k) {
                  @case ('message') {
                    <textarea [id]="uid + k" rows="4" [class.inh]="inh" [attr.aria-description]="desc" [value]="shownValue(k)" [attr.placeholder]="placeholder(k)" [readOnly]="ro()" [disabled]="off"
                      [attr.aria-invalid]="fieldError(k) ? true : null" [attr.aria-describedby]="conf ? uid + 'tag-' + k : null" (input)="set(k, $event)" (blur)="leave(k)"></textarea>
                  }
                  @case ('accent') {
                    <div class="accent" idpDismiss (dismissed)="palette.set(false)">
                      <button type="button" class="swatch" [class.inherit]="accentFollows()" [attr.aria-label]="'admin.theme.accent_colour' | t" aria-haspopup="true" [attr.aria-description]="desc"
                        [attr.aria-expanded]="palette()" [disabled]="ro() || off" (click)="palette.set(!palette())"><span [style.background]="swatch()"></span></button>
                      @if (palette()) {
                        <div class="palette" role="group" [attr.aria-label]="'admin.theme.accent_colours' | t">
                          @for (row of presets; track $index) {
                            <div class="presets">
                              @for (c of row; track c) {
                                <button type="button" class="preset" [attr.aria-label]="c" [attr.title]="c" [attr.aria-pressed]="c === swatch()"
                                  [style.background]="c" (click)="pickPreset(c)"></button>
                              }
                            </div>
                          }
                          <label class="more">{{ 'admin.theme.more_colours_link' | t }}
                            <input type="color" class="visually-hidden" [attr.aria-label]="'admin.theme.more_colours' | t" [value]="swatch()" (input)="pickColour($event)" />
                          </label>
                        </div>
                      }
                      <input type="text" [id]="uid + k" [attr.aria-label]="'admin.theme.accent_hex' | t" [class.inh]="inh" [attr.aria-description]="desc" [value]="shownValue(k)" [attr.placeholder]="placeholder(k)" [readOnly]="ro()"
                        [disabled]="off" [attr.aria-invalid]="fieldError(k) ? true : null" [attr.aria-describedby]="conf ? uid + 'tag-' + k : null" (input)="set(k, $event)" (blur)="leave(k)" />
                    </div>
                  }
                  @case ('font') {
                    <!-- Two choices, each named and drawn in its font (theme-fonts); on the default, Roboto Condensed is the built-in one, sent as ''. -->
                    <div class="fonts" role="radiogroup" [attr.aria-label]="label(k) | t" [id]="uid + k" [class.inh]="inh" [attr.aria-description]="desc"
                      [attr.aria-describedby]="conf ? uid + 'tag-' + k : null">
                      @for (o of fonts; track o.value) {
                        <button type="button" role="radio" [attr.aria-checked]="fontShown() === o.value" [class.is-current]="fontShown() === o.value"
                          [style.font-family]="stack(o.value)" [disabled]="ro() || off" (click)="pickFont(o.value)">{{ o.family }}</button>
                      }
                    </div>
                  }
                  @case ('corners') { <ng-container [ngTemplateOutlet]="levels" [ngTemplateOutletContext]="{ k, inh, desc, conf, off }" /> }
                  @case ('shadow') { <ng-container [ngTemplateOutlet]="levels" [ngTemplateOutletContext]="{ k, inh, desc, conf, off }" /> }
                  @case ('topbar') { <ng-container [ngTemplateOutlet]="levels" [ngTemplateOutletContext]="{ k, inh, desc, conf, off }" /> }
                  @case ('logo_plate') { <ng-container [ngTemplateOutlet]="levels" [ngTemplateOutletContext]="{ k, inh, desc, conf, off }" /> }
                  @default {
                    <input type="text" [id]="uid + k" [class.inh]="inh" [attr.aria-description]="desc" [value]="shownValue(k)" [attr.placeholder]="placeholder(k)" [readOnly]="ro()" [disabled]="off"
                      [attr.aria-invalid]="fieldError(k) ? true : null" [attr.aria-describedby]="conf ? uid + 'tag-' + k : null" (input)="set(k, $event)" (blur)="leave(k)" />
                  }
                }
                @if (fieldError(k); as m) { <div class="kit-field-error" role="alert">{{ m }}</div> }
              </div>
              <ng-container [ngTemplateOutlet]="right" [ngTemplateOutletContext]="{ k }" />
              @if (kept(k); as v) { <ng-container [ngTemplateOutlet]="keptLine" [ngTemplateOutletContext]="{ k, v }" /> }
            </div>
          }
          @for (w of images; track w) {
            @let lock = locked(w);
            @let conf = lock ? null : (configTag(w) ?? (w === 'background' ? configTag('background_preset') : null));
            @let img = imageShown(w);
            <div class="kit-row">
              <div class="lbl">
                <span class="adm-label">{{ label(w) | t }}</span>
                @if (w === 'logo') { <span class="muted small">{{ 'admin.theme.logo_where' | t }}</span> }
                @if (conf) { <span><span class="kit-pill" [id]="uid + 'tag-' + w"><idp-icon name="lock" class="lock" />{{ conf }}</span></span> }
              </div>
              <div class="val">
                @if (w === 'background') {
                  <!-- The presets, each drawn in the theme's accent; choosing one drops an uploaded image (theme-looks). -->
                  <div class="tiles" role="radiogroup" [attr.aria-label]="'admin.theme.presets' | t" [class.inh]="imageFollows(w)" [style.--accent]="preview().accent">
                    @for (o of bgPresets; track o) {
                      <button type="button" role="radio" class="tile" [attr.aria-checked]="presetShown() === o" [class.is-current]="presetShown() === o"
                        [disabled]="ro() || lock || !!conf" (click)="pickBgPreset(o)">
                        <span [class]="'sw bg-' + o" aria-hidden="true"></span><span class="tl">{{ presetLabel(o) | t }}</span>
                      </button>
                    }
                  </div>
                }
                @let droppable = editing() && !lock && !conf && !busy();
                <!-- While editing, the box also takes a dropped image, staged like a chosen one (logo-labels). -->
                <div class="thumb-box" [class.inherit]="imageFollows(w)" [class.over]="over() === w" [attr.aria-describedby]="conf ? uid + 'tag-' + w : null"
                  (dragover)="dragOver(w, $event, droppable)" (dragleave)="over.set(null)" (drop)="droppable && drop(w, $event)">
                  @if (imageFollows(w)) { <span class="visually-hidden">{{ 'admin.theme.follows' | t }}</span> }
                  @if (img) {
                    <img [class]="'thumb ' + w" [src]="img.url" [alt]="label(w) | t" />
                  } @else {
                    <span class="muted">{{ (w === 'logo' ? 'admin.theme.builtin_logo' : 'admin.theme.no_image') | t }}</span>
                  }
                  @if (editing() && !lock && !conf) {
                    <span class="box-actions">
                      <label class="kit-btn">
                        <idp-icon name="upload" /> {{ 'admin.theme.upload' | t }}
                        <input type="file" class="visually-hidden" accept="image/png,image/jpeg,image/webp" [attr.aria-label]="'admin.theme.upload_aria' | t: { name: name(w) }"
                          [disabled]="busy()" (change)="pick(w, $event)" />
                      </label>
                      @if (!client() && ownImage(w)) {
                        <button type="button" [attr.aria-label]="'admin.theme.remove_aria' | t: { name: name(w) }" [disabled]="busy()" (click)="unset(w)"><idp-icon name="delete" /> {{ 'admin.common.remove' | t }}</button>
                      }
                    </span>
                  }
                </div>
                @if (imageError()[w]; as m) { <div class="kit-field-error" role="alert">{{ m }}</div> }
              </div>
              <ng-container [ngTemplateOutlet]="right" [ngTemplateOutletContext]="{ k: w }" />
              @if (keptImage(w)) { <ng-container [ngTemplateOutlet]="keptLine" [ngTemplateOutletContext]="{ k: w, v: null }" /> }
            </div>
          }
          <!-- The preview in the value column, as wide as the fields (theming-panel-tweaks). -->
          <div class="kit-row pv">
            <div class="lbl"><span class="adm-label">{{ 'admin.theme.preview' | t }}</span></div>
            <div class="val"><idp-theme-preview [theme]="preview()" [band]="band()" /></div>
          </div>
        </div>
      </form>
    }

    <!-- A choice among levels (corners, shadow; theme-looks; top bar and logo plate, topbar-style), drawn like the font's. -->
    <ng-template #levels let-k="k" let-inh="inh" let-desc="desc" let-conf="conf" let-off="off">
      <div class="levels" role="radiogroup" [attr.aria-label]="label(k) | t" [id]="uid + k" [class.inh]="inh" [attr.aria-description]="desc"
        [attr.aria-describedby]="conf ? uid + 'tag-' + k : null">
        @for (o of levelsOf(k); track o) {
          <button type="button" role="radio" [attr.aria-checked]="choiceShown(k) === o" [class.is-current]="choiceShown(k) === o"
            [disabled]="ro() || off" (click)="pickChoice(k, o)">{{ levelLabel(k, o) | t }}</button>
        }
      </div>
    </ng-template>

    <!-- The right column: the default's override toggle; a client's reset (an own value, while editing) or lock. -->
    <ng-template #right let-k="k">
      <div class="side">
        @if (!client()) {
          <idp-toggle [checked]="overridable(k)" [label]="'admin.theme.may_override' | t: { name: name(k) }" [readonly]="!ovrEditable()"
            (changed)="setOverridable(k, $event)" />
        } @else if (locked(k)) {
          <span class="lockmark" [attr.title]="'admin.theme.lock_title' | t: { name: name(k) }">
            <idp-icon name="lock" class="lock" [label]="'admin.theme.lock_label' | t: { name: name(k) }" />
          </span>
        } @else if (resettable(k)) {
          <button type="button" class="kit-btn ghost icon" [title]="'admin.theme.use_default' | t" [attr.aria-label]="'admin.theme.use_default_aria' | t: { name: name(k) }"
            [disabled]="busy()" (click)="unset(k)"><idp-icon name="reset" /></button>
        }
      </div>
    </ng-template>

    <!-- A locked field's kept own value (design Decision 3): named in both modes; Clear, while editing, empties it on Save. -->
    <ng-template #keptLine let-k="k" let-v="v">
      <div class="kept muted">
        <span>@if (v) { {{ 'admin.theme.kept_value' | t: { client: client()!.client_id, name: name(k), value: v } }} } @else { {{ 'admin.theme.kept' | t: { client: client()!.client_id, name: name(k) } }} }</span>
        @if (configTag(k); as t) {
          <span class="kit-pill"><idp-icon name="lock" class="lock" />{{ t }}</span>
        } @else if (editing()) {
          <button type="button" class="kit-btn ghost" [disabled]="busy()" [attr.aria-label]="'admin.theme.clear_aria' | t: { client: client()!.client_id, name: name(k) }"
            (click)="unset(k)">{{ 'admin.theme.clear' | t }}</button>
        }
      </div>
    </ng-template>
  `,
  styles: [`
    form { display: flex; flex-direction: column; gap: var(--space-4); }
    .intro { margin: calc(-1 * var(--space-2)) 0 var(--space-4); font-size: var(--font-size-s); }
    /* label | value | right: a client's right column is one icon wide, the default's as wide as its header. */
    .grid { display: grid; grid-template-columns: 9rem minmax(0, 1fr) var(--control-height); gap: var(--space-3); align-items: start; }
    .grid.def { grid-template-columns: 9rem minmax(0, 1fr) max-content; }
    /* Each row of the grid is a kit row (a flex line, for lists). Here it spans the grid and takes its columns,
       so label, value and control line up across rows. */
    .grid > .kit-row { grid-column: 1 / -1; display: grid; grid-template-columns: subgrid; align-items: start; padding: 0; min-height: 0; }
    /* The theme grid's settings are not separate list rows: no divider above each one (the kit's .kit-row ~ .kit-row::before). */
    .grid > .kit-row::before { content: none; }
    .row { display: contents; }
    .lbl { display: flex; flex-direction: column; align-items: flex-start; gap: 2px; min-height: var(--control-height); justify-content: center; min-width: 0; }
    .lbl .adm-label { margin: 0; }
    .side { display: flex; align-items: center; justify-content: center; min-height: var(--control-height); }
    .grid.def .side { justify-content: flex-start; }
    .colhead .ch { align-self: end; font-size: var(--font-size-xs); color: var(--color-text-muted); }
    .colhead .kit-pill { margin-left: var(--space-2); }
    .val { min-width: 0; }
    .val input[type=text] { width: 100%; box-sizing: border-box; }
    /* Own values in full contrast in read mode too; an inherited value dashed and muted (theming-panel-tweaks). */
    input[type=text]:read-only:not(:disabled), textarea:read-only:not(:disabled) { color: var(--color-text); background-color: var(--color-surface); }
    .grid .val .inh { border-style: dashed; color: var(--color-text-muted); background-color: var(--color-surface-sunken); }
    .pv > div { margin-top: var(--space-3); }
    input::placeholder, textarea::placeholder { color: var(--color-text-muted); opacity: 1; }
    textarea { display: block; width: 100%; box-sizing: border-box; height: calc(4 * 1.5em + 2 * var(--space-2) + 2px); padding: var(--space-2) var(--space-3);
      font: inherit; line-height: 1.5; resize: none; color: var(--color-text); background: var(--color-surface);
      border: 1px solid var(--color-border-strong); border-radius: var(--radius-m); }
    textarea:focus { outline: none; border-color: var(--color-primary); box-shadow: 0 0 0 3px color-mix(in srgb, var(--color-primary) 30%, transparent); }
    textarea:disabled { color: var(--color-disabled-text); background-color: var(--color-disabled-bg); border-color: var(--color-disabled-border); cursor: not-allowed; }
    .accent { position: relative; display: flex; gap: var(--space-2); }
    /* The font choice: two options, each in its font (theme-fonts). */
    .fonts, .levels { display: inline-flex; gap: 2px; padding: 3px; border: 1px solid var(--color-border); border-radius: var(--radius-pill, 999px); background: var(--color-surface-hover); }
    .fonts button, .levels button { border: 0; border-radius: var(--radius-pill, 999px); padding: 0.3rem 0.9rem; background: transparent; color: var(--color-text-muted); font-size: var(--font-size-m); }
    .fonts button.on, .levels button.on { background: var(--color-surface-raised); color: var(--color-text); box-shadow: var(--shadow-1); }
    .fonts button:disabled, .levels button:disabled { cursor: default; }
    .fonts button.on:disabled, .levels button.on:disabled { color: var(--color-text); }
    .fonts.inh, .levels.inh { border-style: dashed; }
    .fonts.inh button.on, .levels.inh button.on { color: var(--color-text-muted); box-shadow: none; }
    .accent input { flex: 1 1 auto; min-width: 0; }
    idp-icon.lock { width: 1rem; height: 1rem; color: var(--color-text-muted); }
    .kit-pill idp-icon.lock { width: 0.75rem; height: 0.75rem; margin-right: var(--space-1); vertical-align: -0.1em; }
    .lockmark { display: inline-flex; }
    button.icon { width: var(--control-height); min-height: var(--control-height); padding: 0; }
    .swatch { flex: none; width: var(--control-height); height: var(--control-height); padding: 3px; border: 1px solid var(--color-border-strong); border-radius: var(--radius-m); background: var(--color-surface); cursor: pointer; }
    .swatch:disabled { cursor: default; }
    .swatch > span { display: block; width: 100%; height: 100%; border-radius: 3px; }
    .swatch.inherit { border-style: dashed; }
    .swatch.inherit > span { opacity: 0.45; }
    /* The accent picker: presets, one click picks and closes (accent-any-colour design Decision 3). */
    .palette { position: absolute; top: calc(100% + var(--space-1)); left: 0; z-index: 10; display: flex; flex-direction: column; gap: var(--space-2);
      padding: var(--space-3); background: var(--color-surface-raised); border: 1px solid var(--color-border); border-radius: var(--radius-m); box-shadow: var(--shadow-pop); }
    .palette .presets { display: flex; gap: var(--space-2); }
    .preset { width: 1.5rem; height: 1.5rem; min-height: 0; padding: 0; border: 1px solid rgb(0 0 0 / 0.15); border-radius: 4px; cursor: pointer; }
    .preset[aria-pressed=true] { box-shadow: 0 0 0 2px var(--color-surface-raised), 0 0 0 4px var(--color-primary); }
    .more { align-self: flex-start; margin: 0; font-size: var(--font-size-s); color: var(--color-link); cursor: pointer; }
    .more:has(input:focus-visible) { outline: 2px solid var(--color-primary); outline-offset: 2px; }
    /* An image: the box spans the value column, Upload (and the default's Remove) inside it at its right end. */
    .thumb-box { display: flex; align-items: center; gap: var(--space-3); box-sizing: border-box; height: 4rem; padding: 0 var(--space-3);
      border: 1px solid color-mix(in srgb, var(--color-border) 60%, transparent); border-radius: var(--radius-m); }
    .thumb-box.inherit { border-style: dashed; background: var(--color-surface-sunken); }
    .thumb-box.inherit img { opacity: 0.5; }
    .thumb-box.over { border: 2px dashed var(--color-primary); background: var(--color-primary-subtle); }
    .box-actions { display: flex; gap: var(--space-2); margin-left: auto; flex: none; }
    .thumb.logo { display: block; max-height: calc(4rem - 2 * var(--space-2)); max-width: 16rem; min-width: 0; }
    .thumb.background { display: block; height: calc(4rem - 2 * var(--space-2)); aspect-ratio: 16 / 10; object-fit: cover; border-radius: 4px; }
    .kept { grid-column: 2 / -1; display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); margin-top: calc(-1 * var(--space-2));
      font-size: var(--font-size-xs); font-weight: 400; }
    @media (max-width: 40rem) {
      .grid, .grid.def { grid-template-columns: minmax(0, 1fr) auto; column-gap: var(--space-2); row-gap: var(--space-1); }
      .lbl { grid-column: 1 / -1; min-height: 0; margin-top: var(--space-2); }
      .colhead > span:empty { display: none; }
      .kept { grid-column: 1 / -1; margin-top: 0; }
      .thumb.logo { max-width: 100%; }
    }
    /* The background presets as tiles above the upload box (theme-looks). */
    .tiles { display: flex; flex-wrap: wrap; gap: var(--space-2); margin-bottom: var(--space-2); }
    .tile { display: flex; flex-direction: column; align-items: center; gap: 2px; min-height: 0; padding: 3px; border: 1px solid var(--color-border);
      border-radius: var(--radius-m); background: var(--color-surface); color: var(--color-text-muted); font-size: var(--font-size-xs); cursor: pointer; }
    .tile .sw { display: block; width: 4.5rem; height: 2.75rem; border-radius: 4px; }
    .tile.on { border-color: var(--color-primary); color: var(--color-text); box-shadow: 0 0 0 1px var(--color-primary); }
    .tile:disabled { cursor: default; }
    .tiles.inh .tile.on { border-style: dashed; box-shadow: none; color: var(--color-text-muted); }
    .tiles.inh .tile.on .sw { opacity: 0.6; }
  `, PRESET_STYLES],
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
  protected readonly texts = TEXT_ROWS;
  protected readonly bgPresets = BACKGROUND_PRESETS;
  protected readonly images = IMAGES;
  protected readonly presets = PRESETS;
  protected readonly fonts = FONTS;
  protected readonly stack = fontStack;

  /** Loading is keyed on this (design Decision 13): another client's id resets the editor. */
  private readonly id = computed(() => this.client()?.id ?? null);
  /** The preview's client band: the client's stored name and logo; none in the default's preview. */
  protected readonly band = computed(() => {
    const c = this.client();
    return c ? { name: c.display_name, logo: c.logo_url ?? null } : null;
  });
  /** The theme edited here, as loaded (the default's, or the client's with the default's values inside). */
  protected readonly loaded = signal<LoginTheme | null>(null);
  protected readonly loadError = signal<string | null>(null);
  protected readonly editing = signal(false);
  /** A save in progress: one sequence of requests at a time. */
  protected readonly busy = signal(false);
  private readonly error = signal<ApiError | null>(null);
  protected readonly imageError = signal<Partial<Record<ThemeImageField, string>>>({});
  /** While editing: the values typed, the default's override list, and the images picked or removed. */
  private readonly draft = signal<ThemeValues | null>(null);
  private readonly ovrDraft = signal<ThemeField[] | null>(null);
  private readonly staged = signal<Partial<Record<ThemeImageField, Staged>>>({});
  /** The accent picker's popover is open. */
  protected readonly palette = signal(false);
  /** The texts typed into or picked during this edit: own while being emptied, until left empty or reset. */
  private readonly typed = signal<readonly ThemeText[]>([]);
  /** The last valid accent of the form, for the swatch and the preview while the hex is half typed. */
  private readonly lastAccent = signal('');

  protected readonly form = computed(() => this.draft() ?? valuesOf(this.loaded()));
  /** On a client, the default theme it follows (carried in its answer); null on the default itself. */
  private readonly base = computed<ThemeValuesOf | null>(() => (this.client() ? (this.loaded()?.default ?? null) : null));
  private readonly lockedList = computed<readonly ThemeField[]>(() => (this.client() ? (this.loaded()?.locked ?? []) : []));
  private readonly ovr = computed<readonly ThemeField[]>(() => this.ovrDraft() ?? this.loaded()?.overridable ?? FIELDS);
  protected readonly generalError = computed(() => {
    const e = this.error();
    return e && !(THEME_TEXTS as readonly string[]).includes(e.field ?? '') ? e.message : null;
  });

  /** What the theme's texts would be if saved now; a configured field keeps its configured value. */
  private readonly current = computed<ThemeValues>(() => {
    const f = this.form();
    const out = { ...f, accent: normalAccent(f.accent) };
    const loaded = valuesOf(this.loaded());
    for (const k of THEME_TEXTS) if (this.loaded()?.configured?.[k]) out[k] = loaded[k];
    return out;
  });

  /** The accent follows: inherited on a client, empty on the default (the built-in one applies). */
  protected readonly accentFollows = computed(() => (this.client() ? this.inherits('accent') : this.form().accent.trim() === ''));

  /** Inputs read-only: outside editing, and while a save runs (nothing typed then would be sent). */
  protected readonly ro = computed(() => !this.editing() || this.busy());

  /** The swatch: the own accent when valid, else the last valid, else what applies instead. */
  protected readonly swatch = computed(() => {
    if (this.accentFollows()) return this.inherited('accent');
    const a = this.form().accent.trim();
    if (isHex(a)) return a.toLowerCase();
    return this.lastAccent() || this.inherited('accent');
  });

  protected readonly preview = computed(() => {
    const cur = { ...this.current() };
    if (cur.accent && !isHex(cur.accent)) cur.accent = this.lastAccent();
    const own = { ...cur, logo: this.ownImage('logo'), background: this.ownImage('background') };
    const base = this.base();
    return base ? applied(base, own, this.lockedList()) : applied(own);
  });

  /** Every field configured (on the default, the override list too): nothing to edit. */
  protected readonly allConfigured = computed(() => {
    const c = this.loaded()?.configured ?? {};
    return FIELDS.every((k) => !!c[k]) && (!!this.client() || !!c.overridable);
  });

  constructor() {
    effect(() => {
      const id = this.id();
      untracked(() => void this.load(id));
    });
    inject(DestroyRef).onDestroy(() => this.dropStaged());
  }

  private async load(id: string | null): Promise<void> {
    this.loaded.set(null);
    this.loadError.set(null);
    this.reset();
    this.imageError.set({});
    this.busy.set(false);
    try {
      const t = await this.api.theme(id);
      if (id !== this.id()) return;
      this.loaded.set(t);
      this.lastAccent.set(t.accent);
    } catch (err) {
      if (id !== this.id()) return;
      this.loadError.set(apiError(err).message);
    }
  }

  private reset(): void {
    this.editing.set(false);
    this.palette.set(false);
    this.draft.set(null);
    this.typed.set([]);
    this.ovrDraft.set(null);
    this.dropStaged();
    this.error.set(null);
  }

  /** Discards the staged images, revoking their object URLs. */
  private dropStaged(): void {
    for (const s of Object.values(this.staged())) if (s && s !== 'remove') URL.revokeObjectURL(s.url);
    this.staged.set({});
  }

  /** A configured field's tag, the same whichever source fixed it; null when not configured. */
  protected configTag(k: ThemeField | 'background_preset' | 'overridable'): string | null {
    if (!this.loaded()?.configured?.[k]) return null;
    return t('admin.settings.configured');
  }

  /** A field's name in running text: "heading". */
  protected name(k: ThemeField): string {
    return t(NAME(k));
  }

  /** On a client: the default does not let clients override k. */
  protected locked(k: ThemeField | 'background_preset'): boolean {
    return this.lockedList().includes(k === 'background_preset' ? 'background' : k);
  }

  /** What field k shows instead of an own value: the default's on a client, else the built-in one. */
  private inherited(k: ThemeText): string {
    return this.base()?.[k] || BUILT_IN[k];
  }

  protected placeholder(k: ThemeText): string {
    return this.inherited(k) || (k === 'message' ? t('admin.theme.no_message') : '');
  }

  /**
   * On a client: the text shows the default's value in the inherited look: locked, or no own value and
   * nothing typed into it during this edit. Never on the default.
   */
  protected inherits(k: ThemeText): boolean {
    if (!this.client()) return false;
    if (this.locked(k)) return true;
    return !this.configTag(k) && this.form()[k] === '' && !this.typed().includes(k);
  }

  /**
   * The value an input holds: the own value, or (inherited) the value that applies instead, which is
   * never written to the draft (a locked row's kept value stays as loaded, Decision 7).
   */
  protected shownValue(k: ThemeText): string {
    if (this.inherits(k)) return this.inherited(k);
    if (this.configTag(k)) return valuesOf(this.loaded())[k];
    return this.form()[k];
  }

  /** The reset button: an own value, while editing, on a field neither locked nor configured. */
  protected resettable(k: ThemeField): boolean {
    if (!this.editing() || this.locked(k) || this.configTag(k)) return false;
    if (k === 'background') return !!this.ownImage(k) || !!this.form().background_preset;
    return (THEME_TEXTS as readonly string[]).includes(k) ? !this.inherits(k as ThemeText) : !!this.ownImage(k as ThemeImageField);
  }

  /** A locked text's own value kept from before the lock, as the draft holds it; null when none. */
  protected kept(k: ThemeText): string | null {
    return this.locked(k) && this.form()[k] !== '' ? this.form()[k] : null;
  }

  protected keptImage(w: ThemeImageField): boolean {
    return this.locked(w) && !!this.ownImage(w);
  }

  /** The theme's own image as the draft has it: picked, removed, or as loaded. */
  protected ownImage(w: ThemeImageField): ThemeImage | null {
    const s = this.staged()[w];
    if (s === 'remove') return null;
    if (s) return { url: s.url, content_type: s.file.type };
    return this.loaded()?.[w] ?? null;
  }

  /** The image a box shows: the own one, else (on a client, or locked) the default's, marked as followed. */
  protected imageShown(w: ThemeImageField): ThemeImage | null {
    if (this.locked(w)) return this.base()?.[w] ?? null;
    return this.ownImage(w) ?? this.base()?.[w] ?? null;
  }

  protected imageFollows(w: ThemeImageField): boolean {
    return !!this.client() && (this.locked(w) || (!this.ownImage(w) && !(w === 'background' && this.form().background_preset)));
  }

  protected presetLabel(o: string): Key {
    return `admin.theme.preset.${o}` as Key;
  }

  protected levelLabel(k: ThemeText, o: string): Key {
    return `admin.theme.${k}.${o}` as Key;
  }

  protected levelsOf(k: ThemeText): readonly string[] {
    return LEVELS[k] ?? [];
  }

  /** The level a choice shows as chosen: the own, inherited or built-in one. */
  protected choiceShown(k: ThemeText): string {
    return this.shownValue(k) || BUILT_IN[k];
  }

  /** A level chosen: on the default the built-in one is '' (theme-looks design Decision 5). */
  protected pickChoice(k: ThemeText, v: string): void {
    this.setValue(k, !this.client() && v === BUILT_IN[k] ? '' : v);
  }

  /** The preset the tiles show as chosen: the one that applies, none where an image does. */
  protected presetShown(): string {
    const p = this.preview();
    return p.background ? '' : p.background_preset;
  }

  /** A preset chosen: drops the theme's own image, picked or stored (theme-looks design Decision 2). */
  protected pickBgPreset(v: string): void {
    this.setValue('background_preset', !this.client() && v === BUILT_IN.background_preset ? '' : v);
    if (this.ownImage('background')) this.stage('background', this.loaded()?.background ? 'remove' : undefined);
  }

  protected overridable(k: ThemeField): boolean {
    return this.ovr().includes(k);
  }

  protected ovrEditable(): boolean {
    return this.editing() && !this.busy() && !this.configTag('overridable');
  }

  protected setOverridable(k: ThemeField, on: boolean): void {
    const cur = this.ovr().filter((f) => f !== k);
    this.ovrDraft.set(FIELDS.filter((f) => f === k ? on : cur.includes(f)));
  }

  protected fieldError(k: ThemeText): string | null {
    const e = this.error();
    return e?.field === k ? e.message : null;
  }

  protected edit(): void {
    this.error.set(null);
    this.imageError.set({});
    this.draft.set(valuesOf(this.loaded()));
    this.editing.set(true);
  }

  protected cancel(): void {
    this.reset();
    this.imageError.set({});
    this.lastAccent.set(this.loaded()?.accent ?? '');
  }

  protected set(k: ThemeText, e: Event): void {
    this.setValue(k, (e.target as HTMLInputElement).value);
  }

  private setValue(k: ThemeText, v: string): void {
    if (this.error()?.field === k) this.error.set(null);
    this.draft.set({ ...this.form(), [k]: v });
    if (!this.typed().includes(k)) this.typed.update((t) => [...t, k]);
    if (k === 'accent' && isHex(v.trim())) this.lastAccent.set(v.trim().toLowerCase());
  }

  /**
   * Leaving a client's field emptied during the edit: back to the inherited look, as Reset would; it is
   * saved as following the default either way (theming-panel-tweaks).
   */
  protected leave(k: ThemeText): void {
    if (this.client() && this.editing() && this.form()[k] === '') this.typed.update((t) => t.filter((x) => x !== k));
  }

  /** The font a choice shows as chosen: the own, inherited or built-in one. */
  protected fontShown(): string {
    return this.shownValue('font') || BUILT_IN.font;
  }

  /** A font chosen: on the default the built-in Roboto Condensed is '' (nothing of the theme's own). */
  protected pickFont(v: string): void {
    this.setValue('font', !this.client() && v === BUILT_IN.font ? '' : v);
  }

  /** A preset: sets the field and closes the picker. */
  protected pickPreset(c: string): void {
    this.setValue('accent', c);
    this.palette.set(false);
  }

  protected pickColour(e: Event): void {
    this.setValue('accent', (e.target as HTMLInputElement).value.toLowerCase());
  }

  /**
   * Reset, Clear and the default's Remove: a text emptied (it follows the default again), an image
   * marked for removal (or a picked one dropped when nothing is stored). Sent only on Save.
   */
  protected unset(k: ThemeField): void {
    if ((THEME_TEXTS as readonly string[]).includes(k)) {
      this.setValue(k as ThemeText, '');
      this.typed.update((t) => t.filter((x) => x !== k));
      return;
    }
    const w = k as ThemeImageField;
    this.stage(w, this.loaded()?.[w] ? 'remove' : undefined);
    if (w === 'background' && this.form().background_preset) this.setValue('background_preset', '');
  }

  private stage(w: ThemeImageField, s: Staged | undefined): void {
    const prev = this.staged()[w];
    if (prev && prev !== 'remove') URL.revokeObjectURL(prev.url);
    this.imageError.update((m) => ({ ...m, [w]: undefined }));
    this.staged.update((m) => {
      const out = { ...m };
      if (s) out[w] = s;
      else delete out[w];
      return out;
    });
  }

  /** A picked file: refused at once when the browser can tell (type, size), else held until Save. */
  /** The image box an image is being dragged over, while editing. */
  protected readonly over = signal<ThemeImageField | null>(null);

  protected pick(w: ThemeImageField, e: Event): void {
    const input = e.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = '';
    if (file) this.take(w, file);
  }

  /** Lets a box take the drop only while its image can be changed. */
  protected dragOver(w: ThemeImageField, e: DragEvent, droppable: boolean): void {
    if (!droppable) return;
    e.preventDefault();
    this.over.set(w);
  }

  /** An image dropped on a box while editing, staged like a chosen one. */
  protected drop(w: ThemeImageField, e: DragEvent): void {
    e.preventDefault();
    this.over.set(null);
    const file = e.dataTransfer?.files[0];
    if (file) this.take(w, file);
  }

  private take(w: ThemeImageField, file: File): void {
    if (!IMAGE_TYPES.includes(file.type)) {
      this.imageError.update((m) => ({ ...m, [w]: t('admin.theme.bad_type') }));
      return;
    }
    if (file.size > MAX_IMAGE_BYTES) {
      this.imageError.update((m) => ({ ...m, [w]: t('admin.theme.too_big') }));
      return;
    }
    this.stage(w, { file, url: URL.createObjectURL(file) });
    if (w === 'background' && this.form().background_preset) this.setValue('background_preset', '');
  }

  /**
   * Save (design Decision 5): the plan, computed once before the first request, is each staged image's
   * PUT or DELETE (logo, then background), then one PATCH with what differs. It stops at the first
   * refusal or failure; what was stored before stays stored and leaves the draft.
   */
  protected async save(e: Event): Promise<void> {
    e.preventDefault();
    if (this.busy()) return;
    this.notices.clear();
    this.error.set(null);
    this.imageError.set({});
    this.palette.set(false);
    const id = this.id();
    const loaded = this.loaded();
    const staged = this.staged();
    const ops = IMAGES.flatMap((w) => {
      const s = staged[w];
      if (!s || (s === 'remove' && !loaded?.[w])) return [];
      return [{ w, run: () => (s === 'remove' ? this.api.deleteThemeImage(id, w) : this.api.putThemeImage(id, w, s.file)) }];
    });
    const body = patchOf(valuesOf(loaded), this.current()) as Partial<Record<ThemeText, string>> & { overridable?: ThemeField[] };
    const ovr = this.ovrDraft();
    if (!this.client() && ovr && !this.configTag('overridable') && !sameSet(ovr, loaded?.overridable ?? FIELDS)) body.overridable = ovr;
    if (ops.length === 0 && Object.keys(body).length === 0) {
      this.cancel();
      return;
    }
    const whose = this.client() ? t('admin.theme.whose_client', { client: this.client()!.client_id }) : t('admin.theme.whose_default');
    const saved: string[] = [];
    const stopped = (err: unknown, w?: ThemeImageField) => {
      const a = apiError(err);
      const refused = a.status >= 400 && a.status < 500;
      if (w && refused) {
        const m = a.status === 413 && a.error === 'error' ? t('admin.theme.too_big') : a.message;
        this.imageError.update((x) => ({ ...x, [w]: m }));
      } else {
        this.error.set(a);
      }
      if (!saved.length) return;
      const rest = w
        ? t(refused ? 'admin.theme.image_refused' : 'admin.theme.image_failed', { name: this.name(w) })
        : t(refused ? 'admin.theme.texts_refused' : 'admin.theme.texts_failed');
      const list = listOf(saved);
      this.notices.say(t('admin.theme.partial', { whose, saved: list, rest }));
    };
    this.busy.set(true);
    try {
      for (const op of ops) {
        let got: LoginTheme;
        try {
          got = await op.run();
        } catch (err) {
          if (id !== this.id()) return;
          stopped(err, op.w);
          return;
        }
        if (id !== this.id()) return;
        // Only the images, updated_at and configured: a concurrent text change in the answer must not
        // turn the untouched draft into a change (Decision 5).
        this.loaded.update((l) => l && { ...l, logo: got.logo, background: got.background, updated_at: got.updated_at, configured: got.configured });
        this.stage(op.w, undefined);
        saved.push(this.name(op.w));
      }
      if (Object.keys(body).length > 0) {
        try {
          const got = await this.api.patchTheme(id, body);
          if (id !== this.id()) return;
          this.loaded.set(got);
        } catch (err) {
          if (id !== this.id()) return;
          stopped(err);
          return;
        }
      }
      this.cancel();
      this.notices.say(this.client() ? t('admin.theme.saved_client', { client: this.client()!.client_id }) : t('admin.theme.saved_default'));
    } finally {
      if (id === this.id()) this.busy.set(false);
    }
  }
}
