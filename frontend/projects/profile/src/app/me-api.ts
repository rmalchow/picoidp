import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Injectable, inject, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';

/** GET /api/me. */
export interface Profile {
  id: string;
  username: string;
  email: string;
  display_name: string;
  given_name: string;
  family_name: string;
  avatar_url: string | null;
  editable: string[];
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

/** The error shape of the self-service API, plus Retry-After for 429. */
export interface ApiError {
  status: number;
  error: string;
  message: string;
  field?: string;
  retryAfter?: number;
}

export function apiError(e: unknown): ApiError {
  if (e instanceof HttpErrorResponse) {
    const body = (e.error ?? {}) as Partial<ApiError>;
    const retry = Number(e.headers?.get('Retry-After'));
    return {
      status: e.status,
      error: body.error ?? 'error',
      message: body.message ?? 'Something went wrong. Please try again.',
      field: body.field,
      retryAfter: Number.isFinite(retry) && retry > 0 ? retry : undefined,
    };
  }
  return { status: 0, error: 'error', message: 'Something went wrong. Please try again.' };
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

  async changePassword(current: string, next: string): Promise<void> {
    await firstValueFrom(this.http.post('/api/me/password', { current, new: next }));
  }

  sessions(): Promise<SessionInfo[]> {
    return firstValueFrom(this.http.get<SessionInfo[]>('/api/me/sessions'));
  }

  async endSession(id: string): Promise<void> {
    await firstValueFrom(this.http.delete('/api/me/sessions/' + encodeURIComponent(id)));
  }
}

/** Up to two initials of a display name, for a missing avatar. */
export function initials(name: string): string {
  return name
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((w) => [...w][0].toUpperCase())
    .join('');
}
