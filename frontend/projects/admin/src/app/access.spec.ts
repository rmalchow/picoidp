import { groupEntries, incomingOrder, revokeQuestion, sectionOrder } from './access';
import { type AclEntry } from './admin-api';

function e(id: string, inherited: boolean, depth: number): AclEntry {
  const path = Array.from({ length: depth }, (_, i) => ({ id: 'f' + i, name: 'f' + i }));
  return { id, permission: 'read', recursive: true, inherited, principal: { id: 'p', kind: 'group', name: 'eng-admins' }, target: { id: 't' + id, kind: 'folder', name: 'staff', path } };
}

describe('Access', () => {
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

describe('Access sections', () => {
  it('the inherited rows come first, then the rows granted here, each keeping its order', () => {
    const rows = groupEntries([e('own', false, 0), e('root', true, 0), e('staff', true, 1)]);
    expect(sectionOrder(rows).map((g) => g.entries[0].id)).toEqual(['root', 'staff', 'own']);
  });
});
