import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { firstValueFrom } from 'rxjs';

/** GET /api/me/sessions, one entry: the user's session for one application in one browser. */
export interface SessionInfo {
  id: string;
  /** The application: 'profile', 'admin' or the client's client_id. */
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

/** GET /api/me/device-sign-ins, one entry: a device's sign-in with offline_access, which outlives its browser session. */
export interface DeviceSignInInfo {
  /** The reference that DELETE /api/me/device-sign-ins/{ref} takes: not the sign-in's id. */
  ref: string;
  /** The client's client id, and its display name. */
  client: string;
  client_name: string;
  /** When the person allowed it. */
  allowed: string;
  /** The first exchange or the last refresh. */
  last_used: string;
  /** When it ends, judged now. */
  valid_until: string;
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

export interface PasskeyInfo {
  id: string;
  name: string;
  created_at: string;
  last_used_at: string | null;
  /** It answered with a PIN, fingerprint or face at least once: it counts as two factors. */
  two_factors: boolean;
}

/** GET /api/me/mfa: what the caller holds, and the sign-in setting removals are judged against. */
export interface MfaOverview {
  password: boolean;
  /** last_used_at: `null` while unused since it was added. */
  totp: { created_at: string; last_used_at: string | null } | null;
  passkeys: PasskeyInfo[];
  recovery_codes: number;
  /** Whether the server's setting requires a second factor. */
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

/**
 * The self-service API of the signed-in person for the Security section (/api/me/...): sign-ins, consents and
 * the multi-factor calls. Errors reach the caller as HttpErrorResponse; read them with apiError (app/api-error.ts).
 */
@Injectable({ providedIn: 'root' })
export class SecurityApi {
  private readonly http = inject(HttpClient);

  sessions(): Promise<SessionInfo[]> {
    return firstValueFrom(this.http.get<SessionInfo[]>('/api/me/sessions'));
  }

  async endSession(id: string): Promise<void> {
    await firstValueFrom(this.http.delete('/api/me/sessions/' + encodeURIComponent(id)));
  }

  deviceSignIns(): Promise<DeviceSignInInfo[]> {
    return firstValueFrom(this.http.get<DeviceSignInInfo[]>('/api/me/device-sign-ins'));
  }

  async endDeviceSignIn(ref: string): Promise<void> {
    await firstValueFrom(this.http.delete('/api/me/device-sign-ins/' + encodeURIComponent(ref)));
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
   * Proves a held factor (or a mailed code) for this session: until when it counts, and for a mailed code the
   * mail proof that adding a first second factor needs.
   */
  prove(p: Proof): Promise<{ proved_until: string; mail_proof?: string }> {
    return firstValueFrom(this.http.post<{ proved_until: string; mail_proof?: string }>('/api/me/proof', p));
  }

  proofPasskey(): Promise<PasskeyChallenge> {
    return firstValueFrom(this.http.post<PasskeyChallenge>('/api/me/proof/passkey', null));
  }

  async proofMail(): Promise<void> {
    await firstValueFrom(this.http.post('/api/me/proof/mail', null));
  }

  /** mailProof: the mail proof of prove, for a user holding no second factor yet. */
  totpSetup(mailProof?: string): Promise<TotpSetup> {
    return firstValueFrom(this.http.post<TotpSetup>('/api/me/mfa/totp/setup', mailProof ? { mail_proof: mailProof } : null));
  }

  async addTotp(state: string, code: string): Promise<string[]> {
    const r = await firstValueFrom(this.http.post<{ recovery_codes: string[] }>('/api/me/mfa/totp', { state, code }));
    return r.recovery_codes;
  }

  /** mailProof: as in totpSetup. */
  passkeySetup(mailProof?: string): Promise<PasskeyChallenge> {
    return firstValueFrom(this.http.post<PasskeyChallenge>('/api/me/mfa/passkeys/setup', mailProof ? { mail_proof: mailProof } : null));
  }

  addPasskey(name: string, state: string, credential: unknown): Promise<{ recovery_codes: string[]; pin_hint: boolean }> {
    return firstValueFrom(
      this.http.post<{ recovery_codes: string[]; pin_hint: boolean }>('/api/me/mfa/passkeys', { name, state, credential }),
    );
  }
}
