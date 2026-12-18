import { ChangeDetectionStrategy, Component, DestroyRef, computed, effect, inject, signal } from '@angular/core';
import { type ApiError, Avatar, Icon, PageHead, apiError } from '@idp/shared';
import { type Key, T, t } from './i18n';
import { MeApi, type ProfileField } from './me-api';

const FIELDS: { key: ProfileField; label: Key; required: Key; autocomplete: string }[] = [
  { key: 'display_name', label: 'profile.display_name', required: 'profile.enter_display_name', autocomplete: 'nickname' },
  { key: 'given_name', label: 'profile.given_name', required: 'profile.enter_given_name', autocomplete: 'given-name' },
  { key: 'family_name', label: 'profile.family_name', required: 'profile.enter_family_name', autocomplete: 'family-name' },
  { key: 'username', label: 'profile.username', required: 'profile.enter_username', autocomplete: 'username' },
  { key: 'email', label: 'profile.email', required: 'profile.enter_email', autocomplete: 'email' },
];

/** The square side of an uploaded avatar: the app scales and centre-crops before upload. */
const AVATAR_SIZE = 256;

/** A picture chosen in edit mode and not saved yet: unchanged, a new one, or removed. */
type Pending = null | { blob: Blob; url: string } | 'removed';

/**
 * Profile: one section, the picture beside the names. Picture and names change only in edit mode and
 * are sent only on Save (names first, then the picture). A field is an input only while editing and
 * only if the server lists it as editable; every other field is text with a hint, at all times. The
 * server never lists the email.
 */
