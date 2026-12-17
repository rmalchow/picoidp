import { ChangeDetectionStrategy, Component, ElementRef, Injector, afterNextRender, inject, input, output, signal } from '@angular/core';
import { Icon } from './icon';
import type { IconName } from './icons';

/**
 * A destructive action asking inline (design Decision 2): the button turns into the question with
 * Confirm and Cancel. `iconOnly`: a row action, the label as tooltip. Opening moves the focus to Cancel;
 * Escape or Cancel closes the question and gives the focus back to the button.
 */
@Component({
  selector: 'kit-confirm',
  imports: [Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '[class.asking]': 'asking()' },
  template: `
    @if (asking()) {
      <span class="kit-ask" role="group" [attr.aria-label]="question()" (keydown.escape)="cancel()">
        <span class="q">{{ question() }}</span>
        <button type="button" class="kit-btn danger" [disabled]="busy()" (click)="asking.set(false); confirmed.emit()">{{ confirmLabel() }}</button>
        <button type="button" class="kit-btn ghost cancel" [disabled]="busy()" (click)="cancel()">{{ cancelLabel() }}</button>
      </span>
    } @else if (iconOnly()) {
      <button type="button" class="kit-btn icon" [class.danger]="danger()" [disabled]="busy()" [attr.aria-label]="label()" [title]="label()" (click)="ask()">
        <kit-icon [name]="icon() ?? 'x'" />
      </button>
    } @else {
      <button type="button" [class.danger]="danger()" [disabled]="busy()" [attr.aria-label]="name() || null" (click)="ask()">
        @if (icon(); as i) { <kit-icon [name]="i" /> }
        {{ label() }}
      </button>
    }
  `,
  styles: `
    :host { display: inline-flex; min-width: 0; }
    .kit-ask { display: inline-flex; align-items: center; flex-wrap: wrap; justify-content: flex-end; gap: var(--space-2); }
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
  /** The confirming button's text. */
  readonly cancelLabel = input.required<string>();
  readonly confirmLabel = input.required<string>();
  /** The trigger's accessible name when its label alone does not say what it acts on ("Remove logo"). */
  readonly name = input('');
  readonly confirmed = output<void>();
  protected readonly asking = signal(false);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly injector = inject(Injector);

  protected ask(): void {
    this.asking.set(true);
    afterNextRender(() => this.host.querySelector<HTMLElement>('button.cancel')?.focus(), { injector: this.injector });
  }

  protected cancel(): void {
    this.asking.set(false);
    afterNextRender(() => this.host.querySelector<HTMLElement>('button')?.focus(), { injector: this.injector });
  }
}
