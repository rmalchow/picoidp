import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { Icon, Theme, ThemeButton } from '@idp/kit';
import { MeApi, initials } from './me-api';

/** The shell: top bar (who, theme, sign out), the three section tabs and the routed section. */
@Component({
  selector: 'idp-root',
  imports: [RouterOutlet, RouterLink, RouterLinkActive, Icon, ThemeButton],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <header class="top">
      <a class="brand" href="/profile/" aria-label="PicoIDP, my profile"><span class="brand-mark" aria-hidden="true"></span>PicoIDP</a>
      @if (me.profile(); as p) {
        <span class="who">
          @if (p.avatar_url) {
            <img class="avatar" [src]="p.avatar_url" alt="" />
          } @else {
            <span class="avatar initials" aria-hidden="true">{{ initialsOf() }}</span>
          }
          <span>{{ p.display_name }}</span>
        </span>
      }
      <idp-theme-button />
      <a class="signout" href="/logout"><idp-icon name="logout" /> Sign out</a>
    </header>
    <main>
      <nav class="kit-tabs" aria-label="Sections">
        <a routerLink="apps" routerLinkActive="active" ariaCurrentWhenActive="page"><idp-icon name="app" /> My apps</a>
        <a routerLink="profile" routerLinkActive="active" ariaCurrentWhenActive="page"><idp-icon name="user" /> Profile</a>
        <a routerLink="security" routerLinkActive="active" ariaCurrentWhenActive="page"><idp-icon name="shield" /> Security</a>
      </nav>
      <router-outlet />
    </main>
  `,
  styles: `
    :host { display: block; }
    .top {
      display: flex; align-items: center; gap: var(--space-3);
      height: var(--topbar-height); padding: 0 var(--space-4);
      background: var(--color-topbar-bg); border-bottom: 1px solid var(--color-border);
    }
    .brand {
      display: inline-flex; align-items: center; gap: var(--space-2); margin-right: auto;
      font-weight: 700; font-size: var(--font-size-l); letter-spacing: -0.02em; line-height: 1;
      color: var(--color-text); text-decoration: none;
    }
    /* The keyhole mark, as on the sign-in pages. */
    .brand-mark { position: relative; width: 1.5rem; height: 1.5rem; border-radius: 6px; background: var(--color-primary); }
    .brand-mark::before, .brand-mark::after { content: ''; position: absolute; left: 50%; background: var(--color-text-inverse); }
    .brand-mark::before { top: 0.34rem; width: 0.44rem; height: 0.44rem; margin-left: -0.22rem; border-radius: 50%; }
    .brand-mark::after { top: 0.6rem; width: 0.26rem; height: 0.52rem; margin-left: -0.13rem; border-radius: 1px 1px 2px 2px; }
    .who { display: inline-flex; align-items: center; gap: var(--space-2); }
    .avatar { width: 1.75rem; height: 1.75rem; border-radius: 50%; object-fit: cover; }
    .initials {
      display: inline-flex; align-items: center; justify-content: center;
      font-size: var(--font-size-xs); font-weight: 600;
      color: var(--color-primary); background: var(--color-primary-subtle);
    }
    .signout { display: inline-flex; align-items: center; gap: var(--space-1); text-decoration: none; }
    main { max-width: var(--content-max-width); margin: 0 auto; padding: var(--space-5) var(--space-4); }
    @media (max-width: 30rem) { .who span:last-child { display: none; } }
  `,
})
export class App {
  protected readonly me = inject(MeApi);
  protected readonly initialsOf = computed(() => initials(this.me.profile()?.display_name ?? ''));

  constructor() {
    inject(Theme); // applies the stored theme
    this.me.load().catch(() => undefined); // a 401 goes to /login through the interceptor
  }
}
