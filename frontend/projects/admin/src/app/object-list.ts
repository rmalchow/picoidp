import { ChangeDetectionStrategy, Component, DestroyRef, computed, effect, inject, input, linkedSignal, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Icon } from '@idp/kit';
import { AdminApi, type DirObject, type Kind } from './admin-api';
import { Chip, marksOf } from './chip';
import { Paging } from './paging';
import { Picker } from './picker';
import { KIND_ICON, displayName } from './rules';

const PLURAL: Record<Kind, string> = { user: 'users', group: 'groups', client: 'clients', folder: 'folders' };
const TITLE: Record<Kind, string> = { user: 'Users', group: 'Groups', client: 'Clients', folder: 'Folders' };
const PLACEHOLDER: Record<Kind, string> = {
  user: 'Search by username, email or name…',
  group: 'Search by name or description…',
  client: 'Search by client id or name…',
  folder: 'Search by name…',
};
const DELAY = 250;

/**
 * /users, /groups, /clients (design Decision 4): one list page, the kind from the route's data. Search
 * and filters live in the URL; pages by the search API's cursor; "New …" after picking a folder.
 */
@Component({
  selector: 'idp-object-list',
  imports: [Chip, Icon, Picker, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="page-head">
      <nav class="adm-crumbs" aria-label="Location"><span>Directory</span><idp-icon class="sep" name="chevron-right" /><span aria-current="page">{{ title() }}</span></nav>
      <div class="page-title">
        <h1>{{ title() }}</h1>
        <span class="grow"></span>
        @if (mayCreate()) {
          <button type="button" class="primary" [attr.aria-expanded]="creating()" (click)="creating.set(!creating())">
            <idp-icon name="plus" /> New {{ kind() }}
          </button>
        }
      </div>
      <p class="page-sub" aria-live="polite">{{ countText() }}</p>
    </div>
    @if (creating()) {
      <section class="card create">
        <div class="kit-section-head">
          <h2>Where should the new {{ kind() }} go?</h2>
          <button type="button" class="icon-btn" aria-label="Cancel" title="Cancel" (click)="creating.set(false)"><idp-icon name="x" /></button>
        </div>
        <idp-picker
          label="Search folders you may create in…"
          [kinds]="['folder']"
          need="create"
          refusal="You may not create objects here"
          [autofocus]="true"
          [emptyText]="'You may not create ' + plural() + ' anywhere. Ask an administrator for create on a folder.'"
          (picked)="create($event)"
        />
      </section>
    }
    <section class="card flush">
      <div class="toolbar">
        <div class="search-field">
          <idp-icon name="search" />
          <input type="search" autocomplete="off" [attr.aria-label]="'Search ' + plural()" [placeholder]="placeholder()" [value]="text()" (input)="type($event)" />
        </div>
        @if (folder(); as f) {
          <span class="filter-chip">
            <idp-icon name="folder" /> In {{ name(f) }}
            <button type="button" aria-label="Any folder" title="Any folder" (click)="setParams({ under: null })"><idp-icon name="x" /></button>
          </span>
        } @else {
          <span class="pop">
            <button type="button" class="ghost" [attr.aria-expanded]="pickingFolder()" (click)="pickingFolder.set(!pickingFolder())">
              <idp-icon name="filter" /> In folder
            </button>
          </span>
        }
        @if (kind() === 'user') {
          <button type="button" class="toggle-chip" [attr.aria-pressed]="inactive() === '1'" (click)="setParams({ inactive: inactive() === '1' ? null : '1' })">Include inactive</button>
        }
      </div>
      @if (pickingFolder()) {
        <div class="inline-form">
          <idp-picker label="Search folders…" [kinds]="['folder']" [autofocus]="true" (picked)="pickingFolder.set(false); setParams({ under: $event.id })" />
        </div>
      }
      @if (paging.error(); as e) { <p class="kit-msg bad card-pad" role="alert">{{ e }}</p> }
      @if (paging.items().length) {
        <div class="list-head" aria-hidden="true"><span>{{ kind() === 'user' ? 'Name and email' : 'Name' }}</span><span>Folder</span><span>Status</span><span></span></div>
      }
      <ul class="rows">
        @for (o of paging.items(); track o.id) {
          <li class="row lrow">
            <idp-chip class="c-name" [obj]="o" size="list" [showPath]="false" [showMarks]="false" />
            <span class="c-path">
              @for (f of o.path ?? []; track f.id; let last = $last) {
                <a [routerLink]="['/objects', f.id, 'attributes']">{{ name(f) }}</a>@if (!last) { <span class="sep" aria-hidden="true">›</span> }
              }
            </span>
            <span class="c-state">
              @for (m of marks(o); track m.text) { <span class="pill" [class]="'pill ' + m.tone">@if (m.tone === 'warn') { <idp-icon name="clock" /> }{{ m.text }}</span> }
            </span>
            <span class="c-act row-actions">
              <a class="icon-btn" [routerLink]="['/objects', o.id, 'attributes']" [attr.aria-label]="'Open ' + name(o)" title="Open"><idp-icon name="chevron-right" /></a>
            </span>
          </li>
        }
      </ul>
      @if (!paging.items().length && !paging.loading() && !paging.error()) {
        <div class="empty">
          <span class="big-ico" [class]="'big-ico k-' + kind()"><idp-icon [name]="icon()" /></span>
          @if (filtered()) {
            <p>No {{ plural() }} match{{ text() ? ' “' + text() + '”' : '' }}.</p>
            <button type="button" (click)="clear()">Clear search and filters</button>
          } @else {
            <p>There are no {{ plural() }} you can see yet.</p>
          }
        </div>
      }
      @if (paging.items().length) {
        <div class="list-foot">
          <span>Showing {{ paging.items().length }} of {{ paging.total() }}</span>
          @if (paging.next()) {
            <button type="button" [disabled]="paging.loading()" (click)="paging.more()">Load more</button>
          }
        </div>
      }
    </section>
  `,
  styles: `
    .create { margin-bottom: var(--space-5); }
    .toolbar .search-field { flex-basis: 20rem; }
  `,
})
export class ObjectList {
  private readonly api = inject(AdminApi);
  private readonly router = inject(Router);
  /** From the route's data. */
  readonly kind = input.required<Kind>();
  /** From the query parameters. */
  readonly q = input<string>();
  readonly inactive = input<string>();
  readonly under = input<string>();
  readonly limit = input<string>();

  protected readonly paging = new Paging<DirObject>();
  protected readonly text = linkedSignal(() => this.q() ?? '');
  protected readonly folder = signal<DirObject | null>(null);
  protected readonly creating = signal(false);
  /** "New …" only when the caller may create in some folder. */
  protected readonly mayCreate = signal(false);
  protected readonly marks = marksOf;
  protected readonly pickingFolder = signal(false);
  protected readonly title = computed(() => TITLE[this.kind()]);
  protected readonly plural = computed(() => PLURAL[this.kind()]);
  protected readonly placeholder = computed(() => PLACEHOLDER[this.kind()]);
  protected readonly icon = computed(() => KIND_ICON[this.kind()]);
  protected readonly filtered = computed(() => !!(this.q() || this.under()));
  protected readonly countText = computed(() => {
    const n = this.paging.total();
    if (n == null) return ' ';
    const what = n === 1 ? this.kind() : this.plural();
    return this.filtered() ? `${n} ${what} match` : `${n} ${what}`;
  });
  private timer: ReturnType<typeof setTimeout> | undefined;

  constructor() {
    inject(DestroyRef).onDestroy(() => clearTimeout(this.timer));
    void this.api.createsAnywhere().then((b) => this.mayCreate.set(b));
    effect(() => {
      const kind = this.kind();
      const q = (this.q() ?? '').trim();
      const inactive = this.inactive() === '1';
      const under = this.under() || undefined;
      const limit = Number(this.limit()) || undefined;
      untracked(() => {
        this.creating.set(false);
        void this.paging.load((after) => this.api.search(q, { kind, inactive, under, after, limit }));
      });
    });
    effect(() => {
      const under = this.under();
      untracked(() => {
        this.folder.set(null);
        if (under) this.api.object(under).then((f) => this.under() === under && this.folder.set(f), () => undefined);
      });
    });
  }

  protected name(o: { name: string; kind?: Kind }): string {
    return displayName(o);
  }

  protected type(e: Event): void {
    const v = (e.target as HTMLInputElement).value;
    this.text.set(v);
    clearTimeout(this.timer);
    this.timer = setTimeout(() => this.setParams({ q: v.trim() || null }), DELAY);
  }

  protected setParams(p: Record<string, string | null>): void {
    void this.router.navigate([], { queryParams: p, queryParamsHandling: 'merge', replaceUrl: true });
  }

  protected clear(): void {
    this.text.set('');
    void this.router.navigate([], { queryParams: { inactive: this.inactive() || null } , replaceUrl: true });
  }

  protected create(folder: DirObject): void {
    void this.router.navigate(['/objects', folder.id, 'new', this.kind()]);
  }
}
