import { Injectable, computed, inject, signal } from '@angular/core';
import { AdminApi, type DirObject, type Ref } from './admin-api';

/** The directory tree: the caller's roots, loaded folder children and expanded folders (design Decision 5). */
@Injectable({ providedIn: 'root' })
export class TreeStore {
  private readonly api = inject(AdminApi);
  readonly roots = computed(() => this.api.session()?.roots ?? []);
  readonly children = signal<ReadonlyMap<string, DirObject[]>>(new Map());
  readonly expanded = signal<ReadonlySet<string>>(new Set());
  readonly selected = signal<string | null>(null);

  /** Loads a folder's children (once, until invalidated). */
  async load(id: string, force = false): Promise<DirObject[]> {
    const have = this.children().get(id);
    if (have && !force) return have;
    const items = await this.api.children(id);
    this.children.update((m) => new Map(m).set(id, items));
    return items;
  }

  async expand(id: string): Promise<void> {
    this.expanded.update((s) => new Set(s).add(id));
    await this.load(id);
  }

  collapse(id: string): void {
    this.expanded.update((s) => {
      const n = new Set(s);
      n.delete(id);
      return n;
    });
  }

  toggle(id: string): Promise<void> {
    if (this.expanded().has(id)) {
      this.collapse(id);
      return Promise.resolve();
    }
    return this.expand(id);
  }

  /** Selects obj and expands the tree along its path, from the first path entry that is a root. */
  async reveal(obj: { id: string; path?: Ref[] }): Promise<void> {
    this.selected.set(obj.id);
    const path = obj.path ?? [];
    const roots = new Set(this.roots().map((r) => r.id));
    const start = path.findIndex((p) => roots.has(p.id));
    if (start < 0) return;
    for (const p of path.slice(start)) await this.expand(p.id);
  }

  /** Reloads the given folders where loaded (a never-loaded folder costs nothing); a root's change reloads the session. */
  async invalidate(...folderIds: (string | null | undefined)[]): Promise<void> {
    const loaded = this.children();
    await Promise.all(
      folderIds.filter((id): id is string => !!id && loaded.has(id)).map((id) => this.load(id, true).catch(() => undefined)),
    );
  }

  /** After obj itself changed (renamed, moved, deleted): its folder, and the roots when it is one. */
  async changed(obj: { id: string; folder_id: string | null }, ...more: (string | null | undefined)[]): Promise<void> {
    const isRoot = this.roots().some((r) => r.id === obj.id);
    await Promise.all([
      this.invalidate(obj.folder_id, ...more),
      isRoot ? this.api.loadSession().catch(() => undefined) : Promise.resolve(),
    ]);
  }
}
