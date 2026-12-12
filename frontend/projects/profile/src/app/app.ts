import { HttpErrorResponse } from '@angular/common/http';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { Footer, Icon, Theme, TopBar } from '@idp/kit';
import { MeApi } from './me-api';

/** The shell: top bar (the user menu, with Administration when the profile carries admin_url), the four section tabs and the routed section. */
@Component({
  selector: 'idp-root',
  imports: [RouterOutlet, RouterLink, RouterLinkActive, Footer, Icon, TopBar],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (ready()) {
    <idp-top-bar href="/profile/" [brand]="me.profile()?.brand ?? null" [user]="me.profile()" [adminHref]="me.profile()?.admin_url ?? ''" />
    <main>
      <div class="view">
        <nav class="kit-tabs" aria-label="Sections">
          <a routerLink="apps" routerLinkActive="active" ariaCurrentWhenActive="page"><idp-icon name="app" /> My apps</a>
          <a routerLink="groups" routerLinkActive="active" ariaCurrentWhenActive="page"><idp-icon name="users" /> Groups</a>
          <a routerLink="profile" routerLinkActive="active" ariaCurrentWhenActive="page"><idp-icon name="user" /> Profile</a>
          <a routerLink="security" routerLinkActive="active" ariaCurrentWhenActive="page"><idp-icon name="shield" /> Security</a>
        </nav>
        <router-outlet />
      </div>
      <idp-footer [version]="me.profile()?.version ?? ''" />
    </main>
    }
  `,
  styles: `
    /* Sticky footer: the shell fills the viewport, the section takes the free height, the footer
       comes last, at the window's bottom on a short page and after the content on a long one. */
    :host { display: flex; flex-direction: column; min-height: 100dvh; }
    idp-top-bar { flex: none; }
    main { flex: 1; display: flex; flex-direction: column; width: 100%; max-width: var(--content-max-width); margin: 0 auto; padding: var(--space-5) var(--space-4); }
    .view { flex: 1 0 auto; min-width: 0; }
  `,
})
export class App {
  protected readonly me = inject(MeApi);
  protected readonly theme = inject(Theme); // applies the stored (or carried) theme

  /** Whether the shell may show: the profile is known, or loading it failed for a reason other than
   * a 401. On a 401 the interceptor sends the browser to /login and nothing is shown before it. */
  protected readonly ready = signal(false);

  constructor() {
    this.me.load().then(
      () => this.ready.set(true),
      (e: unknown) => this.ready.set(!(e instanceof HttpErrorResponse && e.status === 401)),
    );
  }
}
