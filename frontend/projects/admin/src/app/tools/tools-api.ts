import { HttpClient, HttpParams } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import type { Page } from '@pico/pico-uikit';
import { firstValueFrom } from 'rxjs';

/** The kinds of object in the directory. */
export type Kind = 'folder' | 'user' | 'group' | 'client';
export type Permission = 'read' | 'write' | 'members' | 'create' | 'delete' | 'credentials' | 'acl' | 'admin';

/** A folder above an object, root first; the root folder is named "/". */
export interface PathRef {
  id: string;
  name: string;
}

/** A related object as a response names it: id always, the rest only where the caller may read it. */
export interface Ref {
  id: string;
  kind?: Kind;
  name?: string;
  display_name?: string;
  email?: string;
  permissions?: Permission[];
  path?: PathRef[];
  active?: boolean;
  /** An audit target or actor that no longer exists. */
  deleted?: boolean;
}

/** An object as a listing returns it (GET /api/search). */
export interface ListObj {
  id: string;
  kind: Kind;
  name: string;
  folder_id: string | null;
  permissions: Permission[];
  path?: PathRef[];
  display_name?: string;
  email?: string;
  username?: string;
  active?: boolean;
  approved_at?: string | null;
  created_at?: string;
}

/** A session root: where the caller's delegation starts (GET /api/session). */
export type Root = ListObj;

/** GET /api/session. */
export interface Session {
  user: { id: string; username: string; display_name: string; avatar_url: string | null };
  roots: Root[];
  profile_url: string;
  version: string;
  /** The build's UTC day, YYYY-MM-DD. */
  build_date: string;
  /** The language this browser shows (offered tag); the server keeps it per browser. */
  language: string;
}

/** GET /api/approvals: whether the caller decides sign-ups or group requests, and how many wait for them. */
export interface Approvals {
  approver: boolean;
  signups: number;
  requests: number;
}

/** A membership request the caller may decide (GET /api/requests), newest first. */
export interface MembershipRequest {
  id: string;
  kind: 'join' | 'extend';
  /** Free text the requester typed: always shown as text. */
  reason: string;
  created_at: string;
  group: Ref;
  user: Ref;
  /** An extension only: the membership's current expiry. */
  expires_at?: string | null;
  /** An extension only: the default expiry for the Approve form. */
  suggested_expires_at?: string;
}

/** One audit event (GET /api/audit). */
export interface AuditEvent {
  id: string;
  occurred_at: string;
  actor: Ref | { id: null; name: string; deleted?: boolean };
  action: string;
  target: Ref | null;
  related_id: string | null;
  detail: Record<string, unknown> | null;
  client_addr?: string;
}

/** One counted step and outcome, summed per bucket. */
export interface StatSeries {
  metric: string;
  action: string;
  values: number[];
}

/** Sign-in statistics of a period (GET /api/statistics). */
export interface Statistics {
  bucket: 'hour' | 'day';
  from: string;
  to: string;
  series: StatSeries[];
}

export type SecondFactor = 'totp' | 'passkey';

/** The server-wide sign-in setting, as stored (null: the built-in). */
export interface PolicyValues {
  passkey_first_factor: boolean | null;
  second_factor_required: boolean | null;
  second_factor_methods: SecondFactor[] | null;
  second_factor_user_verification: boolean | null;
  mail_fallback: boolean | null;
  admin_second_factor_methods: SecondFactor[] | null;
  admin_require_user_verification: boolean | null;
  admin_refuse_passkey_alone: boolean | null;
  admin_refuse_mail_fallback: boolean | null;
  allow_signup: boolean | null;
  require_approval: boolean | null;
  /** The folder new sign-ups land in; null: the built-in one. */
  signup_folder_id: string | null;
}

/** GET /api/policy: the stored values, what applies, and the fields fixed by configuration (the app shows them locked). */
export interface Policy extends PolicyValues {
  effective: PolicyValues & { admin_require_second_factor: boolean };
  configured: Partial<Record<keyof PolicyValues | 'admin_require_second_factor', string>>;
}

export type PolicyPatch = Partial<PolicyValues>;

/** A stored theme image. */
export interface ThemeImage {
  url: string;
  content_type: string;
}

/** The default login theme (GET /api/theme): its own values, "" where the built-in applies. */
export interface LoginTheme {
  wordmark: string;
  accent: string;
  topbar: string;
  background_preset: string;
  logo: ThemeImage | null;
  background: ThemeImage | null;
  configured: Partial<Record<string, string>>;
}

/** A theme picture: the logo or the background. */
export type ThemeImageField = 'logo' | 'background';

export const BACKGROUND_PRESETS: readonly string[] = ['plain', 'aurora', 'gradient', 'dots', 'grid', 'spectrum', 'deep'];
export const TOPBARS: readonly string[] = ['follow', 'dark', 'accent'];

/** Query of GET /api/search; every field narrows the listing. */
export interface SearchQuery {
  kinds?: Kind[];
  ids?: string[];
  inactive?: boolean;
  awaiting?: boolean;
  permission?: Permission;
  after?: string;
  limit?: number;
}

/** Query params whose names differ from the API's: `kinds` is sent as `kind`, `ids` as `id`. */
const PARAM: Record<string, string> = { kinds: 'kind', ids: 'id' };

