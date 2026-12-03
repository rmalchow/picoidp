import type { IconName } from '@idp/kit';
import type { AclEntry, DirObject, Kind, Permission } from './admin-api';

/** Whether the server lists permission p on obj. The app never derives a permission itself (design Decision 6). */
export function can(obj: Pick<DirObject, 'permissions'> | null | undefined, p: Permission): boolean {
  return !!obj && obj.permissions.includes(p);
}

/** The eight permissions with their meaning, in the order the grant form offers them. */
export const PERMISSIONS: readonly { p: Permission; meaning: string }[] = [
  { p: 'read', meaning: 'see the object and its attributes' },
  { p: 'write', meaning: 'change attributes' },
  { p: 'create', meaning: 'create objects in a folder' },
  { p: 'delete', meaning: 'delete the object' },
  { p: 'members', meaning: 'add and remove group members' },
  { p: 'credentials', meaning: 'reset passwords, remove second factors, rotate secrets' },
  { p: 'acl', meaning: 'grant and revoke access' },
  { p: 'admin', meaning: 'move the object; administer everything' },
];

/** The permissions a grant on obj may name: acl, and then only those the caller holds on obj. */
export function grantable(obj: DirObject): Permission[] {
  return can(obj, 'acl') ? PERMISSIONS.map((x) => x.p).filter((p) => can(obj, p)) : [];
}

/** Whether entry may be revoked from obj's Access section: it targets obj, and the caller holds acl and its permission. */
export function revocable(obj: DirObject, entry: AclEntry): boolean {
  return entry.target.id === obj.id && can(obj, 'acl') && can(obj, entry.permission);
}

export type Tab = 'attributes' | 'members' | 'memberships' | 'access' | 'audit';

/** The sections obj offers (design Decision 4). */
export function tabsOf(obj: DirObject): Tab[] {
  const tabs: Tab[] = ['attributes'];
  if (obj.kind === 'group') tabs.push('members');
  if (obj.kind === 'user' || obj.kind === 'group') tabs.push('memberships');
  if (can(obj, 'acl')) tabs.push('access');
  tabs.push('audit');
  return tabs;
}

export const KIND_ICON: Record<Kind, IconName> = { folder: 'folder', user: 'user', group: 'users', client: 'app' };

/** The fields of current whose value differs from loaded: what a PATCH sends (design Decision 7). */
export function patchOf(loaded: Record<string, unknown>, current: Record<string, unknown>): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const [k, v] of Object.entries(current)) {
    if (JSON.stringify(v) !== JSON.stringify(loaded[k])) out[k] = v;
  }
  return out;
}

/** An API time as the value of a datetime-local input, in the browser's time zone. */
export function toLocalInput(iso: string | null): string {
  if (!iso) return '';
  const d = new Date(iso);
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

/** A datetime-local value as an API time in UTC; empty is null. */
export function fromLocalInput(v: string): string | null {
  return v ? new Date(v).toISOString() : null;
}

/** One URL per line, empty lines dropped. */
export function lines(v: string): string[] {
  return v
    .split('\n')
    .map((s) => s.trim())
    .filter(Boolean);
}

/** A number field: empty is null ("the default"). */
export function numberOrNull(v: string): number | null {
  const t = v.trim();
  return t === '' ? null : Number(t);
}
