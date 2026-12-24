import type { AclEntry, DirObject, Factors, Kind, Permission, Ref } from './admin-api';
import { type AdminKey, t } from '../i18n/messages';

/** The object kinds, in the order the app lists them. */
export const KINDS: readonly Kind[] = ['folder', 'user', 'group', 'client'];

/** Each kind's plural: the path of its list and of its create page. */
export const PLURAL: Record<Kind, string> = { folder: 'folders', user: 'users', group: 'groups', client: 'clients' };

/** The permissions, in the API's order. */
export const ORDER: readonly Permission[] = ['read', 'write', 'members', 'create', 'delete', 'credentials', 'acl', 'admin'];

/** What holding a permission gives besides it (access-control's implications, transitively). */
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

/** Whether the server lists permission p on obj. The app never derives a permission itself. */
export function can(obj: { permissions?: Permission[] } | null | undefined, p: Permission): boolean {
  return !!obj?.permissions?.includes(p);
}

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

/** An entry may be revoked where it is listed: not inherited, and the caller holds acl and the permission on its target. */
export function revocable(entry: AclEntry): boolean {
  return !entry.inherited && can(entry.target, 'acl') && can(entry.target, entry.permission);
}

type Root = Pick<DirObject, 'kind' | 'folder_id' | 'permissions'>;

/** The root folder, when it is among the caller's roots. */
export function rootFolder(roots: readonly Root[]): Root | undefined {
  return roots.find((r) => r.kind === 'folder' && r.folder_id === null);
}

/** Whether the caller holds admin on the root folder: the whole directory, its audit log included. */
export function holdsWholeDirectory(roots: readonly Root[]): boolean {
  return can(rootFolder(roots), 'admin');
}

export type Tab = 'attributes' | 'appearance' | 'credentials' | 'access' | 'audit';
export type AccessView = 'incoming' | 'outgoing';

/** The Access views obj offers: Incoming with acl on it; Outgoing for a user, group or folder with acl on it or anywhere. */
export function accessViews(obj: DirObject, aclAnywhere: boolean | null): AccessView[] {
  const views: AccessView[] = [];
  if (can(obj, 'acl')) views.push('incoming');
  if (obj.kind !== 'client' && (can(obj, 'acl') || aclAnywhere)) views.push('outgoing');
  return views;
}

/** The sections obj offers: General (Attributes, with a user's groups or a group's members under it), Credentials for a user, Access when a view is offered, Audit with admin. */
export function tabsOf(obj: DirObject, aclAnywhere: boolean | null = false): Tab[] {
  const tabs: Tab[] = ['attributes'];
  if (obj.kind === 'client') tabs.push('appearance');
  if (obj.kind === 'user' && can(obj, 'credentials')) tabs.push('credentials');
  if (accessViews(obj, aclAnywhere).length) tabs.push('access');
  if (can(obj, 'admin')) tabs.push('audit');
  return tabs;
}

/** A pad of two digits. */
const pad = (n: number) => String(n).padStart(2, '0');

/** The local date (the browser's time zone) of an API time, as 2027-03-31. */
export function day(iso: string | null | undefined): string {
  if (!iso) return '';
  const d = new Date(iso);
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

/** An API time as local date and time, 2027-02-01 00:30:00. */
export function localTime(iso: string): string {
  const d = new Date(iso);
  return `${day(iso)} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}

/** The kind as a lowercase word ("user"), for a reference shown without its name; "object" when the kind is not sent. */
const KIND_WORDS: Record<Kind, AdminKey> = {
  folder: 'admin.chip.kind_folder',
  user: 'admin.chip.kind_user',
  group: 'admin.chip.kind_group',
  client: 'admin.chip.kind_client',
};
export function kindWord(kind: Kind | undefined): string {
  return kind ? t(KIND_WORDS[kind]) : t('admin.object_rules.object');
}

/** An object's name for people: the root folder is shown as the directory; a reference without a name as its kind and a short id. */
export function displayName(o: { id?: string | null; name?: string; kind?: Kind }): string {
  if (o.name === undefined && o.id) return `${kindWord(o.kind)} ${o.id.slice(0, 8)}`;
  return o.name === '/' && (o.kind === 'folder' || o.kind === undefined) ? t('admin.common.directory') : (o.name ?? '');
}

/** A user's second-factor kinds as pill texts: "TOTP", "Passkey" or "Passkey ×2"; none without factors. */
export function factorPills(o: object): string[] {
  const f = (o as { factors?: Factors }).factors;
  if (!f) return [];
  const out = f.totp ? [t('admin.object_rules.totp')] : [];
  if (f.passkeys) out.push(f.passkeys === 1 ? t('admin.field.passkey') : t('admin.object_rules.passkeys_count', { n: f.passkeys }));
  return out;
}

/** Whether a user's email is known not to be verified (an unreadable reference says nothing). */
export function unverified(o: object): boolean {
  return (o as { email_verified?: boolean }).email_verified === false;
}

/** The status marks of a listed object: deleted, disabled, awaiting approval, expired or expiring. */
export interface Mark {
  text: string;
  tone: 'bad' | 'warn' | 'muted';
}

/** The words of the status marks, as the object lists and the folder contents show them. */
export const MARK_WORDS = {
  // Getters: each word is read when it is used, so a language change shows.
  get deleted() {
    return t('admin.chip.deleted');
  },
  get disabled() {
    return t('admin.chip.disabled');
  },
  get awaiting() {
    return t('admin.chip.awaiting');
  },
  expired: (date: string) => t('admin.chip.expired', { date }),
  expires: (date: string) => t('admin.chip.expires', { date }),
};

/** The marks of an object or a reference. The words are the caller's, given in `words`. */
export function marksOf(
  o: Ref,
  words: { deleted: string; disabled: string; awaiting: string; expired: (date: string) => string; expires: (date: string) => string },
): Mark[] {
  if (o.deleted) return [{ text: words.deleted, tone: 'muted' }];
  if (o.kind !== 'user' && o.kind !== undefined) return [];
  if (o.enabled === false) return [{ text: words.disabled, tone: 'bad' }];
  if (o.approved_at === null) return [{ text: words.awaiting, tone: 'warn' }];
  if (o.expires_at && o.active === false) return [{ text: words.expired(day(o.expires_at)), tone: 'bad' }];
  if (o.expires_at) return [{ text: words.expires(day(o.expires_at)), tone: 'warn' }];
  return [];
}

/** The fields of current whose value differs from loaded: what a PATCH sends. */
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

/** A date input's value as an API time: the end of that day in the browser's time zone; empty is null (never). */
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
