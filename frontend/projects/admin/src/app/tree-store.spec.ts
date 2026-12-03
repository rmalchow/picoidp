import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { AdminApi, type DirObject, type Session } from './admin-api';
import { TreeStore } from './tree-store';

function f(id: string, kind: DirObject['kind'] = 'folder'): DirObject {
  return { id, kind, name: id, folder_id: null, permissions: ['read'], created_at: '', updated_at: '' } as DirObject;
}

describe('TreeStore', () => {
  it('expands along the path from the first root it meets', async () => {
    const children = vi.fn(async (id: string) => (id === 'staff' ? [f('engineering')] : [f('alice', 'user')]));
    const session = signal<Session | null>({ user: { id: 'c', username: 'carol', display_name: 'Carol', avatar_url: null }, roots: [f('staff'), f('wiki-editors', 'group')], profile_url: '' });
    TestBed.configureTestingModule({ providers: [{ provide: AdminApi, useValue: { session, children } }] });
    const store = TestBed.inject(TreeStore);

    await store.reveal({ id: 'alice', path: [{ id: 'root', name: '/' }, { id: 'staff', name: 'staff' }, { id: 'engineering', name: 'engineering' }] });

    expect([...store.expanded()]).toEqual(['staff', 'engineering']);
    expect(children).toHaveBeenCalledTimes(2);
    expect(store.children().get('engineering')?.map((o) => o.id)).toEqual(['alice']);
    expect(store.selected()).toBe('alice');
  });

  it('expands nothing when no path entry is a root', async () => {
    const children = vi.fn(async () => []);
    const session = signal<Session | null>({ user: { id: 'c', username: 'c', display_name: 'C', avatar_url: null }, roots: [f('wiki-editors', 'group')], profile_url: '' });
    TestBed.configureTestingModule({ providers: [{ provide: AdminApi, useValue: { session, children } }] });
    const store = TestBed.inject(TreeStore);
    await store.reveal({ id: 'wiki-editors', path: [{ id: 'root', name: '/' }] });
    expect(store.expanded().size).toBe(0);
    expect(children).not.toHaveBeenCalled();
  });
});
