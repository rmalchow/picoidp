import { HttpErrorResponse } from '@angular/common/http';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { Footer, Icon, LANGUAGES, LangMenu, PRODUCT, Theme, TopBar, UserMenu, kt } from '@idp/shared';
import { T } from './i18n';
import { MeApi } from './me-api';

/** The shell: top bar (the user menu, with Administration when the profile carries admin_url), the four section tabs and the routed section. */
@Component({
  selector: 'idp-root',
  imports: [RouterOutlet, RouterLink, RouterLinkActive, Footer, Icon, LangMenu, T, TopBar, UserMenu],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (ready()) {
    <kit-top-bar href="/profile/" [name]="product.name" [brand]="me.profile()?.brand ?? null">
      @if (languageCount > 1) { <idp-lang-menu end save="/api/me" /> }
      @if (me.profile(); as u) {
        <kit-user-menu end [user]="u" [adminHref]="theme.link(u.admin_url ?? '')" [adminLabel]="kitT('menu.admin')"
          [profileLabel]="kitT('menu.profile')" [accountLabel]="kitT('menu.account', { name: u.display_name })"
          [dark]="theme.mode() === 'dark'" [lightLabel]="kitT('menu.light')" [darkLabel]="kitT('menu.dark')"
          signOutHref="/logout" [signOutLabel]="kitT('menu.sign_out')" (themeSwitch)="theme.toggle()" />
      }
    </kit-top-bar>
    <main>
      <div class="view">
        <nav class="kit-tabs" [attr.aria-label]="'profile.nav.sections' | t">
          <a routerLink="apps" routerLinkActive="active" ariaCurrentWhenActive="page"><kit-icon name="app" /> {{ 'profile.nav.apps' | t }}</a>
          <a routerLink="groups" routerLinkActive="active" ariaCurrentWhenActive="page"><kit-icon name="users" /> {{ 'profile.nav.groups' | t }}</a>
          <a routerLink="profile" routerLinkActive="active" ariaCurrentWhenActive="page"><kit-icon name="user" /> {{ 'profile.nav.profile' | t }}</a>
          <a routerLink="security" routerLinkActive="active" ariaCurrentWhenActive="page"><kit-icon name="shield" /> {{ 'profile.nav.security' | t }}</a>
        </nav>
        <router-outlet />
      </div>
      <kit-footer [name]="product.name" [version]="me.profile()?.version ?? ''" docsHref="/docs/" [docsLabel]="kitT('footer.docs')"
        [githubHref]="product.repo" githubLabel="GitHub" attributionsHref="/attributions" [attributionsLabel]="kitT('footer.attributions')" />
    </main>
    }
  `,
  styles: `
    /* Sticky footer: the shell fills the viewport, the section takes the free height, the footer
       comes last, at the window's bottom on a short page and after the content on a long one. */
    :host { display: flex; flex-direction: column; min-height: 100dvh; }
    kit-top-bar { flex: none; }
    main { flex: 1; display: flex; flex-direction: column; width: 100%; max-width: var(--content-max-width); margin: 0 auto; padding: var(--space-5) var(--space-4); }
    .view { flex: 1 0 auto; min-width: 0; }
  `,
})
export class App {
  protected readonly me = inject(MeApi);
  protected readonly theme = inject(Theme); // applies the stored (or carried) theme
  protected readonly product = PRODUCT;
  protected readonly kitT = kt;
  protected readonly languageCount = LANGUAGES.length;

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