@Component({
  selector: 'idp-profile',
  imports: [Avatar, Icon, PageHead, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <kit-page-head><div class="kit-page-heading"><span class="kit-big-ico plain" aria-hidden="true"><kit-icon name="user" /></span><h1>{{ 'profile.nav.profile' | t }}</h1></div></kit-page-head>
    @if (me.profile(); as p) {
      <section class="kit-card">
        <div class="kit-card-head">
          <div class="kit-bar-end"><div class="kit-form-actions">
            @if (editing()) {
              <button type="submit" form="names" class="kit-btn primary" [disabled]="busy() || !dirty()"><kit-icon name="check" /> {{ 'profile.common.save' | t }}</button>
              <button type="button" class="kit-btn ghost" (click)="cancel()" [disabled]="busy()">{{ 'profile.common.cancel' | t }}</button>
            } @else {
              <button type="button" (click)="edit()"><kit-icon name="edit" /> {{ 'profile.common.edit' | t }}</button>
            }
          </div></div>
        </div>
        <div class="kit-card-body-padded">
        @if (saved()) { <p class="kit-notice ok" role="status">{{ 'profile.saved' | t }}</p> }
        @if (topError(); as e) { <p class="kit-notice bad" role="alert">{{ e.message }}</p> }
        <div class="body">
          <div class="picture">
            <kit-avatar class="avatar" [name]="me.profile()?.display_name ?? ''" [src]="shownAvatar()" [alt]="'profile.picture' | t" />
            @if (editing()) {
              <div class="picture-edit">
                <label
                  class="drop"
                  [class.dragging]="dragging()"
                  [class.disabled]="busy()"
                  (dragover)="dragOver($event)"
                  (dragleave)="dragging.set(false)"
                  (drop)="drop($event)"
                >
                  <kit-icon name="upload" />
                  <span>{{ 'profile.drop' | t }}</span>
                  <input type="file" accept="image/png,image/jpeg,image/webp" class="visually-hidden" (change)="pick($event)" [disabled]="busy()" />
                </label>
                @if (shownAvatar()) {
                  <button type="button" class="kit-btn danger" (click)="removePicture()" [disabled]="busy()"><kit-icon name="delete" /> {{ 'profile.remove_picture' | t }}</button>
                }
              </div>
            }
          </div>
          <form id="names" class="fields" (submit)="save($event)">
            @for (f of fields; track f.key) {
              <div [class.wide]="f.key === 'email'">
                @if (editing() && editable(f.key)) {
                  <label [for]="f.key">{{ f.label | t }}</label>
                  <input
                    [id]="f.key"
                    [value]="values()[f.key]"
                    [attr.autocomplete]="f.autocomplete"
                    [attr.aria-invalid]="formError()?.field === f.key || null"
                    (input)="set(f.key, $event)"
                  />
                  @if (formError()?.field === f.key) { <div class="kit-field-error">{{ fieldMessage(f.required, formError()!) }}</div> }
                } @else {
                  <div class="field-label">{{ f.label | t }}</div>
                  <div class="field-value">
                    {{ p[f.key] || '—' }}
                    @if (f.key === 'email') {
                      @if (p.email_verified) { <span class="state ok">{{ 'profile.verified' | t }}</span> }
                      @else { <span class="state warn" [title]="'profile.unverified_hint' | t">{{ 'profile.unverified' | t }}</span> }
                    }
                  </div>
                  @if (!editable(f.key)) { <div class="muted hint">{{ 'profile.admin_only' | t }}</div> }
                }
              </div>
            }
          </form>
        </div>
        </div>
      </section>
    }
  `,
  styles: `
    :host { container-type: inline-size; }
    .state {
      display: inline-block; flex: none; white-space: nowrap; margin-inline-start: var(--space-2); padding: 0 0.5rem; border-radius: var(--radius-pill);
      font-size: var(--font-size-xs); font-weight: 500; line-height: 1.5; vertical-align: middle;
      &.ok { color: var(--tone-ok); background: var(--tone-ok-bg); }
      &.warn { color: var(--tone-warn); background: var(--tone-warn-bg); }
    }
    /* The header's actions keep their size when Edit turns into Save / Cancel (as in the admin Sign-in panel). */
    .body { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: var(--space-5); align-items: start; }
    /* Fixed width, so the names do not shift sideways when Edit is clicked. */
    .picture { width: 9rem; display: flex; flex-direction: column; align-items: center; gap: var(--space-3); }
    .picture-edit { display: flex; flex-direction: column; gap: var(--space-2); width: 100%; }
    .avatar { width: 6rem; height: 6rem; font-size: var(--font-size-xl); }
    .drop {
      display: flex; flex-direction: column; align-items: center; gap: var(--space-1); margin: 0;
      padding: var(--space-3) var(--space-2); text-align: center;
      font-size: var(--font-size-s); color: var(--color-text-muted); cursor: pointer;
      border: 1px dashed var(--color-border-strong); border-radius: var(--radius-m);
    }
    /* Only the label is a drag target: no dragleave flicker over its icon and text. */
    .drop > * { pointer-events: none; }
    .drop:hover, .drop.dragging { color: var(--color-text); background: var(--color-surface-hover); border-color: var(--color-primary); }
    .drop:has(input:focus-visible) { box-shadow: var(--focus-ring); }
    .drop.disabled { cursor: not-allowed; opacity: 0.6; }
    .hint { font-size: var(--font-size-xs); margin-top: var(--space-1); }
    /* Full width; the columns stack when the section gets narrow. */
    .fields { display: grid; grid-template-columns: repeat(auto-fill, minmax(15rem, 1fr)); gap: var(--space-4) var(--space-5); }
    .field-label { font-size: var(--font-size-s); font-weight: 500; color: var(--color-text-muted); margin-bottom: var(--space-1); }
    .field-value { min-height: var(--control-height); display: flex; align-items: center; overflow-wrap: anywhere; }
    /* The email gets the whole row and never breaks; it scrolls on a phone narrower than the address. */
    .wide { grid-column: 1 / -1; }
    .wide .field-value { overflow-wrap: normal; white-space: nowrap; overflow-x: auto; }
    /* Narrow: the picture above the names, laid out as a row. */
    @container (max-width: 34rem) {
      .body { grid-template-columns: minmax(0, 1fr); }
      .picture { width: auto; flex-direction: row; align-items: flex-start; }
      .picture-edit { width: 9rem; }
    }
  `,
})
export class ProfileSection {
  protected readonly me = inject(MeApi);
  protected readonly fields = FIELDS;
  protected readonly values = signal<Record<ProfileField, string>>(empty());
  protected readonly busy = signal(false);
  protected readonly saved = signal(false);
  protected readonly editing = signal(false);
  protected readonly dragging = signal(false);
  /** The one error of the section: a field error goes under its field, any other above the form. */
  protected readonly formError = signal<ApiError | null>(null);

  /** A field's API error as a sentence: "required" names the field ("Enter a display name."), others as the kit says them. */
  protected fieldMessage(required: Key, e: ApiError): string {
    return e.reason === 'required' ? t(required) : e.message;
  }
  /** Changed only through setPending(), which frees the previous preview's object URL. */
  private readonly pending = signal<Pending>(null);
  /** The error shown above the form: any not shown under a name input, e.g. the avatar's `field: "avatar"`. */
  protected readonly topError = computed(() => {
    const e = this.formError();
    return e && !(e.field && this.editing() && this.editable(e.field as ProfileField)) ? e : null;
  });
  /** The picture shown: the pending preview, nothing when removed, else the server's. */
  protected readonly shownAvatar = computed(() => {
    const pd = this.pending();
    if (pd === 'removed') return null;
    return pd ? pd.url : (this.me.profile()?.avatar_url ?? null);
  });
  /** The fields the user may change and has changed. */
  private readonly changes = computed(() => {
    const p = this.me.profile();
    const v = this.values();
    const out: Partial<Record<ProfileField, string>> = {};
    if (!p) return out;
    for (const f of FIELDS) if (this.editable(f.key) && v[f.key] !== p[f.key]) out[f.key] = v[f.key];
    return out;
  });
  protected readonly dirty = computed(() => Object.keys(this.changes()).length > 0 || this.pending() !== null);

  constructor() {
    // Resets the names only: the profile reloads between the names and the picture on Save.
    effect(() => this.reset());
    inject(DestroyRef).onDestroy(() => this.setPending(null));
  }

  protected editable(f: ProfileField): boolean {
    return this.me.profile()?.editable.includes(f) ?? false;
  }

  protected edit(): void {
    this.saved.set(false);
    this.formError.set(null);
    this.editing.set(true);
  }

  protected cancel(): void {
    this.formError.set(null);
    this.setPending(null);
    this.editing.set(false);
    this.reset();
  }

  private reset(): void {
    const p = this.me.profile();
    if (p) this.values.set({ display_name: p.display_name, given_name: p.given_name, family_name: p.family_name, username: p.username, email: p.email });
  }

  private setPending(next: Pending): void {
    const prev = this.pending();
    if (prev && prev !== 'removed' && prev !== next) URL.revokeObjectURL(prev.url);
    this.pending.set(next);
  }

  protected set(f: ProfileField, e: Event): void {
    this.saved.set(false);
    this.values.update((v) => ({ ...v, [f]: (e.target as HTMLInputElement).value }));
  }

  protected async save(e: Event): Promise<void> {
    e.preventDefault();
    this.busy.set(true);
    this.formError.set(null);
    try {
      const changes = this.changes();
      if (Object.keys(changes).length > 0) await this.me.update(changes);
      const pd = this.pending();
      if (pd === 'removed') {
        if (this.me.profile()?.avatar_url) await this.me.removeAvatar();
      } else if (pd) {
        await this.me.setAvatar(pd.blob);
      }
      this.setPending(null);
      this.saved.set(true);
      this.editing.set(false);
    } catch (err) {
      this.formError.set(apiError(err));
    } finally {
      this.busy.set(false);
    }
  }

  protected pick(e: Event): void {
    const input = e.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = '';
    if (file) void this.take(file);
  }

  protected dragOver(e: DragEvent): void {
    e.preventDefault();
    if (!this.busy()) this.dragging.set(true);
  }

  protected drop(e: DragEvent): void {
    e.preventDefault();
    this.dragging.set(false);
    const file = e.dataTransfer?.files?.[0];
    if (file && !this.busy()) void this.take(file);
  }

  /** Crops and scales a chosen or dropped file into the pending picture; nothing is sent. */
  private async take(file: File): Promise<void> {
    this.busy.set(true);
    this.saved.set(false);
    this.formError.set(null);
    try {
      const blob = await squareJpeg(file);
      this.setPending({ blob, url: URL.createObjectURL(blob) });
    } catch {
      this.formError.set({ status: 0, error: 'not_an_image', message: t('profile.not_an_image') });
    } finally {
      this.busy.set(false);
    }
  }

  protected removePicture(): void {
    this.saved.set(false);
    // Over a pending picture with no server picture behind it, removing just drops the pending one.
    this.setPending(this.pending() !== null && !this.me.profile()?.avatar_url ? null : 'removed');
  }
}

function empty(): Record<ProfileField, string> {
  return { display_name: '', given_name: '', family_name: '', username: '', email: '' };
}

/** Draws the image centre-cropped into a 256×256 canvas and exports it as JPEG (no metadata survives). */
async function squareJpeg(file: File): Promise<Blob> {
  const url = URL.createObjectURL(file);
  try {
    const img = new Image();
    img.src = url;
    await img.decode();
    const side = Math.min(img.naturalWidth, img.naturalHeight);
    const canvas = document.createElement('canvas');
    canvas.width = canvas.height = AVATAR_SIZE;
    const ctx = canvas.getContext('2d')!;
    ctx.fillStyle = '#fff';
    ctx.fillRect(0, 0, AVATAR_SIZE, AVATAR_SIZE);
    ctx.drawImage(img, (img.naturalWidth - side) / 2, (img.naturalHeight - side) / 2, side, side, 0, 0, AVATAR_SIZE, AVATAR_SIZE);
    return await new Promise<Blob>((resolve, reject) =>
      canvas.toBlob((b) => (b ? resolve(b) : reject(new Error('no image'))), 'image/jpeg', 0.9),
    );
  } finally {
    URL.revokeObjectURL(url);
  }
}
