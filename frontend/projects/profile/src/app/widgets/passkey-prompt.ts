import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { Icon } from '@pico/pico-uikit';
import { t } from '../i18n/messages';

/**
 * A call to action to add a passkey: a card with a headline, one short explanation and the primary button.
 *
 * The button only emits `start`; the parent runs the browser's passkey prompt. While `busy` the button is
 * disabled and marked busy, so a second press cannot start a second ceremony.
 *
 * The kit has no passkey icon (removed in pico-uikit 0.1.0), so the button uses the kit's "key" icon.
 *
 * Texts: profile.mfa.add_passkey for the headline and button; profile.passkey_prompt.explain for the explanation.
 */
@Component({
  selector: 'idp-passkey-prompt',
  imports: [Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section class="kit-card" aria-labelledby="passkey-prompt-title">
      <div class="kit-card-head"><h2 id="passkey-prompt-title">{{ t('profile.mfa.add_passkey') }}</h2></div>
      <div class="kit-card-body-padded">
        <div class="prompt">
          <p class="explain">{{ t('profile.passkey_prompt.explain') }}</p>
          <div class="action">
            <button type="button" class="kit-btn primary" [disabled]="busy()" [attr.aria-busy]="busy()" (click)="start.emit()">
              <kit-icon name="key" /> {{ t('profile.mfa.add_passkey') }}
            </button>
          </div>
        </div>
      </div>
    </section>
  `,
  styles: `
    :host { display: block; }
    .prompt { display: flex; flex-direction: column; gap: var(--space-3); }
    .explain { margin: 0; color: var(--color-text-muted); }
    .action { display: flex; }
  `,
})
export class PasskeyPrompt {
  protected readonly t = t;
  /** True while the browser's passkey prompt is open: the button is disabled. */
  readonly busy = input(false);

  /** The reader pressed the button: the parent starts the passkey ceremony. */
  readonly start = output<void>();
}
