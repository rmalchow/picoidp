import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { NavigationEnd, Router, RouterOutlet } from '@angular/router';
import { Icon, Theme, TopBar } from '@idp/kit';
import { filter } from 'rxjs';
import { AdminApi } from './admin-api';
import { LiveSearch } from './live-search';
import { Notices } from './notices';
import { can } from './rules';
import { Sidebar } from './sidebar';

/** The shell (design Decision 1): top bar (menu button, search, user menu), sidebar, the routed view. */
@Component({
  selector: 'idp-root',
  imports: [Icon, LiveSearch, RouterOutlet, Sidebar, TopBar],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <idp-top-bar href="/admin/" sub="Administration" [user]="api.session()?.user ?? null" [profileHref]="api.session()?.profile_url ?? ''">
      <button leading type="button" class="icon-btn menu-btn" aria-label="Sections" aria-controls="sidebar" [attr.aria-expanded]="drawer()" (click)="drawer.set(!drawer())">
        <idp-icon name="menu" />
      </button>
      <idp-live-search role="search" />
    </idp-top-bar>
    <div class="shell" [class.drawer-open]="drawer()">
      <idp-sidebar id="sidebar" class="side" [audit]="fullAudit()" />
      <div class="scrim" (click)="drawer.set(false)"></div>
      <main>
        @if (notices.message(); as n) {
          <div class="notice" role="status">
            <idp-icon name="check" />
            <span>{{ n }}</span>
            <button type="button" class="icon-btn" aria-label="Dismiss" title="Dismiss" (click)="notices.clear()"><idp-icon name="x" /></button>
          </div>
        }
        <router-outlet />
      </main>
    </div>
  `,
  styles: `
    :host { display: block; }
    .menu-btn { display: none; margin-left: calc(-1 * var(--space-2)); }
    .shell { display: grid; grid-template-columns: var(--sidebar-width) minmax(0, 1fr); min-height: calc(100vh - var(--topbar-height)); }
    .side { background: var(--color-surface-sunken); border-right: 1px solid var(--color-border); }
    .scrim { display: none; }
    main { min-width: 0; width: 100%; max-width: var(--page-max); padding: var(--space-6) var(--space-6) var(--space-7); }
    .notice {
      display: flex; align-items: center; gap: var(--space-3); margin-bottom: var(--space-5);
      padding: var(--space-2) var(--space-2) var(--space-2) var(--space-4); border-radius: var(--radius-l);
      color: var(--tone-ok); background: var(--tone-ok-bg); font-weight: 500;
    }
    .notice span { flex: 1; }
    .notice .icon-btn { color: inherit; }
    @media (max-width: 48rem) {
      .menu-btn { display: inline-flex; }
      .shell { grid-template-columns: minmax(0, 1fr); }
      .side {
        position: fixed; z-index: 50; top: var(--topbar-height); bottom: 0; left: 0; width: min(18rem, 85vw);
        overflow: auto; transform: translateX(-100%); transition: transform 160ms ease-out; visibility: hidden;
      }
      .drawer-open .side { transform: none; visibility: visible; box-shadow: var(--shadow-pop); }
      .drawer-open .scrim { display: block; position: fixed; inset: var(--topbar-height) 0 0 0; z-index: 45; background: rgb(0 0 0 / 0.3); }
      main { padding: var(--space-4) var(--space-4) var(--space-6); }
    }
  `,
})
export class App {
  protected readonly api = inject(AdminApi);
  protected readonly notices = inject(Notices);
  protected readonly drawer = signal(false);
  /** The whole directory's audit log: a root is the root folder with admin (admin-ui "Audit log in the app"). */
  protected readonly fullAudit = computed(() =>
    (this.api.session()?.roots ?? []).some((r) => r.kind === 'folder' && r.folder_id === null && can(r, 'admin')),
  );

  constructor() {
    inject(Theme); // applies the stored theme
    this.api.loadSession().catch(() => undefined); // a 401 goes to /login through the interceptor
    inject(Router)
      .events.pipe(filter((e) => e instanceof NavigationEnd))
      .subscribe(() => this.drawer.set(false));
  }
}
