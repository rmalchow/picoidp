import { ChangeDetectionStrategy, Component, computed, inject, input, output } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { NavigationEnd, Router, RouterLink } from '@angular/router';
import { Icon, type IconName } from '@idp/kit';
import { filter, map } from 'rxjs';
import { AdminApi, type Kind } from './admin-api';

type Section = 'overview' | 'users' | 'groups' | 'clients' | 'folders' | 'audit' | 'settings';

interface Item {
  id: Section;
  label: string;
  icon: IconName;
  link: string;
  kind?: Kind;
}

const DIRECTORY: readonly Item[] = [
  { id: 'users', label: 'Users', icon: 'user', link: '/users', kind: 'user' },
  { id: 'groups', label: 'Groups', icon: 'users', link: '/groups', kind: 'group' },
  { id: 'clients', label: 'Clients', icon: 'app', link: '/clients', kind: 'client' },
  { id: 'folders', label: 'Folders', icon: 'folder', link: '/folders', kind: 'folder' },
];

const BY_KIND: Record<Kind, Section> = { user: 'users', group: 'groups', client: 'clients', folder: 'folders' };

/** The section a URL belongs to: by its first segment, an object page by the object's kind. */
export function sectionOf(url: string, viewing: Kind | null): Section | null {
  const first = url.split(/[?#]/)[0].split('/').filter(Boolean)[0] ?? '';
  switch (first) {
    case '':
      return 'overview';
    case 'users':
    case 'groups':
    case 'clients':
    case 'folders':
    case 'audit':
    case 'settings':
      return first;
    case 'objects':
      return viewing ? BY_KIND[viewing] : null;
    default:
      return null;
  }
}

/** The sidebar (design Decision 1): Overview, the directory's sections, and the audit log and Settings when offered. */
@Component({
  selector: 'idp-sidebar',
  imports: [Icon, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="drawer-head">
      <span class="brand" role="img" aria-label="PicoIDP"><svg class="brand-mark" viewBox="12 9.422 23.136 23.136" fill="currentColor" aria-hidden="true" focusable="false"><path fill-rule="evenodd" d="M15 9.422H32.136A3 3 0 0 1 35.136 12.422V29.557A3 3 0 0 1 32.136 32.557H15A3 3 0 0 1 12 29.557V12.422A3 3 0 0 1 15 9.422ZM20.168 13.574H26.968A1.4 1.4 0 0 1 28.368 14.974V14.974A1.4 1.4 0 0 1 26.968 16.374H20.168A1.4 1.4 0 0 1 18.768 14.974V14.974A1.4 1.4 0 0 1 20.168 13.574Z"/></svg></span>
      <button type="button" class="icon-btn" aria-label="Close sections" title="Close" (click)="close.emit()"><idp-icon name="x" /></button>
    </div>
    <nav aria-label="Sections">
      <a routerLink="/" [class.on]="active() === 'overview'" [attr.aria-current]="active() === 'overview' ? 'page' : null">
        <idp-icon name="layout" /> Overview
      </a>
      <p class="label">Directory</p>
      @for (i of directory; track i.id) {
        <a [routerLink]="i.link" [class]="'k-' + i.kind" [class.on]="active() === i.id" [attr.aria-current]="active() === i.id ? 'page' : null">
          <idp-icon [name]="i.icon" /> {{ i.label }}
        </a>
      }
      @if (audit() || settings()) {
        <p class="label">Administration</p>
      }
      @if (audit()) {
        <a routerLink="/audit" [class.on]="active() === 'audit'" [attr.aria-current]="active() === 'audit' ? 'page' : null">
          <idp-icon name="history" /> Audit log
        </a>
      }
      @if (settings()) {
        <a routerLink="/settings" [class.on]="active() === 'settings'" [attr.aria-current]="active() === 'settings' ? 'page' : null">
          <idp-icon name="cog" /> Settings
        </a>
      }
    </nav>
  `,
  styles: `
    :host { display: block; padding: var(--space-4) var(--space-3); }
    .drawer-head { display: none; align-items: center; justify-content: space-between; padding: 0 0 var(--space-3) var(--space-3); margin-bottom: var(--space-2); border-bottom: 1px solid var(--color-border); }
    .brand { display: inline-flex; align-items: center; gap: var(--space-2); font-weight: 700; font-size: var(--font-size-l); letter-spacing: -0.02em; }
    /* The built-in logo (docs/brand/builtin-logo.svg, verbatim: check.sh), as in the kit's top bar. */
    .brand-mark { display: block; height: 1.5rem; width: auto; aspect-ratio: 1; flex: none; color: var(--color-primary); }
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
    a.on { background: var(--color-primary-subtle); color: var(--color-primary-text); }
    a.on idp-icon { color: var(--k, var(--color-primary)); }
  `,
})
export class Sidebar {
  private readonly api = inject(AdminApi);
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
}
