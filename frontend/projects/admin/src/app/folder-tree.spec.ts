import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { AdminApi, type DirObject } from './admin-api';
import { FolderTree } from './folder-tree';
import { TreeStore } from './tree-store';

const f = (id: string) => ({ id, kind: 'folder', name: id, folder_id: null, permissions: ['read'], created_at: '', updated_at: '' }) as DirObject;

function setup() {
  const api = { session: signal(null), children: vi.fn(async (id: string) => (id === 'staff' ? [f('engineering')] : [])), object: vi.fn() };
  TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: api }] });
  const store = TestBed.inject(TreeStore);
  const nav = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
  const fixture = TestBed.createComponent(FolderTree);
  fixture.componentRef.setInput('nodes', [f('staff')]);
  fixture.detectChanges();
  TestBed.tick();
  return { store, nav, fixture, el: fixture.nativeElement as HTMLElement };
}

describe('FolderTree', () => {
  it('the first top folder starts open', () => {
    const { store } = setup();
    expect(store.expanded().has('staff')).toBe(true);
  });

  it('a click on the name opens the folder and toggles it', () => {
    const { store, nav, el } = setup();
    el.querySelector<HTMLAnchorElement>('a.node')!.click();
    expect(nav).toHaveBeenCalledWith(['/objects', 'staff', 'attributes']);
    expect(store.expanded().has('staff')).toBe(false);
    el.querySelector<HTMLAnchorElement>('a.node')!.click();
    expect(store.expanded().has('staff')).toBe(true);
  });

  it('the chevron only toggles', () => {
    const { store, nav, el } = setup();
    el.querySelector<HTMLButtonElement>('button.twist')!.click();
    expect(store.expanded().has('staff')).toBe(false);
    expect(nav).not.toHaveBeenCalled();
  });
});
