import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Icon, apiError } from '@idp/kit';
import { Access } from './access';
import { AdminApi, type DirObject } from './admin-api';
import { AuditList } from './audit-list';
import { ClientEditor } from './client-editor';
import { FolderAttrs } from './folder-attrs';
import { GroupAttrs } from './group-attrs';
import { Members } from './members';
import { MembershipsView } from './memberships';
import { KIND_ICON, type Tab, tabsOf } from './rules';
import { TreeStore } from './tree-store';
import { UserAttrs } from './user-attrs';

const LABEL: Record<Tab, string> = {
  attributes: 'Attributes',
  members: 'Members',
  memberships: 'Memberships',
  access: 'Access',
  audit: 'Audit',
};

/** objects/:id/:tab: the object with its readable folders above it and its sections (design Decision 4). */
@Component({
  selector: 'idp-object-pane',
  imports: [Access, AuditList, ClientEditor, FolderAttrs, GroupAttrs, Icon, Members, MembershipsView, RouterLink, UserAttrs],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (missing()) {
      <p class="kit-msg bad" role="alert">This object does not exist, or you cannot see it.</p>
    } @else if (loadError(); as e) {
      <p class="kit-msg bad" role="alert">{{ e }}</p>
    } @else if (obj(); as o) {
      <!-- always rendered, so the heading does not jump; the root folder (the only one named "/") reads "Directory" -->
      <nav class="adm-crumbs" aria-label="Location">
        @for (p of o.path ?? []; track p.id) {
          <a [routerLink]="['/objects', p.id]">{{ p.name === '/' ? 'Directory' : p.name }}</a>
          <idp-icon class="sep" name="chevron-right" />
        }
        <span aria-current="page">{{ o.name === '/' && o.kind === 'folder' ? 'Directory' : o.name }}</span>
      </nav>
      <h1><idp-icon [name]="icon(o)" /> {{ o.name }}</h1>
      @if (notice(); as n) { <p class="kit-msg ok" role="status">{{ n }}</p> }
      <nav class="kit-tabs" aria-label="Sections">
        @for (t of tabs(); track t) {
          <a [routerLink]="['/objects', o.id, t]" [class.active]="t === current()" [attr.aria-current]="t === current() ? 'page' : null">{{ label[t] }}</a>
        }
      </nav>
      @switch (current()) {
        @case ('attributes') {
          @switch (o.kind) {
            @case ('folder') { <idp-folder-attrs [obj]="$any(o)" (changed)="updated($event)" (deleted)="deleted()" /> }
            @case ('user') { <idp-user-attrs [obj]="$any(o)" (changed)="updated($event)" (deleted)="deleted()" /> }
            @case ('group') { <idp-group-attrs [obj]="$any(o)" (changed)="updated($event)" (deleted)="deleted()" /> }
            @case ('client') { <idp-client-editor [obj]="$any(o)" (changed)="updated($event)" (deleted)="deleted()" /> }
          }
        }
        @case ('members') { <idp-members [obj]="$any(o)" /> }
        @case ('memberships') { <idp-memberships [obj]="o" /> }
        @case ('access') { <idp-access [obj]="o" /> }
        @case ('audit') { <section class="kit-section"><idp-audit-list [object]="o.id" /></section> }
      }
    }
  `,
  styles: `h1 { display: flex; align-items: center; gap: var(--space-2); }`,
})
export class ObjectPane {
  private readonly api = inject(AdminApi);
  private readonly store = inject(TreeStore);
  private readonly router = inject(Router);
  readonly id = input.required<string>();
  readonly tab = input<string>('attributes');
  protected readonly label = LABEL;
  protected readonly obj = signal<DirObject | null>(null);
  protected readonly missing = signal(false);
  protected readonly loadError = signal<string | null>(null);
  protected readonly notice = signal<string | null>(null);
  protected readonly tabs = computed(() => {
    const o = this.obj();
    return o ? tabsOf(o) : [];
  });
  protected readonly current = computed(() => this.tab() as Tab);

  constructor() {
    effect(() => {
      const id = this.id();
      untracked(() => void this.load(id));
    });
    // A section the object does not offer leads to its Attributes.
    effect(() => {
      const o = this.obj();
      const t = this.tab();
      if (o && o.id === this.id() && !tabsOf(o).includes(t as Tab)) {
        void this.router.navigate(['/objects', o.id, 'attributes'], { replaceUrl: true });
      }
    });
  }

  private async load(id: string): Promise<void> {
    this.notice.set(this.api.notice());
    this.api.notice.set(null);
    this.missing.set(false);
    this.loadError.set(null);
    try {
      const o = await this.api.object(id);
      if (id !== this.id()) return;
      this.obj.set(o);
      void this.store.reveal(o).catch(() => undefined);
    } catch (err) {
      if (id !== this.id()) return;
      this.obj.set(null);
      this.store.selected.set(null);
      const e = apiError(err);
      if (e.status === 404 || e.status === 400) this.missing.set(true);
      else this.loadError.set(e.message);
    }
  }

  protected icon(o: DirObject) {
    return KIND_ICON[o.kind];
  }

  /** An editor changed the object: show the answer and refresh the tree where it shows the change. */
  protected updated(o: DirObject): void {
    const before = this.obj();
    this.obj.set(o);
    if (!before) return;
    const activeChanged = before.kind === 'user' && o.kind === 'user' && before.active !== o.active;
    if (before.name !== o.name || before.folder_id !== o.folder_id || activeChanged) {
      void this.store.changed(o, before.folder_id);
      if (before.folder_id !== o.folder_id) void this.store.reveal(o).catch(() => undefined);
    }
  }

  protected deleted(): void {
    const o = this.obj();
    if (!o) return;
    void this.store.changed(o);
    const up = o.path?.at(-1)?.id; // the nearest readable folder above it
    void this.router.navigate(up ? ['/objects', up] : ['/']);
  }
}
