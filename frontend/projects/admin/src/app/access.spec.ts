import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { Access, groupEntries, incomingOrder, revokeQuestion } from './access';
import { type AclEntry, AdminApi, type DirObject, type Effective } from './admin-api';

const staff = { id: 'staff', kind: 'folder', name: 'staff', folder_id: 'root', permissions: ['read', 'acl'], created_at: '', updated_at: '' } as DirObject;

async function check(result: Effective): Promise<string> {
  const api = { session: signal(null), acl: vi.fn(async () => []), effective: vi.fn(async () => result) };
  TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: api }] });
  const fixture = TestBed.createComponent(Access);
  fixture.componentRef.setInput('obj', staff);
  fixture.componentRef.setInput('views', ['incoming']);
  fixture.detectChanges();
  await (fixture.componentInstance as unknown as { check(u: DirObject): Promise<void> }).check({ ...staff, id: 'bob', kind: 'user', name: 'bob' } as DirObject);
  fixture.detectChanges();
  return (fixture.nativeElement as HTMLElement).textContent!.replace(/\s+/g, ' ');
}

function e(id: string, inherited: boolean, depth: number): AclEntry {
  const path = Array.from({ length: depth }, (_, i) => ({ id: 'f' + i, name: 'f' + i }));
  return { id, permission: 'read', recursive: true, inherited, principal: { id: 'p', kind: 'group', name: 'eng-admins' }, target: { id: 't' + id, kind: 'folder', name: 'staff', path } };
}

describe('Access', () => {
  it('explains read from below', async () => {
    const text = await check({ permissions: ['read'], entries: [], read_from_below: true, read_as_member: false });
    expect(text).toContain('bob holds read');
    expect(text).toContain('read from access to objects inside staff');
  });

  it('says nothing of below when an entry gives read', async () => {
    const text = await check({ permissions: ['read'], entries: [], read_from_below: false, read_as_member: false });
    expect(text).not.toContain('inside');
    expect(text).not.toContain('as a member');
  });

  it('explains read as a member', async () => {
    const text = await check({ permissions: ['read'], entries: [], read_from_below: false, read_as_member: true });
    expect(text).toContain('bob holds read');
    expect(text).toContain('read as a member of staff');
    expect(text).not.toContain('inside');
  });

  it('lists entries on the object first, then inherited ones nearest folder first', () => {
    expect(incomingOrder([e('root', true, 0), e('own', false, 2), e('staff', true, 1)]).map((x) => x.id)).toEqual(['own', 'staff', 'root']);
  });

  it('a revoke through a group names whom it affects', () => {
    const x = { ...e('x', false, 1), via: { id: 'p', kind: 'group' as const, name: 'eng-admins' } };
    expect(revokeQuestion(x)).toBe('Revoke read (and below) on staff from eng-admins? This affects every member of eng-admins.');
  });

  it('one row per principal and target, permissions in order; a different recursion is another row', () => {
    const p = { id: 'p', kind: 'group' as const, name: 'eng-admins' };
    const t = { id: 't', kind: 'folder' as const, name: 'staff' };
    const mk = (id: string, permission: AclEntry['permission'], recursive: boolean): AclEntry => ({ id, permission, recursive, inherited: false, principal: p, target: t });
    const rows = groupEntries([mk('1', 'write', true), mk('2', 'read', true), mk('3', 'acl', false)]);
    expect(rows.map((r) => r.entries.map((x) => x.permission))).toEqual([['read', 'write'], ['acl']]);
    expect(rows.map((r) => r.recursive)).toEqual([true, false]);
  });
});
