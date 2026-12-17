import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

/** The initials of a display name: the first and last word ("Frank R. Weiss": FW), or the first word alone when `one`. */
function initials(name: string, one: boolean): string {
  const w = name.split(/\s+/).filter(Boolean);
  const pick = w.length > 1 && !one ? [w[0], w[w.length - 1]] : w.slice(0, 1);
  return pick.map((x) => [...x][0].toUpperCase()).join('');
}

/**
 * <kit-avatar [name]="…" [src]="…" [size]="sm|default|lg" [hue]="0-359" [oneLetter]="true" />: the picture, or the initials of
 * the name. The picture is loaded without a referrer. `hue` gives the initials their own colour (a name's hue, kept across
 * the app); without it, the primary tint. `size` sets the disc: sm 1.25rem, default 1.75rem, lg 2.5rem.
 */
@Component({
  selector: 'kit-avatar',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    '[class.sm]': 'size() === "sm"',
    '[class.lg]': 'size() === "lg"',
    '[style.--avatar-h]': 'hue() ?? null',
  },
  template: `
    @if (src(); as s) {
      <img [src]="s" [alt]="alt()" referrerpolicy="no-referrer" />
    } @else {
      <span aria-hidden="true">{{ letters() }}</span>
    }
  `,
  styles: `
    :host {
      display: inline-flex; align-items: center; justify-content: center; flex: none;
      width: 1.75rem; height: 1.75rem; border-radius: 50%; overflow: hidden;
      font-size: var(--font-size-xs); font-weight: 600;
      color: var(--color-primary-text); background: var(--color-primary-subtle);
    }
    :host([style*='--avatar-h']) {
      color: light-dark(hsl(var(--avatar-h) 55% 28%), hsl(var(--avatar-h) 70% 85%));
      background: light-dark(hsl(var(--avatar-h) 60% 88%), hsl(var(--avatar-h) 35% 26%));
    }
    :host(.sm) { width: 1.25rem; height: 1.25rem; font-size: 0.6rem; }
    :host(.lg) { width: 2.5rem; height: 2.5rem; font-size: var(--font-size-m); }
    img { width: 100%; height: 100%; object-fit: cover; }
  `,
})
export class Avatar {
  readonly name = input('');
  readonly src = input<string | null | undefined>(null);
  readonly alt = input('');
  /** sm, default or lg: the disc's size. */
  readonly size = input<'sm' | 'default' | 'lg'>('default');
  /** The colour of the initials and their tint, as a hue (0 to 359); unset: the primary colour. */
  readonly hue = input<number | null>(null);
  /** The first word's initial only, where two letters would crowd the disc. */
  readonly oneLetter = input(false);
  protected readonly letters = computed(() => initials(this.name(), this.oneLetter()));
}
