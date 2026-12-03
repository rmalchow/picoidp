import { ChangeDetectionStrategy, Component, effect, inject, input, untracked } from '@angular/core';
import { Router } from '@angular/router';
import { Icon } from '@idp/kit';
import type { DirObject } from './admin-api';
import { displayName } from './rules';
import { TreeStore } from './tree-store';

/**
 * <idp-folder-tree [nodes]="store.nodes()" />: the folders-only tree of folder pages (design Decision 1),
 * over the shared TreeStore. A click on a folder's name opens its page and toggles it; the chevron only
 * toggles.
 */
@Component({
  selector: 'idp-folder-tree',
  imports: [Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <ul [attr.role]="top() ? 'tree' : 'group'" [attr.aria-label]="top() ? 'Folders' : null">
      @for (n of folders(); track n.id) {
        <li role="treeitem" [attr.aria-expanded]="open(n.id)" [attr.aria-selected]="store.selected() === n.id">
          <div class="trow" [class.on]="store.selected() === n.id">
            @if (leaf(n.id)) {
              <span class="twist" aria-hidden="true"></span>
            } @else {
              <button type="button" class="twist" tabindex="-1" [attr.aria-label]="(open(n.id) ? 'Collapse ' : 'Expand ') + name(n)" (click)="toggle(n.id)">
                <idp-icon [name]="open(n.id) ? 'chevron-down' : 'chevron-right'" />
              </button>
            }
            <a class="node" [href]="'/admin/objects/' + n.id + '/attributes'" [attr.aria-current]="store.selected() === n.id ? 'page' : null" (click)="select($event, n)">
              <idp-icon [name]="open(n.id) ? 'folder-open' : 'folder'" /> <span>{{ name(n) }}</span>
            </a>
          </div>
          @if (open(n.id)) {
            @if (store.children().get(n.id); as kids) {
              <idp-folder-tree [nodes]="kids" [top]="false" />
            }
          }
        </li>
      }
    </ul>
  `,
  styles: `
    ul { list-style: none; margin: 0; padding: 0 0 0 var(--space-4); }
    ul[role='tree'] { padding-left: 0; }
    .trow { display: flex; align-items: center; gap: 2px; border-radius: var(--radius-m); }
    .trow:hover { background: var(--color-surface-hover); }
    .trow.on { background: var(--color-primary-subtle); }
    .trow.on .node { color: var(--color-primary); font-weight: 500; }
    .twist { flex: none; width: 1.5rem; min-height: 2rem; padding: 0; border: 0; background: transparent; color: var(--color-text-muted); }
    .twist:hover { background: transparent; color: var(--color-text); }
    .node {
      display: flex; align-items: center; gap: var(--space-2); flex: 1; min-width: 0; min-height: 2rem; padding-right: var(--space-2);
      color: var(--color-text); text-decoration: none; border-radius: var(--radius-m);
    }
    .node span { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
    .node idp-icon { color: var(--kind-folder); }
  `,
})
export class FolderTree {
  protected readonly store = inject(TreeStore);
  private readonly router = inject(Router);
  readonly nodes = input.required<readonly DirObject[]>();
  readonly top = input(true);
  private opened = false;

  constructor() {
    // The root folder starts open, so its folders show (design Decision 1).
    effect(() => {
      const first = this.top() ? this.nodes()[0] : undefined;
      if (!first || this.opened) return;
      this.opened = true;
      untracked(() => void this.store.expand(first.id).catch(() => undefined));
    });
    // The shown folders' children are loaded, so a folder without subfolders shows no chevron.
    effect(() => {
      const ids = this.folders().map((n) => n.id);
      untracked(() => {
        const have = this.store.children();
        for (const id of ids) if (!have.has(id)) void this.store.load(id).catch(() => undefined);
      });
    });
  }

  /** Known to hold no folder (its children loaded). */
  protected leaf(id: string): boolean {
    const kids = this.store.children().get(id);
    return !!kids && !kids.some((k) => k.kind === 'folder');
  }

  protected folders(): readonly DirObject[] {
    return this.nodes().filter((n) => n.kind === 'folder');
  }

  protected name(n: DirObject): string {
    return displayName(n);
  }

  protected open(id: string): boolean {
    return this.store.expanded().has(id);
  }

  protected toggle(id: string): void {
    void this.store.toggle(id).catch(() => undefined);
  }

  /** The name: open the folder's page and toggle it (a modified click keeps the browser's behaviour). */
  protected select(e: MouseEvent, n: DirObject): void {
    if (e.button !== 0 || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    this.toggle(n.id);
    void this.router.navigate(['/objects', n.id, 'attributes']);
  }
}
