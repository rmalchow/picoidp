import { HttpClient, HttpParams } from '@angular/common/http';
import { Injectable, inject, signal } from '@angular/core';
import { type Application, type Page, type ThemeBrand, followLanguage } from '@idp/shared';
import { firstValueFrom } from 'rxjs';

/** GET /api/me. */
export interface Profile {
  id: string;
  username: string;
  email: string;
  /** Whether the email was confirmed (a code or link mailed to it was used); read-only. */
  email_verified: boolean;
  display_name: string;
  given_name: string;
  family_name: string;
  avatar_url: string | null;
  editable: string[];
  /** The admin app's URL, present when the user holds any ACL entry. */
  admin_url?: string;
  /** The server's build version, for the footer. */
  version: string;
  /** The default theme's brand, for the top bar. */
  brand?: ThemeBrand;
  /** The app's language for this browser: its pick, else its default. */
  language?: string;
}

export type ProfileField = 'username' | 'email' | 'display_name' | 'given_name' | 'family_name';

/** GET /api/me/sessions, one entry: the user's session for one application in one browser. */
export interface SessionInfo {
  id: string;
  /** The application: 'profile' (My profile), 'admin' (the admin app) or the client's client_id. */
  app: string;
  /** The application's name: "My profile", "Administration" or the client's name. */
  app_name: string;
  auth_time: string;
  last_seen_at: string;
  ip: string;
  user_agent: string;
  /** The session this request is made with (My profile's in this browser). */
  current: boolean;
  /** The session belongs to this browser, whichever application it is for. */
  this_browser: boolean;
}

/** GET /api/me/remembered, one entry: a browser that remembers the user's sign-in ("Remember me"). */
export interface RememberedInfo {
  id: string;
  created_at: string;
  last_used_at: string;
  /** Seven days after the last use: the browser asks again after this. */
  expires_at: string;
  ip: string;
  user_agent: string;
  /** The browser this request comes from. */
  this_browser: boolean;
}

/** GET /api/me/consents, one entry: the user's stored consent to a client that asks for it. */
export interface ConsentInfo {
  /** The client's object id, the key of DELETE /api/me/consents/{id}. */
  id: string;
  client_id: string;
  name: string;
  logo_url?: string;
  scopes: string[];
  /** When the consented scopes last grew. */
  granted_at: string;
}

/** GET /api/me/mfa: what the caller holds, and the sign-in setting removals are judged against. */
export interface MfaOverview {
  password: boolean;
  /** last_used_at: `null` while unused since it was added. */
  totp: { created_at: string; last_used_at: string | null } | null;
  passkeys: PasskeyInfo[];
  recovery_codes: number;
  /** Whether the server's setting requires a second factor (My profile and the applications that add nothing). */
  second_factor_required: boolean;
  /** The server's second-factor methods, in canonical order (totp, passkey); empty: none to add. */
  second_factor_methods: string[];
  /** Whether a mailed code stands in for a user holding no factor that counts. */
  mail_fallback: boolean;
  /** Whether a passkey with user verification may sign in on its own. */
  passkey_first_factor: boolean;
  /** Until when the session's last proof lets it add and remove; absent without one. */
  proved_until?: string;
}

/** Request or creation options for navigator.credentials, as JSON, and their sealed state. */
export interface PasskeyChallenge {
  options: unknown;
  state: string;
}

/** POST /api/me/mfa/totp/setup: a new authenticator key, not stored until a code proves it. */
export interface TotpSetup {
  secret: string;
  uri: string;
  /** data:image/png;base64,… */
  qr: string;
  state: string;
}

/** The proof POST /api/me/proof takes: a TOTP code, a passkey answer, or a mailed code. */
export type Proof =
  | { method: 'totp' | 'mail'; code: string }
  | { method: 'passkey'; state: string; credential: unknown };

export interface PasskeyInfo {
  id: string;
  name: string;
  created_at: string;
  last_used_at: string | null;
  /** It answered with a PIN, fingerprint or face at least once: it counts as two factors. */
  two_factors: boolean;
}

/** The caller's open request for a group: to join it, or to extend the membership. */
export interface GroupRequest {
  kind: 'join' | 'extend';
  reason: string;
  created_at: string;
}

/** A folder above a group, as the lists name it: id and name. */
export interface PathRef {
  id: string;
  name: string;
}

/** GET /api/me/groups, one entry: a group the caller is a current member of. */
export interface MyGroup {
  id: string;
  name: string;
  description: string;
  /** The folders above the group, root first. */
  path: PathRef[];
  /** The membership's expiry; `null` for none. */
  expires_at: string | null;
  request: GroupRequest | null;
}

/** GET /api/me/groups/available, one entry: a group the caller reads and is not a member of. */
export type AvailableGroup = Omit<MyGroup, 'expires_at'>;


/** The self-service API under /api/me, and the caller's profile as the app knows it. */
@Injectable({ providedIn: 'root' })
export class MeApi {
  private readonly http = inject(HttpClient);
  readonly profile = signal<Profile | null>(null);

  async load(): Promise<Profile> {
    const p = await firstValueFrom(this.http.get<Profile>('/api/me'));
    if (!this.profile()) followLanguage(p.language); // at the start only: a later load never undoes a choice
    this.profile.set(p);
    return p;
  }

  async update(patch: Partial<Record<ProfileField, string>>): Promise<Profile> {
    const p = await firstValueFrom(this.http.patch<Profile>('/api/me', patch));
    this.profile.set(p);
    return p;
  }

