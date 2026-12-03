import { ChangeDetectionStrategy, Component, type WritableSignal, inject, input, output } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Icon, type IconName } from '@idp/kit';
import type { DirObject } from './admin-api';
import { KIND_ICON } from './rules';
import { TreeStore } from './tree-store';

/**
 * <idp-tree [nodes]="…" />: one level of the tree, recursing into expanded folders. Navigates by
 * default; with [pick]="true" only folders are offered and a click emits (picked).
 */
@Component({
  selector: 'idp-tree',
  imports: [Icon, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <ul role="group">
      @for (n of shown(); track n.id) {
        <li>
          <div class="row" [class.selected]="!pick() && store.selected() === n.id" [class.inactive]="n.kind === 'user' && !n.active">
            @if (n.kind === 'folder') {
              <button type="button" class="twist" [attr.aria-expanded]="open(n.id)" [attr.aria-label]="(open(n.id) ? 'Collapse ' : 'Expand ') + n.name" (click)="toggle(n.id)">
                <idp-icon [name]="open(n.id) ? 'chevron-down' : 'chevron-right'" />
              </button>
            } @else {
              <span class="twist"></span>
            }
            @if (pick()) {
              <button type="button" class="node" (click)="picked.emit(n)"><idp-icon [name]="icon(n)" /> {{ n.name }}</button>
            } @else {
              <a class="node" [routerLink]="['/objects', n.id]" [attr.aria-current]="store.selected() === n.id ? 'page' : null"><idp-icon [name]="icon(n)" /> {{ n.name }}</a>
            }
          </div>
          @if (n.kind === 'folder' && open(n.id)) {
            @if (store.children().get(n.id); as kids) {
              <idp-tree [nodes]="kids" [pick]="pick()" [expanded]="expanded()" (picked)="picked.emit($event)" />
            }
          }
        </li>
      }
    </ul>
  `,
  styles: `
    ul { list-style: none; margin: 0; padding: 0 0 0 var(--space-3); }
    :host(.top) > ul { padding-left: 0; }
    .row { display: flex; align-items: center; gap: 2px; border-radius: var(--radius-s); }
    .row.selected { background: var(--color-primary-subtle); }
    .row.inactive .node { color: var(--color-text-muted); }
    .twist { flex: none; width: 1.5rem; min-height: 1.5rem; padding: 0; border: 0; background: transparent; color: var(--color-text-muted); }
    .node {
      display: inline-flex; align-items: center; gap: var(--space-2); flex: 1; min-width: 0;
      min-height: 1.75rem; padding: 0 var(--space-2); justify-content: flex-start;
      color: var(--color-text); text-decoration: none; white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
      border: 0; background: transparent; font-weight: 400; border-radius: var(--radius-s);
    }
    .node:hover { background: var(--color-surface-hover); }
  `,
})
export class Tree {
  protected readonly store = inject(TreeStore);
  readonly nodes = input.required<readonly DirObject[]>();
  readonly pick = input(false);
  /** In pick mode the picker keeps its own expansion state, so picking does not change the main tree. */
  readonly expanded = input<WritableSignal<ReadonlySet<string>> | null>(null);
  readonly picked = output<DirObject>();

  protected shown(): readonly DirObject[] {
    return this.pick() ? this.nodes().filter((n) => n.kind === 'folder') : this.nodes();
  }

  protected icon(n: DirObject): IconName {
    return n.kind === 'folder' && this.open(n.id) ? 'folder-open' : KIND_ICON[n.kind];
  }

  protected open(id: string): boolean {
    return (this.expanded() ?? this.store.expanded)().has(id);
  }

  protected toggle(id: string): void {
    const own = this.expanded();
    if (!own) {
      void this.store.toggle(id).catch(() => undefined);
      return;
    }
    const next = new Set(own());
    if (next.has(id)) next.delete(id);
    else {
      next.add(id);
      void this.store.load(id).catch(() => undefined);
    }
    own.set(next);
  }
}
