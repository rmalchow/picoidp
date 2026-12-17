import { HttpErrorResponse } from '@angular/common/http';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { NavigationEnd, Router, RouterOutlet } from '@angular/router';
import { Footer, Icon, LANGUAGES, LangMenu, PRODUCT, Theme, TopBar, UserMenu, aroundLink, kt } from '@idp/shared';
import { filter } from 'rxjs';
import { AdminApi } from './admin-api';
import { LiveSearch } from './live-search';
import { Notices } from './notices';
import { Reentry } from './reentry';
import { T, t } from './i18n';
import { holdsWholeDirectory, writesRootFolder } from './rules';
import { Sidebar } from './sidebar';

/** The shell (design Decision 1): top bar (menu button, search, user menu), sidebar, the routed view. */
@Component({
  selector: 'idp-root',
  host: { '(document:click)': 'acted($event)' },
  imports: [Footer, Icon, LangMenu, LiveSearch, RouterOutlet, Sidebar, T, TopBar, UserMenu],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (ready() || reentry.failed()) {
    <kit-top-bar href="/admin/" [name]="product.name" [sub]="'admin.shell.administration' | t" [brand]="api.session()?.brand ?? null">
      <button leading type="button" class="kit-btn icon kit-top-menu" [attr.aria-label]="'admin.shell.sections' | t" aria-controls="sidebar" [attr.aria-expanded]="drawer()" (click)="drawer.set(!drawer())">
        <kit-icon name="menu" />
      </button>
      <idp-live-search role="search" />
      @if (languageCount > 1) { <idp-lang-menu end save="/api/session" /> }
      @if (api.session()?.user; as u) {
        <kit-user-menu end [user]="u" [profileHref]="theme.link(api.session()?.profile_url ?? '')" [profileLabel]="kitT('menu.profile')"
          [adminLabel]="kitT('menu.admin')" [accountLabel]="kitT('menu.account', { name: u.display_name })"
          [dark]="theme.mode() === 'dark'" [lightLabel]="kitT('menu.light')" [darkLabel]="kitT('menu.dark')"
          signOutAction="/admin/logout" [signOutLabel]="kitT('menu.sign_out')" (themeSwitch)="theme.toggle()" />
      }
    </kit-top-bar>
    @if (reentry.failed()) {
      <p class="reentry" role="alert">
        <kit-icon name="lock" />
        <span>{{ failed().before }}<a [href]="reentry.href">{{ 'admin.common.try_again' | t }}</a>{{ failed().after }}</span>
      </p>
    } @else if (reentry.needed()) {
      <p class="reentry" role="alert">
        <kit-icon name="lock" />
        <span>{{ needed().before }}<a [href]="reentry.href" target="_blank" rel="noopener">{{ 'admin.shell.reentry_link' | t }}</a>{{ needed().after }}</span>
      </p>
    }
    <div class="shell" [class.drawer-open]="drawer()">
      <idp-sidebar id="sidebar" class="side kit-sidenav" [audit]="fullAudit()" [settings]="settings()" (close)="drawer.set(false)" />
      <div class="scrim" (click)="drawer.set(false)"></div>
      <main>
        <div class="view"><router-outlet /></div>
        <kit-footer [name]="product.name" [version]="api.session()?.version ?? ''" [docsHref]="docsHref()" [docsLabel]="kitT('footer.docs')"
          [githubHref]="product.repo" githubLabel="GitHub" attributionsHref="/attributions" [attributionsLabel]="kitT('footer.attributions')" />
      </main>
    </div>
    }
  `,
  styles: `
    /* Sticky footer: the shell fills the viewport, the routed view takes the free height, the footer
       comes last, at the window's bottom on a short page and after the content on a long one. */
    :host { display: flex; flex-direction: column; min-height: 100dvh; }
    kit-top-bar { flex: none; }
    .reentry {
      display: flex; align-items: center; gap: var(--space-2); margin: 0; padding: var(--space-2) var(--space-4);
      color: var(--tone-warn); background: var(--tone-warn-bg); border-bottom: 1px solid var(--color-border);
    }
    .reentry > kit-icon { flex: none; }
    .shell { flex: 1; display: grid; grid-template-columns: var(--sidebar-width) minmax(0, 1fr); }
    .scrim { display: none; }
    main { display: flex; flex-direction: column; min-width: 0; width: 100%; max-width: var(--page-max); padding: var(--space-6) var(--space-6) var(--space-7); }
    .view { flex: 1 0 auto; min-width: 0; }
    @media (max-width: 48rem) {
      .shell { grid-template-columns: minmax(0, 1fr); }
      .side {
        position: fixed; z-index: 50; top: 0; bottom: 0; left: 0; width: min(18rem, 85vw);
        overflow: auto; transform: translateX(-100%); transition: transform 160ms ease-out; visibility: hidden;
      }
      .drawer-open .side { transform: none; visibility: visible; box-shadow: var(--shadow-pop); }
      .drawer-open .scrim { display: block; position: fixed; inset: 0; z-index: 45; background: rgb(0 0 0 / 0.3); }
      main { padding: var(--space-4) var(--space-4) var(--space-6); }
    }
  `,
})
export class App {
  protected readonly api = inject(AdminApi);
  protected readonly notices = inject(Notices);
  protected readonly reentry = inject(Reentry);
  /** The two re-entry messages, cut around their {link} (the link text is its own key). */
  protected readonly failed = computed(() => aroundLink(t('admin.shell.reentry_failed')));
  protected readonly needed = computed(() => aroundLink(t('admin.shell.reentry_needed')));
  /** Whether the shell may show: the session is known, or loading it failed for a reason other than a
   * 401 (on a 401 the browser goes to the entry; if the entry failed, the shell shows its message). */
  protected readonly ready = signal(false);
  protected readonly drawer = signal(false);
  protected readonly product = PRODUCT;
  protected readonly kitT = kt;
  protected readonly theme = inject(Theme); // applies the stored theme
  protected readonly languageCount = LANGUAGES.length;
  /** The whole directory's audit log: a root is the root folder with admin (admin-ui "Audit log in the app"). */
  protected readonly fullAudit = computed(() => holdsWholeDirectory(this.api.session()?.roots ?? []));
  /** The Settings page: a root is the root folder with write (admin-ui "Settings page"). */
  protected readonly settings = computed(() => writesRootFolder(this.api.session()?.roots ?? []));
  /** The admin app has a host of its own (the profile is elsewhere). */
  protected readonly ownHost = computed(() => {
    const p = this.api.session()?.profile_url;
    return !!p && new URL(p, location.href).origin !== location.origin;
  });

  /** The documentation lives on the base host only: from an admin host of its own, link it there. */
  protected readonly docsHref = computed(() => {
    const p = this.api.session()?.profile_url;
    return p && this.ownHost() ? new URL('/docs/', p).href : '/docs/';
  });

  constructor() {
    // A 401 goes to the admin entry through the interceptor, with nothing shown before it.
    this.api.loadSession().then(
      () => {
        this.ready.set(true);
        void this.api.loadPending();
      },
      (e: unknown) => this.ready.set(!(e instanceof HttpErrorResponse && e.status === 401)),
    );
    inject(Router)
      .events.pipe(filter((e) => e instanceof NavigationEnd))
      .subscribe(() => this.drawer.set(false));
  }

  /** The next action clears the notice: any button pressed outside the in-flow notice (the page head's .kit-ph-notice). */
  protected acted(e: Event): void {
    const t = e.target as HTMLElement | null;
    if (this.notices.message() && t?.closest('button') && !t.closest('.kit-ph-notice')) this.notices.clear();
  }
}
