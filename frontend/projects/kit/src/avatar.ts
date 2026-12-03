import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

/** Up to two initials of a display name, for a missing avatar. */
export function initials(name: string): string {
  return name
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((w) => [...w][0].toUpperCase())
    .join('');
}

/** <idp-avatar [name]="…" [src]="…" />: the picture, or the initials of the name. Size by the host's font size. */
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
      color: var(--color-primary); background: var(--color-primary-subtle);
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
