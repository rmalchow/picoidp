import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { AdminApi, type DirObject, type FolderObj } from './admin-api';
import { FolderAttrs, pageOf } from './folder-attrs';

const o = (id: string, kind: DirObject['kind']) => ({ id, kind, name: id, folder_id: 'staff', permissions: ['read'], created_at: '', updated_at: '' }) as DirObject;
const staff = { ...o('staff', 'folder'), folder_id: 'root', permissions: ['read', 'create'] } as FolderObj;

describe('pageOf', () => {
  it('cuts pages by offset, the last without a cursor', () => {
    const all = ['a', 'b', 'c'];
    expect(pageOf(all, undefined, 2)).toEqual({ items: ['a', 'b'], next: '2', total: 3 });
    expect(pageOf(all, '2', 2)).toEqual({ items: ['c'], next: null, total: 3 });
  });
});

describe('FolderAttrs', () => {
  it('lists the children in one list, each with its kind, and leads to the create pages with the folder preselected', async () => {
    const api = { session: signal(null), children: vi.fn(async () => [o('engineering', 'folder'), o('alice', 'user'), o('admins', 'group')]) };
    TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: api }] });
    const fixture = TestBed.createComponent(FolderAttrs);
    fixture.componentRef.setInput('obj', staff);
    fixture.detectChanges();
    await new Promise((r) => setTimeout(r));
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    expect(el.querySelectorAll('.group-label').length).toBe(0);
    const rows = [...el.querySelectorAll('li.row')].map((r) => r.textContent!.replace(/\s+/g, ' '));
    expect(rows.length).toBe(3);
    expect(rows[1]).toContain('user');
    expect(el.querySelector('idp-pager')).not.toBeNull();
    expect(el.querySelectorAll('.add-row a').length).toBe(0); // the menu opens on "New ▾"
    el.querySelector<HTMLButtonElement>('.add-row .pop > button')!.click();
    fixture.detectChanges();
    const links = [...el.querySelectorAll<HTMLAnchorElement>('.add-row a')].map((a) => a.getAttribute('href'));
    expect(links).toContain('/users/new?folder=staff');
    expect(links.length).toBe(4);
  });
});
