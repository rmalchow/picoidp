import { PageHead } from './page-head';
import { ChangeDetectionStrategy, Component, computed, effect, inject, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { APP_FILTER_ABOVE, AppFilter, AppLogo, Icon, filterApps, type IconName } from '@idp/kit';
import { AdminApi, type Application, type Kind } from './admin-api';
import { AuditList } from './audit-list';
import { Chip } from './chip';
import { StatsCard } from './stats-card';
import { administers, holdsWholeDirectory, scopeSentence } from './rules';

interface Tile {
  kind: Kind;
  label: string;
  icon: IconName;
  link: string;
  params: Record<string, string>;
}

const TILES: readonly Tile[] = [
  { kind: 'user', label: 'Users', icon: 'user', link: '/users', params: {} },
  { kind: 'group', label: 'Groups', icon: 'users', link: '/groups', params: {} },
  { kind: 'client', label: 'Clients', icon: 'app', link: '/clients', params: {} },
  { kind: 'folder', label: 'Folders', icon: 'folder', link: '/folders', params: {} },
];

/**
 * The landing page (design Decision 7): the caller's scope, counts, for full administrators the
 * sign-in card and the latest events, and for every caller their own applications (app-navigation
 * design Decision 4).
 */
@Component({
  selector: 'idp-overview',
  imports: [AppFilter, AppLogo, AuditList, Chip, Icon, PageHead, RouterLink, StatsCard],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <idp-page-head>
      <div class="page-title"><span class="big-ico plain" aria-hidden="true"><idp-icon name="layout" /></span><h1>Overview</h1></div>
      @if (api.session(); as s) {
        <p class="page-sub">
          Signed in as <strong>{{ s.user.username }}</strong>
          @if (s.roots.length === 0) { — there is nothing this account may administer. }
          @else if (full()) { — you administer the whole directory. }
          @else if (!admin()) { — you may look at {{ seesAll() ? 'the whole directory' : 'part of the directory' }}, without changing anything. }
          @else { — you administer part of the directory. }
        </p>
      }
    </idp-page-head>
    @if (api.session(); as s) {
      @if (s.roots.length === 0) {
        <div class="card empty">
          <span class="big-ico k-folder"><idp-icon name="lock" /></span>
          <p>There is nothing this account may administer. Ask an administrator for access to a folder, group or user.</p>
          <a class="button" [href]="s.profile_url"><idp-icon name="user" /> My profile</a>
        </div>
      } @else {
        <div class="kit-stack">
          <section class="card flush">
            <div class="kit-section-head"><h2>Your scope</h2></div>
            <ul class="rows scope">
              @for (r of s.roots; track r.id) {
                <li class="row">
                  <idp-chip [obj]="r" />
                  <div class="what">
                    <div class="perms">
                      @for (p of r.permissions; track p) { <span class="perm-pill">{{ p }}</span> }
                    </div>
                    <p>{{ sentence(r) }}</p>
                  </div>
                </li>
              }
            </ul>
          </section>
          <div class="tiles">
            @for (t of tiles; track t.kind) {
              <a class="tile" [class]="'tile k-' + t.kind" [routerLink]="t.link" [queryParams]="t.params">
                <span class="big-ico"><idp-icon [name]="t.icon" /></span>
                <span class="n">{{ counts()[t.kind] ?? '–' }}</span>
                <span class="l">{{ counts()[t.kind] === 1 ? t.label.slice(0, -1) : t.label }}</span>
              </a>
            }
          </div>
          @if (full()) {
            <idp-stats-card />
            <section class="card flush">
              <div class="kit-section-head">
                <h2>Recent activity</h2>
                <a routerLink="/audit" class="button ghost">Open audit log <idp-icon name="arrow-right" /></a>
              </div>
              <idp-audit-list [limit]="8" [paged]="false" />
            </section>
          }
        </div>
      }
    }
    @if (apps().length) {
      <section class="card flush apps-card">
        <div class="kit-section-head">
          <h2>My applications</h2>
          @if (apps().length > filterAbove) { <idp-app-filter [(query)]="query" /> }
        </div>
        <div class="apps">
          @for (a of shown(); track a.client_id) {
            <a class="tile app" [href]="a.launch_url" target="_blank" rel="noopener noreferrer">
              <idp-app-logo [src]="a.logo_url ?? null" />
              <span class="an">{{ a.name }}</span>
              <span class="l">{{ host(a.launch_url) }}</span>
            </a>
          } @empty {
            <p class="no-match" role="status">No applications match</p>
          }
        </div>
      </section>
    }
  `,
  styles: `
    .scope .row { display: grid; grid-template-columns: minmax(14rem, 22rem) 1fr; align-items: start; gap: var(--space-5); }
    .what { min-width: 0; p { margin: var(--space-2) 0 0; color: var(--color-text-muted); font-size: var(--font-size-s); max-width: 40rem; } }
    .perms { display: flex; flex-wrap: wrap; gap: var(--space-1); }
    .tiles { display: grid; grid-template-columns: repeat(auto-fit, minmax(12rem, 1fr)); gap: var(--space-5); }
    .tile {
      display: grid; grid-template-columns: auto 1fr; grid-template-rows: auto auto; column-gap: var(--space-3); align-items: center;
      padding: var(--space-4) var(--space-5); border-radius: var(--radius-xl); text-decoration: none; color: var(--color-text);
      background: var(--color-surface-raised); border: 1px solid var(--card-border); box-shadow: var(--shadow-card);
      transition: transform var(--transition-fast), box-shadow var(--transition-fast);
    }
    .tile:hover { color: var(--color-text); transform: translateY(-1px); box-shadow: var(--shadow-pop); }
    .tile .big-ico { grid-row: 1 / 3; }
    .n { font-size: var(--font-size-2xl); font-weight: 600; line-height: 1.1; }
    .l { color: var(--color-text-muted); font-size: var(--font-size-s); }
    .apps-card { margin-top: var(--section-gap); }
    .apps { display: grid; grid-template-columns: repeat(auto-fill, minmax(14rem, 1fr)); gap: var(--space-4); padding: var(--space-4) var(--space-5) var(--space-5); }
    .app idp-app-logo { grid-row: 1 / 3; }
    .apps > .no-match { grid-column: 1 / -1; display: flex; align-items: center; margin: 0; min-height: calc(var(--app-logo-size, 2.5rem) + 2 * var(--space-4) + 2px); color: var(--color-text-muted); }
    .an { font-weight: 600; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
    .app .l { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
    @media (max-width: 48rem) {
      .scope .row { grid-template-columns: minmax(0, 1fr); gap: var(--space-2); }
      .tiles { grid-template-columns: 1fr 1fr; gap: var(--space-3); }
    }
  `,
})
export class Overview {
  protected readonly api = inject(AdminApi);
  protected readonly tiles = TILES;
  protected readonly counts = signal<Partial<Record<Kind, number>>>({});
  protected readonly full = computed(() => holdsWholeDirectory(this.api.session()?.roots ?? []));
  /** Read only (an auditor): the wording says "look at", not "administer" (by the permissions held). */
  protected readonly admin = computed(() => administers(this.api.session()?.roots ?? []));
  protected readonly seesAll = computed(() => (this.api.session()?.roots ?? []).some((r) => r.kind === 'folder' && r.folder_id === null));
  protected readonly sentence = scopeSentence;
  /** The caller's applications; empty when there are none or they cannot be read (the section is left out). */
  protected readonly apps = signal<Application[]>([]);
  protected readonly filterAbove = APP_FILTER_ABOVE;
  protected readonly query = signal('');
  protected readonly shown = computed(() => filterApps(this.apps(), this.query()));

  constructor() {
    this.api.applications().then((list) => this.apps.set(list), () => undefined);
    effect(() => {
      if (!this.api.session()?.roots.length) return;
      const roots = this.api.session()?.roots ?? [];
      untracked(() => {
        // Each count is its list's default query: active users only; folders without those above the
        // caller's roots, which read-upwards shows on the way down but which the caller does not administer.
        const above = new Set(roots.flatMap((r) => (r.path ?? []).map((p) => p.id)));
        for (const r of roots) above.delete(r.id);
        for (const t of TILES) {
          this.api.search('', { kind: t.kind, limit: 0 }).then(
            (p) => this.counts.update((c) => ({ ...c, [t.kind]: Math.max(0, (p.total ?? 0) - (t.kind === 'folder' ? above.size : 0)) })),
            () => undefined,
          );
        }
      });
    });
  }

  protected host(u: string): string {
    try {
      return new URL(u).host;
    } catch {
      return u;
    }
  }
}
