import {
  ChangeDetectionStrategy, Component, DestroyRef, type ElementRef, afterNextRender, computed, inject, input, linkedSignal, output, signal, viewChild,
} from '@angular/core';
import { Icon, apiError } from '@idp/kit';
import { AdminApi, type DirObject, type Kind, type Permission } from './admin-api';
import { Chip } from './chip';
import { Tree } from './tree';
import { TreeStore } from './tree-store';

const DELAY = 250;
const SHOWN = 20;
const KIND_ORDER: Record<Kind, number> = { folder: 0, group: 1, user: 2, client: 3 };

/** Results in the server's order, but objects of the same name together and in one kind order (folder, group, user, client). */
export function kindSorted<T extends { name: string; kind: Kind }>(items: readonly T[]): T[] {
  const first = new Map<string, number>();
  items.forEach((o, i) => first.has(o.name) || first.set(o.name, i));
  return [...items].sort((a, b) => first.get(a.name)! - first.get(b.name)! || KIND_ORDER[a.kind] - KIND_ORDER[b.kind]);
}

/**
 * Picks a second object (design Decision 5, 9, 10): search filtered to `kinds` (one kind: with `kind`,
 * from the first keystroke, inactive users included; several: after 2 characters), only objects
 * carrying `need`; results as chips; folders also from the tree behind "Browse".
 */
@Component({
  selector: 'idp-picker',
  imports: [Chip, Icon, Tree],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <label class="visually-hidden" [for]="fieldId">{{ label() }}</label>
    <div class="bar">
      <div class="search-field">
        <idp-icon name="search" />
        <input #field [id]="fieldId" type="search" autocomplete="off" [value]="q()" (input)="type($event)" (focus)="focused()" [placeholder]="label()" />
      </div>
      @if (kinds().includes('folder') && browsable()) {
        <button type="button" class="ghost" [attr.aria-expanded]="browsing()" (click)="browsing.set(!browsing())">
          <idp-icon [name]="browsing() ? 'folder-open' : 'folder'" /> Browse
        </button>
      }
    </div>
    @if (error(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
    @if (asked()) {
      <ul class="results">
        @for (o of results(); track o.id) {
          <li><button type="button" class="pick" (click)="choose(o)"><idp-chip [obj]="o" [link]="false" [kindWord]="kinds().length > 1" /></button></li>
        } @empty {
          @if (!searching()) { <li class="none">{{ (!q().trim() && emptyText()) || 'Nothing found.' }}</li> }
        }
      </ul>
    }
    @if (browsing()) {
      <div class="tree">
        <idp-tree class="top" [nodes]="store.nodes()" [expanded]="expanded" [need]="need()" [refusal]="refusal()" (picked)="choose($event)" />
      </div>
    }
  `,
  styles: `
    :host { display: block; min-width: 0; }
    .bar { display: flex; gap: var(--space-2); align-items: center; }
    .bar .search-field { max-width: none; }
    .results, .tree {
      margin: var(--space-2) 0 0; padding: var(--space-1); max-height: 18rem; overflow: auto;
      background: var(--color-surface-raised); border: 1px solid var(--color-border); border-radius: var(--radius-l);
    }
    .results { list-style: none; }
    .pick { width: 100%; justify-content: flex-start; min-height: 2.75rem; height: auto; padding: var(--space-1) var(--space-2); border: 0; background: transparent; font-weight: 400; text-align: left; white-space: normal; }
    .pick:hover, .pick:focus-visible { background: var(--color-surface-hover); }
    .none { padding: var(--space-2) var(--space-3); color: var(--color-text-muted); font-size: var(--font-size-s); }
  `,
})
export class Picker {
  private static seq = 0;
  private readonly api = inject(AdminApi);
  protected readonly store = inject(TreeStore);
  readonly kinds = input.required<Kind[]>();
  readonly label = input('Search');
  /** The permission the picked object must carry (sent as `permission`; tree folders without it are disabled). */
  readonly need = input<Permission>('read');
  /** Tooltip of a folder lacking `need`. */
  readonly refusal = input('You may not pick this folder');
  /** Ids not to offer. */
  readonly exclude = input<readonly string[]>([]);
  /** Offer "Browse" (the folder tree) when folders may be picked. */
  readonly browsable = input(true);
  /** The tree open from the start (the move dialog). */
  readonly browse = input(false);
  /** Shown when nothing is found for an empty query. */
  readonly emptyText = input('');
  /** Focus the search field when shown. */
  readonly autofocus = input(false);
  /** Several picks in a row: after a pick the field empties and the results stay open (single kind). */
  readonly multi = input(false);
  private readonly field = viewChild.required<ElementRef<HTMLInputElement>>('field');
  readonly picked = output<DirObject>();
  protected readonly fieldId = `picker-${++Picker.seq}`;
  protected readonly q = signal('');
  private readonly found = signal<DirObject[]>([]);
  protected readonly asked = signal(false);
  protected readonly results = computed(() => {
    const ex = new Set(this.exclude());
    return kindSorted(this.found().filter((o) => this.kinds().includes(o.kind) && !ex.has(o.id))).slice(0, SHOWN);
  });
  protected readonly searching = signal(false);
  protected readonly error = signal<string | null>(null);
  protected readonly browsing = linkedSignal(() => this.browse());
  /** Starts as the store's tree is open, so the way down to the caller's roots is shown. */
  protected readonly expanded = signal<ReadonlySet<string>>(new Set(this.store.expanded()));
  private timer: ReturnType<typeof setTimeout> | undefined;
  private seq = 0;

  constructor() {
    inject(DestroyRef).onDestroy(() => clearTimeout(this.timer));
    afterNextRender(() => {
      if (this.autofocus()) this.field().nativeElement.focus();
    });
  }

  /** A pick: emitted; the field empties and the results close (stay, emptied, for `multi`). */
  protected choose(o: DirObject): void {
    this.picked.emit(o);
    clearTimeout(this.timer);
    this.q.set('');
    this.seq++;
    this.searching.set(false);
    if (this.multi() && this.single()) {
      this.field().nativeElement.focus();
      void this.run('');
    } else {
      this.found.set([]);
      this.asked.set(false);
    }
  }

  private single(): Kind | null {
    return this.kinds().length === 1 ? this.kinds()[0] : null;
  }

  protected focused(): void {
    if (this.single() && !this.asked()) this.run('');
  }

  protected type(e: Event): void {
    const q = (e.target as HTMLInputElement).value;
    this.q.set(q);
    clearTimeout(this.timer);
    if (!this.single() && q.trim().length < 2) {
      this.seq++;
      this.found.set([]);
      this.asked.set(false);
      return;
    }
    this.searching.set(true);
    this.timer = setTimeout(() => this.run(q.trim()), DELAY);
  }

  private async run(q: string): Promise<void> {
    const seq = ++this.seq;
    const kind = this.single();
    this.searching.set(true);
    try {
      this.error.set(null);
      const need = this.need() === 'read' ? undefined : this.need();
      const page = kind
        ? await this.api.search(q, { kind, inactive: kind === 'user', permission: need, limit: SHOWN + this.exclude().length })
        : await this.api.search(q, { permission: need });
      if (seq !== this.seq) return;
      this.found.set(page.items);
      this.asked.set(true);
    } catch (err) {
      if (seq === this.seq) this.error.set(apiError(err).message);
    } finally {
      if (seq === this.seq) this.searching.set(false);
    }
  }
}
