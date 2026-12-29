import { autoClearNotice, noticeTone } from '../notices';
import { ChangeDetectionStrategy, Component, HostListener, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Avatar, Confirm, Icon, type IconName, Notice, PageHead } from '@pico/pico-uikit';
import { AdminApi, type DirObject, type Kind, failureOf } from './admin-api';
import { type AdminKey, t } from '../i18n/messages';
import { ObjectAccess } from './object-access';
import { ObjectAttributes } from './object-attributes';
import { ObjectAudit } from './object-audit';
import { ObjectClient } from './object-client';
import { ObjectSignIns } from './object-sign-ins';
import { ObjectClientAppearance } from './object-client-appearance';
import { ObjectChildren } from './object-children';
import { ObjectGroups } from './object-groups';
import { ObjectLifecycle } from './object-lifecycle';
import { ObjectMembers } from './object-members';
import { ObjectOutgoing } from './object-outgoing';
import { type AccessView, type Tab, accessViews, can, displayName, factorPills, tabsOf, unverified } from './rules';

/** The words of each section tab. */
const TAB_KEYS: Record<Tab, AdminKey> = {
  attributes: 'admin.object_pane.tab_attributes',
  appearance: 'admin.object_pane.tab_appearance',
  credentials: 'admin.object_pane.tab_credentials',
  access: 'admin.pane.access',
  audit: 'admin.pane.audit',
};

/** The word of each Access view. */
const VIEW_KEYS: Record<AccessView, AdminKey> = {
  incoming: 'admin.access.incoming',
  outgoing: 'admin.access.outgoing',
};

/** The icon of each kind in the page head. */
const ICONS: Record<Kind, IconName> = { folder: 'folder', user: 'user', group: 'users', client: 'app' };

/**
 * objects/:id/:tab (route params `id` and `tab`): one object, its breadcrumb and state marks, the object's actions, its
 * sections as tabs. The sections are General (Attributes for every kind, with a user's groups or a group's members under
 * it), Credentials for a user, Access where the caller may see it
 * (Incoming with acl on the object, Outgoing with acl on it or anywhere; `?view=outgoing` picks Outgoing), and Audit with
 * admin. A section the object does not offer leads to Attributes.
 */
