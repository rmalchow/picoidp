import { ChangeDetectionStrategy, Component, computed, effect, inject, signal } from '@angular/core';
import { type ApiError, Icon, apiError, initials } from '@idp/kit';
import { MeApi, type ProfileField } from './me-api';

const FIELDS: { key: ProfileField; label: string; autocomplete: string }[] = [
  { key: 'display_name', label: 'Display name', autocomplete: 'nickname' },
  { key: 'given_name', label: 'Given name', autocomplete: 'given-name' },
  { key: 'family_name', label: 'Family name', autocomplete: 'family-name' },
  { key: 'username', label: 'Username', autocomplete: 'username' },
  { key: 'email', label: 'Email', autocomplete: 'email' },
];

/** The square side of an uploaded avatar: the app scales and centre-crops before upload. */
const AVATAR_SIZE = 256;

/**
 * Profile: avatar and names. A field is an input only while editing and only if the server lists it as
 * editable; every other field is text with a hint, at all times. The server never lists the email.
 */
@Component({
  selector: 'idp-profile',
  imports: [Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    @if (me.profile(); as p) {
      <section class="kit-section">
        <h2>Picture</h2>
        @if (avatarError(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
        <div class="avatar-row">
          @if (p.avatar_url) {
            <img class="avatar" [src]="p.avatar_url" alt="Your picture" />
          } @else {
            <span class="avatar initials" aria-hidden="true">{{ initialsOf() }}</span>
          }
          <div class="kit-form-actions">
            <label class="button">
              <idp-icon name="upload" /> Choose a picture
              <input type="file" accept="image/png,image/jpeg,image/webp" class="visually-hidden" (change)="pick($event)" [disabled]="busy()" />
            </label>
            @if (p.avatar_url) {
              <button type="button" class="danger" (click)="removeAvatar()" [disabled]="busy()"><idp-icon name="delete" /> Remove</button>
            }
          </div>
        </div>
      </section>

      <section class="kit-section">
        <div class="kit-section-head">
          <h2>Names</h2>
          @if (anyEditable()) {
            <div class="kit-form-actions">
              @if (editing()) {
                <button type="submit" form="names" class="primary" [disabled]="busy() || !dirty()"><idp-icon name="check" /> Save</button>
                <button type="button" (click)="cancel()" [disabled]="busy()">Cancel</button>
              } @else {
                <button type="button" (click)="edit()"><idp-icon name="edit" /> Edit</button>
              }
            </div>
          }
        </div>
        @if (saved()) { <p class="kit-msg ok" role="status">Saved.</p> }
        @if (formError(); as e) { @if (!e.field) { <p class="kit-msg bad" role="alert">{{ e.message }}</p> } }
        <form id="names" class="fields" (submit)="save($event)">
          @for (f of fields; track f.key) {
            <div>
              @if (editing() && editable(f.key)) {
                <label [for]="f.key">{{ f.label }}</label>
                <input
                  [id]="f.key"
                  [value]="values()[f.key]"
                  [attr.autocomplete]="f.autocomplete"
                  [attr.aria-invalid]="formError()?.field === f.key || null"
                  (input)="set(f.key, $event)"
                />
                @if (formError()?.field === f.key) { <div class="kit-field-error">{{ formError()!.message }}</div> }
              } @else {
                <div class="field-label">{{ f.label }}</div>
                <div class="field-value">
                  {{ p[f.key] || '—' }}
                  @if (f.key === 'email') {
                    @if (p.email_verified) { <span class="state ok">Verified</span> }
                    @else { <span class="state warn" title="Confirmed at your next sign-in, by a code or link sent to this address">Not verified</span> }
                  }
                </div>
                @if (!editable(f.key)) { <div class="muted hint">Only an administrator can change this.</div> }
              }
            </div>
          }
        </form>
      </section>
    }
  `,
  styles: `
    .state {
      display: inline-block; margin-left: var(--space-2); padding: 0 0.5rem; border-radius: var(--radius-pill);
      font-size: var(--font-size-xs); font-weight: 500; line-height: 1.5; vertical-align: middle;
      &.ok { color: var(--tone-ok); background: var(--tone-ok-bg); }
      &.warn { color: var(--tone-warn); background: var(--tone-warn-bg); }
    }
    .avatar-row { display: flex; align-items: center; gap: var(--space-4); flex-wrap: wrap; }
    .avatar { width: 5rem; height: 5rem; border-radius: 50%; object-fit: cover; }
    .initials {
      display: inline-flex; align-items: center; justify-content: center;
      font-size: var(--font-size-xl); font-weight: 600;
      color: var(--color-primary-text); background: var(--color-primary-subtle);
    }
    label.button {
      display: inline-flex; align-items: center; gap: var(--space-2); margin: 0;
      min-height: var(--control-height); padding: 0 var(--space-3);
      font-size: var(--font-size-m); color: var(--color-text); cursor: pointer;
      background: var(--color-surface); border: 1px solid var(--color-border-strong); border-radius: var(--radius-m);
    }
    label.button:hover { background: var(--color-surface-hover); }
    label.button:has(input:focus-visible) { box-shadow: 0 0 0 3px color-mix(in srgb, var(--color-primary) 30%, transparent); }
    .hint { font-size: var(--font-size-xs); margin-top: var(--space-1); }
    /* Full width; the columns stack when the section gets narrow. */
    .fields { display: grid; grid-template-columns: repeat(auto-fill, minmax(15rem, 1fr)); gap: var(--space-4) var(--space-5); }
    .field-label { font-size: var(--font-size-s); font-weight: 500; color: var(--color-text-muted); margin-bottom: var(--space-1); }
    .field-value { min-height: var(--control-height); display: flex; align-items: center; overflow-wrap: anywhere; }
  `,
})
export class ProfileSection {
  protected readonly me = inject(MeApi);
  protected readonly fields = FIELDS;
  protected readonly values = signal<Record<ProfileField, string>>(empty());
  protected readonly busy = signal(false);
  protected readonly saved = signal(false);
  protected readonly editing = signal(false);
  protected readonly formError = signal<ApiError | null>(null);
  protected readonly avatarError = signal<string | null>(null);
  protected readonly initialsOf = computed(() => initials(this.me.profile()?.display_name ?? ''));
  /** The fields the user may change and has changed. */
  private readonly changes = computed(() => {
    const p = this.me.profile();
    const v = this.values();
    const out: Partial<Record<ProfileField, string>> = {};
    if (!p) return out;
    for (const f of FIELDS) if (this.editable(f.key) && v[f.key] !== p[f.key]) out[f.key] = v[f.key];
    return out;
  });
  protected readonly dirty = computed(() => Object.keys(this.changes()).length > 0);
  protected readonly anyEditable = computed(() => (this.me.profile()?.editable.length ?? 0) > 0);

  constructor() {
    effect(() => this.reset());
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
    this.editing.set(false);
    this.reset();
  }

  private reset(): void {
    const p = this.me.profile();
    if (p) this.values.set({ display_name: p.display_name, given_name: p.given_name, family_name: p.family_name, username: p.username, email: p.email });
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
      await this.me.update(this.changes());
      this.saved.set(true);
      this.editing.set(false);
    } catch (err) {
      this.formError.set(apiError(err));
    } finally {
      this.busy.set(false);
    }
  }

  protected async pick(e: Event): Promise<void> {
    const input = e.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = '';
    if (!file) return;
    this.busy.set(true);
    this.avatarError.set(null);
    try {
      await this.me.setAvatar(await squareJpeg(file));
    } catch (err) {
      this.avatarError.set(err instanceof Error && !('status' in err) ? 'This file is not an image this browser can read.' : apiError(err).message);
    } finally {
      this.busy.set(false);
    }
  }

  protected async removeAvatar(): Promise<void> {
    this.busy.set(true);
    this.avatarError.set(null);
    try {
      await this.me.removeAvatar();
    } catch (err) {
      this.avatarError.set(apiError(err).message);
    } finally {
      this.busy.set(false);
    }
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
