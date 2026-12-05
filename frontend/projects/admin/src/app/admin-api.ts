import { HttpClient, HttpParams } from '@angular/common/http';
import { Injectable, inject, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';

export type Kind = 'folder' | 'user' | 'group' | 'client';
export type Permission = 'read' | 'write' | 'members' | 'create' | 'delete' | 'credentials' | 'acl' | 'admin';

/** A folder above an object, as `path` lists them (root first; the root folder is named `/`). */
export interface PathRef {
  id: string;
  name: string;
}

/**
 * How a response names a related object (design Decision 12): id, kind, name and the caller's
 * permissions always (empty: unreadable); the path and the displayed attributes only when readable.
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
  /** Audit targets and actors only: the object no longer exists. */
  deleted?: boolean;
  /** A user the caller can read: its second-factor kinds. */
  factors?: Factors;
  /** A user the caller can read: whether its email is verified. */
  email_verified?: boolean;
  /** A client the caller can read: its logo URL, `null` without one. */
  logo_url?: string | null;
}

/** A user's second-factor kinds: whether it has TOTP, and how many passkeys. */
export interface Factors {
  totp: boolean;
  passkeys: number;
}

interface Common {
  id: string;
  name: string;
  folder_id: string | null;
  permissions: Permission[];
  created_at: string;
  updated_at: string;
  /** The folders above the object, root first; on GET /api/objects/{id}, search results, writes and session roots. */
  path?: PathRef[];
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
  /** When the user was approved; `null` while awaiting approval (self-signup). */
  approved_at: string | null;
  avatar_url: string | null;
  second_factor: boolean;
  factors: Factors;
  /** Whether the current email was confirmed (a link or code mailed to it was used); read-only. */
  email_verified: boolean;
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
  access_token_ttl: number | null;
  online_ttl: number | null;
  offline_idle_ttl: number | null;
  offline_max_ttl: number | null;
  /** The logo: '' (none), a built-in logo's name, or 'upload' for an uploaded image. */
  logo: string;
  /** Host-relative URL of the logo, `null` without one. */
  logo_url: string | null;
  /** Who may sign in; only on GET /api/objects/{id} and writes to the client. */
  principals: Principal[];
}

/** A client's principal, a reference. */
export type Principal = Ref & { kind: 'user' | 'group' | 'folder' };

/** An object of the directory as the admin API renders it, with the caller's permissions on it. */
export type DirObject = FolderObj | UserObj | GroupObj | ClientObj;

/** GET /api/session. */
export interface Session {
  user: { id: string; username: string; display_name: string; avatar_url: string | null };
  /** Where the caller's delegation starts, each with `path`: the folders above it ([] for the root folder). */
  roots: DirObject[];
  profile_url: string;
}

/** A page of a cursor listing: `next` is the cursor of the following page, null at the end. */
export interface Page<T> {
  items: T[];
  next: string | null;
  total?: number;
}

/** A row of a group's members or of a user's memberships. */
export interface Member {
  member: Ref;
  expires_at: string | null;
  note: string;
}

export interface Membership {
  group: Ref;
  expires_at: string | null;
  note: string;
}

/** Query of GET /api/groups/{id}/members and GET /api/principals/{id}/memberships. */
export interface RelationQuery {
  q?: string;
  expiring?: boolean;
  after?: string;
  limit?: number;
}

/** Query of GET /api/search; `after` and `limit` only with `kind`. */
export interface SearchQuery {
  kind?: Kind;
  inactive?: boolean;
  /** Users only: only those awaiting approval, whatever `inactive` says. */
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
  /** Outgoing with scope=all: the principal the entry names, when it is not the object asked about. */
  via?: Ref;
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
  /** A reference for an existing user the caller can read; `{id: null, name: "system"}` for the system, `"anonymous"` for nobody signed in. */
  actor: Ref | { id: null; name: string; deleted?: boolean };
  action: string;
  /** `null` for an event without a target (a failed sign-in for a name that matches no user). */
  target: Ref | null;
  related_id: string | null;
  detail: Record<string, unknown> | null;
  /** The client address as recorded; only for callers holding admin recursively on the root folder. */
  client_addr?: string;
}

/** One counted step and outcome, summed per bucket (`GET /api/statistics`). */
export interface StatSeries {
  metric: string;
  action: string;
  values: number[];
}

/** Sign-in statistics of a period: `from` is the start of the first bucket, `to` the end of the last; a day is a UTC day. */
export interface Statistics {
  bucket: 'hour' | 'day';
  from: string;
  to: string;
  series: StatSeries[];
}

