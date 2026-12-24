import { ChangeDetectionStrategy, Component, effect, inject, input, signal, untracked } from '@angular/core';
import { Confirm, Notice, SecretPanel } from '@pico/pico-uikit';
import { AdminApi, type ClientObj } from './admin-api';
import { t } from '../i18n/messages';

/**
 * A confidential client's secret: rotation asks first (the inline confirm, not a native dialog), and the new secret
 * is shown once in the kit's secret panel, which copies it and clears it when the person confirms they saved it.
 * The value lives in `secret` only while that panel is open: it is not logged, not put in a URL or a notice, and
 * the signal is cleared when the panel closes or the card is left.
 */
@Component({
  selector: 'idp-object-client-secret',
  imports: [Confirm, Notice, SecretPanel],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section class="kit-card" [attr.aria-busy]="busy() || null">
      <div class="kit-card-head">
        <div class="kit-bar-start"><h2>{{ t('admin.client.secret') }}</h2></div>
        @if (!secret()) {
          <div class="kit-bar-end">
            <kit-confirm [label]="t('admin.client.rotate_secret')" icon="refresh" [danger]="false" [cancelLabel]="t('admin.common.cancel')"
              [confirmLabel]="t('admin.client.rotate')" [busy]="busy()" [question]="t('admin.client.rotate_q')" (confirmed)="rotate()" />
          </div>
        }
      </div>
      <div class="kit-card-body-padded">
        @if (error(); as e) { <kit-notice tone="bad">{{ e }}</kit-notice> }
        @if (secret(); as s) {
          <kit-secret [title]="t('admin.object_client_secret.panel_title')" [note]="t('admin.secret.copy_now')" [values]="[s]"
            [doneLabel]="t('admin.secret.done')" (saved)="close()" />
        } @else {
          <p class="kit-field-hint">{{ t('admin.client.rotate_hint') }}</p>
        }
      </div>
    </section>
  `,
})
export class ObjectClientSecret {
  protected readonly t = t;
  private readonly api = inject(AdminApi);

  /** The client shown, from its page (the parent offers this card only to a confidential client with `credentials`). */
  readonly obj = input.required<ClientObj>();

  protected readonly busy = signal(false);
  protected readonly error = signal<string | null>(null);
  /** The new secret, while the panel shows it. Cleared when the panel closes. */
  protected readonly secret = signal<string | null>(null);

  /** The client the card last showed: a secret shown stays until the page moves to another client. */
  private shownFor: string | null = null;

  constructor() {
    effect(() => {
      const id = this.obj().id;
      untracked(() => {
        if (id === this.shownFor) return;
        this.shownFor = id;
        this.secret.set(null);
        this.error.set(null);
      });
    });
  }

  protected async rotate(): Promise<void> {
    if (this.busy()) return;
    this.busy.set(true);
    this.error.set(null);
    try {
      this.secret.set(await this.api.rotateSecret(this.obj().id));
    } catch {
      this.error.set(t('admin.object_client_secret.failed'));
    } finally {
      this.busy.set(false);
    }
  }

  protected close(): void {
    this.secret.set(null);
  }
}
