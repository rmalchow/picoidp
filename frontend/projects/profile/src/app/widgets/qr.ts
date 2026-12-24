import { ChangeDetectionStrategy, Component, input, signal } from '@angular/core';
import { Icon } from '@pico/pico-uikit';
import { t } from '../i18n/messages';

/**
 * The QR code of an authenticator enrolment, with the secret for typing it in by hand.
 *
 * The server draws the QR code (a PNG, sent as a data: URL in the `qr` field of the setup) and this
 * component only shows it, so no drawing library is needed. The image sits on a white box in both
 * themes: a dark-mode surface would leave the dark modules of the code without contrast for a camera.
 *
 * Texts: profile.mfa.qr_alt, profile.mfa.key_title, profile.mfa.copy, profile.mfa.copied.
 */
@Component({
  selector: 'idp-qr',
  imports: [Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="qr-col">
      <img class="qr" [src]="value()" [alt]="t('profile.mfa.qr_alt')" width="164" height="164" />
      <div class="secret">
        <code [title]="t('profile.mfa.key_title')">{{ grouped() }}</code>
        <button type="button" class="kit-btn icon" [attr.aria-label]="copied() ? t('profile.mfa.copied') : t('profile.mfa.copy')" [title]="copied() ? t('profile.mfa.copied') : t('profile.mfa.copy')" (click)="copy()">
          <kit-icon [name]="copied() ? 'check' : 'copy'" />
        </button>
      </div>
      <span class="kit-visually-hidden" role="status">{{ copied() ? t('profile.mfa.copied') : '' }}</span>
    </div>
  `,
  styles: `
    :host { display: block; }
    .qr-col { display: flex; flex-direction: column; gap: var(--space-2); width: 164px; }
    .qr {
      display: block;
      width: 164px;
      height: 164px;
      max-width: none;
      padding: var(--space-2);
      box-sizing: content-box;
      background: var(--white);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-m);
      image-rendering: pixelated;
    }
    .secret { display: flex; align-items: center; gap: var(--space-2); font-family: var(--font-mono); font-size: var(--font-size-s); word-break: break-all; }
    .secret code { font-family: inherit; color: var(--color-text); }
  `,
})
export class Qr {
  protected readonly t = t;
  /** The QR image source: the server's data: URL of the PNG, as the setup gives it. */
  readonly value = input.required<string>();

  /** The base32 secret for manual entry. Shown while the enrolment is open, never in a URL. */
  readonly secret = input.required<string>();

  protected readonly copied = signal(false);

  /** The secret in groups of four, as the old enrolment showed it. */
  protected grouped(): string {
    return this.secret().replace(/(.{4})(?=.)/g, '$1 ');
  }

  protected async copy(): Promise<void> {
    await navigator.clipboard.writeText(this.secret());
    this.copied.set(true);
  }
}
