import {
  ChangeDetectionStrategy, Component, type ElementRef, afterNextRender, computed, inject, input, linkedSignal, output, signal, viewChild,
} from '@angular/core';
import { Dismiss, Icon, apiError, debounced } from '@idp/shared';
import { AdminApi, type Kind, type ListObj, type Permission, type SearchQuery } from './admin-api';
import { Chip } from './chip';
import { T, t } from './i18n';
import { Tree } from './tree';
import { TreeStore } from './tree-store';

const SHOWN = 20;
/** With listedIn: at most this many pages of 100 candidates per kind. */
const PAGES = 5;
const KIND_ORDER: Record<Kind, number> = { folder: 0, group: 1, user: 2, client: 3 };

/** Results in the server's order, but objects of the same name together and in one kind order (folder, group, user, client). */
export function kindSorted<T extends { name: string; kind: Kind }>(items: readonly T[]): T[] {
  const first = new Map<string, number>();
  items.forEach((o, i) => first.has(o.name) || first.set(o.name, i));
  return [...items].sort((a, b) => first.get(a.name)! - first.get(b.name)! || KIND_ORDER[a.kind] - KIND_ORDER[b.kind]);
}

/**
 * Picks a second object (design Decision 5, 9, 10), a searchable dropdown: results open on focus, before
 * any typing, and follow the text as it is typed (debounced); one search per kind of `kinds`, inactive
 * users included, only objects carrying `need`, at most SHOWN; results as chips; folders also from the
 * tree behind "Browse" (floating over the page, or inline where `browse` opens it from the start). A click outside, Escape or Tab away closes the results (Dismiss).
 */
