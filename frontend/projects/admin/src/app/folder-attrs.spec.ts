import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { AdminApi, type DirObject, type FolderObj, type SearchQuery } from './admin-api';
import { FolderAttrs } from './folder-attrs';

const o = (id: string, kind: DirObject['kind']) => ({ id, kind, name: id, folder_id: 'staff', permissions: ['read'], created_at: '', updated_at: '' }) as DirObject;
const staff = { ...o('staff', 'folder'), folder_id: 'root', permissions: ['read', 'create'] } as FolderObj;

describe('FolderAttrs', () => {
  it('lists the children in one list, each with its kind, and leads to the create pages with the folder preselected', async () => {
    const api = {
      session: signal(null),
      search: vi.fn(async () => ({ items: [o('engineering', 'folder'), o('alice', 'user'), o('admins', 'group')], next: null, total: 3 })),
    };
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

  it('requests one page of 25 and shows the total from the server (Large folder)', async () => {
    const users = Array.from({ length: 60 }, (_, i) => o(`u${String(i).padStart(2, '0')}`, 'user'));
    const search = vi.fn(async (_q: string, { after, limit = 50 }: SearchQuery) => {
      const from = after ? users.findIndex((u) => u.id === after) + 1 : 0;
      const items = users.slice(from, from + limit);
      return { items, next: from + limit < users.length ? items[items.length - 1].id : null, total: users.length };
    });
    TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: { session: signal(null), search } }] });
    const fixture = TestBed.createComponent(FolderAttrs);
    fixture.componentRef.setInput('obj', staff);
    fixture.detectChanges();
    await new Promise((r) => setTimeout(r));
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    expect(search).toHaveBeenCalledTimes(1);
    // Every state of user, as the folder page lists them (object-query Decision 18).
    expect(search).toHaveBeenCalledWith('', { parent: 'staff', inactive: true, after: undefined, limit: 25 });
    expect(el.querySelectorAll('li.row').length).toBe(25);
    expect(el.querySelector('.list-foot')!.textContent!.trim()).toBe('1–25 of 60');

    // The next page is fetched with the first page's next.
    el.querySelector<HTMLButtonElement>('button[aria-label="Next page"]')!.click();
    await new Promise((r) => setTimeout(r));
    fixture.detectChanges();
    expect(search).toHaveBeenLastCalledWith('', { parent: 'staff', inactive: true, after: 'u24', limit: 25 });
    expect(el.querySelector('.list-foot')!.textContent!.trim()).toBe('26–50 of 60');
  });
});
