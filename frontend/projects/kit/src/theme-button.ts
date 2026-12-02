import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { Icon } from './icon';
import type { IconName } from './icons';
import { Theme, type ThemeChoice } from './theme';

const ICON: Record<ThemeChoice, IconName> = { system: 'monitor', light: 'sun', dark: 'moon' };

/** Cycles System → Light → Dark; the icon shows the current choice. */
@Component({
  selector: 'idp-theme-button',
  imports: [Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <button type="button" [attr.aria-label]="text()" [title]="text()" (click)="theme.next()">
      <idp-icon [name]="icon()" />
    </button>
  `,
  styles: `
    button { width: var(--control-height); padding: 0; color: inherit; background: transparent; border-color: transparent; }
    button:hover { background: var(--color-surface-hover); }
  `,
})
export class ThemeButton {
  protected readonly theme = inject(Theme);
  protected readonly icon = computed(() => ICON[this.theme.choice()]);
  protected readonly text = computed(
    () => `Theme: ${this.theme.label()}. Switch to ${this.theme.label(this.theme.following())}.`,
  );
}
