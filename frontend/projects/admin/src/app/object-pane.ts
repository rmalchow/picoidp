import { ChangeDetectionStrategy, Component, DestroyRef, computed, effect, inject, input, signal, untracked, viewChild } from '@angular/core';
import { NavigationEnd, Router, RouterLink } from '@angular/router';
import { Avatar, Icon, apiError } from '@idp/kit';
import { filter } from 'rxjs';
import { Access } from './access';
import { AdminApi, type DirObject } from './admin-api';
import { AuditList } from './audit-list';
import { marksOf } from './chip';
import { ClientEditor } from './client-editor';
import { FolderAttrs } from './folder-attrs';
import { FolderTree } from './folder-tree';
import { GroupAttrs } from './group-attrs';
import { ObjectActions } from './object-actions';
import { KIND_ICON, type Tab, accessViews, can, displayName, tabsOf } from './rules';
import { TreeStore } from './tree-store';
import { UserAttrs } from './user-attrs';

const LABEL: Record<Tab, string> = { attributes: 'Attributes', access: 'Access', audit: 'Audit' };

/**
 * objects/:id/:tab (design Decision 8): breadcrumb, header (kind circle or avatar, name, status marks,
 * ⋯ with Move and Delete), the tabs Attributes · Access · Audit; on folder pages the folder tree beside.
 */
@Component({
  selector: 'idp-object-pane',
  imports: [Access, AuditList, Avatar, ClientEditor, FolderAttrs, FolderTree, GroupAttrs, Icon, ObjectActions, RouterLink, UserAttrs],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="layout" [class.with-tree]="isFolder()" [class.tree-open]="treeOpen()">
      @if (isFolder()) {
        <button type="button" class="tree-toggle ghost" [attr.aria-expanded]="treeOpen()" (click)="treeOpen.set(!treeOpen())">
          <idp-icon name="folder" /> Folders <idp-icon [name]="treeOpen() ? 'chevron-down' : 'chevron-right'" />
        </button>
        <nav class="tree card" aria-label="Folders">
          <idp-folder-tree [nodes]="store.nodes()" />
        </nav>
      }
      <div class="content">
        @if (missing()) {
          <div class="card empty"><p>This object does not exist, or you cannot see it.</p></div>
        } @else if (loadError(); as e) {
          <p class="kit-msg bad" role="alert">{{ e }}</p>
        } @else if (obj(); as o) {
          <div class="page-head">
            <nav class="adm-crumbs" aria-label="Location">
              @for (p of o.path ?? []; track p.id) {
                <a [routerLink]="['/objects', p.id, 'attributes']">{{ name(p) }}</a>
                <idp-icon class="sep" name="chevron-right" />
              }
              <span aria-current="page">{{ name(o) }}</span>
            </nav>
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
              @if (o.kind === 'user' && !o.enabled && canWrite()) {
                <button type="button" class="link-btn" (click)="actions()?.open('enable')">Enable…</button>
              }
              <span class="grow"></span>
              <idp-object-actions [obj]="o" (changed)="updated($event)" (deleted)="deleted()" />
            </div>
          </div>
          <nav class="kit-tabs" aria-label="Sections">
            @for (t of tabs(); track t) {
              <a [routerLink]="['/objects', o.id, t]" [class.active]="t === current()" [attr.aria-current]="t === current() ? 'page' : null">{{ label[t] }}</a>
            }
          </nav>
          @switch (current()) {
            @case ('attributes') {
              @switch (o.kind) {
                @case ('folder') { <idp-folder-attrs [obj]="$any(o)" (changed)="updated($event)" /> }
                @case ('user') { <idp-user-attrs [obj]="$any(o)" (changed)="updated($event)" /> }
                @case ('group') { <idp-group-attrs [obj]="$any(o)" (changed)="updated($event)" /> }
                @case ('client') { <idp-client-editor [obj]="$any(o)" (changed)="updated($event)" /> }
              }
            }
            @case ('access') { @if (views().length) { <idp-access [obj]="o" [views]="views()" [view]="view()" [through]="through()" /> } }
            @case ('audit') { <section class="card flush top"><idp-audit-list [object]="o.id" /></section> }
          }
        }
      </div>
    </div>
  `,
  styles: `
    .layout.with-tree { display: grid; grid-template-columns: 16rem minmax(0, 1fr); gap: var(--space-5); align-items: start; }
    .tree { position: sticky; top: var(--space-4); padding: var(--space-3); max-height: calc(100vh - var(--topbar-height) - 2rem); overflow: auto; }
    .tree-toggle { display: none; }
    .content { min-width: 0; }
    .sub { font-size: var(--font-size-l); }
    .top { padding-top: var(--space-4); }
    @media (max-width: 64rem) { .layout.with-tree { grid-template-columns: 13rem minmax(0, 1fr); gap: var(--space-4); } }
    @media (max-width: 48rem) {
      .layout.with-tree { display: block; }
      .tree-toggle { display: inline-flex; margin-bottom: var(--space-3); }
      .tree { display: none; position: static; max-height: none; margin-bottom: var(--space-4); }
      .tree-open .tree { display: block; }
    }
  `,
})
export class ObjectPane {
  private readonly api = inject(AdminApi);
  protected readonly store = inject(TreeStore);
  private readonly router = inject(Router);
  readonly id = input.required<string>();
  readonly tab = input<string>('attributes');
  /** Access: `?view=outgoing`, `&through=1`. */
  readonly view = input<string>();
  readonly through = input<string>();
  protected readonly label = LABEL;
  protected readonly obj = signal<DirObject | null>(null);
  protected readonly missing = signal(false);
  protected readonly loadError = signal<string | null>(null);
  protected readonly treeOpen = signal(false);
  /** Whether the caller holds acl anywhere; null until known. */
  private readonly aclAnywhere = signal<boolean | null>(null);
  protected readonly isFolder = computed(() => this.obj()?.kind === 'folder');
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
    this.router.events.pipe(filter((e) => e instanceof NavigationEnd)).subscribe(() => this.treeOpen.set(false));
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
      void this.store.reveal(o).catch(() => undefined);
    } catch (err) {
      if (id !== this.id()) return;
      this.obj.set(null);
      this.api.viewing.set(null);
      this.store.selected.set(null);
      const e = apiError(err);
      if (e.status === 404 || e.status === 400) this.missing.set(true);
      else this.loadError.set(e.message);
    }
  }

  protected name(o: { name?: string; kind?: DirObject['kind'] }): string {
    return displayName(o);
  }

  /** An editor changed the object: show the answer and refresh the tree where it shows the change. */
  protected updated(o: DirObject): void {
    const before = this.obj();
    this.obj.set(o);
    if (!before) return;
    if (before.name !== o.name || before.folder_id !== o.folder_id) {
      void this.store.changed(o, before.folder_id);
      if (before.folder_id !== o.folder_id) void this.store.reveal(o).catch(() => undefined);
    }
  }

  protected deleted(): void {
    const o = this.obj();
    if (!o) return;
    void this.store.changed(o);
    const up = o.path?.at(-1)?.id; // the nearest folder above it
    void this.router.navigate(up ? ['/objects', up, 'attributes'] : ['/']);
  }
}
