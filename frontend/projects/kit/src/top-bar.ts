import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { Avatar } from './avatar';
import { Icon } from './icon';
import { ThemeButton } from './theme-button';

/** The user a top bar shows. */
export interface TopBarUser {
  display_name: string;
  avatar_url: string | null;
}

/**
 * <idp-top-bar brand="PicoIDP" href="/admin/" sub="Administration" [user]="…">middle</idp-top-bar>:
 * the brand with the keyhole mark, whatever the app projects, the user, the theme button and "Sign out".
 */
@Component({
  selector: 'idp-top-bar',
  imports: [Avatar, Icon, ThemeButton],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <header class="top">
      <a class="brand" [href]="href()" [attr.aria-label]="sub() ? brand() + ', ' + sub() : brand()">
        <span class="brand-mark" aria-hidden="true"></span>{{ brand() }}
        @if (sub()) { <span class="sub">{{ sub() }}</span> }
      </a>
      <div class="middle"><ng-content /></div>
      @if (user(); as u) {
        <span class="who">
          <idp-avatar [name]="u.display_name" [src]="u.avatar_url" />
          <span class="name">{{ u.display_name }}</span>
        </span>
      }
      <idp-theme-button />
      <a class="signout" href="/logout"><idp-icon name="logout" /> Sign out</a>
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
      display: inline-flex; align-items: center; gap: var(--space-2);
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
    .who { display: inline-flex; align-items: center; gap: var(--space-2); }
    .signout { display: inline-flex; align-items: center; gap: var(--space-1); text-decoration: none; white-space: nowrap; }
    @media (max-width: 40rem) { .name, .sub { display: none; } }
  `,
})
export class TopBar {
  readonly brand = input('PicoIDP');
  readonly href = input.required<string>();
  readonly sub = input<string>();
  readonly user = input<TopBarUser | null>(null);
}
