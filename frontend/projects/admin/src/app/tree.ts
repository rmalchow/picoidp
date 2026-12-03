import { ChangeDetectionStrategy, Component, type WritableSignal, inject, input, output } from '@angular/core';
import { Icon } from '@idp/kit';
import type { DirObject, Permission } from './admin-api';
import { can, displayName } from './rules';
import { TreeStore } from './tree-store';

/**
 * <idp-tree [nodes]="…" [expanded]="…" (picked)="…" />: the picker's folder browser, one level per
 * component, recursing into expanded folders. Folders lacking `need` are shown but not pickable.
 */
@Component({
  selector: 'idp-tree',
  imports: [Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <ul role="group">
      @for (n of folders(); track n.id) {
        <li>
          <div class="trow">
            <button type="button" class="twist" [attr.aria-expanded]="open(n.id)" [attr.aria-label]="(open(n.id) ? 'Collapse ' : 'Expand ') + name(n)" (click)="toggle(n.id)">
              <idp-icon [name]="open(n.id) ? 'chevron-down' : 'chevron-right'" />
            </button>
            <button type="button" class="node k-folder" [disabled]="!pickable(n)" [attr.title]="pickable(n) ? null : refusal()" (click)="picked.emit(n)">
              <idp-icon [name]="open(n.id) ? 'folder-open' : 'folder'" /> {{ name(n) }}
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
    .node idp-icon { color: var(--k); }
    .node:hover:not(:disabled) { background: var(--color-surface-hover); }
    .node:disabled { opacity: 0.5; }
  `,
})
export class Tree {
  protected readonly store = inject(TreeStore);
  readonly nodes = input.required<readonly DirObject[]>();
  /** The picker's own expansion state, so browsing does not change the folder pages' tree. */
  readonly expanded = input.required<WritableSignal<ReadonlySet<string>>>();
  /** The permission a pickable folder must carry. */
  readonly need = input<Permission>('read');
  readonly refusal = input('You may not pick this folder');
  readonly picked = output<DirObject>();

  protected folders(): readonly DirObject[] {
    return this.nodes().filter((n) => n.kind === 'folder');
  }

  protected name(n: DirObject): string {
    return displayName(n);
  }

  protected pickable(n: DirObject): boolean {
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
      void this.store.load(id).catch(() => undefined);
    }
    own.set(next);
  }
}
