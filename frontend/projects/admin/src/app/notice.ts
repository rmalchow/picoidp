import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';
import { Icon, type IconName } from '@idp/kit';
import { T } from './i18n';

export type Tone = 'info' | 'ok' | 'warn' | 'bad';

const ICON: Record<Tone, IconName> = { info: 'info', ok: 'circle-check', warn: 'warning', bad: 'alert' };

/**
 * <idp-notice tone="ok">…</idp-notice>: a notice in a tone (info, ok, warn, bad): its icon, the projected
 * text and actions, and with [dismissible] a Dismiss button. The same component as picogit's pg-notice
 * (picorules ci-ux 4.9): the same markup, classes and icon per tone. A status for the person to read when
 * it appears; an alert in the bad tone.
 */
@Component({
  selector: 'idp-notice',
  imports: [Icon, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '[class]': '"kit-notice " + tone()', '[attr.role]': 'role()' },
  template: `<idp-icon class="notice-icon" [name]="icon()" />
    <div class="notice-body"><ng-content /></div>
    @if (dismissible()) {
      <button type="button" class="iconbtn notice-dismiss" [attr.aria-label]="'admin.common.dismiss' | t" (click)="dismiss.emit()"><idp-icon name="x" /></button>
    }`,
})
export class Notice {
  readonly tone = input.required<Tone>();
  readonly dismissible = input(false);
  readonly dismiss = output<void>();
  protected readonly icon = computed(() => ICON[this.tone()]);
  protected readonly role = computed(() => (this.tone() === 'bad' ? 'alert' : 'status'));
}
