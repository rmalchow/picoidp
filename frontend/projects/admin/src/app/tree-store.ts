import { Injectable, computed, effect, inject, signal, untracked } from '@angular/core';
import { AdminApi, type DirObject } from './admin-api';

/**
 * The picker's folder tree (design Decision 5): it starts at the root folder (`top`), which every caller
 * with roots can read because read extends upwards (read-upwards Decision 7), and opens on load
 * along the path to each of the caller's roots. Also: loaded sub-folders and expanded folders.
 */
@Injectable({ providedIn: 'root' })
export class TreeStore {
  private readonly api = inject(AdminApi);
  readonly roots = computed(() => this.api.session()?.roots ?? []);
  /** The root folder; null without roots (nothing to administer). */
  readonly top = signal<DirObject | null>(null);
  /** The tree's top level: the root folder, or nothing. */
  readonly nodes = computed(() => {
    const t = this.top();
    return t ? [t] : [];
  });
  readonly children = signal<ReadonlyMap<string, DirObject[]>>(new Map());
  readonly expanded = signal<ReadonlySet<string>>(new Set());

  constructor() {
    effect(() => {
      const roots = this.roots();
      untracked(() => void this.start(roots).catch(() => undefined));
    });
  }

  /** Sets the top from the first root's path (or the root itself when it is the root folder) and opens the way to each root. */
  async start(roots: readonly DirObject[]): Promise<void> {
    const first = roots[0];
    if (!first) {
      this.top.set(null);
      return;
    }
    const id = first.path?.[0]?.id ?? first.id;
    const have = this.top();
    this.top.set(id === first.id ? first : have?.id === id ? have : await this.api.object(id));
    for (const r of roots) for (const p of r.path ?? []) await this.expand(p.id);
  }

  /**
   * Loads a folder's sub-folders (once, until invalidated): folders come first in the listing, so pages
   * are requested until one holds another kind or none follows (folder-children-pagination Decision 7).
   */
  async load(id: string, force = false): Promise<DirObject[]> {
    const have = this.children().get(id);
    if (have && !force) return have;
    const folders: DirObject[] = [];
    let after: string | undefined;
    for (;;) {
      const page = await this.api.children(id, after);
      folders.push(...page.items.filter((o) => o.kind === 'folder'));
      if (!page.next || page.items.some((o) => o.kind !== 'folder')) break;
      after = page.next;
    }
    this.children.update((m) => new Map(m).set(id, folders));
    return folders;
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

  /** Reloads the given folders where loaded (a never-loaded folder costs nothing). */
  async invalidate(...folderIds: (string | null | undefined)[]): Promise<void> {
    const loaded = this.children();
    await Promise.all(
      folderIds.filter((id): id is string => !!id && loaded.has(id)).map((id) => this.load(id, true).catch(() => undefined)),
    );
  }

  /** After obj itself changed (renamed, moved, deleted): its folder, the session when it is a root, the top when it is the root folder. */
  async changed(obj: { id: string; folder_id: string | null }, ...more: (string | null | undefined)[]): Promise<void> {
    const isRoot = this.roots().some((r) => r.id === obj.id);
    const isTop = this.top()?.id === obj.id;
    await Promise.all([
      this.invalidate(obj.folder_id, ...more),
      isRoot ? this.api.loadSession().catch(() => undefined) : Promise.resolve(),
      isTop ? this.api.object(obj.id).then((o) => this.top.set(o), () => undefined) : Promise.resolve(),
    ]);
  }
}
