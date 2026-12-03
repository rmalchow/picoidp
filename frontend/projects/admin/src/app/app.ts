import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { NavigationEnd, Router, RouterLink, RouterOutlet } from '@angular/router';
import { Icon, Theme, TopBar } from '@idp/kit';
import { filter } from 'rxjs';
import { AdminApi } from './admin-api';
import { can } from './rules';
import { Tree } from './tree';
import { TreeStore } from './tree-store';

/** The shell: top bar (search, Audit log, My profile, user), the tree and the routed view (design Decision 4). */
@Component({
  selector: 'idp-root',
  imports: [Icon, RouterLink, RouterOutlet, TopBar, Tree],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <idp-top-bar href="/admin/" sub="Administration" [user]="api.session()?.user ?? null">
      <form class="search" role="search" (submit)="search($event, q.value)">
        <label for="top-search" class="visually-hidden">Search</label>
        <input #q id="top-search" type="search" placeholder="Search" autocomplete="off" />
      </form>
      @if (fullAudit()) {
        <a class="link" routerLink="/audit"><idp-icon name="history" /> Audit log</a>
      }
      @if (api.session(); as s) {
        <a class="link" [href]="s.profile_url"><idp-icon name="user" /> My profile</a>
      }
    </idp-top-bar>
    <div class="panes" [class.tree-open]="treeOpen()">
      <button type="button" class="tree-toggle" [attr.aria-expanded]="treeOpen()" (click)="treeOpen.set(!treeOpen())">
        <idp-icon name="folder" /> Directory
      </button>
      <nav class="tree" aria-label="Directory">
        <idp-tree class="top" [nodes]="store.roots()" />
      </nav>
      <main>
        <router-outlet />
      </main>
    </div>
  `,
  styles: `
    :host { display: block; }
    .search { flex: 0 1 16rem; min-width: 6rem; }
    .search input { height: 2rem; }
    .link { display: inline-flex; align-items: center; gap: var(--space-1); text-decoration: none; white-space: nowrap; }
    .panes { display: grid; grid-template-columns: minmax(14rem, 18rem) 1fr; min-height: calc(100vh - var(--topbar-height)); }
    .tree { padding: var(--space-3); border-right: 1px solid var(--color-border); background: var(--color-surface); overflow: auto; }
    .tree-toggle { display: none; }
    main { min-width: 0; padding: var(--space-5) var(--space-4); max-width: 64rem; }
    @media (max-width: 48rem) {
      .panes { grid-template-columns: 1fr; }
      .tree-toggle { display: inline-flex; margin: var(--space-2) var(--space-4) 0; justify-self: start; }
      .tree { display: none; border-right: 0; border-bottom: 1px solid var(--color-border); }
      .tree-open .tree { display: block; }
    }
    @media (max-width: 40rem) { .link { display: none; } }
  `,
})
export class App {
  protected readonly api = inject(AdminApi);
  protected readonly store = inject(TreeStore);
  private readonly router = inject(Router);
  protected readonly treeOpen = signal(false);
  /** The whole directory's audit log: a root is the root folder with admin (design Decision 6). */
  protected readonly fullAudit = computed(() =>
    (this.api.session()?.roots ?? []).some((r) => r.kind === 'folder' && r.folder_id === null && can(r, 'admin')),
  );

  constructor() {
    inject(Theme); // applies the stored theme
    this.api.loadSession().catch(() => undefined); // a 401 goes to /login through the interceptor
    this.router.events.pipe(filter((e) => e instanceof NavigationEnd)).subscribe(() => this.treeOpen.set(false));
  }

  protected search(e: Event, q: string): void {
    e.preventDefault();
    void this.router.navigate(['/search'], { queryParams: { q } });
  }
}
