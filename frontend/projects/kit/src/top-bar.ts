import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { type TopBarUser, UserMenu } from './user-menu';

export type { TopBarUser } from './user-menu';

/**
 * <idp-top-bar brand="PicoIDP" href="/admin/" sub="Administration" [user]="…" profileHref="…">middle</idp-top-bar>:
 * what the app projects as `[leading]` (a menu button), the brand with the keyhole mark, whatever the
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
        <span class="brand-mark" aria-hidden="true"></span>{{ brand() }}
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
    /* The keyhole mark, as on the sign-in pages. */
    .brand-mark { position: relative; width: 1.5rem; height: 1.5rem; border-radius: 6px; background: var(--color-primary); }
    .brand-mark::before, .brand-mark::after { content: ''; position: absolute; left: 50%; background: var(--color-text-inverse); }
    .brand-mark::before { top: 0.34rem; width: 0.44rem; height: 0.44rem; margin-left: -0.22rem; border-radius: 50%; }
    .brand-mark::after { top: 0.6rem; width: 0.26rem; height: 0.52rem; margin-left: -0.13rem; border-radius: 1px 1px 2px 2px; }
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
