import { ChangeDetectionStrategy, Component, input, output, signal } from '@angular/core';
import { Icon, type IconName } from '@idp/kit';

/** A destructive action asking inline: the button turns into the question with Confirm and Cancel (design Decision 7). */
@Component({
  selector: 'idp-confirm',
  imports: [Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (asking()) {
      <span class="ask" role="group" [attr.aria-label]="question()">
        <span>{{ question() }}</span>
        <button type="button" class="danger" [disabled]="busy()" (click)="asking.set(false); confirmed.emit()">Confirm</button>
        <button type="button" [disabled]="busy()" (click)="asking.set(false)">Cancel</button>
      </span>
    } @else {
      <button type="button" [class.danger]="danger()" [disabled]="busy()" (click)="asking.set(true)">
        @if (icon(); as i) { <idp-icon [name]="i" /> }
        {{ label() }}
      </button>
    }
  `,
  styles: `
    :host { display: inline-flex; }
    .ask { display: inline-flex; align-items: center; flex-wrap: wrap; gap: var(--space-2); }
  `,
})
export class Confirm {
  readonly label = input.required<string>();
  readonly question = input.required<string>();
  readonly icon = input<IconName>();
  readonly danger = input(true);
  readonly busy = input(false);
  readonly confirmed = output<void>();
  protected readonly asking = signal(false);
}
