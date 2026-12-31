import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { Footer, KitLangMenu, Theme, TopBar, UserMenu } from '@pico/pico-uikit';
import { ProfileApi } from './profile-page/profile-api';
import { t, useLanguage } from './i18n/messages';
import { kt } from '@idp/i18n/kit';
import { LANGUAGES } from '@idp/i18n/languages.generated';
import { language } from '@idp/i18n/messages';

/**
 * The profile shell: the top bar, the four sections as tabs, and the page. No side navigation and no
 * page header: the profile is a bare page beside the other apps.
 */
@Component({
  selector: 'idp-root',
  imports: [Footer, KitLangMenu, RouterLink, RouterLinkActive, RouterOutlet, TopBar, UserMenu],
  changeDetection: ChangeDetectionStrategy.OnPush,
  styleUrl: './app.css',
  template: `
    <kit-top-bar name="PicoIDP" href="/profile/" [sub]="kt('menu.profile')" [skipLabel]="kt('menu.skip')" skipTarget="main">
      <kit-lang-menu end [languages]="languages" [current]="language()" [buttonLabel]="kt('lang.label')" [menuLabel]="kt('lang.list')" (choose)="chooseLanguage($event)" />
      <kit-user-menu end [user]="user()" [accountLabel]="t('profile.nav.account')" profileHref="" [profileLabel]="kt('menu.profile')"
        [adminHref]="adminHref()" [adminLabel]="kt('menu.admin')" [dark]="theme.mode() === 'dark'" [darkLabel]="kt('menu.dark')" [lightLabel]="kt('menu.light')"
        signOutHref="/logout" [signOutLabel]="kt('menu.sign_out')" (themeSwitch)="theme.toggle()" />
    </kit-top-bar>

    <main id="main" class="profile">
      <nav class="kit-tabs" [attr.aria-label]="t('profile.nav.profile_sections')">
        <a routerLink="/apps" routerLinkActive="is-active">{{ t('profile.nav.apps') }}</a>
        <a routerLink="/groups" routerLinkActive="is-active">{{ t('profile.nav.groups') }}</a>
        <a routerLink="/profile" routerLinkActive="is-active">{{ t('profile.nav.profile') }}</a>
        <a routerLink="/security" routerLinkActive="is-active">{{ t('profile.nav.security') }}</a>
      </nav>
      <router-outlet />
    </main>

    <kit-footer name="PicoIDP" [version]="footerBuild()" docsHref="/docs/" [docsLabel]="kt('footer.docs')" githubHref="https://git.rand0m.me/share/picoidp" githubLabel="GitHub" />
  `,
})
export class App {
  protected readonly theme = inject(Theme);
  private readonly api = inject(ProfileApi);
  protected readonly t = t;
  protected readonly kt = kt;
  protected readonly language = language;
  protected readonly languages = [...LANGUAGES];

  /** The top bar's user: the display name (the username while none is set) and the picture, from GET /api/me. */
  protected readonly user = signal<{ display_name: string; avatar_url: string | null }>({ display_name: '', avatar_url: null });
  /** The footer's build: the server's version, from GET /api/me ("" until it loads). */
  protected readonly footerBuild = signal('');
  /** The admin app's address, empty when the caller holds no ACL entry: then no "Administration" item. */
  protected readonly adminHref = signal('');

  constructor() {
    this.api.get().then((p) => {
      this.user.set({ display_name: p.display_name || p.username, avatar_url: p.avatar_url });
      this.adminHref.set(p.admin_url ?? '');
      this.footerBuild.set(p.version);
      void useLanguage(p.language);
    }, () => undefined);
  }

  /** A language the reader picks: shown at once, and kept for this browser. */
  protected chooseLanguage(tag: string): void {
    void useLanguage(tag);
    this.api.setLanguage(tag).catch(() => undefined);
  }
}
