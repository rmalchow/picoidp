import { HttpClient, HttpParams } from '@angular/common/http';
import { Injectable, inject, signal } from '@angular/core';
import { type Application, type Page, type ThemeBrand, followLanguage } from '@idp/kit';
import { firstValueFrom } from 'rxjs';
import { KINDS, PLURAL } from './rules';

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
  /** A user the caller can read: its last completed sign-in, `null` for none. */
  last_sign_in_at?: string | null;
  /** A client the caller can read: its logo URL, `null` without one. */
  logo_url?: string | null;
}

/** A user's second-factor kinds: whether it has TOTP, and how many passkeys, with their last uses. */
export interface Factors {
  totp: boolean;
  passkeys: number;
  /** The TOTP's last use; `null` while unused since it was added. */
  totp_used_at?: string | null;
  /** The latest use among the passkeys; `null` while none was used. */
  passkeys_used_at?: string | null;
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
  /** The user's last completed sign-in (a step-up is none); `null` for none. */
  last_sign_in_at: string | null;
  /** Whether the user has a password (a listed object only). */
  has_password?: boolean;
  /** Until when an unverified address may receive sign-in codes; `null` for none (a listed object only). */
  code_window_until?: string | null;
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
  /** Every authorization request asks which account to use (the account choice). */
  ask_every_time: boolean;
  /** Never asks for consent: the user is taken to have allowed every scope it requests. */
  implicit_consent: boolean;
  /** Authorization requests must carry a PKCE code challenge; always true for a public client. */
  require_pkce: boolean;
  /** The logo: '' (none), a built-in logo's name, or 'upload' for an uploaded image. */
  logo: string;
  /** Host-relative URL of the logo, `null` without one. */
  logo_url: string | null;
  /** The client's sign-in requirement: what it adds to the server's setting. */
  require_second_factor: boolean;
  /** The methods that count here, among the server's; [] for the server's. */
  second_factor_methods: SecondFactor[];
  require_user_verification: boolean;
  refuse_passkey_alone: boolean;
  refuse_mail_fallback: boolean;
  /** The server's setting at the time of the answer, whatever the caller may read of it. */
  server_requirement: ServerRequirement;
}

/** The server's sign-in setting as a client answer gives it. */
export interface ServerRequirement {
  second_factor_required: boolean;
  second_factor_methods: SecondFactor[];
  second_factor_user_verification: boolean;
  passkey_first_factor: boolean;
  mail_fallback: boolean;
}

/** An object of the directory as the admin API renders it, with the caller's permissions on it. */
export type DirObject = FolderObj | UserObj | GroupObj | ClientObj;

/**
 * An object as a listing returns it (GET /api/search, design Decision 18): its list record, permissions and
 * folders above, not every attribute; those come from GET /api/objects/{id} (a DirObject).
 */
export type ListObj =
  | FolderObj
  | Omit<UserObj, 'given_name' | 'family_name' | 'code_window_until'>
  | GroupObj
  | (Pick<ClientObj, keyof Common | 'kind' | 'client_id' | 'display_name' | 'launch_url' | 'logo' | 'logo_url'>);

/** GET /api/session. */
export interface Session {
  user: { id: string; username: string; display_name: string; avatar_url: string | null };
  /** Where the caller's delegation starts, each with `path`: the folders above it ([] for the root folder). */
  roots: DirObject[];
  profile_url: string;
  /** The server's build version, for the footer. */
  version: string;
  /** The default theme's brand, for the top bar. */
  brand?: ThemeBrand;
  /** The app's language for this browser: its pick, else its default. */
  language?: string;
}

/** A page of a cursor listing: `next` is the cursor of the following page, null at the end. */
export type { Page } from '@idp/kit';

/** A membership, a row of a group's members or of a user's memberships, newest first; it names its user and group by id only. */
export interface Membership {
  id: string;
  group_id: string;
  member_user_id: string;
  expires_at: string | null;
  /** Absent when the caller cannot read the row's other side. */
  note?: string;
  created_at: string;
}

