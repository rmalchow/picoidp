import type { IconName } from '@idp/kit';
import type { AclEntry, DirObject, Factors, Kind, Permission, Ref } from './admin-api';

/** Whether the server lists permission p on obj. The app never derives a permission itself (design Decision 6). */
export function can(obj: { permissions?: Permission[] } | null | undefined, p: Permission): boolean {
  return !!obj?.permissions?.includes(p);
}

/**
 * The eight permissions in the API's order, with what each allows and includes: display text for the
 * grant form and the Overview, copied from access-control "Permissions" (it decides nothing).
 */
export const PERMISSIONS: readonly { p: Permission; meaning: string; includes: string }[] = [
  { p: 'read', meaning: 'see it (and, on a folder, what is in it)', includes: '' },
  { p: 'write', meaning: 'change attributes', includes: 'includes read' },
  { p: 'members', meaning: 'add and remove group members', includes: 'includes read' },
  { p: 'create', meaning: 'create objects in a folder', includes: 'includes read' },
  { p: 'delete', meaning: 'delete it', includes: 'includes write and read' },
  { p: 'credentials', meaning: 'send sign-in mails, remove second factors, rotate client secrets', includes: 'includes read' },
  { p: 'acl', meaning: 'grant and revoke access, only permissions you hold yourself', includes: 'includes read' },
  { p: 'admin', meaning: 'everything above, and move objects', includes: '' },
];

const ORDER = PERMISSIONS.map((x) => x.p);

/** What holding p gives besides p (access-control's implications, transitively). */
const INCLUDED: Record<Permission, readonly Permission[]> = {
  read: [],
  write: ['read'],
  members: ['read'],
  create: ['read'],
  delete: ['write', 'read'],
  credentials: ['read'],
  acl: ['read'],
  admin: ['read', 'write', 'members', 'create', 'delete', 'credentials', 'acl'],
};

/** The ticked permission that already includes p, if any (the grant form greys p out then). */
export function includedBy(p: Permission, ticked: readonly Permission[]): Permission | null {
  return ticked.find((q) => q !== p && INCLUDED[q].includes(p)) ?? null;
}

/** The ticked permissions worth granting: those no other ticked one includes, in the API's order. */
export function toGrant(ticked: readonly Permission[]): Permission[] {
  return ORDER.filter((p) => ticked.includes(p) && !includedBy(p, ticked));
}

/** The permissions a grant on target may name: acl, and then only those the caller holds on it. */
export function grantable(target: { permissions?: Permission[] }): Permission[] {
  return can(target, 'acl') ? ORDER.filter((p) => can(target, p)) : [];
}

/**
 * Whether entry may be revoked where it is listed: it is not inherited (an inherited entry is revoked
 * on its folder), and the caller holds acl and the entry's permission on the entry's target.
 */
export function revocable(entry: AclEntry): boolean {
  return !entry.inherited && can(entry.target, 'acl') && can(entry.target, entry.permission);
}

type Root = Pick<DirObject, 'kind' | 'folder_id' | 'permissions'>;

/** The root folder, when it is among the caller's roots. */
export function rootFolder(roots: readonly Root[]): Root | undefined {
  return roots.find((r) => r.kind === 'folder' && r.folder_id === null);
}

/** Whether a root is the root folder with admin: the whole directory, its audit log included. */
export function holdsWholeDirectory(roots: readonly Root[]): boolean {
  return can(rootFolder(roots), 'admin');
}

/**
 * Whether a root is the root folder with write: the default theme (PATCH /api/theme) may be changed,
 * and the Settings page is offered. Write on the root folder comes only from an entry on it, so it is
 * then always a root (admin-theming-ui design Decision 2).
 */
export function writesRootFolder(roots: readonly Root[]): boolean {
  return can(rootFolder(roots), 'write');
}

/** Whether the roots carry more than `read`: the caller administers, rather than only sees, something. */
export function administers(roots: readonly { permissions?: Permission[] }[]): boolean {
  return roots.some((r) => (r.permissions ?? []).some((p) => p !== 'read'));
}

export type Tab = 'attributes' | 'access' | 'theming' | 'audit';
export type AccessView = 'incoming' | 'outgoing';

/**
 * The Access views obj offers (design Decision 10): Incoming with acl on it; Outgoing for a user,
 * group or folder when the caller holds acl on it or anywhere. `aclAnywhere` null: not known yet.
 */
export function accessViews(obj: DirObject, aclAnywhere: boolean | null): AccessView[] {
  const views: AccessView[] = [];
  if (can(obj, 'acl')) views.push('incoming');
  if (obj.kind !== 'client' && (can(obj, 'acl') || aclAnywhere)) views.push('outgoing');
  return views;
}

/** The sections obj offers (design Decision 8): Access when a view is offered, Theming for a client, Audit with admin. */
export function tabsOf(obj: DirObject, aclAnywhere: boolean | null = false): Tab[] {
  const tabs: Tab[] = ['attributes'];
  if (accessViews(obj, aclAnywhere).length) tabs.push('access');
  if (obj.kind === 'client') tabs.push('theming');
  if (can(obj, 'admin')) tabs.push('audit');
  return tabs;
}

export const KIND_ICON: Record<Kind, IconName> = { folder: 'folder', user: 'user', group: 'users', client: 'app' };
/** The sign-in steps (the statistics' metrics, the sign-in events' detail `step`) in words. */
export const STEPS: Record<string, string> = {
  signin: 'Sign-in (session)', password: 'Password', passkey: 'Passkey', second_factor: 'Second factor', code: 'Mail code',
  password_reset: 'Password reset', signup: 'Sign-up', resume: 'Resumed',
};
/** The kinds, in the order the app lists them. */
export const KINDS: readonly Kind[] = ['folder', 'user', 'group', 'client'];
/** Each kind's plural: its list's path and the API's collection. */
export const PLURAL: Record<Kind, string> = { folder: 'folders', user: 'users', group: 'groups', client: 'clients' };
/** Each kind's list title. */
export const TITLE: Record<Kind, string> = { folder: 'Folders', user: 'Users', group: 'Groups', client: 'Clients' };

