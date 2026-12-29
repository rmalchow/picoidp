import { HttpClient, HttpErrorResponse, HttpParams } from '@angular/common/http';
import { Injectable, inject, signal } from '@angular/core';
import type { Page } from '@pico/pico-uikit';
import { firstValueFrom } from 'rxjs';
import { PLURAL } from './rules';

/** The object kinds of the directory. */
export type Kind = 'folder' | 'user' | 'group' | 'client';

/** The permissions the server lists on an object for the caller. */
export type Permission = 'read' | 'write' | 'members' | 'create' | 'delete' | 'credentials' | 'acl' | 'admin';

/** A folder above an object, root first (the root folder is named `/`). */
export interface PathRef {
  id: string;
  name: string;
}

/**
 * How a response names a related object: id, kind, name and the caller's permissions always (empty: unreadable);
 * the path and the displayed attributes only when readable.
 */
export interface Ref {
  id: string;
  kind?: Kind;
  name?: string;
  permissions?: Permission[];
  path?: PathRef[];
  email?: string;
  display_name?: string;
  description?: string;
  avatar_url?: string | null;
  enabled?: boolean;
  expires_at?: string | null;
  active?: boolean;
  /** A user: when approved; `null` while awaiting approval. */
  approved_at?: string | null;
  /** The object no longer exists. */
  deleted?: boolean;
  factors?: Factors;
  email_verified?: boolean;
  last_sign_in_at?: string | null;
  logo_url?: string | null;
}

/** GET /api/users/{id}/sign-ins, one entry: a sign-in of the user at an application that holds a refresh token. */
export interface SignInInfo {
  /** The reference that DELETE /api/users/{id}/sign-ins/{ref} takes: not the sign-in's id. */
  ref: string;
  client: string;
  client_name: string;
  kind: 'device' | 'browser';
  allowed: string;
  last_used: string;
  valid_until: string;
}

/** POST /api/users/{id}/sign-ins/revoke-devices: how many device sign-ins ended, by client. */
export interface RevokeDevicesResult {
  total: number;
  clients: { client: string; name: string; count: number }[];
}

/** A user's second-factor kinds: whether it has TOTP, and how many passkeys. For an administrator holding `credentials`
 * on the user, also when the TOTP secret was enrolled and each passkey (its id, the name the user gave it, its enrolment). */
export interface Factors {
  totp: boolean;
  passkeys: number;
  totp_used_at?: string | null;
  passkeys_used_at?: string | null;
  totp_enrolled_at?: string | null;
  passkey_list?: PasskeyInfo[];
}

export interface PasskeyInfo {
  id: string;
  name: string;
  created_at: string;
}

interface Common {
  id: string;
  name: string;
  folder_id: string | null;
  permissions: Permission[];
  created_at: string;
  updated_at: string;
  /** The folders above the object, root first. */
  path?: PathRef[];
}

export interface FolderObj extends Common {
  kind: 'folder';
  description: string;
}

export interface UserObj extends Common {
  kind: 'user';
  username: string;
  email: string;
  display_name: string;
  given_name: string;
  family_name: string;
  enabled: boolean;
  expires_at: string | null;
  active: boolean;
  /** When the user was approved; `null` while awaiting approval. */
  approved_at: string | null;
  avatar_url: string | null;
  second_factor: boolean;
  factors: Factors;
  /** Read-only: whether the current email was confirmed. */
  email_verified: boolean;
  last_sign_in_at: string | null;
}

export interface GroupObj extends Common {
  kind: 'group';
  description: string;
}

export interface ClientObj extends Common {
  kind: 'client';
  client_id: string;
  display_name: string;
  confidential: boolean;
  redirect_uris: string[];
  post_logout_redirect_uris: string[];
  grant_types: string[];
  launch_url: string;
  send_groups: boolean;
  groups_format: 'name' | 'path';
  ask_every_time: boolean;
  implicit_consent: boolean;
  require_pkce: boolean;
  require_second_factor: boolean;
  second_factor_methods: string[];
  require_user_verification: boolean;
  refuse_passkey_alone: boolean;
  refuse_mail_fallback: boolean;
  logo: string;
  logo_url: string | null;
}

/** An object of the directory with the caller's permissions on it. */
export type DirObject = FolderObj | UserObj | GroupObj | ClientObj;

/** An object as a listing returns it: its list record, not every attribute. */
export type ListObj = Ref & Pick<Common, 'name' | 'permissions' | 'path'> & { kind: Kind; folder_id?: string | null };

/** GET /api/session. */
export interface Session {
  user: { id: string; username: string; display_name: string; avatar_url: string | null };
  /** Where the caller's delegation starts, each with `path`. */
  roots: DirObject[];
  profile_url: string;
  version: string;
}

/** A membership, a row of a group's members: it names its user and group by id. */
export interface Membership {
  id: string;
  group_id: string;
  member_user_id: string;
  expires_at: string | null;
  note?: string;
  created_at: string;
}

/** A client's principal row: a user, group or folder allowed to sign in to it, by id and kind. */
export interface ClientPrincipal {
  client_id: string;
  principal_id: string;
  principal_kind: 'user' | 'group' | 'folder';
  created_at: string;
}