/** One of the caller's applications (GET /api/applications), as My apps lists it. */
export interface Application {
  client_id: string;
  name: string;
  launch_url: string;
  /** The client's logo (built-in or uploaded), host-relative; absent when it has none. */
  logo_url?: string;
}

/** A stored theme image: its host-relative URL (versioned by digest) and type. */
export interface ThemeImage {
  url: string;
  content_type: string;
}

/**
 * A login theme as the admin API returns it (GET /api/theme, GET /api/clients/{id}/theme): its own
 * values only, `""` and `null` where it inherits.
 */
export interface LoginTheme {
  wordmark: string;
  heading: string;
  message: string;
  accent: string;
  logo: ThemeImage | null;
  background: ThemeImage | null;
  updated_at: string | null;
  /**
   * The fields fixed by configuration, with their source: `IDP_SETTINGS_FILE` or the variable's name;
   * on the default, `overridable` for a configured list of fields clients may override.
   */
  configured: Partial<Record<ThemeField | 'overridable', string>>;
  /** The default's only: the fields clients may override (theming-follow-default design Decision 2). */
  overridable?: ThemeField[];
  /** A client's only: the fields it may not override. */
  locked?: ThemeField[];
  /** A client's only: the default theme's values, configured values laid over. */
  default?: ThemeValuesOf;
}

/** A theme's six values, as the default's values in a client's answer. */
export type ThemeValuesOf = Pick<LoginTheme, ThemeText | ThemeImageField>;

export type ThemeText = 'wordmark' | 'heading' | 'message' | 'accent';
export type ThemeImageField = 'logo' | 'background';
export type ThemeField = ThemeText | ThemeImageField;

/** A sign-in policy field (sign-in-policy design Decision 10, self-signup Decision 14, passkey-matrix Decision 1). */
export type PolicyField =
  | 'require_mfa' | 'require_passkey' | PasskeyField | 'allow_signup' | 'require_approval' | 'signup_folder_id';
export const POLICY_FIELDS: readonly PolicyField[] = [
  'require_mfa', 'require_passkey', 'passkey_key_uv', 'passkey_key', 'passkey_synced_uv', 'passkey_synced',
  'allow_signup', 'require_approval', 'signup_folder_id',
];
/** The passkey table's fields, one per kind of passkey answer (passkey-matrix design Decision 1). */
export type PasskeyField = 'passkey_key_uv' | 'passkey_key' | 'passkey_synced_uv' | 'passkey_synced';
export const PASSKEY_FIELDS: readonly PasskeyField[] = ['passkey_key_uv', 'passkey_key', 'passkey_synced_uv', 'passkey_synced'];
/** What a kind of passkey answer may do. */
export type PasskeyUse = 'sign-in' | 'second-factor' | 'none';
/** The boolean fields; `signup_folder_id` is a folder id, the passkey fields are uses. */
export type BoolPolicyField = Exclude<PolicyField, 'signup_folder_id' | PasskeyField>;

/** The policy's own values: booleans, uses, and the sign-up folder's id; `null` where unset. */
export type PolicyValues = Record<BoolPolicyField, boolean | null> & Record<PasskeyField, PasskeyUse | null> & { signup_folder_id: string | null };

/** What applies, field by field (a passkey requirement's implied MFA not folded in). */
export type EffectivePolicy = Record<BoolPolicyField, boolean> & Record<PasskeyField, PasskeyUse> & { signup_folder_id: string | null };

/** What the sign-up fields of a policy answer name: the folders (absent: deleted) and the admitting clients. */
interface PolicyRefs {
  /** The fields fixed by configuration, with their source: `IDP_SETTINGS_FILE` or the variable's name. */
  configured: Partial<Record<PolicyField | 'overridable', string>>;
  /** The clients admitting users of the effective sign-up folder (empty without an existing one). */
  signup_clients: Ref[];
  /** The existing folders the answer names, by id; a folder id not here names a deleted folder. */
  refs: Record<string, Ref>;
}

/** The default sign-in policy (GET /api/policy): own values, `null` where unset (the built-in). */
export interface DefaultPolicy extends PolicyValues, PolicyRefs {
  /** The fields clients may override. */
  overridable: PolicyField[];
  /** What applies, the built-ins included. */
  effective: EffectivePolicy;
}

