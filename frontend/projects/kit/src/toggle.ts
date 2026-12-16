import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';

/**
 * <idp-toggle [checked]="on" (changed)="on = $event">Label</idp-toggle>: a boolean setting as a switch. A
 * native checkbox with role="switch" under the look, so keyboard, form and screen reader work as usual.
 * `readonly`: the same switch showing a value that is not edited here, in the plain disabled look;
 * `label` names it when no text is projected.
 */
@Component({
  selector: 'idp-toggle',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <label>
      <input type="checkbox" role="switch" [checked]="checked()" [disabled]="disabled() || readonly()" [attr.aria-readonly]="readonly() || null"
        [attr.aria-label]="label() || null" (change)="changed.emit($any($event.target).checked)" />
      <span class="track" aria-hidden="true"></span>
      <span class="text"><ng-content /></span>
    </label>
  `,
  styles: `
    :host { display: inline-flex; }
    label { position: relative; display: inline-flex; align-items: center; gap: var(--space-2); margin: 0; cursor: pointer;
      color: var(--color-text); font-size: var(--font-size-s); font-weight: 400; }
    /* Visually hidden, not opacity 0 (6.1.5): the input stays operable, its focus ring is drawn on the track. */
    input { position: absolute; width: 1px; height: 1px; margin: 0; overflow: hidden; clip-path: inset(50%); white-space: nowrap; border: 0; }
    .track { position: relative; flex: none; width: 2.25rem; height: 1.25rem; border-radius: 999px;
      background: var(--color-border-strong); transition: background-color var(--transition-fast); }
    .track::after { content: ''; position: absolute; top: 0.125rem; left: 0.125rem; width: 1rem; height: 1rem; border-radius: 50%;
      background: var(--color-surface); box-shadow: var(--shadow-1); transition: transform var(--transition-fast); }
    input:checked + .track { background: var(--color-primary); }
    input:checked + .track::after { transform: translateX(1rem); }
    input:focus-visible + .track { outline: var(--focus-ring); outline-offset: 2px; }
    /* Disabled, and read-only alike (a value this view does not edit): the plain disabled look, greyed
       track and knob, yet on and off stay apart: on keeps a muted primary track with the knob right. */
    label:has(input:disabled) { cursor: not-allowed; }
    input:disabled + .track { background: var(--color-border); cursor: not-allowed; }
    input:disabled:checked + .track { background: color-mix(in srgb, var(--color-primary) 40%, var(--color-border)); }
    input:disabled + .track::after { background: var(--color-surface-hover); box-shadow: none; }
    input:disabled ~ .text { color: var(--color-text-muted); cursor: not-allowed; }
  `,
})
export class Toggle {
  readonly checked = input(false);
  readonly disabled = input(false);
  readonly readonly = input(false);
  readonly label = input('');
  readonly changed = output<boolean>();
}