/** Query of GET /api/groups/{id}/members. */
export interface RelationQuery {
  q?: string;
  expiring?: boolean;
  after?: string;
  limit?: number;
}

/** Query of GET /api/search: every field narrows the listing. */
export interface SearchQuery {
  kinds?: Kind[];
  ids?: string[];
  parent?: string;
  member_of?: string;
  member?: string;
  inactive?: boolean;
  /** Users only: those awaiting approval. */
  awaiting?: boolean;
  under?: string;
  permission?: Permission;
  after?: string;
  limit?: number;
}

export interface AclEntry {
  id: string;
  permission: Permission;
  recursive: boolean;
  inherited: boolean;
  principal: Ref;
  target: Ref;
  via?: Ref;
}

/** A created object; a confidential client carries its secret once. */
export type Created = DirObject & { secret?: string };

/** A failed request as the screens read it: the status, the API's error code and the field it names. */
export interface ApiFailure {
  status: number;
  error: string;
  field?: string;
}

/** The failure of a rejected request; a request that never reached the server has status 0. */
export function failureOf(err: unknown): ApiFailure {
  if (err instanceof HttpErrorResponse) {
    const body = (err.error ?? {}) as Partial<ApiFailure>;
    return { status: err.status, error: body.error ?? 'error', field: body.field };
  }
  return { status: 0, error: 'error' };
}

const enc = encodeURIComponent;

/** Query values as request parameters: `kinds` as `kind`, `ids` as `id`, true as 1; empty values left out. */
const PARAM: Record<string, string> = { kinds: 'kind', ids: 'id' };

function params(q: object): Record<string, string | string[]> {
  const p: Record<string, string | string[]> = {};
  for (const [k, v] of Object.entries(q)) {
    if (v == null || v === false || v === '' || (Array.isArray(v) && !v.length)) continue;
    p[PARAM[k] ?? k] = Array.isArray(v) ? v.map(String) : v === true ? '1' : String(v);
  }
  return p;
}

/** The admin API: one method per endpoint the object screens use, and the caller's session. */
@Injectable({ providedIn: 'root' })
export class AdminApi {
  private readonly http = inject(HttpClient);
  readonly session = signal<Session | null>(null);

  private get<T>(url: string, query?: Record<string, string | string[]>): Promise<T> {
    return firstValueFrom(this.http.get<T>(url, { params: query ? new HttpParams({ fromObject: query }) : undefined }));
  }

  /** The session, loaded once and kept in `session`. */
  async ensureSession(): Promise<Session> {
    const current = this.session();
    if (current) return current;
    const s = await this.get<Session>('/api/session');
    this.session.set(s);
    return s;
  }

  /** Whether the caller holds acl on any object of the kind, for the Outgoing view. */
  async holdsAclAnywhere(): Promise<boolean> {
    try {
      const p = await this.search('', { permission: 'acl', limit: 0 });
      return (p.total ?? 0) > 0;
    } catch {
      return false;
    }
  }

  /** Whether the caller may create in some folder: "New" is offered only then. */
  async createsAnywhere(): Promise<boolean> {
    try {
      const p = await this.search('', { kinds: ['folder'], permission: 'create', limit: 0 });
      return (p.total ?? 0) > 0;
    } catch {
      return false;
    }
  }

  object(id: string): Promise<DirObject> {
    return this.get<DirObject>(`/api/objects/${enc(id)}`);
  }

  patch(id: string, body: Record<string, unknown>): Promise<DirObject> {
    return firstValueFrom(this.http.patch<DirObject>(`/api/objects/${enc(id)}`, body));
  }

  create(folderId: string, kind: Kind, body: Record<string, unknown>): Promise<Created> {
    return firstValueFrom(this.http.post<Created>(`/api/folders/${enc(folderId)}/${PLURAL[kind]}`, body));
  }

  move(id: string, folderId: string): Promise<DirObject> {
    return firstValueFrom(this.http.post<DirObject>(`/api/objects/${enc(id)}/move`, { folder_id: folderId }));
  }

  async remove(id: string): Promise<void> {
    await firstValueFrom(this.http.delete(`/api/objects/${enc(id)}`));
  }

  members(id: string, q: RelationQuery = {}): Promise<Page<Membership>> {
    return this.get<Page<Membership>>(`/api/groups/${enc(id)}/members`, params(q));
  }

  /** The groups a user belongs to: its membership rows (the group's id in group_id), paged. */
  memberships(userId: string, q: RelationQuery = {}): Promise<Page<Membership>> {
    return this.get<Page<Membership>>(`/api/principals/${enc(userId)}/memberships`, params(q));
  }

  async addMember(id: string, memberId: string, expiresAt: string | null, note: string): Promise<void> {
    await firstValueFrom(this.http.post(`/api/groups/${enc(id)}/members`, { member_id: memberId, expires_at: expiresAt, note }));
  }

  async removeMember(id: string, memberId: string): Promise<void> {
    await firstValueFrom(this.http.delete(`/api/groups/${enc(id)}/members/${enc(memberId)}`));
  }