/** An object's name for people: the root folder (the only folder named `/`) is "Directory". */
export function displayName(o: { id?: string | null; name?: string; kind?: Kind }): string {
  // A reference without a name (a mapping row's unreadable side): its kind and a shortened id.
  if (o.name === undefined && o.id) return `${o.kind ?? 'object'} ${o.id.slice(0, 8)}`;
  return o.name === '/' && (o.kind === 'folder' || o.kind === undefined) ? 'Directory' : (o.name ?? '');
}

const pad = (n: number) => String(n).padStart(2, '0');

/** The local date (the browser's time zone) of an API time, as 2027-03-31. */
export function day(iso: string | null | undefined): string {
  if (!iso) return '';
  const d = new Date(iso);
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

/** An RFC 3339 instant, as the API writes times. */
export const INSTANT = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:\d{2})$/;

/** An API time as local date and time, 2027-02-01 00:30:00. */
export function localTime(iso: string): string {
  const d = new Date(iso);
  return `${day(iso)} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}

/** A user's second-factor kinds as pill texts: "TOTP", "Passkey" or "Passkey ×2"; none without factors. */
export function factorPills(o: object): string[] {
  const f = (o as { factors?: Factors }).factors;
  if (!f) return [];
  const out = f.totp ? ['TOTP'] : [];
  if (f.passkeys) out.push(f.passkeys === 1 ? 'Passkey' : `Passkey ×${f.passkeys}`);
  return out;
}

/** The "Unverified" pill of a user whose email is not verified; none for a verified one or an unreadable reference. */
export const UNVERIFIED = { text: 'Unverified', tone: 'warn', why: 'The address has not been confirmed since it was last set' } as const;

/** Whether a user's email is known not to be verified (an unreadable reference says nothing). */
export function unverified(o: object): boolean {
  return (o as { email_verified?: boolean }).email_verified === false;
}

/**
 * The kinds in words with their last uses, for the Second factor section: "Authenticator app (TOTP), used
 * 2026-12-10, and 2 passkeys, last used 2026-12-11."; an unused factor without a use; "" without factors.
 */
export function factorWords(o: object): string {
  const f = (o as { factors?: Factors }).factors;
  if (!f) return '';
  const parts = f.totp ? ['Authenticator app (TOTP)' + (f.totp_used_at ? `, used ${day(f.totp_used_at)},` : '')] : [];
  if (f.passkeys) {
    const used = f.passkeys_used_at ? `, ${f.passkeys === 1 ? '' : 'last '}used ${day(f.passkeys_used_at)}` : '';
    parts.push((f.passkeys === 1 ? '1 passkey' : `${f.passkeys} passkeys`) + used);
  }
  return parts.length ? words(parts).replace(/,$/, '') + '.' : '';
}

/** A listed or opened user's last sign-in, `null` for none or for another kind. */
export function lastSignIn(o: object): string | null {
  return (o as { last_sign_in_at?: string | null }).last_sign_in_at ?? null;
}

/** A list as words: "a", "a and b", "a, b and c" (or "or"). */
export function words(list: readonly string[], last = 'and'): string {
  return list.length < 2 ? (list[0] ?? '') : `${list.slice(0, -1).join(', ')} ${last} ${list.at(-1)}`;
}

/**
 * What the permissions held on a root allow and do not allow, for the Overview (design Decision 7).
 * Composed from the server's list; it derives nothing.
 */
export function scopeSentence(root: Pick<DirObject, 'kind' | 'permissions' | 'folder_id'>): string {
  const has = (p: Permission) => can(root, p);
  const where = root.kind === 'folder' ? (root.folder_id === null ? 'the whole directory' : 'this folder') : `this ${root.kind}`;
  if (has('admin')) return `You can do everything in ${where}.`;
  const look = [has('read') && 'see', has('write') && 'change', has('delete') && 'delete'].filter((x): x is string => !!x);
  const yes = [
    look.length ? `${words(look)} ${root.kind === 'folder' ? `everything in ${where}` : where}` : '',
    has('create') ? 'create objects' : '',
    has('members') ? 'add and remove group members' : '',
    has('credentials') ? 'send sign-in mails and remove second factors' : '',
    has('acl') ? 'grant and revoke access' : '',
  ].filter(Boolean);
  const objects = [!has('create') && 'create', !has('delete') && 'delete', 'move'].filter((x): x is string => !!x);
  const no = [
    !has('write') ? 'change attributes' : '',
    `${words(objects, 'or')} objects`,
    !has('members') ? 'manage group members' : '',
    !has('credentials') ? 'reset credentials' : '',
    !has('acl') ? 'grant access' : '',
  ].filter(Boolean);
  const can_ = yes.length > 1 ? `${yes.slice(0, -1).join(', ')}, and ${yes.at(-1)}` : yes[0];
  return `You can ${can_}. You cannot ${words(no, 'or')}.`;
}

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
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

/** A datetime-local value as an API time in UTC; empty is null. */
export function fromLocalInput(v: string): string | null {
  return v ? new Date(v).toISOString() : null;
}

/**
 * A date input's value as an API time: the end of that day (23:59:59) in the browser's time zone, so
 * that `day` gives the same date back; empty is null ("never").
 */
export function fromDateInput(v: string): string | null {
  if (!v) return null;
  const [y, m, d] = v.split('-').map(Number);
  return new Date(y, m - 1, d, 23, 59, 59).toISOString();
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
