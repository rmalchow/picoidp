import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { Router, RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { Footer, Icon, KitGlobalSearch, KitLangMenu, Theme, TopBar, UserMenu } from '@pico/pico-uikit';
import { ApprovalsBadge } from './tools/approvals-badge';
import { ToolsApi } from './tools/tools-api';
import { holdsWholeDirectory, writesRootFolder } from './tools/rules';
import { t, useLanguage } from './i18n/messages';
import { kt } from '@idp/i18n/kit';
import { LANGUAGES } from '@idp/i18n/languages.generated';
import { language } from '@idp/i18n/messages';

/**
 * The admin shell: top bar, side navigation and the page. Each section is listed only for whoever may use it
 * (the same rules as the route guards): approvals for approvers, audit log for admins of the root folder,
 * settings for writers of the root folder.
 */
@Component({
  selector: 'idp-root',
  imports: [Footer, Icon, KitGlobalSearch, KitLangMenu, RouterLink, RouterLinkActive, RouterOutlet, TopBar, UserMenu],
  changeDetection: ChangeDetectionStrategy.OnPush,
  styleUrl: './app.css',
  template: `
    <kit-top-bar name="PicoIDP" href="/admin/" [sub]="t('admin.shell.administration')" [skipLabel]="kt('menu.skip')" skipTarget="main">
      <kit-global-search [label]="t('admin.common.search')" [placeholder]="t('admin.shell.search_placeholder')" (chosen)="open($event.result.id)" (showAll)="allResults($event)" />
      <kit-lang-menu end [languages]="languages" [current]="language()" [buttonLabel]="kt('lang.label')" [menuLabel]="kt('lang.list')" (choose)="chooseLanguage($event)" />
      <kit-user-menu end [user]="user()" [accountLabel]="t('admin.field.account')" [profileHref]="profileHref()" [profileLabel]="kt('menu.profile')"
        [adminHref]="''" [adminLabel]="kt('menu.admin')" [dark]="theme.mode() === 'dark'" [darkLabel]="kt('menu.dark')" [lightLabel]="kt('menu.light')"
        signOutHref="/logout" [signOutLabel]="kt('menu.sign_out')" (themeSwitch)="theme.toggle()" />
    </kit-top-bar>

    <div class="kit-shell">
      <aside class="kit-sidenav side" [attr.aria-label]="t('admin.shell.administration')">
        <nav class="kit-nav" [attr.aria-label]="t('admin.shell.sections')">
          <a routerLink="/" routerLinkActive="is-current" [routerLinkActiveOptions]="{ exact: true }">
            <kit-icon name="layout" /> {{ t('admin.nav.overview') }}
          </a>
          <a routerLink="/folders" routerLinkActive="is-current">
            <kit-icon name="folders" /> {{ t('admin.title.folder') }}
          </a>
          <a routerLink="/users" routerLinkActive="is-current">
            <kit-icon name="user" /> {{ t('admin.title.user') }}
          </a>
          <a routerLink="/groups" routerLinkActive="is-current">
            <kit-icon name="users" /> {{ t('admin.title.group') }}
          </a>
          <a routerLink="/clients" routerLinkActive="is-current">
            <kit-icon name="app" /> {{ t('admin.title.client') }}
          </a>
          @if (approver()) {
            <a routerLink="/approvals" routerLinkActive="is-current">
              <kit-icon name="check" /> {{ t('admin.nav.approvals') }}
              @if (badge.count() > 0) { <span class="kit-pill warn">{{ badge.count() }}</span> }
            </a>
          }
          @if (wholeLog()) {
            <a routerLink="/audit" routerLinkActive="is-current">
              <kit-icon name="history" /> {{ t('admin.nav.audit') }}
            </a>
          }
          @if (writesRoot()) {
            <a routerLink="/settings" routerLinkActive="is-current">
              <kit-icon name="cog" /> {{ t('admin.nav.settings') }}
            </a>
          }
        </nav>
      </aside>

      <main id="main" class="kit-shell-main">
        <router-outlet />
      </main>

      <kit-footer name="PicoIDP" [version]="footerBuild()" docsHref="/docs/" [docsLabel]="kt('footer.docs')" githubHref="https://git.rand0m.me/share/picoidp" githubLabel="GitHub" />
    </div>
  `,
})
export class App {
  private readonly router = inject(Router);
  protected readonly theme = inject(Theme);

  /** A search result opens its object's page. */
  protected open(id: string): void {
    void this.router.navigate(['/objects', id]);
  }

  /** A language the reader picks: shown at once, and kept for this browser. */
  protected chooseLanguage(tag: string): void {
    void useLanguage(tag);
    this.tools.setLanguage(tag).catch(() => undefined);
  }

  /** "All results" opens the search page with the same text. */
  protected allResults(text: string): void {
    void this.router.navigate(['/search'], { queryParams: { q: text } });
  }
  private readonly tools = inject(ToolsApi);
  protected readonly badge = inject(ApprovalsBadge);
  protected readonly t = t;
  protected readonly kt = kt;
  protected readonly language = language;
  protected readonly languages = [...LANGUAGES];
  /** The top bar's user and the profile's address, both from GET /api/session (the profile address is absolute). */
  protected readonly user = signal<{ display_name: string; avatar_url: string | null }>({ display_name: '', avatar_url: null });
  protected readonly profileHref = signal('');

  protected readonly approver = signal(false);
  protected readonly wholeLog = signal(false);
  protected readonly writesRoot = signal(false);
  /** The footer's build line: the short sha and the build day, from GET /api/session ("" until it loads). */
  protected readonly footerBuild = signal('');

  constructor() {
    this.tools.session().then((s) => {
      this.user.set({ display_name: s.user.display_name || s.user.username, avatar_url: s.user.avatar_url });
      this.profileHref.set(s.profile_url);
      this.footerBuild.set([s.version, s.build_date].filter(Boolean).join(' · '));
      this.wholeLog.set(holdsWholeDirectory(s.roots));
      this.writesRoot.set(writesRootFolder(s.roots));
      void useLanguage(s.language);
    }, () => undefined);
    this.tools.approvals().then((a) => this.approver.set(a.approver), () => undefined);
    void this.badge.refresh();
  }
}