/** A row of a client's principals (GET /api/clients/{id}/principals), newest first; it names the principal by id and kind only. */
export interface ClientPrincipal {
  client_id: string;
  principal_id: string;
  principal_kind: 'user' | 'group' | 'folder';
  created_at: string;
}

/** A mapping row with its other side: the object when the caller can read it, else a reference by id and kind alone. */
export interface Resolved<R> {
  row: R;
  other: Ref;
}

/** Query of GET /api/groups/{id}/members and GET /api/principals/{id}/memberships. */
export interface RelationQuery {
  q?: string;
  expiring?: boolean;
  after?: string;
  limit?: number;
}

/** Query of GET /api/search; every field narrows the listing, all combinable (design Decision 16). */
export interface SearchQuery {
  kinds?: Kind[];
  ids?: string[];
  parent?: string;
  member_of?: string;
  member?: string;
  principal_of?: string;
  inactive?: boolean;
  /** Users only: only those awaiting approval, whatever `inactive` says. */
  awaiting?: boolean;
  under?: string;
  permission?: Permission;
  after?: string;
  limit?: number;
}

/** GET /api/approvals: whether the caller decides sign-ups or group requests at all, and how many wait for them. */
export interface Approvals {
  approver: boolean;
  signups: number;
  requests: number;
}

/** A membership request the caller may decide (GET /api/requests), newest first. */
export interface MembershipRequest {
  id: string;
  kind: 'join' | 'extend';
  /** Free text the requester typed: shown as text, never as markup. */
  reason: string;
  created_at: string;
  group: Ref;
  user: Ref;
  /** An extension only: the membership's current expiry. */
  expires_at?: string | null;
  /** An extension only: the current expiry plus the last term, the Approve… row's default. */
  suggested_expires_at?: string;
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
  /** `read` held as a current member of this group, without an entry giving it. */
  read_as_member: boolean;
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
  /** `roboto-condensed` or `noto-sans`; '' inherits (theme-fonts). */
  font: string;
  /** theme-looks: the corners, the card's shadow, and the background preset (the background image's alternative); '' inherits. */
  corners: string;
  shadow: string;
  /** topbar-style: the top bar's style (follow, dark or accent) and the logo plate (none or light); '' inherits. */
  topbar: string;
  logo_plate: string;
  background_preset: string;
  logo: ThemeImage | null;
  background: ThemeImage | null;
  updated_at: string | null;
  /**
   * The fields fixed by configuration, with their source (`IDP_SETTINGS_FILE` or the variable's name), which the app does not show;
   * on the default, `overridable` for a configured list of fields clients may override.
   */
  configured: Partial<Record<ThemeField | 'background_preset' | 'overridable', string>>;
  /** The default's only: the fields clients may override (theming-follow-default design Decision 2). */
  overridable?: ThemeField[];
  /** A client's only: the fields it may not override. */
  locked?: ThemeField[];
  /** A client's only: the default theme's values, configured values laid over. */
  default?: ThemeValuesOf;
}

/** A theme's values, as the default's values in a client's answer. */
export type ThemeValuesOf = Pick<LoginTheme, ThemeText | ThemeImageField>;

/** The theme's string fields: the texts, the accent, the font and the looks (theme-looks). */
export type ThemeText = 'wordmark' | 'heading' | 'message' | 'accent' | 'font' | 'corners' | 'shadow' | 'topbar' | 'logo_plate' | 'background_preset';
export type ThemeImageField = 'logo' | 'background';
/** The fields "Clients may override" names: the background covers its preset. */
export type ThemeField = Exclude<ThemeText, 'background_preset'> | ThemeImageField;

/** A second-factor method of the sign-in setting. */
export type SecondFactor = 'totp' | 'passkey';
/** Every second-factor method, in canonical order: lists of them are always built in this order. */
export const SECOND_FACTOR_METHODS: readonly SecondFactor[] = ['totp', 'passkey'];

