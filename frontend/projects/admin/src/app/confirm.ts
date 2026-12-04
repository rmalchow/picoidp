import { ChangeDetectionStrategy, Component, input, output, signal } from '@angular/core';
import { Icon, type IconName } from '@idp/kit';

/**
 * A destructive action asking inline (design Decision 2): the button turns into the question with
 * Confirm and Cancel. `iconOnly`: a row action, the label as tooltip.
 */
@Component({
  selector: 'idp-confirm',
  imports: [Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '[class.asking]': 'asking()' },
  template: `
    @if (asking()) {
      <span class="ask" role="group" [attr.aria-label]="question()">
        <span class="q">{{ question() }}</span>
        <button type="button" class="danger" [disabled]="busy()" (click)="asking.set(false); confirmed.emit()">{{ confirmLabel() }}</button>
        <button type="button" class="ghost" [disabled]="busy()" (click)="asking.set(false)">Cancel</button>
      </span>
    } @else if (iconOnly()) {
      <button type="button" class="icon-btn" [class.danger]="danger()" [disabled]="busy()" [attr.aria-label]="label()" [title]="label()" (click)="asking.set(true)">
        <idp-icon [name]="icon() ?? 'x'" />
      </button>
    } @else {
      <button type="button" [class.danger]="danger()" [disabled]="busy()" [attr.aria-label]="name() || null" (click)="asking.set(true)">
        @if (icon(); as i) { <idp-icon [name]="i" /> }
        {{ label() }}
      </button>
    }
  `,
  styles: `
    :host { display: inline-flex; min-width: 0; }
    .ask { display: inline-flex; align-items: center; flex-wrap: wrap; justify-content: flex-end; gap: var(--space-2); }
    .q { font-size: var(--font-size-s); }
  `,
})
export class Confirm {
  readonly label = input.required<string>();
  readonly question = input.required<string>();
  readonly icon = input<IconName>();
  readonly danger = input(true);
  readonly busy = input(false);
  readonly iconOnly = input(false);
  readonly confirmLabel = input('Confirm');
  /** The trigger's accessible name when its label alone does not say what it acts on ("Remove logo"). */
  readonly name = input('');
  readonly confirmed = output<void>();
  protected readonly asking = signal(false);
}
