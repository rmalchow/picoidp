import { ChangeDetectionStrategy, Component, computed, effect, inject, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Icon, type IconName } from '@idp/kit';
import { AdminApi, type Kind } from './admin-api';
import { AuditList } from './audit-list';
import { Chip } from './chip';
import { can, scopeSentence } from './rules';

interface Tile {
  kind: Kind;
  label: string;
  icon: IconName;
  link: string;
  params: Record<string, string>;
}

const TILES: readonly Tile[] = [
  { kind: 'user', label: 'Users', icon: 'user', link: '/users', params: { inactive: '1' } },
  { kind: 'group', label: 'Groups', icon: 'users', link: '/groups', params: {} },
  { kind: 'client', label: 'Clients', icon: 'app', link: '/clients', params: {} },
  { kind: 'folder', label: 'Folders', icon: 'folder', link: '/folders', params: {} },
];

/** The landing page (design Decision 7): the caller's scope, counts, and for full administrators the latest events. */
@Component({
  selector: 'idp-overview',
  imports: [AuditList, Chip, Icon, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (api.session(); as s) {
      <div class="page-head">
        <div class="page-title"><h1>Overview</h1></div>
        <p class="page-sub">
          Signed in as <strong>{{ s.user.username }}</strong>
          @if (s.roots.length === 0) { — there is nothing this account may administer. }
          @else if (full()) { — you administer the whole directory. }
          @else { — you administer part of the directory. }
        </p>
      </div>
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
                      @for (p of r.permissions; track p) { <span class="pill info">{{ p }}</span> }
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
                <span class="l">{{ t.label }}</span>
              </a>
            }
          </div>
          @if (full()) {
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
  `,
  styles: `
    .scope .row { align-items: flex-start; gap: var(--space-5); }
    .scope idp-chip { flex: 0 1 16rem; }
    .what { flex: 1; min-width: 0; p { margin: var(--space-2) 0 0; color: var(--color-text-muted); font-size: var(--font-size-s); max-width: 40rem; } }
    .perms { display: flex; flex-wrap: wrap; gap: var(--space-1); }
    .tiles { display: grid; grid-template-columns: repeat(auto-fill, minmax(11rem, 1fr)); gap: var(--space-4); }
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
    @media (max-width: 48rem) {
      .scope .row { flex-direction: column; gap: var(--space-2); }
      .scope idp-chip { flex: none; }
      .tiles { grid-template-columns: 1fr 1fr; gap: var(--space-3); }
    }
  `,
})
export class Overview {
  protected readonly api = inject(AdminApi);
  protected readonly tiles = TILES;
  protected readonly counts = signal<Partial<Record<Kind, number>>>({});
  protected readonly full = computed(() =>
    (this.api.session()?.roots ?? []).some((r) => r.kind === 'folder' && r.folder_id === null && can(r, 'admin')),
  );
  protected readonly sentence = scopeSentence;

  constructor() {
    effect(() => {
      if (!this.api.session()?.roots.length) return;
      untracked(() => {
        for (const t of TILES) {
          this.api.search('', { kind: t.kind, inactive: t.kind === 'user', limit: 0 }).then(
            (p) => this.counts.update((c) => ({ ...c, [t.kind]: p.total ?? 0 })),
            () => undefined,
          );
        }
      });
    });
  }
}
