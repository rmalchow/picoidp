import { ChangeDetectionStrategy, Component, input, model } from '@angular/core';
import { type AdminKey, t } from '../i18n/messages';

/** An expiry preset: `never`, or how long from now the expiry falls (24 hours, a week, a month, three or six months). */
export type ExpiryPreset = 'never' | 'h24' | 'w1' | 'm1' | 'm3' | 'm6';

/** The presets that expire, shortest first. */
export const EXPIRY_PRESETS: readonly ExpiryPreset[] = ['h24', 'w1', 'm1', 'm3', 'm6'];

const LABELS: Record<ExpiryPreset, AdminKey> = {
  never: 'admin.object_groups.never',
  h24: 'admin.expiry.h24',
  w1: 'admin.expiry.w1',
  m1: 'admin.expiry.m1',
  m3: 'admin.expiry.m3',
  m6: 'admin.expiry.m6',
};

/**
 * The expiry a preset gives, counted from `from`, as an API time (an ISO instant). `never` gives null: no expiry.
 * A month is calendar months, so 1 March plus one month is 1 April.
 */
export function expiryAt(p: ExpiryPreset, from: Date = new Date()): string | null {
  const d = new Date(from);
  switch (p) {
    case 'never':
      return null;
    case 'h24':
      d.setHours(d.getHours() + 24);
      break;
    case 'w1':
      d.setDate(d.getDate() + 7);
      break;
    case 'm1':
      d.setMonth(d.getMonth() + 1);
      break;
    case 'm3':
      d.setMonth(d.getMonth() + 3);
      break;
    case 'm6':
      d.setMonth(d.getMonth() + 6);
      break;
  }
  return d.toISOString();
}

/** How the add rows show the expiry choice: `segments` (one row of radio pills), `list` (radios, each with its date) or `buttons` (preset buttons). */
export type ExpiryVariant = 'segments' | 'list' | 'buttons';

/** The variant the add rows use. */
export const ADD_EXPIRY_VARIANT: ExpiryVariant = 'segments';

let nextChoiceId = 0;

/**
 * The expiry as a choice that shows every option: a row of radio pills, a list of radios with each date, or preset buttons,
 * by `variant`. Nothing is chosen until the person picks one (`value` null).
 */
@Component({
  selector: 'idp-expiry-choice',
  changeDetection: ChangeDetectionStrategy.OnPush,
  styles: `
    /* The kit's segmented control (.kit-seg) draws the track: block-level, so no line box leaves a strip under it. */
    .idp-seg-track { display: flex; width: max-content; max-width: 100%; }
    .idp-presets { display: flex; flex-wrap: wrap; gap: var(--space-2); }
  `,
  template: `
    @switch (variant()) {
      @case ('segments') {
        <div class="kit-seg idp-seg-track" role="group" [attr.aria-label]="label()">
          @for (p of options(); track p) {
            <button type="button" [class.is-active]="value() === p" [attr.aria-pressed]="value() === p" (click)="value.set(p)">{{ t(LABELS[p]) }}</button>
          }
        </div>
      }
      @case ('list') {
        <fieldset class="kit-fieldset">
          <legend class="kit-label">{{ label() }}</legend>
          @for (p of options(); track p) {
            <label class="kit-choice">
              <input type="radio" [name]="groupId" [value]="p" [checked]="value() === p" (change)="value.set(p)" />
              <span>{{ t(LABELS[p]) }}</span>
              <span class="kit-note">{{ dateOf(p) }}</span>
            </label>
          }
        </fieldset>
      }
      @default {
        <div class="idp-presets" role="group" [attr.aria-label]="label()">
          @for (p of options(); track p) {
            <button type="button" class="kit-btn" [class.primary]="value() === p" [attr.aria-pressed]="value() === p" (click)="value.set(p)">{{ t(LABELS[p]) }}</button>
          }
        </div>
      }
    }
  `,
})
export class ExpiryChoice {
  protected readonly t = t;
  protected readonly LABELS = LABELS;
  /** Which layout to draw. */
  readonly variant = input<ExpiryVariant>('segments');
  /** The presets offered, in order. */
  readonly options = input<readonly ExpiryPreset[]>(['never', ...EXPIRY_PRESETS]);
  /** The group's name for a screen reader. */
  readonly label = input.required<string>();
  /** The chosen preset; null until one is chosen. */
  readonly value = model<ExpiryPreset | null>(null);
  /** The radio group's name, unique per instance. */
  protected readonly groupId = `idp-expiry-${++nextChoiceId}`;

  /** The date a preset gives, as YYYY-MM-DD in local time ("" for never). */
  protected dateOf(p: ExpiryPreset): string {
    const at = expiryAt(p);
    if (!at) return '';
    const d = new Date(at);
    const pad = (n: number) => String(n).padStart(2, '0');
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
  }
}