  /** The entries on an object (its inherited ones too). */
  async acl(id: string): Promise<AclEntry[]> {
    return (await this.get<{ items: AclEntry[] }>(`/api/objects/${enc(id)}/acl`)).items;
  }

  /** The entries that name a principal, on targets the caller holds acl on. */
  async principalAcl(id: string): Promise<AclEntry[]> {
    return (await this.get<{ items: AclEntry[] }>(`/api/principals/${enc(id)}/acl`, { scope: 'all' })).items;
  }

  grant(id: string, principalId: string, permission: Permission, recursive: boolean): Promise<AclEntry> {
    return firstValueFrom(this.http.post<AclEntry>(`/api/objects/${enc(id)}/acl`, { principal_id: principalId, permission, recursive }));
  }

  async revoke(id: string, entryId: string): Promise<void> {
    await firstValueFrom(this.http.delete(`/api/objects/${enc(id)}/acl/${enc(entryId)}`));
  }

  /** Mails the user where to sign in and opens the address to sign-in codes for 7 days. */
  async sendSignIn(id: string): Promise<void> {
    await firstValueFrom(this.http.post(`/api/users/${enc(id)}/sign-in-mail`, null));
  }

  /** Approves a user awaiting approval. */
  approve(id: string): Promise<UserObj> {
    return firstValueFrom(this.http.post<UserObj>(`/api/users/${enc(id)}/approve`, null));
  }

  /** Deletes another user's password; their sessions end. */
  async deletePassword(id: string): Promise<void> {
    await firstValueFrom(this.http.delete(`/api/users/${enc(id)}/password`));
  }

  /** The user's sign-ins: browser applications' and devices', without the admin app's own (device-sign-ins). */
  userSignIns(id: string): Promise<SignInInfo[]> {
    return firstValueFrom(this.http.get<SignInInfo[]>(`/api/users/${enc(id)}/sign-ins`));
  }

  /** Ends one of the user's sign-ins by its reference; the user is mailed. */
  async endUserSignIn(id: string, ref: string): Promise<void> {
    await firstValueFrom(this.http.delete(`/api/users/${enc(id)}/sign-ins/${enc(ref)}`));
  }

  /** Ends every device sign-in of the user; the answer counts them by client. The user is mailed when any ended. */
  revokeDeviceSignIns(id: string): Promise<RevokeDevicesResult> {
    return firstValueFrom(this.http.post<RevokeDevicesResult>(`/api/users/${enc(id)}/sign-ins/revoke-devices`, null));
  }

  /** Removes the user's authenticator app; the user's sessions end and the user is mailed. */
  async removeTotp(id: string): Promise<void> {
    await firstValueFrom(this.http.delete(`/api/users/${enc(id)}/totp`));
  }

  /** Removes one of the user's passkeys; the user's sessions end and the user is mailed. */
  async removePasskey(id: string, passkeyId: string): Promise<void> {
    await firstValueFrom(this.http.delete(`/api/users/${enc(id)}/passkeys/${enc(passkeyId)}`));
  }

  async removeAvatar(id: string): Promise<void> {
    await firstValueFrom(this.http.delete(`/api/users/${enc(id)}/avatar`));
  }

  /** A client's principals (users, groups and folders who may sign in to it), a page at a time. */
  clientPrincipals(id: string, q: { q?: string; kinds?: Kind[]; after?: string; limit?: number } = {}): Promise<Page<ClientPrincipal>> {
    return this.get<Page<ClientPrincipal>>(`/api/clients/${enc(id)}/principals`, params(q));
  }

  addClientPrincipal(id: string, principalId: string): Promise<ClientObj> {
    return firstValueFrom(this.http.post<ClientObj>(`/api/clients/${enc(id)}/principals`, { principal_id: principalId }));
  }

  removeClientPrincipal(id: string, principalId: string): Promise<ClientObj> {
    return firstValueFrom(this.http.delete<ClientObj>(`/api/clients/${enc(id)}/principals/${enc(principalId)}`));
  }

  /** Sets a client's logo to a built-in one by name, or removes it with ''. */
  setClientLogo(id: string, logo: string): Promise<ClientObj> {
    return this.patch(id, { logo }) as Promise<ClientObj>;
  }

  /** Uploads a PNG, JPEG or WebP image as a client's logo, sent with the file's own type. */
  uploadClientLogo(id: string, file: Blob): Promise<ClientObj> {
    return firstValueFrom(this.http.put<ClientObj>(`/api/clients/${enc(id)}/logo`, file, { headers: { 'Content-Type': file.type } }));
  }

  /** Rotates a confidential client's secret; the new one is returned once. */
  async rotateSecret(id: string): Promise<string> {
    return (await firstValueFrom(this.http.post<{ secret: string }>(`/api/clients/${enc(id)}/secret`, null))).secret;
  }

  /** A page of the readable objects matching q and opts, with the total when asked for. */
  search(q: string, opts: SearchQuery = {}): Promise<Page<ListObj>> {
    return this.get<Page<ListObj>>('/api/search', params({ q, ...opts }));
  }
}