/** A stored field of the server-wide sign-in setting. */
export type PolicyField =
  | 'passkey_first_factor' | 'second_factor_required' | 'second_factor_methods' | 'second_factor_user_verification' | 'mail_fallback'
  | 'admin_second_factor_methods' | 'admin_require_user_verification' | 'admin_refuse_passkey_alone' | 'admin_refuse_mail_fallback'
  | 'allow_signup' | 'require_approval' | 'signup_folder_id';
export const POLICY_FIELDS: readonly PolicyField[] = [
  'passkey_first_factor', 'second_factor_required', 'second_factor_methods', 'second_factor_user_verification', 'mail_fallback',
  'admin_second_factor_methods', 'admin_require_user_verification', 'admin_refuse_passkey_alone', 'admin_refuse_mail_fallback',
  'allow_signup', 'require_approval', 'signup_folder_id',
];
/** A field configuration may set: the stored ones, and the break-glass `admin_require_second_factor`. */
export type ConfiguredField = PolicyField | 'admin_require_second_factor';

/** What applies, the built-ins included. */
export interface EffectivePolicy {
  /** A passkey with user verification signs in on its own. */
  passkey_first_factor: boolean;
  /** Every sign-in where an application adds nothing needs a second factor. */
  second_factor_required: boolean;
  /** The second-factor methods that count and may be added; empty: none. */
  second_factor_methods: SecondFactor[];
  /** A passkey counts only with a PIN or biometric. */
  second_factor_user_verification: boolean;
  /** A mailed code stands in for users holding no factor that counts. */
  mail_fallback: boolean;
  /** The admin app requires a second factor: only configuration turns it off. */
  admin_require_second_factor: boolean;
  /** The admin app's methods, among the server's; empty: the server's. */
  admin_second_factor_methods: SecondFactor[];
  admin_require_user_verification: boolean;
  admin_refuse_passkey_alone: boolean;
  admin_refuse_mail_fallback: boolean;
  allow_signup: boolean;
  require_approval: boolean;
  signup_folder_id: string | null;
}

/** Enabled users counted by the second factors they hold (an authenticator app, a passkey). */
export interface Enrolment {
  totp_only: number;
  passkey_only: number;
  both: number;
  none: number;
}

/** The setting's own values: `null` where unset (the built-in). */
export type PolicyValues = { [F in PolicyField]: EffectivePolicy[F] | null };

/** The server-wide sign-in setting (GET /api/policy). */
export interface Policy extends PolicyValues {
  effective: EffectivePolicy;
  /** The fields fixed by configuration, with their source (`IDP_SETTINGS_FILE` or the variable's name), which the app does not show. */
  configured: Partial<Record<ConfiguredField, string>>;
  /** The clients admitting users of the effective sign-up folder (empty without an existing one). */
  signup_clients: Ref[];
  /** The existing folders the answer names, by id; a folder id not here names a deleted folder. */
  refs: Record<string, Ref>;
  enrolment: Enrolment | null; // null unless the caller may read the statistics
}

/** A write of the setting: `null` unsets. */
export type PolicyPatch = Partial<PolicyValues>;

/** A created object; a confidential client carries its secret once. */
export type Created = DirObject & { secret?: string };

const enc = encodeURIComponent;

/**
 * A query object as request parameters: each field under its name (`kinds` as `kind`, `ids` as `id`), an array
 * repeated, `true` as `1`; undefined, null, false, empty strings and empty arrays left out (0 is sent).
 */
const PARAM: Record<string, string> = { kinds: 'kind', ids: 'id' };

function params(q: object): Record<string, string | string[]> {
  const p: Record<string, string | string[]> = {};
  for (const [k, v] of Object.entries(q)) {
    if (v == null || v === false || v === '' || (Array.isArray(v) && !v.length)) continue;
    p[PARAM[k] ?? k] = Array.isArray(v) ? v.map(String) : v === true ? '1' : String(v);
  }
  return p;
}

