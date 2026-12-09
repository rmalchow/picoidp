import { HttpClient } from '@angular/common/http';
import { Injectable, inject, signal } from '@angular/core';
import type { Application, ThemeBrand } from '@idp/kit';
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
  totp: { created_at: string } | null;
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
  /** Until when the session's last proof of a held factor lets it remove; absent without one. */
  proved_until?: string;
}

export interface PasskeyInfo {
  id: string;
  name: string;
  created_at: string;
  last_used_at: string | null;
  /** It answered with a PIN, fingerprint or face at least once: it counts as two factors. */
  two_factors: boolean;
}

/** The self-service API under /api/me, and the caller's profile as the app knows it. */
@Injectable({ providedIn: 'root' })
export class MeApi {
  private readonly http = inject(HttpClient);
  readonly profile = signal<Profile | null>(null);

  async load(): Promise<Profile> {
    const p = await firstValueFrom(this.http.get<Profile>('/api/me'));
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

  renamePasskey(id: string, name: string): Promise<PasskeyInfo> {
    return firstValueFrom(this.http.patch<PasskeyInfo>('/api/me/mfa/passkeys/' + encodeURIComponent(id), { name }));
  }

  async removePasskey(id: string): Promise<void> {
    await firstValueFrom(this.http.delete('/api/me/mfa/passkeys/' + encodeURIComponent(id)));
  }

  async newRecoveryCodes(): Promise<string[]> {
    const r = await firstValueFrom(this.http.post<{ recovery_codes: string[] }>('/api/me/mfa/recovery-codes', null));
    return r.recovery_codes;
  }
}
