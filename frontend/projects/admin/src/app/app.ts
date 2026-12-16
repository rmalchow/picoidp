import { HttpErrorResponse } from '@angular/common/http';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { NavigationEnd, Router, RouterOutlet } from '@angular/router';
import { Footer, Icon, Theme, TopBar, aroundLink } from '@idp/kit';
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
  imports: [Footer, Icon, LiveSearch, RouterOutlet, Sidebar, T, TopBar],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (ready() || reentry.failed()) {
    <idp-top-bar href="/admin/" [sub]="'admin.shell.administration' | t" [brand]="api.session()?.brand ?? null" [user]="api.session()?.user ?? null" [profileHref]="api.session()?.profile_url ?? ''" signOutAction="/admin/logout" languageSave="/api/session">
      <button leading type="button" class="kit-btn icon menu-btn" [attr.aria-label]="'admin.shell.sections' | t" aria-controls="sidebar" [attr.aria-expanded]="drawer()" (click)="drawer.set(!drawer())">
        <idp-icon name="menu" />
      </button>
      <idp-live-search role="search" />
    </idp-top-bar>
    @if (reentry.failed()) {
      <p class="reentry" role="alert">
        <idp-icon name="lock" />
        <span>{{ failed().before }}<a [href]="reentry.href">{{ 'admin.common.try_again' | t }}</a>{{ failed().after }}</span>
      </p>
    } @else if (reentry.needed()) {
      <p class="reentry" role="alert">
        <idp-icon name="lock" />
        <span>{{ needed().before }}<a [href]="reentry.href" target="_blank" rel="noopener">{{ 'admin.shell.reentry_link' | t }}</a>{{ needed().after }}</span>
      </p>
    }
    <div class="shell" [class.drawer-open]="drawer()">
      <idp-sidebar id="sidebar" class="side" [audit]="fullAudit()" [settings]="settings()" (close)="drawer.set(false)" />
      <div class="scrim" (click)="drawer.set(false)"></div>
      <main>
        <div class="view"><router-outlet /></div>
        <idp-footer [docsHref]="docsHref()" [version]="api.session()?.version ?? ''" />
      </main>
    </div>
    <div class="toast-region" role="status" aria-live="polite">
      @if (notices.message(); as n) {
        <div class="toast">
          <idp-icon name="check" />
          <span>{{ n }}</span>
          <button type="button" class="kit-btn icon" [attr.aria-label]="'admin.common.dismiss' | t" [title]="'admin.common.dismiss' | t" (click)="notices.clear()"><idp-icon name="x" /></button>
        </div>
      }
    </div>
    }
  `,
  styles: `
    /* Sticky footer: the shell fills the viewport, the routed view takes the free height, the footer
       comes last, at the window's bottom on a short page and after the content on a long one. */
    :host { display: flex; flex-direction: column; min-height: 100dvh; }
    idp-top-bar { flex: none; }
    .reentry {
      display: flex; align-items: center; gap: var(--space-2); margin: 0; padding: var(--space-2) var(--space-4);
      color: var(--tone-warn); background: var(--tone-warn-bg); border-bottom: 1px solid var(--color-border);
    }
    .reentry > idp-icon { flex: none; }
    .menu-btn { display: none; margin-left: calc(-1 * var(--space-2)); }
    .shell { flex: 1; display: grid; grid-template-columns: var(--sidebar-width) minmax(0, 1fr); }
    .side { background: var(--color-surface-sunken); border-right: 1px solid var(--color-border); }
    .scrim { display: none; }
    main { display: flex; flex-direction: column; min-width: 0; width: 100%; max-width: var(--page-max); padding: var(--space-6) var(--space-6) var(--space-7); }
    .view { flex: 1 0 auto; min-width: 0; }
    .toast-region { position: fixed; inset-block-end: var(--space-5); inset-inline-end: var(--space-5); z-index: 60; max-inline-size: min(28rem, calc(100vw - 2 * var(--space-4))); }
    .toast {
      display: flex; align-items: center; gap: var(--space-3);
      padding: var(--space-2) var(--space-2) var(--space-2) var(--space-4); border-radius: var(--radius-l);
      color: var(--color-text); background: var(--color-surface-raised); border: 1px solid var(--color-border);
      box-shadow: var(--shadow-pop); font-weight: 500; animation: toast-in 160ms ease-out;
    }
    .toast > idp-icon { color: var(--tone-ok); flex: none; }
    .toast span { flex: 1; }
    @keyframes toast-in { from { opacity: 0; transform: translateY(0.5rem); } }
    @media (max-width: 48rem) {
      .menu-btn { display: inline-flex; }
      .shell { grid-template-columns: minmax(0, 1fr); }
      .side {
        position: fixed; z-index: 50; top: 0; bottom: 0; left: 0; width: min(18rem, 85vw);
        overflow: auto; transform: translateX(-100%); transition: transform 160ms ease-out; visibility: hidden;
      }
      .drawer-open .side { transform: none; visibility: visible; box-shadow: var(--shadow-pop); }
      .drawer-open .scrim { display: block; position: fixed; inset: 0; z-index: 45; background: rgb(0 0 0 / 0.3); }
      main { padding: var(--space-4) var(--space-4) var(--space-6); }
      .toast-region { inset-inline: var(--space-3); inset-block-end: var(--space-3); max-inline-size: none; }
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
    inject(Theme); // applies the stored theme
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

  /** The next action clears the notice: any button pressed outside the toast. */
  protected acted(e: Event): void {
    const t = e.target as HTMLElement | null;
    if (this.notices.message() && t?.closest('button') && !t.closest('.toast')) this.notices.clear();
  }
}
