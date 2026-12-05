import { PageHead } from './page-head';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, effect, inject, input, signal, untracked, viewChild } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Avatar, Icon, apiError } from '@idp/kit';
import { Access } from './access';
import { AdminApi, type DirObject } from './admin-api';
import { AuditList } from './audit-list';
import { marksOf } from './chip';
import { ClientEditor } from './client-editor';
import { FolderAttrs } from './folder-attrs';
import { GroupAttrs } from './group-attrs';
import { ObjectActions } from './object-actions';
import { KIND_ICON, type Tab, UNVERIFIED, accessViews, can, displayName, factorPills, tabsOf, unverified } from './rules';
import { PolicyEditor } from './policy-editor';
import { ThemeEditor } from './theme-editor';
import { TreeStore } from './tree-store';
import { UserAttrs } from './user-attrs';

const LABEL: Record<Tab, string> = { attributes: 'Attributes', access: 'Access', theming: 'Theming', 'sign-in': 'Sign-in', audit: 'Audit' };

/**
 * objects/:id/:tab (design Decision 8): breadcrumb, header (kind circle or avatar, name, status marks,
 * ⋯ with Move and Delete), the tabs Attributes · Access · Audit; the same for every kind.
 */
@Component({
  selector: 'idp-object-pane',
  imports: [Access, AuditList, Avatar, ClientEditor, FolderAttrs, GroupAttrs, Icon, ObjectActions, PageHead, PolicyEditor, RouterLink, ThemeEditor, UserAttrs],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="content">
      <idp-page-head>
        @if (shown(); as o) {
          <nav class="adm-crumbs" aria-label="Location">
            @for (p of o.path ?? []; track p.id) {
              <a [routerLink]="['/objects', p.id, 'attributes']">{{ name(p) }}</a>
              <idp-icon class="sep" name="chevron-right" />
            }
            <span aria-current="page">{{ name(o) }}</span>
          </nav>
        }
        @if (shown(); as o) {
          <div class="page-title">
            <span class="big-ico" [class]="'big-ico k-' + o.kind" aria-hidden="true">
              @if (o.kind === 'user') {
                <idp-avatar [name]="o.display_name || o.name" [src]="o.avatar_url" />
              } @else {
                <idp-icon [name]="icon()" />
              }
            </span>
            <h1>{{ name(o) }}</h1>
            @if (o.kind === 'client' && o.display_name) { <span class="muted sub">{{ o.display_name }}</span> }
            @for (m of marks(); track m.text) {
              <span class="pill" [class]="'pill ' + m.tone">@if (m.tone === 'warn') { <idp-icon name="clock" /> }{{ m.text }}</span>
            }
            @if (o.kind === 'user') {
              @if (o.second_factor) {
                <span class="pill ok" title="A second factor is enrolled"><idp-icon name="shield" /> 2FA</span>
                @for (p of factorPills(o); track p) { <span class="pill ok">{{ p }}</span> }
              }
              @else { <span class="pill" title="No second factor enrolled">No 2FA</span> }
              @if (unverified(o)) { <span class="pill warn" [title]="unverifiedPill.why">{{ unverifiedPill.text }}</span> }
            }
            @if (o.kind === 'user' && !o.enabled && canWrite()) {
              <button type="button" class="link-btn" (click)="actions()?.open('enable')">Enable…</button>
            }
            <!-- Whatever pill comes first: a disabled user awaiting approval must still be approvable. -->
            @if (o.kind === 'user' && o.approved_at === null && canWrite()) {
              <button type="button" class="link-btn" (click)="actions()?.open('approve')">Approve…</button>
            }
            <span class="grow"></span>
            <idp-object-actions [obj]="o" (changed)="updated($event)" (deleted)="deleted()" />
          </div>
        }
        @if (shown(); as o) {
          <nav class="kit-tabs" aria-label="Sections">
            @for (t of tabs(); track t) {
              <a [routerLink]="['/objects', o.id, t]" [class.active]="t === current()" [attr.aria-current]="t === current() ? 'page' : null">{{ label[t] }}</a>
            }
          </nav>
        }
      </idp-page-head>
      @if (missing()) {
        <div class="card empty"><p>This object does not exist, or you cannot see it.</p></div>
      } @else if (loadError(); as e) {
        <p class="kit-msg bad" role="alert">{{ e }}</p>
      } @else if (obj(); as o) {
        @switch (current()) {
          @case ('attributes') {
            @switch (o.kind) {
              @case ('folder') { <idp-folder-attrs [obj]="$any(o)" (changed)="updated($event)" /> }
              @case ('user') { <idp-user-attrs [obj]="$any(o)" (changed)="updated($event)" /> }
              @case ('group') { <idp-group-attrs [obj]="$any(o)" (changed)="updated($event)" /> }
              @case ('client') { <idp-client-editor [obj]="$any(o)" (changed)="updated($event)" /> }
            }
          }
          @case ('access') { @if (views().length) { <idp-access [obj]="o" [views]="views()" [view]="view()" /> } }
          @case ('theming') {
            @if (o.kind === 'client') {
              <section class="kit-section"><idp-theme-editor [client]="$any(o)" [editable]="canWrite()" /></section>
            }
          }
          @case ('sign-in') {
            @if (o.kind === 'client') {
              <section class="kit-section"><idp-policy-editor [client]="$any(o)" [editable]="canWrite()" /></section>
            }
          }
          @case ('audit') { <section class="card flush"><idp-audit-list [object]="o.id" /></section> }
        }
      }
    </div>
  `,
  styles: `
    .content { min-width: 0; }
    .sub { font-size: var(--font-size-l); }
  `,
})
export class ObjectPane {
  private readonly api = inject(AdminApi);
  private readonly store = inject(TreeStore);
  private readonly router = inject(Router);
  readonly id = input.required<string>();
  readonly tab = input<string>('attributes');
  /** Access: `?view=outgoing`. */
  readonly view = input<string>();
  protected readonly factorPills = factorPills;
  protected readonly unverified = unverified;
  protected readonly unverifiedPill = UNVERIFIED;
  protected readonly label = LABEL;
  protected readonly obj = signal<DirObject | null>(null);
  protected readonly missing = signal(false);
  /** The object the head shows: none while loading, missing or failed, the head keeping its rows. */
  protected readonly shown = computed(() => (this.missing() || this.loadError() ? null : this.obj()));
  protected readonly loadError = signal<string | null>(null);
  /** Whether the caller holds acl anywhere; null until known. */
  private readonly aclAnywhere = signal<boolean | null>(null);
  protected readonly icon = computed(() => KIND_ICON[this.obj()?.kind ?? 'folder']);
  protected readonly marks = computed(() => {
    const o = this.obj();
    return o ? marksOf(o) : [];
  });
  protected readonly tabs = computed(() => {
    const o = this.obj();
    return o ? tabsOf(o, this.aclAnywhere()) : [];
  });
  protected readonly views = computed(() => {
    const o = this.obj();
    return o ? accessViews(o, this.aclAnywhere()) : [];
  });
  protected readonly current = computed(() => this.tab() as Tab);
  protected readonly actions = viewChild(ObjectActions);
  protected readonly canWrite = computed(() => can(this.obj(), 'write'));

  constructor() {
    this.api.holdsAclAnywhere().then((b) => this.aclAnywhere.set(b));
    inject(DestroyRef).onDestroy(() => this.api.viewing.set(null));
    effect(() => {
      const id = this.id();
      untracked(() => void this.load(id));
    });
    // A section the object does not offer leads to its Attributes (Access only once acl anywhere is known).
    effect(() => {
      const o = this.obj();
      const t = this.tab();
      const known = this.aclAnywhere() !== null;
      if (!o || o.id !== this.id()) return;
      const offered = tabsOf(o, this.aclAnywhere()).includes(t as Tab);
      if (!offered && (known || t !== 'access')) {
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
      if (id !== this.id()) return;
      this.obj.set(o);
      this.api.viewing.set(o.kind);
    } catch (err) {
      if (id !== this.id()) return;
      this.obj.set(null);
      this.api.viewing.set(null);
      const e = apiError(err);
      if (e.status === 404 || e.status === 400) this.missing.set(true);
      else this.loadError.set(e.message);
    }
  }

  protected name(o: { name?: string; kind?: DirObject['kind'] }): string {
    return displayName(o);
  }

  /** An editor changed the object: show the answer and refresh the picker's folder tree where it shows the change. */
  protected updated(o: DirObject): void {
    const before = this.obj();
    this.obj.set(o);
    if (!before) return;
    if (before.name !== o.name || before.folder_id !== o.folder_id) void this.store.changed(o, before.folder_id);
  }

  protected deleted(): void {
    const o = this.obj();
    if (!o) return;
    void this.store.changed(o);
    const up = o.path?.at(-1)?.id; // the nearest folder above it
    void this.router.navigate(up ? ['/objects', up, 'attributes'] : ['/']);
  }
}
