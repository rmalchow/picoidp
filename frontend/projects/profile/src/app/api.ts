import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { firstValueFrom } from 'rxjs';

/** An application the signed-in person may open, from GET /api/me/applications. */
export interface Application {
  client_id: string;
  name: string;
  launch_url: string;
  /** The client's logo, host-relative; absent when it has none. */
  logo_url?: string;
}

/** The self-service API of the signed-in person (/api/me/...). Only the calls the rebuilt pages use are here. */
@Injectable({ providedIn: 'root' })
export class MeApi {
  private readonly http = inject(HttpClient);

  applications(): Promise<Application[]> {
    return firstValueFrom(this.http.get<Application[]>('/api/me/applications'));
  }
}