/** The admin API, one method per endpoint, and the caller's session. */
@Injectable({ providedIn: 'root' })
export class AdminApi {
  private readonly http = inject(HttpClient);
  readonly session = signal<Session | null>(null);
  /** The kind of the object the routed view shows, for the sidebar's active item. */
  readonly viewing = signal<Kind | null>(null);
  /** What waits for the caller's approval (GET /api/approvals); null until loaded. */
  readonly pending = signal<Approvals | null>(null);
  private aclAnywhere?: Promise<boolean>;
  private createAnywhere?: Promise<boolean>;

  private get<T>(url: string, params?: Record<string, string | string[]>): Promise<T> {
    return firstValueFrom(this.http.get<T>(url, { params: params ? new HttpParams({ fromObject: params }) : undefined }));
  }

  /** Loads the session; what was asked once per session (holdsAclAnywhere, createsAnywhere) is asked anew. */
  async loadSession(): Promise<Session> {
    const s = await this.get<Session>('/api/session');
    if (!this.session()) followLanguage(s.language); // at the start only: a later load never undoes a choice
    this.aclAnywhere = this.createAnywhere = undefined;
    this.session.set(s);
    return s;
  }

  /** Whether the caller holds `acl` on any object (asked once per session, design Decision 8). */
  holdsAclAnywhere(): Promise<boolean> {
    this.aclAnywhere ??= Promise.all(
      KINDS.map((kind) =>
        this.search('', { kinds: [kind], permission: 'acl', inactive: kind === 'user', limit: 0 }).then((p) => p.total ?? 0),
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
    this.createAnywhere ??= this.search('', { kinds: ['folder'], permission: 'create', limit: 0 }).then(
      (p) => (p.total ?? 0) > 0,
      () => {
        this.createAnywhere = undefined;
        return false;
      },
    );
    return this.createAnywhere;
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

  async addMember(id: string, memberId: string, expiresAt: string | null, note: string): Promise<void> {
    await firstValueFrom(this.http.post(`/api/groups/${enc(id)}/members`, { member_id: memberId, expires_at: expiresAt, note }));
  }

  async removeMember(id: string, memberId: string): Promise<void> {
    await firstValueFrom(this.http.delete(`/api/groups/${enc(id)}/members/${enc(memberId)}`));
  }

  memberships(id: string, q: RelationQuery = {}): Promise<Page<Membership>> {
    return this.get<Page<Membership>>(`/api/principals/${enc(id)}/memberships`, params(q));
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

  /** "Send sign-in": mails the user where to sign in (no secret) and opens their address to sign-in codes for 7 days. */
  async sendSignIn(id: string): Promise<void> {
    await firstValueFrom(this.http.post(`/api/users/${enc(id)}/sign-in-mail`, null));
  }

  /** Approves a user awaiting approval; 409 `not_awaiting` when approved already. */
  approve(id: string): Promise<UserObj> {
    return firstValueFrom(this.http.post<UserObj>(`/api/users/${enc(id)}/approve`, null));
  }

  approvals(): Promise<Approvals> {
    return this.get<Approvals>('/api/approvals');
  }

  /** Loads what waits for the caller into `pending`; a failure keeps what was known. */
  async loadPending(): Promise<void> {
    try {
      this.pending.set(await this.approvals());
    } catch {
      // the sidebar and the Overview show what they had
    }
  }

  /** A page of the membership requests the caller may decide, newest first. */
  requests(q: { after?: string; limit?: number } = {}): Promise<Page<MembershipRequest>> {
    return this.get<Page<MembershipRequest>>('/api/requests', params(q));
  }

  /** Approves a request: the membership until expiresAt (null: none); without note an extension keeps its note. 404: decided meanwhile. */
  async approveRequest(id: string, expiresAt: string | null, note?: string): Promise<void> {
    await firstValueFrom(this.http.post(`/api/requests/${enc(id)}/approve`, note === undefined ? { expires_at: expiresAt } : { expires_at: expiresAt, note }));
  }

  async declineRequest(id: string): Promise<void> {
    await firstValueFrom(this.http.post(`/api/requests/${enc(id)}/decline`, null));
  }

  /** Deletes another user's password (never the caller's own: 409 `own_password`); their sessions end and they are mailed. */
  async deletePassword(id: string): Promise<void> {
    await firstValueFrom(this.http.delete(`/api/users/${enc(id)}/password`));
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

  /** One page of a client's principals, newest first; `kinds` and `q` narrow it (`q` to readable principals). */
  clientPrincipals(id: string, q: RelationQuery & { kinds?: Kind[] } = {}): Promise<Page<ClientPrincipal>> {
    return this.get<Page<ClientPrincipal>>(`/api/clients/${enc(id)}/principals`, params(q));
  }

  addClientPrincipal(id: string, principalId: string): Promise<ClientObj> {
    return firstValueFrom(this.http.post<ClientObj>(`/api/clients/${enc(id)}/principals`, { principal_id: principalId }));
  }

  removeClientPrincipal(id: string, principalId: string): Promise<ClientObj> {
    return firstValueFrom(this.http.delete<ClientObj>(`/api/clients/${enc(id)}/principals/${enc(principalId)}`));
  }

  /** A page of the readable objects matching q and opts, with the total; `limit` 50 when not given. */
  search(q: string, opts: SearchQuery = {}): Promise<Page<ListObj>> {
    return this.get<Page<ListObj>>('/api/search', params({ q, ...opts }));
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

  /** The server-wide sign-in setting. */
  policy(): Promise<Policy> {
    return this.get('/api/policy');
  }

  patchPolicy(body: PolicyPatch): Promise<Policy> {
    return firstValueFrom(this.http.patch<Policy>('/api/policy', body));
  }

  /** The caller's own applications, the list My apps shows. */
  applications(): Promise<Application[]> {
    return this.get<Application[]>('/api/applications');
  }

  /** The sign-in statistics; without options the last 24 hours in hourly buckets. */
  statistics(opts: { bucket?: 'hour' | 'day'; from?: string; to?: string } = {}): Promise<Statistics> {
    return this.get<Statistics>('/api/statistics', params(opts));
  }

  /** `since` (inclusive) and `until` (exclusive): RFC 3339 times. */
  audit(opts: { object?: string; before?: string; since?: string; until?: string; limit?: number } = {}): Promise<Page<AuditEvent>> {
    return this.get<Page<AuditEvent>>('/api/audit', params(opts));
  }
}

/** The readable objects among ids, by id, in one search per 100 ids (inactive users included); an id not in the map is unreadable or gone. */
export async function resolve(api: Pick<AdminApi, 'search'>, ids: readonly string[]): Promise<Map<string, ListObj>> {
  const all = [...new Set(ids)];
  const out = new Map<string, ListObj>();
  for (let i = 0; i < all.length; i += 100) {
    const chunk = all.slice(i, i + 100);
    for (const o of (await api.search('', { ids: chunk, inactive: true, limit: chunk.length })).items) out.set(o.id, o);
  }
  return out;
}

/** A page of mapping rows with each row's other side resolved: one search per page (object-query Decision 17). */
export async function resolved<R>(api: Pick<AdminApi, 'search'>, page: Page<R>, other: (r: R) => { id: string; kind: Kind }): Promise<Page<Resolved<R>>> {
  const objs = await resolve(api, page.items.map((r) => other(r).id));
  const items = page.items.map((row) => {
    const o = other(row);
    return { row, other: objs.get(o.id) ?? { id: o.id, kind: o.kind, permissions: [] } };
  });
  return { ...page, items };
}
