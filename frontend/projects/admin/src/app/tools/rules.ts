import { t } from '../i18n/messages';
import type { Kind, ListObj, Permission, Root } from './tools-api';

/** Whether an object or root grants the permission. */
export function can(obj: { permissions?: Permission[] } | null | undefined, p: Permission): boolean {
  return !!obj?.permissions?.includes(p);
}

/** The root folder among the caller's roots (the one with no parent folder). */
export function rootFolder(roots: readonly Root[]): Root | undefined {
  return roots.find((r) => r.kind === 'folder' && r.folder_id === null);
}

/** Admin on the root folder: the whole directory, its audit log and statistics included. */
export function holdsWholeDirectory(roots: readonly Root[]): boolean {
  return can(rootFolder(roots), 'admin');
}

/** Write on the root folder: the default theme and the sign-in setting may be changed. */
export function writesRootFolder(roots: readonly Root[]): boolean {
  return can(rootFolder(roots), 'write');
}

/** Whether the caller administers, rather than only sees, something (any permission beyond read). */
export function administers(roots: readonly { permissions?: Permission[] }[]): boolean {
  return roots.some((r) => (r.permissions ?? []).some((p) => p !== 'read'));
}

/** The name an object is shown by: a user's display name, else its name; the root folder reads "Directory". */
export function displayName(o: Partial<ListObj> & { id?: string | null }): string {
  if (o.name === undefined && o.id) return `${o.kind ?? 'object'} ${o.id.slice(0, 8)}`;
  if (o.kind === 'user' && o.display_name) return o.display_name;
  return o.name === '/' && (o.kind === 'folder' || o.kind === undefined) ? t('admin.common.directory') : (o.name ?? '');
}

/** The kinds of the directory, in the order the Overview tiles show them. */
export const KINDS: readonly Kind[] = ['user', 'group', 'client', 'folder'];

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

/** A plain sum of counts. */
export const total = (values: readonly number[]): number => values.reduce((a, b) => a + b, 0);

/** An HTTP failure as the page shows it: its status, and the server's message (or a plain one when it sent none). */
export function failure(err: unknown): { status: number; message: string } {
  const e = err as { status?: number; error?: { message?: string } | string; message?: string } | null;
  const body = e?.error;
  const message = (typeof body === 'string' ? body : body?.message) || e?.message || t('admin.rules.generic_error');
  return { status: e?.status ?? 0, message };
}

/** A date input's value (yyyy-mm-dd) as the end of that local day, in RFC 3339; '' is no date (null). */
export function fromDay(v: string): string | null {
  if (!v) return null;
  const [y, m, d] = v.split('-').map(Number);
  return new Date(y, m - 1, d, 23, 59, 59).toISOString();
}