@Component({
  selector: 'idp-object-pane',
  imports: [Avatar, Confirm, ObjectAccess, ObjectAttributes, ObjectAudit, ObjectChildren, ObjectClient, ObjectClientAppearance, ObjectGroups, ObjectLifecycle, ObjectMembers, ObjectOutgoing, Icon, Notice, PageHead, RouterLink, ObjectSignIns],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kit-page-head>
      <nav class="kit-crumbs" [attr.aria-label]="t('admin.list.location')">
        @if (obj(); as o) {
          <ol>
            @for (p of o.path ?? []; track p.id) {
              <li><a [routerLink]="['/objects', p.id, 'attributes']">{{ folderName(p.name) }}</a></li>
            }
            <li><span aria-current="page">{{ name(o) }}</span></li>
          </ol>
        }
      </nav>
      <div class="kit-page-heading">
        @if (obj(); as o) {
          <span class="kit-big-ico" [class]="'kit-big-ico kit-k-' + o.kind" aria-hidden="true">
            @if (o.kind === 'user') { <kit-avatar [name]="o.display_name || o.name" [src]="o.avatar_url" /> } @else { <kit-icon [name]="icons[o.kind]" /> }
          </span>
          <h1>{{ name(o) }}</h1>
          @if (o.kind === 'user') {
            @if (o.enabled === false) { <span class="kit-pill bad">{{ t('admin.chip.disabled') }}</span> }
            @if (o.approved_at === null) { <span class="kit-pill warn">{{ t('admin.chip.awaiting') }}</span> }
            @if (o.second_factor) {
              <span class="kit-pill ok"><kit-icon name="shield" /> {{ t('admin.field.second_factor') }}</span>
              @for (p of factorPills(o); track p) { <span class="kit-pill ok">{{ p }}</span> }
            } @else {
              <span class="kit-note">{{ t('admin.object_pane.no_second_factor') }}</span>
            }
            @if (unverified(o)) { <span class="kit-pill warn">{{ t('admin.object_pane.unverified') }}</span> }
          }
        }
      </div>
      @if (obj(); as o) {
        <div class="kit-ph-actions">
          <div class="idp-actions">
            <button type="button" class="kit-btn icon" aria-haspopup="menu" [attr.aria-expanded]="menuOpen()"
              [attr.aria-label]="t('admin.object_pane.actions')" [attr.title]="t('admin.object_pane.actions')" (click)="toggleMenu()"><kit-icon name="more" /></button>
            @if (menuOpen()) {
              <div class="kit-menu" role="menu">
                @if (o.kind === 'user' && o.approved_at === null && can(o, 'write')) {
                  <button type="button" role="menuitem" (click)="approve(); menuOpen.set(false)">{{ t('admin.action.approve') }}</button>
                }
                @if (o.kind === 'user' && can(o, 'credentials')) {
                  <button type="button" role="menuitem" (click)="sendSignIn(); menuOpen.set(false)"><kit-icon name="mail" /> {{ t('admin.user.send_signin') }}</button>
                }
                <idp-object-lifecycle [obj]="o" (changed)="replaced($event)" (notice)="notice.set($event)" />
                @if (can(o, 'delete')) {
                  <kit-confirm [label]="t('admin.common.delete')" icon="delete" [name]="t('admin.action.delete_name', { name: name(o) })"
                    [question]="t('admin.object_pane.delete_question')" [cancelLabel]="t('admin.object_pane.keep')"
                    [confirmLabel]="t('admin.common.delete')" [busy]="busy()" (confirmed)="remove(o)" />
                }
              </div>
            }
          </div>
        </div>
      }
      <nav class="kit-tabs" [attr.aria-label]="t('admin.shell.sections')">
        @if (obj(); as o) {
          @for (tab of tabs(); track tab) {
            <a [routerLink]="['/objects', o.id, tab]" [class.is-active]="tab === current()" [attr.aria-current]="tab === current() ? 'page' : null">{{ tabLabel(tab) }}</a>
          }
        }
      </nav>
      <div class="kit-ph-notice">
        @if (notice(); as n) { <kit-notice [tone]="n.tone" [dismissible]="true" [dismissLabel]="t('admin.common.dismiss')" (dismiss)="notice.set(null)">{{ n.text }}</kit-notice> }
      </div>
    </kit-page-head>

    @if (missing()) {
      <section class="kit-card kit-empty"><div class="kit-card-body-padded"><p>{{ t('admin.object_pane.missing') }}</p></div></section>
    } @else if (loadError(); as e) {
      <kit-notice tone="bad">{{ e }}</kit-notice>
    } @else if (obj(); as o) {
      @switch (current()) {
        @case ('attributes') {
          <div class="kit-stack">
            <idp-object-attributes [obj]="o" (changed)="replaced($event)" />
            @if (o.kind === 'client') { <idp-object-client [obj]="o" (changed)="replaced($event)" /> }
            @if (o.kind === 'folder') { <idp-object-children [obj]="o" /> }
            @if (o.kind === 'user') { <idp-object-groups [obj]="o" /> }
            @if (o.kind === 'group') { <idp-object-members [obj]="o" /> }
          </div>
        }
        @case ('appearance') { @if (o.kind === 'client') { <idp-object-client-appearance [obj]="o" /> } }
        @case ('credentials') {
          @if (o.kind === 'user') {
            <section class="kit-card"><div class="kit-card-body-padded">
              <idp-object-lifecycle [obj]="o" [section]="'credentials'" (changed)="replaced($event)" (notice)="notice.set($event)" />
            </div></section>
            @if (can(o, 'credentials')) {
              <section class="kit-card"><div class="kit-card-body-padded">
                <idp-object-sign-ins [obj]="o" (notice)="notice.set($event)" />
              </div></section>
            }
          }
        }
        @case ('access') {
          <ng-template #viewSwitch>
            @if (views().length > 1) {
              <nav class="kit-seg" [attr.aria-label]="t('admin.object_pane.access_views')">
                @for (v of views(); track v) {
                  <a [routerLink]="[]" [queryParams]="{ view: v }" queryParamsHandling="merge" [class.is-active]="v === currentView()" [attr.aria-current]="v === currentView() ? 'page' : null">{{ viewLabel(v) }}</a>
                }
              </nav>
            }
          </ng-template>
          @if (currentView() === 'outgoing') { <idp-object-outgoing [obj]="o" [switchTpl]="viewSwitch" /> } @else { <idp-object-access [obj]="o" [switchTpl]="viewSwitch" /> }
        }
        @case ('audit') { <idp-object-audit [obj]="o" /> }
      }
    }
  `,
  styles: `
    /* The Actions menu opens below its trigger, at the header's end. */
    .idp-actions { position: relative; display: inline-flex; }
    /* A state in words, not a badge. */
  `,
})
export class ObjectPane {
  protected readonly t = t;
  protected readonly icons = ICONS;
  protected readonly factorPills = factorPills;
  protected readonly unverified = unverified;
  protected readonly can = can;
  private readonly api = inject(AdminApi);
  private readonly router = inject(Router);

  readonly id = input.required<string>();
  readonly tab = input<string>('attributes');
  /** `?view=` on the Access tab: `outgoing` picks the Outgoing view where it is offered. */
  readonly view = input<string>();

  protected readonly obj = signal<DirObject | null>(null);
  protected readonly missing = signal(false);
  protected readonly loadError = signal<string | null>(null);
  protected readonly notice = signal<{ tone: 'ok' | 'bad' | 'warn'; text: string } | null>(null);
  private readonly autoClear = autoClearNotice(this.notice, noticeTone);
  protected readonly busy = signal(false);
  /** Whether the page's Actions menu is open. */
  protected readonly menuOpen = signal(false);

  protected toggleMenu(): void {
    this.menuOpen.set(!this.menuOpen());
  }

  /** A click outside the Actions menu closes it. */
  @HostListener('document:click', ['$event'])
  protected closeMenu(e: Event): void {
    if (!(e.target as Element).closest?.('.idp-actions')) this.menuOpen.set(false);
  }
  /** Whether the caller holds acl on some object (the Outgoing view is offered then); null until asked. */
  private readonly aclAnywhere = signal<boolean | null>(null);
  protected readonly tabs = computed<Tab[]>(() => {
    const o = this.obj();
    return o ? tabsOf(o, this.aclAnywhere()) : [];
  });
  protected readonly current = computed(() => this.tab() as Tab);
  protected readonly views = computed<AccessView[]>(() => {
    const o = this.obj();
    return o ? accessViews(o, this.aclAnywhere()) : [];
  });
  protected readonly currentView = computed<AccessView>(() =>
    this.view() === 'outgoing' && this.views().includes('outgoing') ? 'outgoing' : (this.views()[0] ?? 'incoming'),
  );

  constructor() {
    effect(() => {
      const id = this.id();
      untracked(() => void this.load(id));
    });
    // A section the object does not offer leads to its Attributes (once it is known what the caller holds).
    effect(() => {
      const o = this.obj();
      const tabName = this.tab();
      const anywhere = this.aclAnywhere();
      if (!o || anywhere === null || o.id !== this.id()) return;
      if (!tabsOf(o, anywhere).includes(tabName as Tab)) {
        void this.router.navigate(['/objects', o.id, 'attributes'], { replaceUrl: true });
      }
    });
  }

  private async load(id: string): Promise<void> {
    this.missing.set(false);
    this.loadError.set(null);
    if (this.obj()?.id !== id) this.obj.set(null);
    try {
      const o = await this.api.object(id);
      if (this.aclAnywhere() === null) this.aclAnywhere.set(await this.api.holdsAclAnywhere());
      if (id === this.id()) this.obj.set(o);
    } catch (err) {
      if (id !== this.id()) return;
      const e = failureOf(err);
      if (e.status === 404 || e.status === 400) this.missing.set(true);
      else this.loadError.set(t('admin.object_pane.load_failed'));
    }
  }

  protected tabLabel(tab: Tab): string {
    return t(TAB_KEYS[tab]);
  }

  protected viewLabel(v: AccessView): string {
    return t(VIEW_KEYS[v]);
  }

  protected name(o: { name?: string; kind?: Kind; display_name?: string }): string {
    if (o.kind === 'user' && o.display_name) return o.display_name;
    return displayName(o);
  }

  protected folderName(name: string): string {
    return displayName({ name, kind: 'folder' });
  }

  /** A lifecycle action changed the object: show it as it now is (no notice of its own; the action sends one). */
  protected replaced(o: DirObject): void {
    this.obj.set(o);
  }

  protected async approve(): Promise<void> {
    const o = this.obj();
    if (!o || o.kind !== 'user') return;
    try {
      this.obj.set(await this.api.approve(o.id));
      this.notice.set({ tone: 'ok', text: t('admin.object_pane.approved', { name: this.name(o) }) });
    } catch {
      this.notice.set({ tone: 'bad', text: t('admin.object_pane.approve_failed') });
    }
  }

  protected async sendSignIn(): Promise<void> {
    const o = this.obj();
    if (!o) return;
    try {
      await this.api.sendSignIn(o.id);
      this.notice.set({ tone: 'ok', text: t('admin.object_pane.sign_in_sent') });
    } catch {
      this.notice.set({ tone: 'bad', text: t('admin.object_pane.sign_in_failed') });
    }
  }

  /** Deletes the object, then leaves for the folder it was in. */
  protected async remove(o: DirObject): Promise<void> {
    this.busy.set(true);
    try {
      await this.api.remove(o.id);
      const up = o.path?.at(-1)?.id;
      void this.router.navigate(up ? ['/objects', up, 'attributes'] : ['/']);
    } catch {
      this.notice.set({ tone: 'bad', text: t('admin.object_pane.delete_failed') });
    } finally {
      this.busy.set(false);
    }
  }
}
