import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { AdminApi, type DirObject, type Page, type Ref, type Session } from './admin-api';
import { TreeStore } from './tree-store';

function f(id: string, kind: DirObject['kind'] = 'folder', path?: Ref[]): DirObject {
  return { id, kind, name: id, folder_id: null, permissions: ['read'], created_at: '', updated_at: '', path } as DirObject;
}

const way = [{ id: 'root', name: '/' }, { id: 'staff', name: 'staff' }];

function store(roots: DirObject[]) {
  const children = vi.fn(async (id: string, _after?: string): Promise<Page<DirObject>> => ({
    items: id === 'staff' ? [f('engineering')] : [f('alice', 'user')],
    next: null,
    total: 1,
  }));
  const object = vi.fn(async (id: string) => f(id));
  const session = signal<Session | null>({ user: { id: 'b', username: 'bob', display_name: 'Bob', avatar_url: null }, roots, profile_url: '', version: 'dev' });
  TestBed.configureTestingModule({ providers: [{ provide: AdminApi, useValue: { session, children, object } }] });
  return { store: TestBed.inject(TreeStore), children, object };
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

  it('loads a folder in one request when its first page ends in another kind, caching folders only', async () => {
    const { store: s, children } = store([]);
    children.mockResolvedValueOnce({ items: [f('qa'), f('alice', 'user')], next: 'alice', total: 60 });
    expect((await s.load('eng')).map((o) => o.id)).toEqual(['qa']);
    expect(children).toHaveBeenCalledTimes(1);
    expect(s.children().get('eng')!.map((o) => o.id)).toEqual(['qa']);
  });

  it('follows next while a page holds folders alone (Many sub-folders in the tree)', async () => {
    const { store: s, children } = store([]);
    const folders = Array.from({ length: 60 }, (_, i) => f(`f${String(i).padStart(2, '0')}`));
    const users = Array.from({ length: 40 }, (_, i) => f(`u${i}`, 'user'));
    children
      .mockResolvedValueOnce({ items: folders.slice(0, 50), next: 'f49', total: 160 })
      .mockResolvedValueOnce({ items: [...folders.slice(50), ...users], next: 'u39', total: 160 });
    const got = await s.load('staff');
    expect(children).toHaveBeenCalledTimes(2);
    expect(children).toHaveBeenLastCalledWith('staff', 'f49');
    expect(got.length).toBe(60);
    expect(got.every((o) => o.kind === 'folder')).toBe(true);
  });
});
