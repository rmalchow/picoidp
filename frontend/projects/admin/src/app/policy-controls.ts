import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';
import { Icon } from '@idp/kit';

/**
 * The Sign-in panel's own controls (passkey-matrix design Decision 13, owner feedback of 2026-12-05):
 * drawn the same in reading and editing, disabled while reading, so that switching modes moves nothing.
 */

const SWITCH_TEXT = { default: 'follows default', off: 'off', on: 'on', locked: 'locked to default' } as const;

/**
 * <idp-policy-switch [value]="own" (changed)="own = $event" label="Require MFA" />: a client's own
 * boolean, or null to follow the default. Four looks: an empty outline (follows the default), off,
 * on, and the outline with a lock (the default does not let clients set it, not clickable). A click
 * cycles follows default → off → on → follows default. A button whose name carries the state.
 */
@Component({
  selector: 'idp-policy-switch',
  imports: [Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <button type="button" class="sw" [attr.data-state]="state()" [disabled]="disabled() || locked()"
      [attr.aria-label]="label() + ': ' + stateText()" [title]="stateText()" (click)="next()">
      <span class="track" aria-hidden="true">@if (locked()) { <idp-icon name="lock" class="lock" /> }</span>
    </button>
  `,
  styles: `
    :host { display: inline-flex; align-items: center; }
    .sw { all: unset; display: inline-flex; align-items: center; cursor: pointer; border-radius: 999px; }
    .sw:disabled { cursor: not-allowed; }
    .sw:focus-visible .track { box-shadow: 0 0 0 3px color-mix(in srgb, var(--color-primary) 30%, transparent); }
    /* The size of idp-toggle's track, so that both line up in one column. */
    .track { position: relative; display: inline-flex; align-items: center; justify-content: center; box-sizing: border-box;
      width: 2.25rem; height: 1.25rem; border-radius: 999px; transition: background-color var(--transition-fast); }
    .track::after { content: ''; position: absolute; top: 0.125rem; left: 0.125rem; width: 1rem; height: 1rem; border-radius: 50%;
      background: var(--color-surface); box-shadow: 0 1px 2px rgb(0 0 0 / 0.25); transition: transform var(--transition-fast); }
    [data-state=default] .track, [data-state=locked] .track { border: 1.5px solid var(--color-border-strong); background: transparent; }
    [data-state=default] .track::after, [data-state=locked] .track::after { display: none; }
    [data-state=off] .track { background: var(--color-border-strong); }
    [data-state=on] .track { background: var(--color-primary); }
    [data-state=on] .track::after { transform: translateX(1rem); }
    /* Disabled: idp-toggle's disabled look. */
    .sw:disabled[data-state=default] .track, .sw:disabled[data-state=locked] .track { border-color: var(--color-border); }
    .sw:disabled[data-state=off] .track { background: var(--color-border); }
    .sw:disabled[data-state=on] .track { background: color-mix(in srgb, var(--color-primary) 40%, var(--color-border)); }
    .sw:disabled .track::after { background: var(--color-surface-hover); box-shadow: none; }
    idp-icon.lock { width: 0.75rem; height: 0.75rem; color: var(--color-text-muted); }
  `,
})
export class PolicySwitch {
  readonly value = input<boolean | null>(null);
  readonly locked = input(false);
  readonly disabled = input(false);
  readonly label = input.required<string>();
  readonly changed = output<boolean | null>();

  protected readonly state = computed(() => (this.locked() ? 'locked' : this.value() === null ? 'default' : this.value() ? 'on' : 'off'));
  protected readonly stateText = computed(() => SWITCH_TEXT[this.state()]);

  protected next(): void {
    const v = this.value();
    this.changed.emit(v === null ? false : v === false ? true : null);
  }
}

/** One step of a bar: the value it stands for and its name. */
export interface Step {
  readonly value: string;
  readonly label: string;
}

/** A passkey kind's uses in the bar's order, left to right: each step counts for more. */
export const USE_STEPS: readonly Step[] = [
  { value: 'none', label: 'Not accepted' }, { value: 'second-factor', label: 'Second factor' }, { value: 'sign-in', label: 'Sign-in' },
];

/**
 * What a sign-in must include, in the bar's order: Require MFA and Require passkey as one row. The
 * middle step (`mfa`, a second factor required) is labelled TOTP (sign-in-panel-polish Decision 4),
 * though a passkey or a recovery code meets it too; the band's explanation says so.
 */
export const LEVEL_STEPS: readonly Step[] = [
  { value: 'password', label: 'Password' }, { value: 'mfa', label: 'TOTP' }, { value: 'passkey', label: 'Passkey' },
];

/**
 * <idp-step-bar [steps]="USE_STEPS" [value]="use" (changed)="use = $event" label="Synced passkey, no verification" />:
 * one choice among ordered steps as a bar, filled from the left up to the chosen step; a click on a
 * step chooses it. `followable`: a client's own value, null to follow the default: nothing filled,
 * and a small outline after the bar chooses it. `locked`: the outline with a lock, not clickable.
 * A radio group of native radios (arrow keys, screen readers), named by `label`.
 */
@Component({
  selector: 'idp-step-bar',
  imports: [Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="bar" role="radiogroup" [attr.aria-label]="label() + (locked() ? ': locked to default' : '')"
      [attr.data-value]="locked() ? 'locked' : (value() ?? 'default')">
      <div class="steps" [class.locked]="locked()">
        @for (s of steps(); track s.value; let i = $index) {
          <label class="step" [class.fill]="filled(i)" [title]="s.label">
            <input type="radio" [name]="name" [checked]="!locked() && value() === s.value" [disabled]="off()" [attr.aria-label]="s.label" (change)="changed.emit(s.value)" />
          </label>
        }
        @if (locked()) { <idp-icon name="lock" class="lock" /> }
      </div>
      @if (followable()) {
        <label class="dflt" title="Use default">
          <input type="radio" [name]="name" [checked]="locked() || value() === null" [disabled]="off()" aria-label="Use default" (change)="changed.emit(null)" />
          <span class="mini" aria-hidden="true"></span>
        </label>
      }
    </div>
  `,
  styles: `
    /* As wide as its cell allows, up to --bar-max: the panel never scrolls inside (owner feedback). */
    :host { display: flex; align-items: center; width: 100%; max-width: var(--bar-max, 15rem); }
    .bar { display: flex; flex: 1; align-items: center; min-width: 0; }
    .steps { position: relative; display: flex; flex: 1; gap: 2px; min-width: 0; }
    input { position: absolute; opacity: 0; width: 1px; height: 1px; margin: 0; }
    .step { position: relative; flex: 1 1 0; min-width: 1.5rem; box-sizing: border-box; height: 1.25rem; margin: 0;
      border: 1.5px solid var(--color-border-strong); background: transparent; cursor: pointer; transition: background-color var(--transition-fast); }
    .step:first-of-type { border-radius: 999px 0 0 999px; }
    .step:last-of-type { border-radius: 0 999px 999px 0; }
    .step.fill { border-color: var(--color-primary); background: var(--color-primary); }
    .step:not(.fill):hover:has(input:enabled) { background: color-mix(in srgb, var(--color-primary) 15%, transparent); }
    .step:has(input:focus-visible), .dflt:has(input:focus-visible) { outline: 2px solid var(--color-primary); outline-offset: 2px; }
    .step:has(input:disabled), .dflt:has(input:disabled) { cursor: default; }
    /* Disabled: idp-toggle's disabled look. */
    .step:has(input:disabled) { border-color: var(--color-border); }
    .step.fill:has(input:disabled) { border-color: transparent; background: color-mix(in srgb, var(--color-primary) 40%, var(--color-border)); }
    .lock { position: absolute; left: 50%; top: 50%; transform: translate(-50%, -50%); width: 0.75rem; height: 0.75rem; color: var(--color-text-muted); }
    /* "Use default": a small empty toggle, a dot in it while chosen. */
    .dflt { position: relative; flex: none; display: inline-flex; align-items: center; justify-content: center; box-sizing: border-box;
      width: 1.5rem; height: 1.25rem; margin: 0 0 0 var(--space-2); border: 1.5px solid var(--color-border-strong); border-radius: 999px; cursor: pointer; }
    .dflt:has(input:disabled) { border-color: var(--color-border); }
    .mini { width: 0.4rem; height: 0.4rem; border-radius: 50%; }
    .dflt:has(input:checked) .mini { background: var(--color-text-muted); }
  `,
})
export class StepBar {
  private static seq = 0;
  readonly steps = input.required<readonly Step[]>();
  readonly value = input<string | null>(null);
  readonly followable = input(false);
  readonly locked = input(false);
  readonly disabled = input(false);
  readonly label = input.required<string>();
  readonly changed = output<string | null>();
  protected readonly name = `step-bar-${++StepBar.seq}`;
  protected readonly off = computed(() => this.disabled() || this.locked());

  protected filled(i: number): boolean {
    const v = this.value();
    return !this.locked() && v !== null && i <= this.steps().findIndex((s) => s.value === v);
  }
}
