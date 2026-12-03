import type { AclEntry, DirObject, Permission, Ref } from './admin-api';
import { accessViews, can, grantable, includedBy, patchOf, revocable, scopeSentence, tabsOf, toGrant, userState } from './rules';

function folder(permissions: Permission[], kind: DirObject['kind'] = 'folder'): DirObject {
  return { id: 'apps', kind, name: 'apps', folder_id: 'root', permissions, created_at: '', updated_at: '' } as DirObject;
}

function entry(permission: Permission, target: Ref, inherited = false): AclEntry {
  return { id: 'e-' + permission, permission, recursive: false, inherited, principal: { id: 'p', kind: 'group', name: 'admins' }, target };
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
  it('can() reads the server list, references included', () => {
    expect(can(folder(['read', 'delete']), 'delete')).toBe(true);
    expect(can({ permissions: [] }, 'read')).toBe(false);
    expect(can({}, 'read')).toBe(false);
  });

  it('acl without admin: no admin to grant', () => {
    expect(grantable(folder(['read', 'write', 'acl']))).toEqual(['read', 'write', 'acl']);
    expect(grantable(folder(['read', 'write', 'admin']))).toEqual([]);
  });

  it('revocable(entry) reads the target, not the page object', () => {
    const apps = { id: 'apps', kind: 'folder' as const, name: 'apps', permissions: ['read', 'write', 'acl'] as Permission[] };
    const tools = { id: 'tools', kind: 'folder' as const, name: 'tools', permissions: ['read'] as Permission[] };
    expect(revocable(entry('write', apps))).toBe(true);
    expect(revocable(entry('admin', apps))).toBe(false);
    expect(revocable(entry('write', tools))).toBe(false);
    expect(revocable(entry('write', apps, true))).toBe(false); // inherited: revoked on its folder
  });

  it('greys out what a ticked permission includes and grants only the rest', () => {
    expect(includedBy('write', ['delete'])).toBe('delete');
    expect(includedBy('read', ['write'])).toBe('write');
    expect(includedBy('credentials', ['admin', 'credentials'])).toBe('admin');
    expect(includedBy('members', ['write'])).toBeNull();
    expect(toGrant(['credentials', 'write', 'read'])).toEqual(['write', 'credentials']);
    expect(toGrant(['admin', 'acl'])).toEqual(['admin']);
  });
});

describe('tabs and Access views', () => {
  it('Attributes, Access, Audit for every kind; no Members or Memberships tabs', () => {
    expect(tabsOf(folder(['read', 'acl'], 'group'))).toEqual(['attributes', 'access', 'audit']);
    expect(tabsOf(folder(['read'], 'user'), false)).toEqual(['attributes', 'audit']);
  });

  it('Outgoing only without acl on the object but acl elsewhere', () => {
    expect(accessViews(folder(['read'], 'user'), true)).toEqual(['outgoing']);
    expect(accessViews(folder(['read', 'acl'], 'user'), false)).toEqual(['incoming', 'outgoing']);
    expect(accessViews(folder(['read'], 'user'), false)).toEqual([]);
    expect(accessViews(folder(['read'], 'user'), null)).toEqual([]);
  });

  it('a client has Incoming only, and only with acl', () => {
    expect(accessViews(folder(['read', 'acl'], 'client'), true)).toEqual(['incoming']);
    expect(tabsOf(folder(['read'], 'client'), true)).toEqual(['attributes', 'audit']);
  });
});

describe('words for people', () => {
  it('a user state names disabled, expired and expiring', () => {
    expect(userState({ enabled: false, expires_at: null, active: false })).toBe('Disabled');
    expect(userState({ enabled: true, expires_at: '2027-03-31T00:00:00Z', active: false })).toBe('Expired on 2027-03-31');
    expect(userState({ enabled: true, expires_at: '2027-03-31T00:00:00Z', active: true })).toBe('Active, expires on 2027-03-31');
    expect(userState({ enabled: true, expires_at: null, active: true })).toBe('Active');
  });

  it('the Overview states what a delegation allows and does not', () => {
    const bob = folder(['read', 'write', 'credentials']);
    expect(scopeSentence(bob)).toBe(
      'You can see and change everything in this folder, and send password resets and remove second factors. ' +
        'You cannot create, delete or move objects, manage group members or grant access.',
    );
    expect(scopeSentence({ ...folder(['read', 'admin']), folder_id: null })).toBe('You can do everything in the whole directory.');
  });
});