  async setAvatar(image: Blob): Promise<void> {
    await firstValueFrom(this.http.put('/api/me/avatar', image, { headers: { 'Content-Type': image.type } }));
    await this.load();
  }

  async removeAvatar(): Promise<void> {
    await firstValueFrom(this.http.delete('/api/me/avatar'));
    await this.load();
  }

  applications(): Promise<Application[]> {
    return firstValueFrom(this.http.get<Application[]>('/api/me/applications'));
  }

  /** A page of the caller's groups, by name; `q` narrows them as the admin search does. */
  groups(q: string, after: string | undefined, limit: number): Promise<Page<MyGroup>> {
    return this.groupPage<MyGroup>('/api/me/groups', q, after, limit);
  }

  /** A page of the groups the caller may apply to, by name; `q` as in groups. */
  availableGroups(q: string, after: string | undefined, limit: number): Promise<Page<AvailableGroup>> {
    return this.groupPage<AvailableGroup>('/api/me/groups/available', q, after, limit);
  }

  private groupPage<T>(url: string, q: string, after: string | undefined, limit: number): Promise<Page<T>> {
    let params = new HttpParams().set('limit', limit);
    if (q) params = params.set('q', q);
    if (after) params = params.set('after', after);
    return firstValueFrom(this.http.get<Page<T>>(url, { params }));
  }

  /** Asks to join a group or to extend the membership; the reason is optional, one line. */
  requestGroup(id: string, kind: GroupRequest['kind'], reason: string): Promise<GroupRequest> {
    return firstValueFrom(this.http.post<GroupRequest>(`/api/me/groups/${encodeURIComponent(id)}/request`, { kind, reason }));
  }

  async withdrawRequest(id: string): Promise<void> {
    await firstValueFrom(this.http.delete(`/api/me/groups/${encodeURIComponent(id)}/request`));
  }

  sessions(): Promise<SessionInfo[]> {
    return firstValueFrom(this.http.get<SessionInfo[]>('/api/me/sessions'));
  }

  async endSession(id: string): Promise<void> {
    await firstValueFrom(this.http.delete('/api/me/sessions/' + encodeURIComponent(id)));
  }

  remembered(): Promise<RememberedInfo[]> {
    return firstValueFrom(this.http.get<RememberedInfo[]>('/api/me/remembered'));
  }

  /** Forgets a remembered sign-in; this browser's also ends its sessions in this browser. */
  async forgetRemembered(id: string): Promise<void> {
    await firstValueFrom(this.http.delete('/api/me/remembered/' + encodeURIComponent(id)));
  }

  consents(): Promise<ConsentInfo[]> {
    return firstValueFrom(this.http.get<ConsentInfo[]>('/api/me/consents'));
  }

  /** Withdraws the consent to a client and revokes the user's grants to it; sessions stay. */
  async revokeConsent(id: string): Promise<void> {
    await firstValueFrom(this.http.delete('/api/me/consents/' + encodeURIComponent(id)));
  }

  mfa(): Promise<MfaOverview> {
    return firstValueFrom(this.http.get<MfaOverview>('/api/me/mfa'));
  }

  async removeTotp(): Promise<void> {
    await firstValueFrom(this.http.delete('/api/me/mfa/totp'));
  }


  async removePasskey(id: string): Promise<void> {
    await firstValueFrom(this.http.delete('/api/me/mfa/passkeys/' + encodeURIComponent(id)));
  }

  async newRecoveryCodes(): Promise<string[]> {
    const r = await firstValueFrom(this.http.post<{ recovery_codes: string[] }>('/api/me/mfa/recovery-codes', null));
    return r.recovery_codes;
  }

  /**
   * Proves a held factor (or a mailed code) for this session: until when it counts, and for a mailed
   * code the mail proof that adding a first second factor needs.
   */
  async prove(p: Proof): Promise<{ proved_until: string; mail_proof?: string }> {
    return firstValueFrom(this.http.post<{ proved_until: string; mail_proof?: string }>('/api/me/proof', p));
  }

  async proofPasskey(): Promise<PasskeyChallenge> {
    return firstValueFrom(this.http.post<PasskeyChallenge>('/api/me/proof/passkey', null));
  }

  async proofMail(): Promise<void> {
    await firstValueFrom(this.http.post('/api/me/proof/mail', null));
  }

  /** mailProof: prove's, for a user holding no second factor yet. */
  async totpSetup(mailProof?: string): Promise<TotpSetup> {
    return firstValueFrom(this.http.post<TotpSetup>('/api/me/mfa/totp/setup', mailProof ? { mail_proof: mailProof } : null));
  }

  async addTotp(state: string, code: string): Promise<string[]> {
    const r = await firstValueFrom(this.http.post<{ recovery_codes: string[] }>('/api/me/mfa/totp', { state, code }));
    return r.recovery_codes;
  }

  /** mailProof: prove's, for a user holding no second factor yet. */
  async passkeySetup(mailProof?: string): Promise<PasskeyChallenge> {
    return firstValueFrom(this.http.post<PasskeyChallenge>('/api/me/mfa/passkeys/setup', mailProof ? { mail_proof: mailProof } : null));
  }

  async addPasskey(name: string, state: string, credential: unknown): Promise<{ recovery_codes: string[]; pin_hint: boolean }> {
    return firstValueFrom(
      this.http.post<{ recovery_codes: string[]; pin_hint: boolean }>('/api/me/mfa/passkeys', { name, state, credential }),
    );
  }
}
