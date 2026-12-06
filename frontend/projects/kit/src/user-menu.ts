import {
  ChangeDetectionStrategy, Component, ElementRef, Injector, afterNextRender, inject, input, signal, viewChild,
} from '@angular/core';
import { Avatar } from './avatar';
import { Icon } from './icon';
import { Theme } from './theme';

/** The user a top bar shows. */
export interface TopBarUser {
  display_name: string;
  avatar_url: string | null;
}

/**
 * <idp-user-menu [user]="…" profileHref="…" adminHref="…" />: the avatar and display name as one button
 * opening "Administration" and "My profile" (each when given, carrying the theme), the switch to the other theme (labelled by the theme it switches to) and, set apart,
 * "Sign out". Arrow keys move, Escape closes and returns the focus, a click outside closes.
 */
@Component({
  selector: 'idp-user-menu',
  imports: [Avatar, Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '(document:pointerdown)': 'outside($event)' },
  template: `
    <button
      #button
      type="button"
      class="who"
      aria-haspopup="menu"
      [attr.aria-expanded]="open()"
      [attr.aria-label]="user().display_name + ', account menu'"
      (click)="toggle()"
      (keydown)="buttonKey($event)"
    >
      <idp-avatar [name]="user().display_name" [src]="user().avatar_url" />
      <span class="name">{{ user().display_name }}</span>
      <idp-icon class="caret" name="chevron-down" />
    </button>
    @if (open()) {
      <div #menu class="menu" role="menu" [attr.aria-label]="user().display_name" (keydown)="menuKey($event)">
        @if (adminHref()) { <a role="menuitem" [href]="theme.link(adminHref())"><idp-icon name="cog" /> Administration</a> }
        @if (profileHref()) { <a role="menuitem" [href]="theme.link(profileHref())"><idp-icon name="user" /> My profile</a> }
        <button type="button" role="menuitem" (click)="switchTheme()">
          @if (theme.mode() === 'dark') { <idp-icon name="sun" /> Light mode } @else { <idp-icon name="moon" /> Dark mode }
        </button>
        <div class="sep" role="separator"></div>
        @if (signOutAction()) {
          <form method="post" [action]="signOutAction()"><button type="submit" role="menuitem"><idp-icon name="logout" /> Sign out</button></form>
        } @else {
          <a role="menuitem" href="/logout"><idp-icon name="logout" /> Sign out</a>
        }
      </div>
    }
  `,
  styles: `
    :host { position: relative; display: inline-flex; }
    .who {
      gap: var(--space-2); padding: 0 var(--space-2) 0 var(--space-1); min-height: 2.25rem;
      border-color: transparent; background: transparent; border-radius: var(--radius-pill); font-weight: 500;
    }
    .who:hover, .who[aria-expanded='true'] { background: var(--color-surface-hover); }
    .who idp-avatar { width: 1.75rem; height: 1.75rem; }
    .caret { color: var(--color-text-muted); width: 0.9em; height: 0.9em; }
    .menu {
      position: absolute; top: calc(100% + var(--space-2)); right: 0; z-index: 40;
      min-width: 13rem; max-width: calc(100vw - 2 * var(--space-3)); padding: var(--space-1);
      background: var(--color-surface-raised); border: 1px solid var(--color-border);
      border-radius: var(--radius-l); box-shadow: var(--shadow-pop);
    }
    .menu a, .menu button {
      display: flex; align-items: center; justify-content: flex-start; gap: var(--space-3); width: 100%;
      min-height: 2.25rem; padding: 0 var(--space-3); border: 0; border-radius: var(--radius-m);
      background: transparent; color: var(--color-text); font: inherit; font-weight: 400; text-decoration: none; cursor: pointer;
    }
    .menu a:hover, .menu button:hover, .menu a:focus-visible, .menu button:focus-visible {
      background: var(--color-surface-hover); outline: none; box-shadow: none;
    }
    .menu idp-icon { color: var(--color-text-muted); }
    .menu form { margin: 0; }
    .sep { height: 1px; margin: var(--space-1) var(--space-2); background: var(--color-border); }
    @media (max-width: 48rem) { .name, .caret { display: none; } .who { padding: 0; } }
  `,
})
export class UserMenu {
  readonly user = input.required<TopBarUser>();
  /** Where "My profile" leads; empty: no such item (inside the profile app). */
  readonly profileHref = input('');
  /** Where "Administration" leads; empty: no such item (the admin app, or no ACL entry). */
  readonly adminHref = input('');
  /**
   * Sign out at once by posting to this address (the admin app's own sign-out, protected by the
   * same-origin check); empty: a link to the confirmation page /logout.
   */
  readonly signOutAction = input('');
  protected readonly theme = inject(Theme);
  protected readonly open = signal(false);
  private readonly button = viewChild.required<ElementRef<HTMLButtonElement>>('button');
  private readonly menu = viewChild<ElementRef<HTMLElement>>('menu');
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly injector = inject(Injector);

  protected toggle(): void {
    if (this.open()) this.close(false);
    else this.show(false);
  }

  private show(focusFirst: boolean): void {
    this.open.set(true);
    if (focusFirst) afterNextRender(() => this.items()[0]?.focus(), { injector: this.injector });
  }

  /** Closes; returns the focus to the button when asked (Escape, an item chosen). */
  close(refocus: boolean): void {
    if (!this.open()) return;
    this.open.set(false);
    if (refocus) this.button().nativeElement.focus();
  }

  private items(): HTMLElement[] {
    return [...(this.menu()?.nativeElement.querySelectorAll<HTMLElement>('[role=menuitem]') ?? [])];
  }

  protected buttonKey(e: KeyboardEvent): void {
    if (e.key === 'ArrowDown' || ((e.key === 'Enter' || e.key === ' ') && !this.open())) {
      e.preventDefault();
      this.show(true);
    } else if (e.key === 'Escape') {
      this.close(true);
    }
  }

  protected menuKey(e: KeyboardEvent): void {
    const items = this.items();
    const i = items.indexOf(document.activeElement as HTMLElement);
    switch (e.key) {
      case 'ArrowDown':
        e.preventDefault();
        items[(i + 1) % items.length]?.focus();
        break;
      case 'ArrowUp':
        e.preventDefault();
        items[(i - 1 + items.length) % items.length]?.focus();
        break;
      case 'Home':
        e.preventDefault();
        items[0]?.focus();
        break;
      case 'End':
        e.preventDefault();
        items.at(-1)?.focus();
        break;
      case 'Escape':
        e.preventDefault();
        this.close(true);
        break;
      case 'Tab':
        this.close(true); // the Tab then moves on from the button
        break;
    }
  }

  protected switchTheme(): void {
    this.theme.toggle();
    this.close(true);
  }

  protected outside(e: Event): void {
    if (this.open() && !this.host.contains(e.target as Node)) this.close(false);
  }
}
