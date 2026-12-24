import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { type DropRejection, ImageField, Notice } from '@pico/pico-uikit';
import { type ApiError, apiError } from '../api-error';
import { t, type ProfileKey } from '../i18n/messages';
import { type Profile, type ProfileField, ProfileApi } from './profile-api';

/** The three cards of the page: the picture, the names, the account (username and email). */
type Section = 'picture' | 'name' | 'account';

/** The fields of the form, in order. Each is an input only while its card is being edited and only if the server lists it as editable. */
const FIELDS: { key: ProfileField; label: ProfileKey; autocomplete: string }[] = [
  { key: 'display_name', label: 'profile.display_name', autocomplete: 'nickname' },
  { key: 'given_name', label: 'profile.given_name', autocomplete: 'given-name' },
  { key: 'family_name', label: 'profile.family_name', autocomplete: 'family-name' },
  { key: 'username', label: 'profile.username', autocomplete: 'username' },
  { key: 'email', label: 'profile.email', autocomplete: 'email' },
];

/** The card each text field belongs to: Save on a card sends only that card's fields. */
const SECTION_OF: Record<ProfileField, 'name' | 'account'> = {
  display_name: 'name',
  given_name: 'name',
  family_name: 'name',
  username: 'account',
  email: 'account',
};

/** The line for a field left empty, by field. */
const REQUIRED: Record<ProfileField, ProfileKey> = {
  display_name: 'profile.enter_display_name',
  given_name: 'profile.enter_given_name',
  family_name: 'profile.enter_family_name',
  username: 'profile.enter_username',
  email: 'profile.enter_email',
};

/** The square side of an uploaded picture: the page scales and centre-crops it before upload. */
const PICTURE_SIZE = 256;

/** A chosen file that the browser cannot draw. */
class NotAnImage extends Error {}

/**
 * Profile: three cards, one per section (the picture, the names, the account). Each card has its own Edit, Save and
 * Cancel, as the policy and attribute cards of the admin app do: Edit turns that card's fields into inputs, Save sends
 * only that card's changes, and one card is edited at a time. The account card has no Edit: its username and email
 * are read-only here. Any field the server does not list as editable stays text, with a hint saying why.
 *
 * Route: `profile`.
 */