/** A client's sign-in policy (GET /api/clients/{id}/policy): own values, `null` where it follows the default. */
export interface ClientPolicy extends PolicyValues, PolicyRefs {
  /** The fields the client may not override. */
  locked: PolicyField[];
  /** What applies, field by field. */
  effective: EffectivePolicy;
  /** What the default applies: the "Default" choice of each field. */
  default: EffectivePolicy;
  /** Whether the client's principals admit users of the effective sign-up folder; null without one. */
  signup_admitted: boolean | null;
}

/** A policy write: `null` unsets; `overridable` (the default only) replaces the list. */
export type PolicyPatch = Partial<PolicyValues> & { overridable?: PolicyField[] };

/** A created object; a confidential client carries its secret once. */
export type Created = DirObject & { secret?: string };

const PLURAL: Record<Kind, string> = { folder: 'folders', user: 'users', group: 'groups', client: 'clients' };

const enc = encodeURIComponent;

function relationParams(q: RelationQuery): Record<string, string> {
  const p: Record<string, string> = {};
  if (q.q) p['q'] = q.q;
  if (q.expiring) p['expiring'] = '1';
  if (q.after) p['after'] = q.after;
  if (q.limit) p['limit'] = String(q.limit);
  return p;
}

/** The admin API, one method per endpoint, and the caller's session. */
@Injectable({ providedIn: 'root' })
export class AdminApi {
  private readonly http = inject(HttpClient);
  readonly session = signal<Session | null>(null);
  /** The kind of the object the routed view shows, for the sidebar's active item. */
  readonly viewing = signal<Kind | null>(null);
  private aclAnywhere?: Promise<boolean>;
  private createAnywhere?: Promise<boolean>;

  private get<T>(url: string, params?: Record<string, string>): Promise<T> {
    return firstValueFrom(this.http.get<T>(url, { params: params ? new HttpParams({ fromObject: params }) : undefined }));
  }

  async loadSession(): Promise<Session> {
    const s = await this.get<Session>('/api/session');
    this.session.set(s);
    return s;
  }

  /** Whether the caller holds `acl` on any object (asked once per session, design Decision 8). */
  holdsAclAnywhere(): Promise<boolean> {
    this.aclAnywhere ??= Promise.all(
      (['folder', 'user', 'group', 'client'] as Kind[]).map((kind) =>
        this.search('', { kind, permission: 'acl', inactive: kind === 'user', limit: 0 }).then((p) => p.total ?? 0),
      ),
    ).then(
      (totals) => totals.some((n) => n > 0),
      () => {
        this.aclAnywhere = undefined;
        return false;
      },
    );
    return this.aclAnywhere;
  }

  /** Whether the caller may create in some folder (asked once per session): "New …" is offered only then. */
  createsAnywhere(): Promise<boolean> {
    this.createAnywhere ??= this.search('', { kind: 'folder', permission: 'create', limit: 0 }).then(
      (p) => (p.total ?? 0) > 0,
      () => {
        this.createAnywhere = undefined;
        return false;
      },
    );
    return this.createAnywhere;
  }