/** A query object as request parameters: arrays repeated, `true` as 1; empty, false and null left out (0 is sent). */
function params(q: object): HttpParams {
  let p = new HttpParams();
  for (const [k, v] of Object.entries(q)) {
    if (v == null || v === false || v === '' || (Array.isArray(v) && !v.length)) continue;
    const name = PARAM[k] ?? k;
    if (Array.isArray(v)) for (const x of v) p = p.append(name, String(x));
    else p = p.set(name, v === true ? '1' : String(v));
  }
  return p;
}

const enc = encodeURIComponent;

/** The theme's base path: the default's for no client, else the client's. */
function themePath(clientId?: string): string {
  return clientId === undefined ? '/api/theme' : `/api/clients/${enc(clientId)}/theme`;
}

/** The theme's text fields, as a PATCH takes them. */
export type ThemeTextPatch = Partial<Pick<LoginTheme, 'wordmark' | 'accent' | 'topbar' | 'background_preset'>>;

/** The API calls of the tools pages: one method per endpoint. */
@Injectable({ providedIn: 'root' })
export class ToolsApi {
  private readonly http = inject(HttpClient);

  private get<T>(url: string, q?: object): Promise<T> {
    return firstValueFrom(this.http.get<T>(url, { params: q ? params(q) : undefined }));
  }

  session(): Promise<Session> {
    return this.get<Session>('/api/session');
  }

  /** PATCH /api/session: saves the language this browser shows. */
  setLanguage(language: string): Promise<unknown> {
    return firstValueFrom(this.http.patch('/api/session', { language }));
  }

  approvals(): Promise<Approvals> {
    return this.get<Approvals>('/api/approvals');
  }

  /** A page of the objects matching q and opts; `limit: 0` gives only the total. */
  search(q: string, opts: SearchQuery = {}): Promise<Page<ListObj>> {
    return this.get<Page<ListObj>>('/api/search', { q, ...opts });
  }

  /** A page of the membership requests the caller may decide, newest first. */
  requests(q: { after?: string; limit?: number } = {}): Promise<Page<MembershipRequest>> {
    return this.get<Page<MembershipRequest>>('/api/requests', q);
  }

  /** Approves a request: the membership until expiresAt (null: none); without note an extension keeps its note. 404: decided meanwhile. */
  async approveRequest(id: string, expiresAt: string | null, note?: string): Promise<void> {
    const body = note === undefined ? { expires_at: expiresAt } : { expires_at: expiresAt, note };
    await firstValueFrom(this.http.post(`/api/requests/${enc(id)}/approve`, body));
  }

  async declineRequest(id: string): Promise<void> {
    await firstValueFrom(this.http.post(`/api/requests/${enc(id)}/decline`, null));
  }

  /** Approves a user awaiting approval; `active` in the answer says whether the account is now usable. */
  approveUser(id: string): Promise<{ active: boolean }> {
    return firstValueFrom(this.http.post<{ active: boolean }>(`/api/users/${enc(id)}/approve`, null));
  }

  /** Deletes an object (a rejected sign-up is a deleted user). */
  async remove(id: string): Promise<void> {
    await firstValueFrom(this.http.delete(`/api/objects/${enc(id)}`));
  }

  /** The audit trail, newest first; `actor` is a principal's id, `action` one of auditActions(). */
  audit(opts: { object?: string; actor?: string; action?: string; before?: string; since?: string; limit?: number } = {}): Promise<Page<AuditEvent>> {
    return this.get<Page<AuditEvent>>('/api/audit', opts);
  }

  auditActions(): Promise<string[]> {
    return this.get<{ actions: string[] }>('/api/audit/actions').then((r) => r.actions);
  }

  /** The sign-in statistics; without options the last 24 hours in hourly buckets. */
  statistics(opts: { bucket?: 'hour' | 'day'; from?: string; to?: string } = {}): Promise<Statistics> {
    return this.get<Statistics>('/api/statistics', opts);
  }

  policy(): Promise<Policy> {
    return this.get<Policy>('/api/policy');
  }

  patchPolicy(body: PolicyPatch): Promise<Policy> {
    return firstValueFrom(this.http.patch<Policy>('/api/policy', body));
  }

  /** The default login theme. */
  theme(): Promise<LoginTheme> {
    return this.get<LoginTheme>('/api/theme');
  }

  /** Changes the named texts; "" makes a field inherit the built-in look. */
  patchTheme(body: ThemeTextPatch): Promise<LoginTheme> {
    return firstValueFrom(this.http.patch<LoginTheme>('/api/theme', body));
  }

  /** A client's theme: the default's values with the client's own laid over (`configured` names the locked ones). */
  clientTheme(id: string): Promise<LoginTheme> {
    return this.get<LoginTheme>(`/api/clients/${enc(id)}/theme`);
  }

  patchClientTheme(id: string, body: ThemeTextPatch): Promise<LoginTheme> {
    return firstValueFrom(this.http.patch<LoginTheme>(`/api/clients/${enc(id)}/theme`, body));
  }

  /** Uploads a theme picture (PNG, JPEG or WebP) for the default theme, or for a client when `clientId` is given. */
  uploadThemeImage(which: ThemeImageField, image: Blob, clientId?: string): Promise<LoginTheme> {
    return firstValueFrom(this.http.put<LoginTheme>(`${themePath(clientId)}/${which}`, image, { headers: { 'Content-Type': image.type } }));
  }

  /** Removes a theme picture; the built-in (or the default's, for a client) applies again. */
  removeThemeImage(which: ThemeImageField, clientId?: string): Promise<LoginTheme> {
    return firstValueFrom(this.http.delete<LoginTheme>(`${themePath(clientId)}/${which}`));
  }
}
