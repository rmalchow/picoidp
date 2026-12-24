import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';

/** The fields of the profile a person may read or change; the email is listed here but the server never makes it editable. */
export type ProfileField = 'username' | 'email' | 'display_name' | 'given_name' | 'family_name';

/** GET /api/me: the caller's profile. */
export interface Profile {
  id: string;
  username: string;
  email: string;
  /** Whether the email was confirmed (a code or link mailed to it was used); read-only. */
  email_verified: boolean;
  display_name: string;
  given_name: string;
  family_name: string;
  /** The language this browser shows (offered tag); the server keeps it per browser. */
  language: string;
  /** The saved picture's address, host-relative; null when there is none. */
  avatar_url: string | null;
  /** The fields the caller may change. */
  editable: string[];
  /** The build's version, shown in the footer. */
  version: string;
  /** The admin app's absolute address, given only when the caller holds some ACL entry; absent otherwise. */
  admin_url?: string;
}

/** The profile calls of the self-service API (/api/me, /api/me/avatar). */
@Injectable({ providedIn: 'root' })
export class ProfileApi {
  private readonly http = inject(HttpClient);

  get(): Promise<Profile> {
    return firstValueFrom(this.http.get<Profile>('/api/me'));
  }

  /** Changes the named fields only; returns the profile as the server now holds it. */
  update(patch: Partial<Record<ProfileField, string>>): Promise<Profile> {
    return firstValueFrom(this.http.patch<Profile>('/api/me', patch));
  }

  /** PATCH /api/me: saves the language this browser shows. */
  setLanguage(language: string): Promise<Profile> {
    return firstValueFrom(this.http.patch<Profile>('/api/me', { language }));
  }

  /** Stores the picture; the image is sent as it is, with its own type. */
  async setAvatar(image: Blob): Promise<void> {
    await firstValueFrom(this.http.put('/api/me/avatar', image, { headers: { 'Content-Type': image.type } }));
  }

  async removeAvatar(): Promise<void> {
    await firstValueFrom(this.http.delete('/api/me/avatar'));
  }
}
