import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { type TopBarUser, UserMenu } from './user-menu';

export type { TopBarUser } from './user-menu';

/**
 * <idp-top-bar brand="PicoIDP" href="/admin/" sub="Administration" [user]="…" profileHref="…">middle</idp-top-bar>:
 * what the app projects as `[leading]` (a menu button), the brand with its mark, whatever the
 * app projects, and the user menu (My profile, the theme switch, Sign out).
 */
@Component({
  selector: 'idp-top-bar',
  imports: [UserMenu],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <header class="top">
      <ng-content select="[leading]" />
      <a class="brand" [href]="href()" [attr.aria-label]="sub() ? brand() + ', ' + sub() : brand()">
        <svg class="brand-mark" viewBox="0 0 220 100" aria-hidden="true" focusable="false"><path fill="currentColor" fill-rule="evenodd" d="M24 0h52a24 24 0 0 1 24 24v52a24 24 0 0 1-24 24H24A24 24 0 0 1 0 76V24A24 24 0 0 1 24 0zM50 20a30 30 0 1 0 0 60a30 30 0 1 0 0-60z"/><rect fill="currentColor" x="120" y="0" width="100" height="25" rx="10"/><rect fill="currentColor" x="120" y="37.5" width="90" height="25" rx="10"/><rect fill="currentColor" x="120" y="75" width="60" height="25" rx="10"/></svg>
        @if (sub()) { <span class="sub">{{ sub() }}</span> }
      </a>
      <div class="middle"><ng-content /></div>
      @if (user(); as u) {
        <idp-user-menu [user]="u" [profileHref]="profileHref()" [signOutPost]="signOutPost()" />
      }
    </header>
  `,
  styles: `
    :host { display: block; }
    .top {
      display: flex; align-items: center; gap: var(--space-3);
      height: var(--topbar-height); padding: 0 var(--space-4);
      background: var(--color-topbar-bg); border-bottom: 1px solid var(--color-border);
    }
    .brand {
      display: inline-flex; align-items: center; gap: var(--space-2); flex: none;
      font-weight: 700; font-size: var(--font-size-l); letter-spacing: -0.02em; line-height: 1;
      color: var(--color-text); text-decoration: none;
    }
    .sub { font-weight: 500; font-size: var(--font-size-m); color: var(--color-text-muted); letter-spacing: 0; }
    /* The mark (docs/brand/pico-mark-small.svg), inline in the text colour, as on the sign-in pages. */
    .brand-mark { display: block; height: 1.25rem; width: auto; aspect-ratio: 220 / 100; flex: none; }
    .middle { flex: 1; display: flex; align-items: center; justify-content: flex-end; gap: var(--space-3); min-width: 0; }
    @media (max-width: 40rem) { .sub { display: none; } .top { gap: var(--space-2); padding: 0 var(--space-3); } }
  `,
})
export class TopBar {
  readonly brand = input('PicoIDP');
  readonly href = input.required<string>();
  readonly sub = input<string>();
  readonly user = input<TopBarUser | null>(null);
  /** Where the menu's "My profile" leads. */
  readonly profileHref = input('');
  /** Sign out without the confirmation page (UserMenu.signOutPost). */
  readonly signOutPost = input(false);
}