@Component({
  selector: 'idp-profile-page',
  imports: [ImageField, Notice, NgTemplateOutlet],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <h1 class="kit-page-title">{{ t('profile.nav.profile') }}</h1>

    @if (formError() && !profile()) {
      <kit-notice tone="bad"><span class="kit-visually-hidden">{{ t('profile.profile_page.error_label') }}</span>{{ formError()!.message }}</kit-notice>
    }

    @if (profile(); as p) {
      <section class="kit-card" aria-labelledby="profile-picture-title">
        <div class="kit-card-head">
          <h2 id="profile-picture-title">{{ t('profile.profile_page.picture') }}</h2>
          <div class="kit-bar-end"><ng-container [ngTemplateOutlet]="actions" [ngTemplateOutletContext]="{ $implicit: 'picture' }" /></div>
        </div>
        <div class="kit-card-body-padded">
          <ng-container [ngTemplateOutlet]="notices" [ngTemplateOutletContext]="{ $implicit: 'picture' }" />
          <form id="form-picture" class="profile-form" novalidate (submit)="save('picture', $event)">
            <div class="picture">
              <kit-image [src]="shownPicture()" [alt]="t('profile.picture')" [emptyText]="t('profile.profile_page.picture_empty')" [editing]="editing() === 'picture'" [(file)]="chosen"
                [label]="t('profile.profile_page.picture_label')" [dropLabel]="t('profile.profile_page.picture_drop')" [hint]="t('profile.profile_page.picture_hint')"
                [removePictureLabel]="t('profile.remove_picture')" (removed)="removePicture()" [rejectedText]="pictureRejected" />
            </div>
          </form>
        </div>
      </section>

      <section class="kit-card" aria-labelledby="profile-name-title">
        <div class="kit-card-head">
          <h2 id="profile-name-title">{{ t('profile.profile_page.name_section') }}</h2>
          <div class="kit-bar-end"><ng-container [ngTemplateOutlet]="actions" [ngTemplateOutletContext]="{ $implicit: 'name' }" /></div>
        </div>
        <div class="kit-card-body-padded">
          <ng-container [ngTemplateOutlet]="notices" [ngTemplateOutletContext]="{ $implicit: 'name' }" />
          <form id="form-name" class="profile-form" novalidate (submit)="save('name', $event)">
            <div class="kit-form-blocks">
              <div class="kit-form-block wide">
                <ng-container [ngTemplateOutlet]="row" [ngTemplateOutletContext]="{ $implicit: fieldOf('display_name') }" />
              </div>
            </div>
            <div class="kit-form-blocks">
              <div class="kit-form-block">
                <ng-container [ngTemplateOutlet]="row" [ngTemplateOutletContext]="{ $implicit: fieldOf('given_name') }" />
              </div>
              <div class="kit-form-block">
                <ng-container [ngTemplateOutlet]="row" [ngTemplateOutletContext]="{ $implicit: fieldOf('family_name') }" />
              </div>
            </div>
          </form>
        </div>
      </section>

      <section class="kit-card" aria-labelledby="profile-account-title">
        <div class="kit-card-head">
          <h2 id="profile-account-title">{{ t('profile.profile_page.account_section') }}</h2>
        </div>
        <div class="kit-card-body-padded">
          <ng-container [ngTemplateOutlet]="notices" [ngTemplateOutletContext]="{ $implicit: 'account' }" />
          <form id="form-account" class="profile-form" novalidate (submit)="save('account', $event)">
            <div class="kit-form-blocks">
              <div class="kit-form-block">
                <ng-container [ngTemplateOutlet]="row" [ngTemplateOutletContext]="{ $implicit: fieldOf('username') }" />
              </div>
              <div class="kit-form-block">
                <ng-container [ngTemplateOutlet]="row" [ngTemplateOutletContext]="{ $implicit: fieldOf('email') }" />
              </div>
            </div>
          </form>
        </div>
      </section>

      <ng-template #actions let-s>
        <div class="kit-form-actions">
          @if (editing() === s) {
            <button type="button" class="kit-btn ghost" [disabled]="busy()" (click)="cancel()">{{ t('profile.common.cancel') }}</button>
            <button type="submit" [attr.form]="'form-' + s" class="kit-btn primary" [disabled]="busy() || !dirtyIn(s)">{{ t('profile.common.save') }}</button>
          } @else {
            <button type="button" class="kit-btn" [disabled]="editing() !== null" (click)="edit(s)">{{ t('profile.common.edit') }}</button>
          }
        </div>
      </ng-template>

      <ng-template #notices let-s>
        @if (savedIn() === s) {
          <kit-notice tone="ok" [dismissible]="true" [dismissLabel]="t('profile.profile_page.dismiss')" (dismiss)="savedIn.set(null)">{{ t('profile.saved') }}</kit-notice>
        }
        @if (editing() === s) {
          @if (topError(); as message) {
            <kit-notice tone="bad" [dismissible]="true" [dismissLabel]="t('profile.profile_page.dismiss')" (dismiss)="formError.set(null)">
              <span class="kit-visually-hidden">{{ t('profile.profile_page.error_label') }}</span>{{ message }}
            </kit-notice>
          }
        }
      </ng-template>

      <ng-template #row let-f>
        <div class="kit-form-row split">
          @if (isEditing(f.key) && editable(f.key)) {
            <label class="kit-label" [attr.for]="f.key">{{ t(f.label) }}@if (isRequired(f.key)) { <span class="kit-required" aria-hidden="true"> *</span> }</label>
            <input [id]="f.key" [required]="isRequired(f.key)" [value]="valueOf(f.key)" [attr.autocomplete]="f.autocomplete"
              [attr.aria-invalid]="errorOf(f.key) ? 'true' : null" [attr.aria-describedby]="errorOf(f.key) ? f.key + '-error' : null"
              (input)="set(f.key, $event)" />
            @if (errorOf(f.key); as message) { <p class="kit-field-error" [id]="f.key + '-error'">{{ message }}</p> }
          } @else {
            @if (editable(f.key)) {
              <span class="kit-label">{{ t(f.label) }}</span>
            } @else {
              <div class="kit-form-label">
                <span class="kit-label">{{ t(f.label) }}</span>
                @if (f.key !== 'username') { <p class="kit-field-hint">{{ t('profile.admin_only') }}</p> }
              </div>
            }
            <span class="value">
              {{ savedOf(f.key) || empty }}
              @if (f.key === 'email') {
                @if (p.email_verified) {
                  <span class="kit-pill ok">{{ t('profile.verified') }}</span>
                } @else {
                  <span class="kit-pill warn" [title]="t('profile.unverified_hint')">{{ t('profile.unverified') }}</span>
                }
              }
            </span>
          }
        </div>
      </ng-template>
    }
  `,
  styles: `
    .profile-form { display: flex; flex-direction: column; gap: var(--space-4); }
    .picture { display: flex; flex-direction: column; align-items: flex-start; gap: var(--space-3); }
    /* The picture and its drop zone share one width, so the zone is not squeezed to its own content in edit mode. */
    .picture > kit-image { display: block; width: 16rem; max-width: 100%; }
    .value { display: inline-flex; align-items: center; flex-wrap: wrap; gap: var(--space-2); min-height: var(--control-height); overflow-wrap: anywhere; }
  `,
})
export class ProfilePage {
  private readonly api = inject(ProfileApi);

  protected readonly t = t;
  /** The line shown for an empty saved value. */
  protected readonly empty = '—';

  /** The profile as the server last returned it. */
  protected readonly profile = signal<Profile | null>(null);
  /** The card being edited, or null when the page is in display mode. */
  protected readonly editing = signal<Section | null>(null);
  /** The card whose Save last went through; its notice shows until dismissed. */
  protected readonly savedIn = signal<Section | null>(null);
  protected readonly busy = signal(false);
  /** The field values while editing. */
  protected readonly values = signal<Record<ProfileField, string>>(emptyValues());
  /** A picture chosen in edit mode and not saved yet. */
  protected readonly chosen = signal<File | null>(null);
  /** The saved picture is to be removed on Save. */
  protected readonly removed = signal(false);
  /** The one error of the page: a field error goes under its field, any other in the card being edited. */
  protected readonly formError = signal<ApiError | null>(null);

  /** The picture shown beside the names: the saved one, unless it is to be removed. */
  protected readonly shownPicture = computed(() => (this.removed() ? null : (this.profile()?.avatar_url ?? null)));
  /** An error not shown under a field that is being edited. */
  protected readonly topError = computed(() => {
    const e = this.formError();
    if (!e) return null;
    if (e.field && this.editing() && this.editable(e.field as ProfileField)) return null;
    return e.message;
  });

  constructor() {
    void this.load();
  }

  /** A field's entry of FIELDS, for the row template. */
  protected fieldOf(key: ProfileField): (typeof FIELDS)[number] {
    return FIELDS.find((f) => f.key === key)!;
  }

  /** Whether a field's card is the one being edited. */
  protected isEditing(f: ProfileField): boolean {
    return this.editing() === SECTION_OF[f];
  }

  /** The value a field has while editing, and the saved one in display mode (typed here, as the row template's fields are not). */
  protected valueOf(key: ProfileField): string {
    return this.values()[key];
  }

  protected savedOf(key: ProfileField): string {
    return this.profile()?.[key] ?? '';
  }

  /** Whether the caller may change a field here. The username is fixed in this UI, whatever the server lists. */
  protected editable(f: ProfileField): boolean {
    return f !== 'username' && (this.profile()?.editable.includes(f) ?? false);
  }

  /** A field's error as a sentence: "required" uses the page's own line for the field. */
  protected errorOf(f: ProfileField): string | null {
    const e = this.formError();
    if (!e || e.field !== f) return null;
    return e.reason === 'required' ? t(REQUIRED[f]) : e.message;
  }

  /** The line for a picture the drop zone refused. */
  protected pictureRejected(r: DropRejection): string {
    return r.reason === 'type'
      ? t('profile.profile_page.picture_wrong_type', { name: r.name })
      : t('profile.profile_page.picture_too_large', { name: r.name, size: r.size, limit: r.limit });
  }

  /** Given and family name may be left empty; the other fields may not (the server accepts an empty given or family name). */
  protected isRequired(f: ProfileField): boolean {
    return f !== 'given_name' && f !== 'family_name';
  }

  /** Whether a card has changes to save. */
  protected dirtyIn(s: Section): boolean {
    if (s === 'picture') return this.chosen() !== null || (this.removed() && !!this.profile()?.avatar_url);
    return Object.keys(this.changesIn(s)).length > 0;
  }

  protected edit(s: Section): void {
    this.savedIn.set(null);
    this.formError.set(null);
    this.reset();
    this.editing.set(s);
  }

  protected cancel(): void {
    this.formError.set(null);
    this.reset();
    this.editing.set(null);
  }

  protected set(f: ProfileField, e: Event): void {
    this.savedIn.set(null);
    this.values.update((v) => ({ ...v, [f]: (e.target as HTMLInputElement).value }));
  }

  protected removePicture(): void {
    this.savedIn.set(null);
    // With no saved picture behind it, removing only drops the chosen one.
    if (!this.profile()?.avatar_url) {
      this.chosen.set(null);
      return;
    }
    this.chosen.set(null);
    this.removed.set(true);
  }

  /** Saves one card: its changed fields, or its picture. The card closes when the save went through. */
  protected async save(s: Section, e: Event): Promise<void> {
    e.preventDefault();
    const p = this.profile();
    if (!p) return;
    this.busy.set(true);
    this.formError.set(null);
    try {
      const changes = this.changesIn(s);
      if (Object.keys(changes).length > 0) await this.api.update(changes);
      if (s === 'picture') {
        const image = this.chosen();
        if (image) {
          await this.api.setAvatar(await squareJpeg(image));
        } else if (this.removed() && p.avatar_url) {
          await this.api.removeAvatar();
        }
      }
      this.profile.set(await this.api.get());
      this.chosen.set(null);
      this.removed.set(false);
      this.savedIn.set(s);
      this.editing.set(null);
    } catch (err) {
      this.formError.set(err instanceof NotAnImage ? { status: 0, error: 'not_an_image', message: t('profile.not_an_image') } : apiError(err));
    } finally {
      this.busy.set(false);
    }
  }

  /** The fields of a text card the caller may change and has changed. */
  private changesIn(s: Section): Partial<Record<ProfileField, string>> {
    const out: Partial<Record<ProfileField, string>> = {};
    const p = this.profile();
    if (!p || s === 'picture') return out;
    const v = this.values();
    for (const f of FIELDS) if (SECTION_OF[f.key] === s && this.editable(f.key) && v[f.key] !== p[f.key]) out[f.key] = v[f.key];
    return out;
  }

  private async load(): Promise<void> {
    try {
      this.profile.set(await this.api.get());
    } catch (err) {
      this.formError.set(apiError(err));
    }
  }

  private reset(): void {
    const p = this.profile();
    if (p) {
      this.values.set({ display_name: p.display_name, given_name: p.given_name, family_name: p.family_name, username: p.username, email: p.email });
    }
    this.chosen.set(null);
    this.removed.set(false);
  }
}

function emptyValues(): Record<ProfileField, string> {
  return { display_name: '', given_name: '', family_name: '', username: '', email: '' };
}

/** Draws the image centre-cropped into a square canvas and exports it as JPEG, so no metadata goes up. */
async function squareJpeg(file: File): Promise<Blob> {
  const url = URL.createObjectURL(file);
  try {
    const img = new Image();
    img.src = url;
    await img.decode();
    const side = Math.min(img.naturalWidth, img.naturalHeight);
    const canvas = document.createElement('canvas');
    canvas.width = canvas.height = PICTURE_SIZE;
    const ctx = canvas.getContext('2d');
    if (!ctx) throw new NotAnImage();
    ctx.fillStyle = '#fff';
    ctx.fillRect(0, 0, PICTURE_SIZE, PICTURE_SIZE);
    ctx.drawImage(img, (img.naturalWidth - side) / 2, (img.naturalHeight - side) / 2, side, side, 0, 0, PICTURE_SIZE, PICTURE_SIZE);
    return await new Promise<Blob>((resolve, reject) =>
      canvas.toBlob((b) => (b ? resolve(b) : reject(new NotAnImage())), 'image/jpeg', 0.9),
    );
  } catch {
    throw new NotAnImage();
  } finally {
    URL.revokeObjectURL(url);
  }
}