  /** One page of a folder's readable children: folders, users, groups, clients, each kind by name. */
  children(id: string, after?: string, limit?: number): Promise<Page<DirObject>> {
    return this.get<Page<DirObject>>(`/api/folders/${enc(id)}/children`, relationParams({ after, limit }));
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

  members(id: string, q: RelationQuery = {}): Promise<Page<Member>> {
    return this.get<Page<Member>>(`/api/groups/${enc(id)}/members`, relationParams(q));
  }

  async addMember(id: string, memberId: string, expiresAt: string | null, note: string): Promise<void> {
    await firstValueFrom(this.http.post(`/api/groups/${enc(id)}/members`, { member_id: memberId, expires_at: expiresAt, note }));
  }

  async removeMember(id: string, memberId: string): Promise<void> {
    await firstValueFrom(this.http.delete(`/api/groups/${enc(id)}/members/${enc(memberId)}`));
  }

  memberships(id: string, q: RelationQuery = {}): Promise<Page<Membership>> {
    return this.get<Page<Membership>>(`/api/principals/${enc(id)}/memberships`, relationParams(q));
  }

  async acl(id: string): Promise<AclEntry[]> {
    return (await this.get<{ items: AclEntry[] }>(`/api/objects/${enc(id)}/acl`)).items;
  }

  /** Entries naming the principal id, or anything it stands for (scope=all), on targets the caller holds acl on. */
  async principalAcl(id: string): Promise<AclEntry[]> {
    return (await this.get<{ items: AclEntry[] }>(`/api/principals/${enc(id)}/acl`, { scope: 'all' })).items;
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

  /** Approves a user awaiting approval; 409 `not_awaiting` when approved already. */
  approve(id: string): Promise<UserObj> {
    return firstValueFrom(this.http.post<UserObj>(`/api/users/${enc(id)}/approve`, null));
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

  /** Without `kind`: at most 50 of every kind, unpaged (q 2+ characters); with `kind`: a page and the total. */
  search(q: string, opts: SearchQuery = {}): Promise<Page<DirObject>> {
    const params: Record<string, string> = {};
    if (q) params['q'] = q;
    if (opts.kind) params['kind'] = opts.kind;
    if (opts.inactive) params['inactive'] = '1';
    if (opts.awaiting) params['awaiting'] = '1';
    if (opts.under) params['under'] = opts.under;
    if (opts.permission) params['permission'] = opts.permission;
    if (opts.after) params['after'] = opts.after;
    if (opts.limit != null) params['limit'] = String(opts.limit);
    return this.get<Page<DirObject>>('/api/search', params);
  }

  /** The theme's base path: the default's for `null`, else the client's (an object id). */
  private themePath(id: string | null): string {
    return id === null ? '/api/theme' : `/api/clients/${enc(id)}/theme`;
  }

  theme(id: string | null): Promise<LoginTheme> {
    return this.get<LoginTheme>(this.themePath(id));
  }

  /** Changes the named texts and the accent, `""` making a field inherit; on the default also the fields clients may override. */
  patchTheme(id: string | null, body: Partial<Record<ThemeText, string>> & { overridable?: ThemeField[] }): Promise<LoginTheme> {
    return firstValueFrom(this.http.patch<LoginTheme>(this.themePath(id), body));
  }

  /** Puts the image as the request body, declared by its own type. */
  putThemeImage(id: string | null, which: ThemeImageField, image: Blob): Promise<LoginTheme> {
    return firstValueFrom(this.http.put<LoginTheme>(`${this.themePath(id)}/${which}`, image, { headers: { 'Content-Type': image.type } }));
  }

  /** Sets a client's logo to a built-in one by name, or removes it with ''. */
  setClientLogo(id: string, logo: string): Promise<ClientObj> {
    return this.patch(id, { logo }) as Promise<ClientObj>;
  }

  /** Uploads a PNG, JPEG or WebP image as a client's logo, sent with the file's own type. */
  uploadClientLogo(id: string, file: Blob): Promise<ClientObj> {
    return firstValueFrom(this.http.put<ClientObj>(`/api/clients/${enc(id)}/logo`, file, { headers: { 'Content-Type': file.type } }));
  }

  deleteThemeImage(id: string | null, which: ThemeImageField): Promise<LoginTheme> {
    return firstValueFrom(this.http.delete<LoginTheme>(`${this.themePath(id)}/${which}`));
  }

  /** The default's policy for `null`, else the client's (an object id). */
  policy(id: string | null): Promise<DefaultPolicy | ClientPolicy> {
    return this.get(id === null ? '/api/policy' : `/api/clients/${enc(id)}/policy`);
  }

  patchPolicy(id: string | null, body: PolicyPatch): Promise<DefaultPolicy | ClientPolicy> {
    return firstValueFrom(this.http.patch<DefaultPolicy | ClientPolicy>(id === null ? '/api/policy' : `/api/clients/${enc(id)}/policy`, body));
  }

  /** The caller's own applications, the list My apps shows. */
  applications(): Promise<Application[]> {
    return this.get<Application[]>('/api/applications');
  }

  /** The sign-in statistics; without options the last 24 hours in hourly buckets. */
  statistics(opts: { bucket?: 'hour' | 'day'; from?: string; to?: string } = {}): Promise<Statistics> {
    const params: Record<string, string> = {};
    if (opts.bucket) params['bucket'] = opts.bucket;
    if (opts.from) params['from'] = opts.from;
    if (opts.to) params['to'] = opts.to;
    return this.get<Statistics>('/api/statistics', params);
  }

  /** `since` (inclusive) and `until` (exclusive): RFC 3339 times. */
  audit(opts: { object?: string; before?: string; since?: string; until?: string; limit?: number } = {}): Promise<Page<AuditEvent>> {
    const params: Record<string, string> = {};
    if (opts.object) params['object'] = opts.object;
    if (opts.before) params['before'] = opts.before;
    if (opts.since) params['since'] = opts.since;
    if (opts.until) params['until'] = opts.until;
    if (opts.limit) params['limit'] = String(opts.limit);
    return this.get<Page<AuditEvent>>('/api/audit', params);
  }
}
