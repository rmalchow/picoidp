import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { Icon, Theme, TopBar } from '@idp/kit';
import { MeApi } from './me-api';

/** The shell: top bar (Administration link, the user menu), the three section tabs and the routed section. */
@Component({
  selector: 'idp-root',
  imports: [RouterOutlet, RouterLink, RouterLinkActive, Icon, TopBar],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <idp-top-bar href="/profile/" [user]="me.profile()">
      @if (me.profile()?.admin_url; as url) {
        <a class="admin" [href]="theme.link(url)">Administration</a>
      }
    </idp-top-bar>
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
    .admin { text-decoration: none; white-space: nowrap; }
    main { max-width: var(--content-max-width); margin: 0 auto; padding: var(--space-5) var(--space-4); }
  `,
})
export class App {
  protected readonly me = inject(MeApi);
  protected readonly theme = inject(Theme); // applies the stored (or carried) theme

  constructor() {
    this.me.load().catch(() => undefined); // a 401 goes to /login through the interceptor
  }
}
