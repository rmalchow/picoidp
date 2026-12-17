import { ChangeDetectionStrategy, Component, computed, inject, input, output } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { NavigationEnd, Router, RouterLink } from '@angular/router';
import { Brand, Icon, type IconName } from '@idp/shared';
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
      <span class="brand" role="img" [attr.aria-label]="api.session()?.brand?.wordmark || 'PicoIDP'"><kit-brand [brand]="api.session()?.brand ?? null" name="PicoIDP" /></span>
      <button type="button" class="kit-btn icon" [attr.aria-label]="'admin.nav.close_sections' | t" [title]="'admin.common.close' | t" (click)="close.emit()"><kit-icon name="x" /></button>
    </div>
    <nav class="kit-nav" [attr.aria-label]="'admin.shell.sections' | t">
      <a routerLink="/" [class.is-current]="active() === 'overview'" [attr.aria-current]="active() === 'overview' ? 'page' : null">
        <kit-icon name="layout" /> {{ 'admin.nav.overview' | t }}
      </a>
      @if (api.pending()?.approver) {
        <a routerLink="/approvals" [class.is-current]="active() === 'approvals'" [attr.aria-current]="active() === 'approvals' ? 'page' : null">
          <kit-icon name="inbox" /> {{ 'admin.nav.approvals' | t }}
          @if (waiting(); as n) { <span class="count" [attr.aria-label]="'admin.nav.waiting' | t: { n: n }">{{ n }}</span> }
        </a>
      }
      <p class="kit-nav-label">{{ 'admin.common.directory' | t }}</p>
      @for (i of directory; track i.id) {
        <a [routerLink]="i.link" [class]="'k-' + i.kind" [class.is-current]="active() === i.id" [attr.aria-current]="active() === i.id ? 'page' : null">
          <kit-icon [name]="i.icon" /> {{ i.label | t }}
        </a>
      }
      @if (audit() || settings()) {
        <p class="kit-nav-label">{{ 'admin.shell.administration' | t }}</p>
      }
      @if (audit()) {
        <a routerLink="/audit" [class.is-current]="active() === 'audit'" [attr.aria-current]="active() === 'audit' ? 'page' : null">
          <kit-icon name="history" /> {{ 'admin.nav.audit' | t }}
        </a>
      }
      @if (settings()) {
        <a routerLink="/settings" [class.is-current]="active() === 'settings'" [attr.aria-current]="active() === 'settings' ? 'page' : null">
          <kit-icon name="cog" /> {{ 'admin.nav.settings' | t }}
        </a>
      }
    </nav>
  `,
  styles: `
    :host { display: block; padding: var(--space-4) var(--space-3); }
    .drawer-head { display: none; align-items: center; justify-content: space-between; padding: 0 0 var(--space-3) var(--space-3); margin-bottom: var(--space-2); border-bottom: 1px solid var(--color-border); }
    @media (max-width: 48rem) { .drawer-head { display: flex; } }
    a kit-icon { width: 1.125rem; height: 1.125rem; color: var(--k, var(--color-text-muted)); }
    a.is-current kit-icon { color: var(--k, var(--color-primary)); }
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
