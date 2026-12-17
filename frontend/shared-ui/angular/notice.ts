import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';
import { Icon } from './icon';
import type { IconName } from './icons';

export type Tone = 'info' | 'ok' | 'warn' | 'bad';

const ICON: Record<Tone, IconName> = { info: 'info', ok: 'circle-check', warn: 'warning', bad: 'alert' };

/**
 * <kit-notice tone="ok">…</kit-notice>: a notice in a tone (info, ok, warn, bad): its icon, the projected
 * text and actions, and with [dismissible] a Dismiss button. Markup, classes and icon per tone follow
 * picorules ci-ux 4.9. A status for the person to read when
 * it appears; an alert in the bad tone.
 */
@Component({
  selector: 'kit-notice',
  imports: [Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '[class]': '"kit-notice " + tone()', '[attr.role]': 'role()' },
  styles: `kit-icon { width: var(--icon-size); height: var(--icon-size); }`,
  template: `<kit-icon [name]="icon()" />
    <div class="kit-notice-body"><ng-content /></div>
    @if (dismissible()) {
      <div class="kit-notice-actions"><button type="button" class="kit-btn ghost icon" [attr.aria-label]="dismissLabel()" [title]="dismissLabel()" (click)="dismiss.emit()"><kit-icon name="x" /></button></div>
    }`,
})
export class Notice {
  readonly tone = input.required<Tone>();
  readonly dismissible = input(false);
  /** The dismiss button's name, read when dismissible. */
  readonly dismissLabel = input('');
  readonly dismiss = output<void>();
  protected readonly icon = computed(() => ICON[this.tone()]);
  protected readonly role = computed(() => (this.tone() === 'bad' ? 'alert' : 'status'));
}
