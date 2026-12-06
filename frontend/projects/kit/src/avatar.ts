import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

/** The initials of a display name's first and last word ("Frank R. Weiss": FW), for a missing avatar. */
function initials(name: string): string {
  const w = name.split(/\s+/).filter(Boolean);
  const pick = w.length > 1 ? [w[0], w[w.length - 1]] : w;
  return pick.map((x) => [...x][0].toUpperCase()).join('');
}

/** <idp-avatar [name]="…" [src]="…" />: the picture, or the initials of the name; 1.75rem unless the caller sets width, height and font-size. */
@Component({
  selector: 'idp-avatar',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (src(); as s) {
      <img [src]="s" [alt]="alt()" />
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
    img { width: 100%; height: 100%; object-fit: cover; }
  `,
})
export class Avatar {
  readonly name = input('');
  readonly src = input<string | null | undefined>(null);
  readonly alt = input('');
  protected readonly letters = computed(() => initials(this.name()));
}
