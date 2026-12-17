import {
  ChangeDetectionStrategy, Component, ElementRef, Injector, afterNextRender, inject, input, output, signal, viewChild,
} from '@angular/core';
import { Avatar } from './avatar';
import { menuKey } from './menu-keys';

/** The user a menu shows: the display name, and the picture (null: the initials of the name). */
export interface TopBarUser {
  display_name: string;
  avatar_url: string | null;
}

/**
 * <kit-user-menu end [user]="…" [profileHref]="…" [adminHref]="…" signOutAction="…" …>: the avatar and the display
 * name as one button, opening a menu of the links that are given ("Administration", "My profile"; an empty href
 * leaves its item out), the switch to the other colour mode (the labels are the caller's: `dark` says which mode is
 * shown now, and `themeSwitch` is emitted when the item is chosen), and, set apart, "Sign out". Sign-out posts to
 * `signOutAction` when given (the same-origin check of the app protects it), else links `signOutHref`.
 * Arrow keys move, Escape closes and returns the focus, a click outside closes.
 *
 * The component names no route and no product: every link, label and action comes from the caller. Its icons are
 * drawn inline (Lucide, ISC licence; credited on the attributions page of the product).
 */
@Component({
  selector: 'kit-user-menu',
  imports: [Avatar],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '(document:pointerdown)': 'outside($event)' },
  template: `
    <button
      #button
      type="button"
      class="who"
      aria-haspopup="menu"
      [attr.aria-expanded]="open()"
      [attr.aria-label]="accountLabel()"
      (click)="toggle()"
      (keydown)="buttonKey($event)"
    >
      <kit-avatar [name]="user().display_name" [src]="user().avatar_url" />
      <span class="name">{{ user().display_name }}</span>
      <svg class="ico caret" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><path d="m6 9 6 6 6-6" /></svg>
    </button>
    @if (open()) {
      <div #menu class="kit-menu" role="menu" [attr.aria-label]="user().display_name" (keydown)="menuKey($event)">
        @if (adminHref()) {
          <a role="menuitem" [href]="adminHref()"><svg class="ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><path d="M9.671 4.136a2.34 2.34 0 0 1 4.659 0 2.34 2.34 0 0 0 3.319 1.915 2.34 2.34 0 0 1 2.33 4.033 2.34 2.34 0 0 0 0 3.831 2.34 2.34 0 0 1-2.33 4.033 2.34 2.34 0 0 0-3.319 1.915 2.34 2.34 0 0 1-4.659 0 2.34 2.34 0 0 0-3.32-1.915 2.34 2.34 0 0 1-2.33-4.033 2.34 2.34 0 0 0 0-3.831A2.34 2.34 0 0 1 6.35 6.051a2.34 2.34 0 0 0 3.319-1.915" /><circle cx="12" cy="12" r="3" /></svg> {{ adminLabel() }}</a>
        }
        @if (profileHref()) {
          <a role="menuitem" [href]="profileHref()"><svg class="ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><path d="M19 21v-2a4 4 0 0 0-4-4H9a4 4 0 0 0-4 4v2" /><circle cx="12" cy="7" r="4" /></svg> {{ profileLabel() }}</a>
        }
        <button type="button" role="menuitem" (click)="switchTheme()">
          @if (dark()) {
            <svg class="ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><circle cx="12" cy="12" r="4" /><path d="M12 2v2" /><path d="M12 20v2" /><path d="m4.93 4.93 1.41 1.41" /><path d="m17.66 17.66 1.41 1.41" /><path d="M2 12h2" /><path d="M20 12h2" /><path d="m6.34 17.66-1.41 1.41" /><path d="m19.07 4.93-1.41 1.41" /></svg> {{ lightLabel() }}
          } @else {
            <svg class="ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><path d="M20.985 12.486a9 9 0 1 1-9.473-9.472c.405-.022.617.46.402.803a6 6 0 0 0 8.268 8.268c.344-.215.825-.004.803.401" /></svg> {{ darkLabel() }}
          }
        </button>
        <hr role="separator" />
        @if (signOutAction()) {
          <form method="post" [action]="signOutAction()"><button type="submit" role="menuitem"><svg class="ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><path d="m16 17 5-5-5-5" /><path d="M21 12H9" /><path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4" /></svg> {{ signOutLabel() }}</button></form>
        } @else {
          <a role="menuitem" [href]="signOutHref()"><svg class="ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><path d="m16 17 5-5-5-5" /><path d="M21 12H9" /><path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4" /></svg> {{ signOutLabel() }}</a>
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
    .who kit-avatar { width: 1.75rem; height: 1.75rem; }
    .ico { flex: none; width: 1.1em; height: 1.1em; vertical-align: -0.15em; color: var(--color-text-muted); }
    .caret { width: 0.9em; height: 0.9em; }
    @media (max-width: 48rem) { .name, .caret { display: none; } .who { padding: 0; } }
  `,
})
export class UserMenu {
  readonly user = input.required<TopBarUser>();
  /** The button's accessible name, e.g. "Account of Erika". */
  readonly accountLabel = input.required<string>();
  /** Where "My profile" leads; empty: no such item. */
  readonly profileHref = input('');
  /** Where "Administration" leads; empty: no such item. */
  readonly adminHref = input('');
  readonly profileLabel = input.required<string>();
  readonly adminLabel = input.required<string>();
  /** Whether the mode shown now is dark: the item then offers the light mode, and the other way round. */
  readonly dark = input(false);
  readonly lightLabel = input.required<string>();
  readonly darkLabel = input.required<string>();
  /** Sign out at once by posting to this address; empty: a link to `signOutHref` (a confirmation page). */
  readonly signOutAction = input('');
  readonly signOutHref = input('');
  readonly signOutLabel = input.required<string>();
  /** Emitted when the mode item is chosen; the caller switches the mode. */
  readonly themeSwitch = output<void>();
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
    menuKey(e, this.items(), () => this.close(true));
  }

  protected switchTheme(): void {
    this.themeSwitch.emit();
    this.close(true);
  }

  protected outside(e: Event): void {
    if (this.open() && !this.host.contains(e.target as Node)) this.close(false);
  }
}
