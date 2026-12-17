import { ChangeDetectionStrategy, Component, type WritableSignal, inject, input, output, signal } from '@angular/core';
import { Icon, apiError } from '@idp/shared';
import type { ListObj, Permission } from './admin-api';
import { T } from './i18n';
import { can, displayName } from './rules';
import { TreeStore } from './tree-store';

/**
 * <idp-tree [nodes]="…" [expanded]="…" (picked)="…" />: the picker's folder browser (nodes: folders), one level per
 * component, recursing into expanded folders. Folders lacking `need` are shown but not pickable. A folder
 * whose sub-folders fail to load closes again, the error shown below its level.
 */
@Component({
  selector: 'idp-tree',
  imports: [Icon, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <ul role="group">
      @for (n of nodes(); track n.id) {
        <li>
          <div class="trow">
            <button type="button" class="twist" [attr.aria-expanded]="open(n.id)" [attr.aria-label]="(open(n.id) ? 'admin.tree.collapse' : 'admin.tree.expand') | t: { name: name(n) }" (click)="toggle(n.id)">
              <kit-icon [name]="open(n.id) ? 'chevron-down' : 'chevron-right'" />
            </button>
            <button type="button" class="node kit-k-folder" [disabled]="!pickable(n)" [attr.title]="pickable(n) ? null : (refusal() || ('admin.picker.refusal' | t))" (click)="picked.emit(n)">
              <kit-icon [name]="open(n.id) ? 'folder-open' : 'folder'" /> {{ name(n) }}
            </button>
          </div>
          @if (open(n.id)) {
            @if (store.children().get(n.id); as kids) {
              <idp-tree [nodes]="kids" [expanded]="expanded()" [need]="need()" [refusal]="refusal()" (picked)="picked.emit($event)" />
            }
          }
        </li>
      }
    </ul>
    @if (error(); as e) { <p class="kit-notice bad" role="alert">{{ e }}</p> }
  `,
  styles: `
    ul { list-style: none; margin: 0; padding: 0 0 0 var(--space-4); }
    :host(.top) > ul { padding-left: 0; }
    .trow { display: flex; align-items: center; gap: 2px; }
    .twist { flex: none; width: 1.5rem; min-height: 1.75rem; padding: 0; border: 0; background: transparent; color: var(--color-text-muted); }
    .node {
      flex: 1; min-width: 0; justify-content: flex-start; min-height: 1.75rem; padding: 0 var(--space-2); gap: var(--space-2);
      border: 0; background: transparent; font-weight: 400; border-radius: var(--radius-m);
      white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
    }
    .node kit-icon { color: var(--k); }
    .node:hover:not(:disabled) { background: var(--color-surface-hover); }
    .node:disabled { opacity: 0.5; }
  `,
})
export class Tree {
  protected readonly store = inject(TreeStore);
  readonly nodes = input.required<readonly ListObj[]>();
  /** The picker's own expansion state, so browsing does not change the folder pages' tree. */
  readonly expanded = input.required<WritableSignal<ReadonlySet<string>>>();
  /** The permission a pickable folder must carry. */
  readonly need = input<Permission>('read');
  /** Tooltip of a folder lacking `need`; "You may not pick this folder" when unset. */
  readonly refusal = input('');
  readonly picked = output<ListObj>();
  protected readonly error = signal<string | null>(null);

  protected name(n: ListObj): string {
    return displayName(n);
  }

  protected pickable(n: ListObj): boolean {
    return can(n, this.need());
  }

  protected open(id: string): boolean {
    return this.expanded()().has(id);
  }

  protected toggle(id: string): void {
    const own = this.expanded();
    const next = new Set(own());
    if (!next.delete(id)) {
      next.add(id);
      this.error.set(null);
      this.store.load(id).catch((err) => {
        this.error.set(apiError(err).message);
        own.update((s) => new Set([...s].filter((x) => x !== id)));
      });
    }
    own.set(next);
  }
}
