import { PageHead } from './page-head';
import { ChangeDetectionStrategy, Component, computed, effect, inject, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { type Application, AppTiles, Icon, type IconName } from '@idp/kit';
import { AdminApi, type Kind } from './admin-api';
import { AuditList } from './audit-list';
import { Chip } from './chip';
import { StatsCard } from './stats-card';
import { type Key, T } from './i18n';
import { administers, holdsWholeDirectory, rootFolder, scopeSentence } from './rules';

interface Tile {
  kind: Kind;
  one: Key;
  many: Key;
  icon: IconName;
  link: string;
  params: Record<string, string>;
}

const TILES: readonly Tile[] = [
  { kind: 'user', one: 'admin.kind.user', many: 'admin.title.user', icon: 'user', link: '/users', params: {} },
  { kind: 'group', one: 'admin.kind.group', many: 'admin.title.group', icon: 'users', link: '/groups', params: {} },
  { kind: 'client', one: 'admin.kind.client', many: 'admin.title.client', icon: 'app', link: '/clients', params: {} },
  { kind: 'folder', one: 'admin.kind.folder', many: 'admin.title.folder', icon: 'folder', link: '/folders', params: {} },
];

/**
 * The landing page (design Decision 7): what waits for the caller's approval, the caller's scope, counts, for full administrators the
 * sign-in card and the latest events, and for every caller their own applications (app-navigation
 * design Decision 4), as the profile's My apps shows them (kit AppTiles).
 */
@Component({
  selector: 'idp-overview',
  imports: [AppTiles, AuditList, Chip, Icon, PageHead, RouterLink, StatsCard, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <idp-page-head>
      <div class="page-title"><span class="idp-big-ico plain" aria-hidden="true"><idp-icon name="layout" /></span><h1>{{ 'admin.nav.overview' | t }}</h1></div>
      @if (api.session(); as s) {
        <p class="page-sub">
          {{ 'admin.overview.signed_in_as' | t }} <strong>{{ s.user.username }}</strong>
          @if (s.roots.length === 0) { {{ 'admin.overview.sub_nothing' | t }} }
          @else if (full()) { {{ 'admin.overview.sub_full' | t }} }
          @else if (!admin()) { {{ (seesAll() ? 'admin.overview.sub_look_whole' : 'admin.overview.sub_look_part') | t }} }
          @else { {{ 'admin.overview.sub_part' | t }} }
        </p>
      }
    </idp-page-head>
    @if (api.session(); as s) {
      @if (s.roots.length === 0) {
        <div class="kit-card kit-empty">
          <span class="idp-big-ico idp-k-folder"><idp-icon name="lock" /></span>
          <p>{{ 'admin.overview.nothing' | t }}</p>
          <a class="kit-btn" [href]="s.profile_url"><idp-icon name="user" /> {{ 'admin.overview.my_profile' | t }}</a>
        </div>
      } @else {
        <div class="kit-stack">
          @if (waiting(); as n) {
            <section class="kit-card pending">
              <span class="idp-big-ico plain" aria-hidden="true"><idp-icon name="inbox" /></span>
              <h2>{{ 'admin.overview.pending' | t: { n: n } }}</h2>
              <a routerLink="/approvals" class="kit-btn">{{ 'admin.overview.review' | t }} <idp-icon name="arrow-right" /></a>
            </section>
          }
          <section class="kit-card flush">
            <div class="kit-card-head"><h2>{{ 'admin.overview.scope' | t }}</h2></div>
            <ul class="kit-rows scope">
              @for (r of s.roots; track r.id) {
                <li class="kit-row">
                  <idp-chip [obj]="r" />
                  <div class="what">
                    <div class="perms">
                      @for (p of r.permissions; track p) { <span class="kit-pill info">{{ p }}</span> }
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
                <span class="idp-big-ico"><idp-icon [name]="t.icon" /></span>
                <span class="n">{{ counts()[t.kind] ?? '–' }}</span>
                <span class="l">{{ (counts()[t.kind] === 1 ? t.one : t.many) | t }}</span>
              </a>
            }
          </div>
          @if (full()) {
            <idp-stats-card />
            <section class="kit-card flush">
              <div class="kit-card-head">
                <h2>{{ 'admin.overview.recent' | t }}</h2>
                <a routerLink="/audit" class="kit-btn ghost">{{ 'admin.overview.open_audit' | t }} <idp-icon name="arrow-right" /></a>
              </div>
              <idp-audit-list [limit]="8" [paged]="false" />
            </section>
          }
        </div>
      }
    }
    @if (apps().length) {
      <idp-app-tiles class="apps-card" [heading]="'admin.overview.apps' | t" [apps]="apps()" />
    }
  `,
  styles: `
    .pending { display: flex; align-items: center; gap: var(--space-3); h2 { flex: 1; margin: 0; } }
    .scope .kit-row { display: grid; grid-template-columns: minmax(14rem, 22rem) 1fr; align-items: start; gap: var(--space-5); }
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
    .tile .idp-big-ico { grid-row: 1 / 3; }
    .n { font-size: var(--font-size-2xl); font-weight: 600; line-height: 1.1; }
    .l { color: var(--color-text-muted); font-size: var(--font-size-s); }
    .apps-card { margin-top: var(--section-gap); }
    @media (max-width: 48rem) {
      .scope .kit-row { grid-template-columns: minmax(0, 1fr); gap: var(--space-2); }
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
  protected readonly seesAll = computed(() => !!rootFolder(this.api.session()?.roots ?? []));
  protected readonly sentence = scopeSentence;
  /** The number of sign-ups and group requests waiting for the caller; 0 hides the card. */
  protected readonly waiting = computed(() => {
    const p = this.api.pending();
    return p ? p.signups + p.requests : 0;
  });
  /** The caller's applications; empty when there are none or they cannot be read (the section is left out). */
  protected readonly apps = signal<Application[]>([]);

  constructor() {
    void this.api.loadPending();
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
          this.api.search('', { kinds: [t.kind], limit: 0 }).then(
            (p) => this.counts.update((c) => ({ ...c, [t.kind]: Math.max(0, (p.total ?? 0) - (t.kind === 'folder' ? above.size : 0)) })),
            () => undefined,
          );
        }
      });
    });
  }
}
