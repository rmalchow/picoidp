import { HttpClient, HttpParams } from '@angular/common/http';
import { Injectable, inject, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';

export type Kind = 'folder' | 'user' | 'group' | 'client';
export type Permission = 'read' | 'write' | 'members' | 'create' | 'delete' | 'credentials' | 'acl' | 'admin';

/** How a response names a related object; `kind` is absent where the context implies it. */
export interface Ref {
  id: string;
  kind?: Kind;
  name: string;
}

interface Common {
  id: string;
  name: string;
  folder_id: string | null;
  permissions: Permission[];
  created_at: string;
  updated_at: string;
  /** The folders above the object, root first; on GET /api/objects/{id}, writes and session roots. */
  path?: Ref[];
}

export interface FolderObj extends Common {
  kind: 'folder';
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
  avatar_url: string | null;
  second_factor: boolean;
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
  groups_claim: 'client' | 'all';
  groups_format: 'name' | 'path';
  access_token_ttl: number | null;
  online_ttl: number | null;
  offline_idle_ttl: number | null;
  offline_max_ttl: number | null;
  /** Who may sign in; only on GET /api/objects/{id} and writes to the client. */
  principals: Principal[];
}

/** A client's principal; `path` (the folders above it) only when the caller can read it. */
export type Principal = Ref & { kind: 'user' | 'group' | 'folder'; path?: { id: string; name: string }[] };

/** An object of the directory as the admin API renders it, with the caller's permissions on it. */
export type DirObject = FolderObj | UserObj | GroupObj | ClientObj;

/** GET /api/session. */
export interface Session {
  user: { id: string; username: string; display_name: string; avatar_url: string | null };
  /** Where the caller's delegation starts, each with `path`: the folders above it ([] for the root folder). */
  roots: DirObject[];
  profile_url: string;
}

export interface Member {
  member: Ref;
  expires_at: string | null;
  note: string;
}

/** GET /api/principals/{id}/memberships: a page of a user's groups, by the listing cursor. */
export interface Memberships {
  items: { group: Ref; expires_at: string | null; note: string }[];
  next: string | null;
  total: number;
}

export interface AclEntry {
  id: string;
  permission: Permission;
  recursive: boolean;
  inherited: boolean;
  principal: Ref;
  target: Ref;
}

export interface Effective {
  permissions: Permission[];
  entries: AclEntry[];
  /** `read` held without an entry giving it: the user holds access to objects below (read extends upwards). */
  read_from_below: boolean;
}

export interface AuditEvent {
  id: string;
  occurred_at: string;
  actor: { id: string | null; name: string };
  action: string;
  target: { id: string; kind: Kind };
  related_id: string | null;
  detail: Record<string, unknown> | null;
}

export interface AuditPage {
  items: AuditEvent[];
  next: string | null;
}

/** A created object; a confidential client carries its secret once. */
export type Created = DirObject & { secret?: string };

const PLURAL: Record<Kind, string> = { folder: 'folders', user: 'users', group: 'groups', client: 'clients' };

const enc = encodeURIComponent;

/** The admin API, one method per endpoint, and the caller's session. */
@Injectable({ providedIn: 'root' })
export class AdminApi {
  private readonly http = inject(HttpClient);
  readonly session = signal<Session | null>(null);
  /** A one-off note for the next object view (never a secret). */
  readonly notice = signal<string | null>(null);

  private get<T>(url: string, params?: Record<string, string>): Promise<T> {
    return firstValueFrom(this.http.get<T>(url, { params: params ? new HttpParams({ fromObject: params }) : undefined }));
  }

  async loadSession(): Promise<Session> {
    const s = await this.get<Session>('/api/session');
    this.session.set(s);
    return s;
  }

  async children(id: string): Promise<DirObject[]> {
    return (await this.get<{ items: DirObject[] }>(`/api/folders/${enc(id)}/children`)).items;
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

  async members(id: string): Promise<Member[]> {
    return (await this.get<{ items: Member[] }>(`/api/groups/${enc(id)}/members`)).items;
  }

  async addMember(id: string, memberId: string, expiresAt: string | null, note: string): Promise<void> {
    await firstValueFrom(this.http.post(`/api/groups/${enc(id)}/members`, { member_id: memberId, expires_at: expiresAt, note }));
  }

  async removeMember(id: string, memberId: string): Promise<void> {
    await firstValueFrom(this.http.delete(`/api/groups/${enc(id)}/members/${enc(memberId)}`));
  }

  memberships(id: string): Promise<Memberships> {
    return this.get<Memberships>(`/api/principals/${enc(id)}/memberships`);
  }

  async acl(id: string): Promise<AclEntry[]> {
    return (await this.get<{ items: AclEntry[] }>(`/api/objects/${enc(id)}/acl`)).items;
  }

  grant(id: string, principalId: string, permission: Permission, recursive: boolean): Promise<AclEntry> {
    return firstValueFrom(
      this.http.post<AclEntry>(`/api/objects/${enc(id)}/acl`, { principal_id: principalId, permission, recursive }),
    );
  }

  async revoke(id: string, entryId: string): Promise<void> {
    await firstValueFrom(this.http.delete(`/api/objects/${enc(id)}/acl/${enc(entryId)}`));
  }

  effective(id: string, userId?: string): Promise<Effective> {
    return this.get<Effective>(`/api/objects/${enc(id)}/effective`, userId ? { user: userId } : undefined);
  }

  async passwordReset(id: string): Promise<void> {
    await firstValueFrom(this.http.post(`/api/users/${enc(id)}/password-reset`, null));
  }

  async removeMfa(id: string): Promise<void> {
    await firstValueFrom(this.http.delete(`/api/users/${enc(id)}/mfa`));
  }

  async removeAvatar(id: string): Promise<void> {
    await firstValueFrom(this.http.delete(`/api/users/${enc(id)}/avatar`));
  }

  async rotateSecret(id: string): Promise<string> {
    return (await firstValueFrom(this.http.post<{ secret: string }>(`/api/clients/${enc(id)}/secret`, null))).secret;
  }

  addClientPrincipal(id: string, principalId: string): Promise<ClientObj> {
    return firstValueFrom(this.http.post<ClientObj>(`/api/clients/${enc(id)}/principals`, { principal_id: principalId }));
  }

  removeClientPrincipal(id: string, principalId: string): Promise<ClientObj> {
    return firstValueFrom(this.http.delete<ClientObj>(`/api/clients/${enc(id)}/principals/${enc(principalId)}`));
  }

  async search(q: string): Promise<DirObject[]> {
    return (await this.get<{ items: DirObject[] }>('/api/search', { q })).items;
  }

  audit(opts: { object?: string; before?: string } = {}): Promise<AuditPage> {
    const params: Record<string, string> = {};
    if (opts.object) params['object'] = opts.object;
    if (opts.before) params['before'] = opts.before;
    return this.get<AuditPage>('/api/audit', params);
  }
}