@Component({
  selector: 'idp-picker',
  imports: [Chip, Icon, T, Tree],
  hostDirectives: [Dismiss],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <label class="visually-hidden" [for]="fieldId">{{ shownLabel() }}</label>
    <div class="bar">
      <div class="kit-search kit-search-field">
        <kit-icon name="search" />
        <input #field [id]="fieldId" type="search" maxlength="100" autocomplete="off" [value]="q()" (input)="type($event)" (focus)="focused()" [placeholder]="placeholder() || shownLabel()" />
        @if (asked()) {
          <ul class="results">
            @for (o of results(); track o.id) {
              <li><button type="button" class="pick" (mousedown)="$event.preventDefault()" (click)="choose(o)"><idp-chip [obj]="o" [link]="false" /></button></li>
            } @empty {
              @if (!searching()) { <li class="none">{{ (!q().trim() && emptyText()) || ('admin.search.nothing_found' | t) }}</li> }
            }
          </ul>
        }
      </div>
      @if (kinds().includes('folder') && browsable()) {
        <button type="button" class="kit-btn ghost" [attr.aria-expanded]="browsing()" (click)="browsing.set(!browsing())">
          <kit-icon [name]="browsing() ? 'folder-open' : 'folder'" /> {{ 'admin.picker.browse' | t }}
        </button>
      }
    </div>
    @if (error(); as e) { <p class="kit-notice bad" role="alert">{{ e }}</p> }
    @if (browsing()) {
      <div class="tree" [class.float]="!browse()">
        <idp-tree class="top" [nodes]="store.nodes()" [expanded]="expanded" [need]="need()" [refusal]="refusal() || ('admin.picker.refusal' | t)" (picked)="choose($event)" />
      </div>
    }
  `,
  styles: `
    :host { display: block; position: relative; min-width: 0; }
    .bar { display: flex; gap: var(--space-2); align-items: center; }
    .bar .kit-search-field { max-width: none; }
    .results, .tree {
      padding: var(--space-1); max-height: 18rem; overflow: auto;
      background: var(--color-surface-raised); border: 1px solid var(--color-border); border-radius: var(--radius-l);
    }
    .tree { margin: var(--space-2) 0 0; }
    /* Opened by "Browse": an overlay like the results, so the form below does not move. */
    .tree.float { position: absolute; top: 100%; left: 0; width: min(28rem, 100%); z-index: 40; box-shadow: var(--shadow-pop); margin-top: var(--space-1); }
    /* An overlay under the field, as wide as it: opening it moves nothing. */
    .results { position: absolute; top: calc(100% + var(--space-1)); left: 0; right: 0; z-index: 40; margin: 0; list-style: none; box-shadow: var(--shadow-pop); }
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
  /** The field's label; "Search" when unset. */
  readonly label = input('');
  protected shownLabel(): string {
    return this.label() || t('admin.common.search');
  }
  /** The field's placeholder; the label when unset ("Add…" in the add rows that end a list). */
  readonly placeholder = input('');
  /** The permission the picked object must carry (sent as `permission`; tree folders without it are disabled). */
  readonly need = input<Permission>('read');
  /** Tooltip of a folder lacking `need`; "You may not pick this folder" when unset. */
  readonly refusal = input('');
  /** Ids not to offer. */
  readonly exclude = input<readonly string[]>([]);
  /**
   * The related objects not to offer, on every page of their list (a client's principals, a group's members, a user's
   * groups): which of the candidates this filter lists (`principal_of`, `member_of`, `member`) is asked after each page
   * of them (object-query Decision 17).
   */
  readonly listedIn = input<Pick<SearchQuery, 'principal_of' | 'member_of' | 'member'> | null>(null);
  /** Offer "Browse" (the folder tree) when folders may be picked. */
  readonly browsable = input(true);
  /** The tree open from the start (the move dialog). */
  readonly browse = input(false);
  /** Shown when nothing is found for an empty query. */
  readonly emptyText = input('');
  /** Focus the search field when shown. */
  readonly autofocus = input(false);
  /** Several picks in a row: after a pick the field empties and the results stay open. */
  readonly multi = input(false);
  private readonly field = viewChild.required<ElementRef<HTMLInputElement>>('field');
  readonly picked = output<ListObj>();
  protected readonly fieldId = `picker-${++Picker.seq}`;
  protected readonly q = signal('');
  private readonly found = signal<ListObj[]>([]);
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
  private seq = 0;
  private readonly debounce = debounced((q: string) => this.run(q));

  constructor() {
    inject(Dismiss).dismissed.subscribe(() => {
      if (this.asked()) this.close();
      if (!this.browse()) this.browsing.set(false);
    });
    afterNextRender(() => {
      if (this.autofocus()) this.field().nativeElement.focus();
    });
  }

  /** A pick: emitted; the field empties and the results close (stay, emptied, for `multi`). */
  protected choose(o: ListObj): void {
    this.picked.emit(o);
    this.debounce.cancel();
    this.q.set('');
    this.seq++;
    this.searching.set(false);
    if (this.multi()) {
      this.field().nativeElement.focus();
      void this.run('');
    } else {
      this.close();
      if (!this.browse()) this.browsing.set(false);
    }
  }

  protected close(): void {
    this.debounce.cancel();
    this.seq++;
    this.searching.set(false);
    this.found.set([]);
    this.asked.set(false);
  }

  protected focused(): void {
    if (!this.asked()) void this.run(this.q().trim());
  }

  protected type(e: Event): void {
    const q = (e.target as HTMLInputElement).value;
    this.q.set(q);
    this.searching.set(true);
    this.debounce.call(q.trim());
  }

  private async run(q: string): Promise<void> {
    const seq = ++this.seq;
    this.searching.set(true);
    try {
      this.error.set(null);
      const need = this.need() === 'read' ? undefined : this.need();
      const of = this.listedIn();
      const want = SHOWN + this.exclude().length;
      const pages = await Promise.all(
        this.kinds().map(async (kind) => {
          const inactive = kind === 'user';
          // listedIn: a page of candidates, then which of them the list names (`id` takes at most 100), exact at
          // any list size; further pages while too few are left.
          const out: ListObj[] = [];
          let after: string | undefined;
          let n = 0;
          do {
            const page = await this.api.search(q, { kinds: [kind], inactive, permission: need, after, limit: of ? 100 : Math.min(200, want) });
            const ids = page.items.map((o) => o.id);
            const listed = of && ids.length ? (await this.api.search('', { ...of, ids, kinds: [kind], inactive, limit: ids.length })).items.map((o) => o.id) : [];
            out.push(...page.items.filter((o) => !listed.includes(o.id)));
            after = page.next ?? undefined;
          } while (of && after && out.length < want && ++n < PAGES);
          return out;
        }),
      );
      if (seq !== this.seq) return;
      const items = pages.flat();
      this.found.set(pages.length > 1 ? items.sort((a, b) => a.name.localeCompare(b.name)) : items);
      this.asked.set(true);
    } catch (err) {
      if (seq === this.seq) this.error.set(apiError(err).message);
    } finally {
      if (seq === this.seq) this.searching.set(false);
    }
  }
}
