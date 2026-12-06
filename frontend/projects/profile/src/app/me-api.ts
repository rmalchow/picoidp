import { HttpClient } from '@angular/common/http';
import { Injectable, inject, signal } from '@angular/core';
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
}

export type ProfileField = 'username' | 'email' | 'display_name' | 'given_name' | 'family_name';

/** GET /api/me/sessions, one entry. */
export interface SessionInfo {
  id: string;
  auth_time: string;
  last_seen_at: string;
  ip: string;
  user_agent: string;
  current: boolean;
}

/** GET /api/me/mfa: what the caller holds, and the sign-in setting removals are judged against. */
export interface MfaOverview {
  password: boolean;
  totp: { created_at: string } | null;
  passkeys: PasskeyInfo[];
  recovery_codes: number;
  /** The second-factor methods that count, in canonical order (totp, passkey, mail); empty: the password alone suffices. */
  second_factors: string[];
  passkey_sign_in: boolean;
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

/** GET /api/me/applications, one entry: a client the user may open. */
export interface Application {
  client_id: string;
  name: string;
  launch_url: string;
  /** The client's logo (built-in or uploaded), host-relative; absent when it has none. */
  logo_url?: string;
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
