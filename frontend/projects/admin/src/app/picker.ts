import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, input, output, signal } from '@angular/core';
import { Icon, apiError } from '@idp/kit';
import { AdminApi, type DirObject, type Kind } from './admin-api';
import { KIND_ICON } from './rules';
import { Tree } from './tree';
import { TreeStore } from './tree-store';

/**
 * Picks a second object (design Decision 9): search after 2 characters and 250 ms, filtered to
 * `kinds`; with folders accepted, also the caller's tree.
 */
@Component({
  selector: 'idp-picker',
  imports: [Icon, Tree],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <label [for]="fieldId">{{ label() }}</label>
    <input [id]="fieldId" type="search" autocomplete="off" [value]="q()" (input)="type($event)" placeholder="Search by username, email or name of group or folder" />
    @if (error(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
    @if (q().trim().length >= 2) {
      <ul class="results">
        @for (o of results(); track o.id) {
          <li><button type="button" (click)="picked.emit(o)"><idp-icon [name]="icon(o)" /> {{ o.name }} @if (o.kind === 'user') { <span class="muted">{{ o.email }}</span> }</button></li>
        } @empty {
          @if (!searching()) { <li class="muted">Nothing found.</li> }
        }
      </ul>
    }
    @if (kinds().includes('folder')) {
      <div class="tree">
        <idp-tree class="top" [nodes]="store.nodes()" [pick]="true" [expanded]="expanded" (picked)="picked.emit($event)" />
      </div>
    }
  `,
  styles: `
    :host { display: block; }
    ul.results { list-style: none; margin: var(--space-2) 0; padding: 0; max-height: 16rem; overflow: auto; }
    ul.results button { width: 100%; justify-content: flex-start; border: 0; background: transparent; font-weight: 400; }
    ul.results button:hover { background: var(--color-surface-hover); }
    .tree { margin-top: var(--space-2); max-height: 16rem; overflow: auto; border: 1px solid var(--color-border); border-radius: var(--radius-m); padding: var(--space-1); }
  `,
})
export class Picker {
  private static seq = 0;
  private readonly api = inject(AdminApi);
  protected readonly store = inject(TreeStore);
  readonly kinds = input.required<Kind[]>();
  readonly label = input('Find');
  readonly picked = output<DirObject>();
  protected readonly fieldId = `picker-${++Picker.seq}`;
  protected readonly q = signal('');
  private readonly found = signal<DirObject[]>([]);
  protected readonly results = computed(() => this.found().filter((o) => this.kinds().includes(o.kind)));
  protected readonly searching = signal(false);
  protected readonly error = signal<string | null>(null);
  /** Starts as the main tree is open, so the way down to the caller's roots is shown. */
  protected readonly expanded = signal<ReadonlySet<string>>(new Set(this.store.expanded()));
  private timer: ReturnType<typeof setTimeout> | undefined;

  constructor() {
    inject(DestroyRef).onDestroy(() => clearTimeout(this.timer));
  }

  protected icon(o: DirObject) {
    return KIND_ICON[o.kind];
  }

  protected type(e: Event): void {
    const q = (e.target as HTMLInputElement).value;
    this.q.set(q);
    clearTimeout(this.timer);
    if (q.trim().length < 2) {
      this.found.set([]);
      return;
    }
    this.searching.set(true);
    this.timer = setTimeout(async () => {
      try {
        this.error.set(null);
        const items = await this.api.search(q.trim());
        if (this.q() === q) this.found.set(items);
      } catch (err) {
        this.error.set(apiError(err).message);
      } finally {
        this.searching.set(false);
      }
    }, 250);
  }
}
