import type { AclEntry, DirObject, Permission } from './admin-api';
import { can, grantable, patchOf, revocable, tabsOf } from './rules';

function folder(permissions: Permission[]): DirObject {
  return { id: 'apps', kind: 'folder', name: 'apps', folder_id: 'root', permissions, created_at: '', updated_at: '' };
}

function entry(permission: Permission, target = 'apps'): AclEntry {
  return { id: 'e-' + permission, permission, recursive: false, inherited: target !== 'apps', principal: { id: 'p', kind: 'group', name: 'admins' }, target: { id: target, name: target } };
}

describe('patchOf', () => {
  it('sends only the changed fields', () => {
    expect(patchOf({ name: 'engineering-leads', description: 'x' }, { name: 'eng-leads', description: 'x' })).toEqual({ name: 'eng-leads' });
  });

  it('sends null for a cleared expiry', () => {
    expect(patchOf({ expires_at: '2027-01-01T00:00:00.000Z', email: 'a@x' }, { expires_at: null, email: 'a@x' })).toEqual({ expires_at: null });
  });

  it('compares lists by value', () => {
    expect(patchOf({ grant_types: ['authorization_code'] }, { grant_types: ['authorization_code'] })).toEqual({});
  });
});

describe('permissions', () => {
  it('can() reads the server list', () => {
    expect(can(folder(['read', 'delete']), 'delete')).toBe(true);
    expect(can(folder(['read']), 'delete')).toBe(false);
  });

  it('acl without admin: no admin to grant, no revoking an admin entry', () => {
    const apps = folder(['read', 'write', 'acl']);
    expect(grantable(apps)).toEqual(['read', 'write', 'acl']);
    expect(revocable(apps, entry('admin'))).toBe(false);
    expect(revocable(apps, entry('write'))).toBe(true);
  });

  it('nothing to grant or revoke without acl, and inherited entries are revoked on their target', () => {
    const apps = folder(['read', 'write', 'admin']);
    expect(grantable(apps)).toEqual([]);
    expect(revocable(apps, entry('write'))).toBe(false);
    expect(revocable(folder(['read', 'acl', 'admin']), entry('admin', 'root'))).toBe(false);
  });
});

describe('tabsOf', () => {
  it('offers Memberships for a user only: groups do not nest', () => {
    const obj = (kind: DirObject['kind']) => ({ ...folder(['read']), kind }) as DirObject;
    expect(tabsOf(obj('user'))).toContain('memberships');
    expect(tabsOf(obj('group'))).not.toContain('memberships');
    expect(tabsOf(obj('group'))).toContain('members');
  });
});
