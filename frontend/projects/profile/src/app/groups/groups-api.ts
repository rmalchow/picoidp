import { HttpClient, HttpParams } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { type Page } from '@pico/pico-uikit';
import { firstValueFrom } from 'rxjs';

/** The folders above a group, root first. */
export interface PathRef {
  id: string;
  name: string;
}

/** The caller's open request for a group: to join it, or to extend the membership. */
export interface GroupRequest {
  kind: 'join' | 'extend';
  reason: string;
  created_at: string;
}

/** GET /api/me/groups, one entry: a group the caller is a current member of. */
export interface MyGroup {
  id: string;
  name: string;
  description: string;
  path: PathRef[];
  /** The membership's expiry; null for none. */
  expires_at: string | null;
  request: GroupRequest | null;
}

/** GET /api/me/groups/available, one entry: a group the caller reads and is not a member of. */
export type AvailableGroup = Omit<MyGroup, 'expires_at'>;

/** The group calls of the self-service API (/api/me/groups...). */
@Injectable({ providedIn: 'root' })
export class GroupsApi {
  private readonly http = inject(HttpClient);

  /** A page of the caller's groups, by name; `q` narrows them. */
  groups(q: string, after: string | undefined, limit: number): Promise<Page<MyGroup>> {
    return this.page<MyGroup>('/api/me/groups', q, after, limit);
  }

  /** A page of the groups the caller may apply to, by name; `q` as in groups. */
  availableGroups(q: string, after: string | undefined, limit: number): Promise<Page<AvailableGroup>> {
    return this.page<AvailableGroup>('/api/me/groups/available', q, after, limit);
  }

  /** Asks to join a group, or to extend the membership; the reason is optional, one line. */
  requestGroup(id: string, kind: GroupRequest['kind'], reason: string): Promise<GroupRequest> {
    return firstValueFrom(this.http.post<GroupRequest>(`/api/me/groups/${encodeURIComponent(id)}/request`, { kind, reason }));
  }

  /** Withdraws the caller's open request for a group. */
  async withdrawRequest(id: string): Promise<void> {
    await firstValueFrom(this.http.delete(`/api/me/groups/${encodeURIComponent(id)}/request`));
  }

  private page<T>(url: string, q: string, after: string | undefined, limit: number): Promise<Page<T>> {
    let params = new HttpParams().set('limit', limit);
    if (q) params = params.set('q', q);
    if (after) params = params.set('after', after);
    return firstValueFrom(this.http.get<Page<T>>(url, { params }));
  }
}
