import { ChangeDetectionStrategy, Component, input, output, signal } from '@angular/core';
import { Icon } from '@idp/kit';
import { T } from './i18n';

/** A client secret, shown once (design Decision 8). The value lives only in the input of this view. */
@Component({
  selector: 'idp-secret-box',
  imports: [Icon, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="kit-msg info" role="status">
      <p><strong>{{ 'secret.copy_now' | t }}</strong></p>
      <div class="row">
        <code>{{ secret() }}</code>
        <button type="button" (click)="copy()"><idp-icon [name]="copied() ? 'check' : 'copy'" /> {{ (copied() ? 'secret.copied' : 'secret.copy') | t }}</button>
        <button type="button" class="primary" (click)="done.emit()">{{ doneLabel() ?? ('secret.done' | t) }}</button>
      </div>
    </div>
  `,
  styles: `
    .row { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
    code { font-size: var(--font-size-m); overflow-wrap: anywhere; user-select: all; }
  `,
})
export class SecretBox {
  readonly secret = input.required<string>();
  /** The closing button's text, in the current language; null: Done. */
  readonly doneLabel = input<string | null>(null);
  readonly done = output<void>();
  protected readonly copied = signal(false);

  protected async copy(): Promise<void> {
    try {
      await navigator.clipboard.writeText(this.secret());
      this.copied.set(true);
    } catch {
      // no clipboard access: the code is selectable
    }
  }
}
