import { ChangeDetectionStrategy, Component, computed, inject, input, output } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { NavigationEnd, Router, RouterLink } from '@angular/router';
import { Brand, Icon, type IconName } from '@idp/kit';
import { filter, map } from 'rxjs';
import { AdminApi, type Kind } from './admin-api';
import { type Key, T } from './i18n';
import { KIND_ICON, PLURAL } from './rules';

type Section = 'overview' | 'approvals' | 'users' | 'groups' | 'clients' | 'folders' | 'audit' | 'settings';

interface Item {
  id: Section;
  label: Key;
  icon: IconName;
  link: string;
  kind?: Kind;
}

const DIRECTORY: readonly Item[] = (['user', 'group', 'client', 'folder'] as const).map((kind) => ({
  id: PLURAL[kind] as Section, label: `admin.title.${kind}` as const, icon: KIND_ICON[kind], link: '/' + PLURAL[kind], kind,
}));

/** The section a URL belongs to: by its first segment, an object page by the object's kind. */
export function sectionOf(url: string, viewing: Kind | null): Section | null {
  const first = url.split(/[?#]/)[0].split('/').filter(Boolean)[0] ?? '';
  switch (first) {
    case '':
      return 'overview';
    case 'approvals':
    case 'users':
    case 'groups':
    case 'clients':
    case 'folders':
    case 'audit':
    case 'settings':
      return first;
    case 'objects':
      return viewing ? (PLURAL[viewing] as Section) : null;
    default:
      return null;
  }
}

/** The sidebar (design Decision 1): Overview, Pending approvals for an approver, the directory's sections, and the audit log and Settings when offered. */
@Component({
  selector: 'idp-sidebar',
  imports: [Brand, Icon, RouterLink, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="drawer-head">
      <span class="brand" role="img" [attr.aria-label]="api.session()?.brand?.wordmark || 'PicoIDP'"><idp-brand [brand]="api.session()?.brand ?? null" /></span>
      <button type="button" class="kit-btn icon" [attr.aria-label]="'admin.nav.close_sections' | t" [title]="'admin.common.close' | t" (click)="close.emit()"><idp-icon name="x" /></button>
    </div>
    <nav [attr.aria-label]="'admin.shell.sections' | t">
      <a routerLink="/" [class.is-current]="active() === 'overview'" [attr.aria-current]="active() === 'overview' ? 'page' : null">
        <idp-icon name="layout" /> {{ 'admin.nav.overview' | t }}
      </a>
      @if (api.pending()?.approver) {
        <a routerLink="/approvals" [class.is-current]="active() === 'approvals'" [attr.aria-current]="active() === 'approvals' ? 'page' : null">
          <idp-icon name="inbox" /> {{ 'admin.nav.approvals' | t }}
          @if (waiting(); as n) { <span class="count" [attr.aria-label]="'admin.nav.waiting' | t: { n: n }">{{ n }}</span> }
        </a>
      }
      <p class="label">{{ 'admin.common.directory' | t }}</p>
      @for (i of directory; track i.id) {
        <a [routerLink]="i.link" [class]="'k-' + i.kind" [class.is-current]="active() === i.id" [attr.aria-current]="active() === i.id ? 'page' : null">
          <idp-icon [name]="i.icon" /> {{ i.label | t }}
        </a>
      }
      @if (audit() || settings()) {
        <p class="label">{{ 'admin.shell.administration' | t }}</p>
      }
      @if (audit()) {
        <a routerLink="/audit" [class.is-current]="active() === 'audit'" [attr.aria-current]="active() === 'audit' ? 'page' : null">
          <idp-icon name="history" /> {{ 'admin.nav.audit' | t }}
        </a>
      }
      @if (settings()) {
        <a routerLink="/settings" [class.is-current]="active() === 'settings'" [attr.aria-current]="active() === 'settings' ? 'page' : null">
          <idp-icon name="cog" /> {{ 'admin.nav.settings' | t }}
        </a>
      }
    </nav>
  `,
  styles: `
    :host { display: block; padding: var(--space-4) var(--space-3); }
    .drawer-head { display: none; align-items: center; justify-content: space-between; padding: 0 0 var(--space-3) var(--space-3); margin-bottom: var(--space-2); border-bottom: 1px solid var(--color-border); }
    .brand { display: inline-flex; align-items: center; gap: var(--space-2); font-weight: 700; font-size: var(--font-size-l); letter-spacing: -0.02em; }
    @media (max-width: 48rem) { .drawer-head { display: flex; } }
    nav { display: flex; flex-direction: column; gap: 2px; }
    .label {
      margin: var(--space-5) var(--space-3) var(--space-2); font-size: var(--font-size-xs); font-weight: 600;
      letter-spacing: 0.08em; text-transform: uppercase; color: var(--color-text-muted);
    }
    a {
      display: flex; align-items: center; gap: var(--space-3); min-height: 2.25rem; padding: 0 var(--space-3);
      border-radius: var(--radius-m); color: var(--color-text); font-weight: 500; text-decoration: none;
    }
    a idp-icon { width: 1.125rem; height: 1.125rem; color: var(--k, var(--color-text-muted)); }
    a:hover { background: var(--color-surface-hover); color: var(--color-text); }
    a.is-current { background: var(--color-primary-subtle); color: var(--color-primary-text); }
    a.is-current idp-icon { color: var(--k, var(--color-primary)); }
    .count {
      margin-left: auto; min-width: 1.5rem; padding: 0 0.4rem; border-radius: var(--radius-pill); text-align: center;
      font-size: var(--font-size-xs); font-weight: 600; line-height: 1.5; color: var(--color-primary-text); background: var(--color-primary-subtle);
    }
    a.is-current .count { background: var(--color-surface-raised); }
  `,
})
export class Sidebar {
  protected readonly api = inject(AdminApi);
  /** Whether the whole directory's audit log is offered. */
  readonly audit = input(false);
  /** Whether the Settings page is offered (write on the root folder). */
  readonly settings = input(false);
  /** The drawer's close button (below 48rem). */
  readonly close = output<void>();
  protected readonly directory = DIRECTORY;
  private readonly url = toSignal(
    inject(Router).events.pipe(
      filter((e) => e instanceof NavigationEnd),
      map((e) => e.urlAfterRedirects),
    ),
    { initialValue: inject(Router).url },
  );
  protected readonly active = computed(() => sectionOf(this.url(), this.api.viewing()));
  /** The number of sign-ups and group requests waiting for the caller. */
  protected readonly waiting = computed(() => {
    const p = this.api.pending();
    return p ? p.signups + p.requests : 0;
  });
}
