import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { Access } from './access';
import { AdminApi, type DirObject, type Effective } from './admin-api';

const staff = { id: 'staff', kind: 'folder', name: 'staff', folder_id: 'root', permissions: ['read', 'acl'], created_at: '', updated_at: '' } as DirObject;

async function check(result: Effective): Promise<string> {
  const api = { session: signal(null), acl: vi.fn(async () => []), effective: vi.fn(async () => result) };
  TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: api }] });
  const fixture = TestBed.createComponent(Access);
  fixture.componentRef.setInput('obj', staff);
  fixture.detectChanges();
  await (fixture.componentInstance as unknown as { check(u: DirObject): Promise<void> }).check({ ...staff, id: 'bob', kind: 'user', name: 'bob' } as DirObject);
  fixture.detectChanges();
  return (fixture.nativeElement as HTMLElement).textContent!.replace(/\s+/g, ' ');
}

describe('Access, Check a user', () => {
  it('explains read from below', async () => {
    const text = await check({ permissions: ['read'], entries: [], read_from_below: true });
    expect(text).toContain('bob holds read');
    expect(text).toContain('read — because bob holds access to objects inside this folder');
  });

  it('says nothing of below when an entry gives read', async () => {
    const text = await check({ permissions: ['read'], entries: [], read_from_below: false });
    expect(text).not.toContain('because');
  });
});
