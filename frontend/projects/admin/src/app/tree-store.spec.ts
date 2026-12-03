import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { AdminApi, type DirObject, type Ref, type Session } from './admin-api';
import { TreeStore } from './tree-store';

function f(id: string, kind: DirObject['kind'] = 'folder', path?: Ref[]): DirObject {
  return { id, kind, name: id, folder_id: null, permissions: ['read'], created_at: '', updated_at: '', path } as DirObject;
}

const way = [{ id: 'root', name: '/' }, { id: 'staff', name: 'staff' }];

function store(roots: DirObject[]) {
  const children = vi.fn(async (id: string) => (id === 'staff' ? [f('engineering')] : [f('alice', 'user')]));
  const object = vi.fn(async (id: string) => f(id));
  const session = signal<Session | null>({ user: { id: 'b', username: 'bob', display_name: 'Bob', avatar_url: null }, roots, profile_url: '' });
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

  it('reveals from the root folder', async () => {
    const { store: s, children } = store([]);
    await s.reveal({ id: 'alice', path: [...way, { id: 'engineering', name: 'engineering' }] });
    expect([...s.expanded()]).toEqual(['root', 'staff', 'engineering']);
    expect(children).toHaveBeenCalledTimes(3);
    expect(s.selected()).toBe('alice');
  });

  it('reveals the root folder itself: nothing expanded, the top selected', async () => {
    const { store: s, children } = store([]);
    await s.reveal({ id: 'root', path: [] });
    expect(s.expanded().size).toBe(0);
    expect(children).not.toHaveBeenCalled();
    expect(s.selected()).toBe('root');
  });
});
