import type { IconName } from '@idp/kit';
import type { AclEntry, DirObject, Factors, Kind, Permission, Ref } from './admin-api';
import { type Key, t } from './i18n';

/** Whether the server lists permission p on obj. The app never derives a permission itself (design Decision 6). */
export function can(obj: { permissions?: Permission[] } | null | undefined, p: Permission): boolean {
  return !!obj?.permissions?.includes(p);
}

/**
 * The eight permissions in the API's order, with what each allows and includes: display text for the
 * grant form and the Overview, copied from access-control "Permissions" (it decides nothing).
 */
export const PERMISSIONS: readonly { p: Permission; meaning: string; includes: string }[] = (
  [
    ['read', null],
    ['write', 'perm.includes_read'],
    ['members', 'perm.includes_read'],
    ['create', 'perm.includes_read'],
    ['delete', 'perm.includes_write_read'],
    ['credentials', 'perm.includes_read'],
    ['acl', 'perm.includes_read'],
    ['admin', null],
  ] as const
).map(([p, includes]) => ({
  p,
  // Getters: read where shown, so in the current language.
  get meaning() {
    return t(`perm.${p}`);
  },
  get includes() {
    return includes ? t(includes) : '';
  },
}));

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
export const STEPS: Record<string, string> = words_of(['signin', 'password', 'passkey', 'second_factor', 'code', 'password_reset', 'signup', 'resume'], 'step');

/** An object whose property k reads t(prefix.k) when read: a table of words in the current language. */
function words_of<K extends string>(keys: readonly K[], prefix: string): Record<K, string> {
  const o = {} as Record<K, string>;
  for (const k of keys) Object.defineProperty(o, k, { enumerable: true, get: () => t(`${prefix}.${k}` as Key) });
  return o;
}
/** The kinds, in the order the app lists them. */
export const KINDS: readonly Kind[] = ['folder', 'user', 'group', 'client'];
/** Each kind's plural: its list's path and the API's collection. */
export const PLURAL: Record<Kind, string> = { folder: 'folders', user: 'users', group: 'groups', client: 'clients' };
/** Each kind's list title. */
export const TITLE: Record<Kind, string> = words_of(KINDS, 'title');

/** An object's name for people: the root folder (the only folder named `/`) is "Directory". */
export function displayName(o: { id?: string | null; name?: string; kind?: Kind }): string {
  // A reference without a name (a mapping row's unreadable side): its kind and a shortened id.
  if (o.name === undefined && o.id) return `${o.kind ?? 'object'} ${o.id.slice(0, 8)}`;
  return o.name === '/' && (o.kind === 'folder' || o.kind === undefined) ? t('common.directory') : (o.name ?? '');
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
export const UNVERIFIED = {
  get text() {
    return t('rules.unverified');
  },
  tone: 'warn' as const,
  get why() {
    return t('rules.unverified_why');
  },
};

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
  const parts = f.totp ? [f.totp_used_at ? t('rules.totp_used', { date: day(f.totp_used_at) }) : t('rules.totp')] : [];
  if (f.passkeys) {
    const used = f.passkeys_used_at ? t(f.passkeys === 1 ? 'rules.passkey_used' : 'rules.passkeys_used', { date: day(f.passkeys_used_at) }) : '';
    parts.push(t('rules.passkeys', { n: f.passkeys }) + used);
  }
  return parts.length ? words(parts).replace(/,$/, '') + '.' : '';
}

/** A listed or opened user's last sign-in, `null` for none or for another kind. */
export function lastSignIn(o: object): string | null {
  return (o as { last_sign_in_at?: string | null }).last_sign_in_at ?? null;
}

/** A list as words: "a", "a and b", "a, b and c" (or "or"). */
export function words(list: readonly string[], last: 'and' | 'or' = 'and'): string {
  return list.length < 2 ? (list[0] ?? '') : t(last === 'and' ? 'list.and' : 'list.or', { rest: list.slice(0, -1).join(', '), last: list.at(-1)! });
}

/**
 * What the permissions held on a root allow and do not allow, for the Overview (design Decision 7).
 * Composed from the server's list; it derives nothing.
 */
export function scopeSentence(root: Pick<DirObject, 'kind' | 'permissions' | 'folder_id'>): string {
  const has = (p: Permission) => can(root, p);
  const where = root.kind === 'folder' ? (root.folder_id === null ? 'dir' : 'folder') : root.kind;
  if (has('admin')) return t(`scope.admin_${where}` as Key);
  const look = [has('read') && t('scope.see'), has('write') && t('scope.change'), has('delete') && t('scope.delete')].filter((x): x is string => !!x);
  const yes = [
    look.length ? t(`scope.look_${where}` as Key, { verbs: words(look) }) : '',
    has('create') ? t('scope.create_objects') : '',
    has('members') ? t('scope.members') : '',
    has('credentials') ? t('scope.credentials') : '',
    has('acl') ? t('scope.acl') : '',
  ].filter(Boolean);
  const objects = [!has('create') && t('scope.create'), !has('delete') && t('scope.delete'), t('scope.move')].filter((x): x is string => !!x);
  const no = [
    !has('write') ? t('scope.no_write') : '',
    t('scope.no_objects', { verbs: words(objects, 'or') }),
    !has('members') ? t('scope.no_members') : '',
    !has('credentials') ? t('scope.no_credentials') : '',
    !has('acl') ? t('scope.no_acl') : '',
  ].filter(Boolean);
  const can_ = yes.length > 1 ? t('list.serial_and', { rest: yes.slice(0, -1).join(', '), last: yes.at(-1)! }) : yes[0];
  return t('scope.sentence', { yes: can_, no: words(no, 'or') });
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
