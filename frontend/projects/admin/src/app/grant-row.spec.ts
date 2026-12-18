import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { AdminApi, type DirObject } from './admin-api';
import { GrantRow } from './grant-row';
import type { AccessView } from './rules';

const o = (name: string, kind: DirObject['kind'], permissions: DirObject['permissions'] = []) =>
  ({ id: name, kind, name, folder_id: 'root', permissions, created_at: '', updated_at: '' }) as DirObject;
const sales = o('sales', 'folder', ['read', 'admin', 'acl']);

function setup(obj: DirObject, view: AccessView) {
  const grant = vi.fn(async () => undefined);
  const empty = vi.fn(async () => ({ items: [], next: null, total: 0 }));
  TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: { session: signal(null), grant, search: empty, object: vi.fn() } }] });
  const fixture = TestBed.createComponent(GrantRow);
  fixture.componentRef.setInput('obj', obj);
  fixture.componentRef.setInput('view', view);
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const pick = (x: DirObject) => {
    (fixture.componentInstance as unknown as { pick(x: DirObject): void }).pick(x);
    fixture.detectChanges();
  };
  const tick = (p: string) => {
    el.querySelector<HTMLButtonElement>('.perm-btn')!.click();
    fixture.detectChanges();
    const box = [...el.querySelectorAll<HTMLLabelElement>('.perm-opt')].find((l) => l.querySelector('strong')!.textContent === p)!.querySelector('input')!;
    box.checked = true;
    box.dispatchEvent(new Event('change'));
    fixture.detectChanges();
  };
  const grantBtn = () => el.querySelector<HTMLButtonElement>('.grant-foot .primary');
  return { el, pick, tick, grantBtn, grant };
}

describe('GrantRow', () => {
  it('Outgoing: the object stands as principal; nothing to grant before a target is picked', () => {
    const { el, grantBtn } = setup(o('erin', 'user'), 'outgoing');
    expect(el.querySelector('.idp-acl-who idp-chip')!.textContent).toMatch(/erin\s*this user/);
    expect(el.querySelector('.idp-acl-on idp-picker')).not.toBeNull();
    expect(el.querySelector<HTMLButtonElement>('.perm-btn')!.disabled).toBe(true);
    expect(grantBtn()).toBeNull();
  });

  it('Incoming: permissions before the pick, Grant disabled until a principal is picked', () => {
    const { el, tick, grantBtn } = setup(sales, 'incoming');
    expect(el.querySelector('.idp-acl-on idp-chip')!.textContent).toContain('sales');
    tick('read');
    expect(grantBtn()!.disabled).toBe(true);
    expect(el.querySelector('.hint')!.textContent).toContain('Pick whom to grant to.');
  });

  it('Add and Cancel appear once one thing is chosen; Add stays disabled and says what is missing', () => {
    const { el, pick, tick, grantBtn } = setup(sales, 'incoming');
    expect(el.querySelector('.grant-foot')).toBeNull();
    tick('read');
    expect(el.querySelector('.grant-foot')).not.toBeNull();
    expect(grantBtn()!.textContent).toContain('Add');
    expect(grantBtn()!.disabled).toBe(true);
    expect(el.querySelector('.hint')!.textContent).toContain('Pick whom to grant to.');
    pick(o('sales-team', 'group'));
    expect(grantBtn()!.disabled).toBe(false);
    expect(el.querySelector('.hint')).toBeNull();
  });

  it('Grant disabled with no permission ticked', () => {
    const { el, pick, grantBtn } = setup(sales, 'incoming');
    pick(o('sales-team', 'group'));
    expect(grantBtn()!.disabled).toBe(true);
    expect(el.querySelector('.hint')!.textContent).toContain('Pick at least one permission.');
  });

  it('Grant enabled for a valid entry, recursive by default on a folder', async () => {
    const { el, pick, tick, grantBtn, grant } = setup(sales, 'incoming');
    pick(o('sales-team', 'group'));
    tick('admin');
    expect(el.querySelector('.hint')).toBeNull();
    expect(grantBtn()!.disabled).toBe(false);
    grantBtn()!.click();
    await new Promise((r) => setTimeout(r));
    expect(grant).toHaveBeenCalledWith('sales', 'sales-team', 'admin', true);
  });

  it('Outgoing: picking another target clears the ticked permissions', () => {
    const { el, pick, tick, grantBtn } = setup(o('erin', 'user'), 'outgoing');
    pick(sales);
    tick('read');
    expect(grantBtn()!.disabled).toBe(false);
    el.querySelector<HTMLButtonElement>('.idp-acl-on .kit-btn.icon')!.click();
    pick(o('wiki', 'client', ['read', 'acl']));
    expect(grantBtn()!.disabled).toBe(true);
    expect(el.querySelector('.perm-btn')!.textContent).toContain('Permissions');
  });
});
