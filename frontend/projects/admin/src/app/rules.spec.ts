import type { AclEntry, DirObject, Permission, Ref } from './admin-api';
import { accessViews, can, day, factorPills, factorWords, fromDateInput, grantable, includedBy, localTime, patchOf, revocable, scopeSentence, tabsOf, toGrant, unverified, writesRootFolder } from './rules';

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
    expect(tabsOf(folder(['read', 'acl', 'admin'], 'group'))).toEqual(['attributes', 'access', 'audit']);
    expect(tabsOf(folder(['read', 'admin'], 'user'), false)).toEqual(['attributes', 'audit']);
  });

  it('Audit only with admin on the object', () => {
    expect(tabsOf(folder(['read', 'write', 'members', 'acl'], 'group'))).toEqual(['attributes', 'access']);
    expect(tabsOf(folder(['read'], 'user'), false)).toEqual(['attributes']);
  });

  it('Outgoing only without acl on the object but acl elsewhere', () => {
    expect(accessViews(folder(['read'], 'user'), true)).toEqual(['outgoing']);
    expect(accessViews(folder(['read', 'acl'], 'user'), false)).toEqual(['incoming', 'outgoing']);
    expect(accessViews(folder(['read'], 'user'), false)).toEqual([]);
    expect(accessViews(folder(['read'], 'user'), null)).toEqual([]);
  });

  it('a client has Incoming only, and only with acl', () => {
    expect(accessViews(folder(['read', 'acl'], 'client'), true)).toEqual(['incoming']);
    expect(tabsOf(folder(['read'], 'client'), true)).toEqual(['attributes', 'theming']);
  });

  it('Theming for a client only, before Audit', () => {
    expect(tabsOf(folder(['read', 'acl', 'admin'], 'client'))).toEqual(['attributes', 'access', 'theming', 'audit']);
    expect(tabsOf(folder(['read'], 'client'))).toEqual(['attributes', 'theming']);
    expect(tabsOf(folder(['read', 'acl'], 'user'))).not.toContain('theming');
  });
});

describe('writesRootFolder', () => {
  const root = (permissions: Permission[]) => ({ ...folder(permissions), folder_id: null });
  it('holds for write on the root folder, through admin or alone', () => {
    expect(writesRootFolder([root(['read', 'write', 'members', 'create', 'delete', 'credentials', 'acl', 'admin'])])).toBe(true);
    expect(writesRootFolder([folder(['read']), root(['read', 'write'])])).toBe(true);
  });
  it('does not hold for read on the root folder, nor for write below it', () => {
    expect(writesRootFolder([root(['read'])])).toBe(false);
    expect(writesRootFolder([folder(['read', 'write'])])).toBe(false);
    expect(writesRootFolder([])).toBe(false);
  });
});

describe('words for people', () => {
  it('the Overview states what a delegation allows and does not', () => {
    const bob = folder(['read', 'write', 'credentials']);
    expect(scopeSentence(bob)).toBe(
      'You can see and change everything in this folder and send sign-in mails and remove second factors. ' +
        'You cannot create, delete, or move objects, manage group members, or grant access.',
    );
    expect(scopeSentence({ ...folder(['read', 'admin']), folder_id: null })).toBe('You can do everything in the whole directory.');
  });
});

// The tests run in Europe/Berlin (vitest-base.config.mts), UTC+1 in winter, UTC+2 in summer.
describe('dates in the browser time zone', () => {
  it('a picked day ends at 23:59:59 local time', () => {
    expect(fromDateInput('2027-01-31')).toBe('2027-01-31T22:59:59.000Z');
    expect(fromDateInput('2027-07-31')).toBe('2027-07-31T21:59:59.000Z');
    expect(fromDateInput('')).toBeNull();
  });

  it('an instant shows as its local day and time', () => {
    expect(day('2027-01-31T22:59:59Z')).toBe('2027-01-31');
    expect(day('2027-01-31T23:30:00Z')).toBe('2027-02-01');
    expect(day(fromDateInput('2027-03-28'))).toBe('2027-03-28'); // the day summer time begins
    expect(day(null)).toBe('');
    expect(localTime('2027-01-31T23:30:00Z')).toBe('2027-02-01 00:30:00');
  });
});

describe('unverified', () => {
  it('holds only for an email known not to be verified', () => {
    expect(unverified({ email_verified: false })).toBe(true);
    expect(unverified({ email_verified: true })).toBe(false);
    expect(unverified({})).toBe(false); // an unreadable reference says nothing
  });
});

describe('factorPills and factorWords', () => {
  it('name TOTP and the passkey count, nothing without factors', () => {
    const f = (totp: boolean, passkeys: number) => ({ factors: { totp, passkeys } });
    expect(factorPills(f(true, 0))).toEqual(['TOTP']);
    expect(factorPills(f(false, 1))).toEqual(['Passkey']);
    expect(factorPills(f(true, 2))).toEqual(['TOTP', 'Passkey ×2']);
    expect(factorPills(f(false, 0))).toEqual([]);
    expect(factorPills({})).toEqual([]); // an unreadable reference
    expect(factorWords(f(true, 0))).toBe('Authenticator app (TOTP).');
    expect(factorWords(f(false, 1))).toBe('1 passkey.');
    expect(factorWords(f(true, 2))).toBe('Authenticator app (TOTP) and 2 passkeys.');
    expect(factorWords(f(false, 0))).toBe('');
  });

  it('add the last uses where there are any', () => {
    const used = (totp_used_at: string | null, passkeys: number, passkeys_used_at: string | null) =>
      ({ factors: { totp: true, passkeys, totp_used_at, passkeys_used_at } });
    expect(factorWords(used('2026-12-10T12:00:00Z', 0, null))).toBe('Authenticator app (TOTP), used 2026-12-10.');
    expect(factorWords(used('2026-12-10T12:00:00Z', 2, '2026-12-11T12:00:00Z'))).toBe('Authenticator app (TOTP), used 2026-12-10, and 2 passkeys, last used 2026-12-11.');
    expect(factorWords(used(null, 1, '2026-12-11T12:00:00Z'))).toBe('Authenticator app (TOTP) and 1 passkey, used 2026-12-11.');
    expect(factorWords(used('2026-12-10T12:00:00Z', 2, null))).toBe('Authenticator app (TOTP), used 2026-12-10, and 2 passkeys.');
  });
});
