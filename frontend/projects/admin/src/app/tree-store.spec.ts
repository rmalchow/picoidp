import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { AdminApi, type DirObject, type ListObj, type Page, type Ref, type SearchQuery, type Session } from './admin-api';
import { TreeStore } from './tree-store';

function f(id: string, kind: DirObject['kind'] = 'folder', path?: Ref[]): DirObject {
  return { id, kind, name: id, folder_id: null, permissions: ['read'], created_at: '', updated_at: '', path } as DirObject;
}

const way = [{ id: 'root', name: '/' }, { id: 'staff', name: 'staff' }];

function store(roots: DirObject[]) {
  const search = vi.fn(async (_q: string, o: SearchQuery): Promise<Page<ListObj>> => ({
    items: o.parent === 'staff' ? [f('engineering')] : [f('qa')],
    next: null,
    total: 1,
  }));
  const object = vi.fn(async (id: string) => f(id));
  const session = signal<Session | null>({ user: { id: 'b', username: 'bob', display_name: 'Bob', avatar_url: null }, roots, profile_url: '', version: 'dev' });
  TestBed.configureTestingModule({ providers: [{ provide: AdminApi, useValue: { session, search, object } }] });
  return { store: TestBed.inject(TreeStore), search, object };
}

describe('TreeStore', () => {
  it('starts at the root folder from the first root and opens the way to each root', async () => {
    const roots = [f('engineering', 'folder', way), f('wiki-editors', 'group', [way[0]])];
    const { store: s, object } = store(roots);
    await s.start(roots);
    expect(object).toHaveBeenCalledWith('root');
    expect(s.nodes().map((o) => o.id)).toEqual(['root']);
    expect([...s.expanded()]).toEqual(['root', 'staff']);
  });

  it('takes a root that is the root folder as the top, without a request', async () => {
    const roots = [f('root', 'folder', [])];
    const { store: s, object } = store(roots);
    await s.start(roots);
    expect(s.top()?.id).toBe('root');
    expect(object).not.toHaveBeenCalled();
    expect(s.expanded().size).toBe(0);
  });

  it('has no tree without roots', async () => {
    const { store: s } = store([]);
    await s.start([]);
    expect(s.nodes()).toEqual([]);
  });

  it("loads a folder's sub-folders with one search for folders only, caching them", async () => {
    const { store: s, search } = store([]);
    expect((await s.load('eng')).map((o) => o.id)).toEqual(['qa']);
    expect(search).toHaveBeenCalledTimes(1);
    expect(search).toHaveBeenCalledWith('', { parent: 'eng', kinds: ['folder'], after: undefined, limit: 200 });
    expect(s.children().get('eng')!.map((o) => o.id)).toEqual(['qa']);
    await s.load('eng');
    expect(search).toHaveBeenCalledTimes(1);
  });

  it('follows next to the last page (Many sub-folders in the tree)', async () => {
    const { store: s, search } = store([]);
    const folders = Array.from({ length: 260 }, (_, i) => f(`f${String(i).padStart(3, '0')}`));
    search
      .mockResolvedValueOnce({ items: folders.slice(0, 200), next: 'f199', total: 260 })
      .mockResolvedValueOnce({ items: folders.slice(200), next: null, total: 260 });
    const got = await s.load('staff');
    expect(search).toHaveBeenCalledTimes(2);
    expect(search).toHaveBeenLastCalledWith('', { parent: 'staff', kinds: ['folder'], after: 'f199', limit: 200 });
    expect(got.length).toBe(260);
  });
});
