import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, effect, inject, input, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { apiError } from '@idp/kit';
import { AdminApi, type AuditEvent } from './admin-api';

/** Audit events, newest first, paged by the API's cursor (design Decision 11). Without `object`: the whole directory. */
@Component({
  selector: 'idp-audit-list',
  imports: [DatePipe, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (error(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
    <table class="adm-table">
      <thead><tr><th>Time</th><th>Actor</th><th>Action</th><th>Target</th><th>Detail</th></tr></thead>
      <tbody>
        @for (e of events(); track e.id) {
          <tr>
            <td class="nowrap">{{ e.occurred_at | date: 'yyyy-MM-dd HH:mm:ss' }}</td>
            <td>{{ e.actor.name }}</td>
            <td><code>{{ e.action }}</code></td>
            <td><a [routerLink]="['/objects', e.target.id]">{{ e.target.kind }}</a></td>
            <td>
              @for (kv of detail(e); track kv[0]) { <div><span class="muted">{{ kv[0] }}:</span> {{ kv[1] }}</div> }
            </td>
          </tr>
        } @empty {
          @if (!loading()) { <tr><td colspan="5" class="muted">No events.</td></tr> }
        }
      </tbody>
    </table>
    @if (next()) {
      <p><button type="button" [disabled]="loading()" (click)="more()">Load more</button></p>
    }
  `,
})
export class AuditList {
  private readonly api = inject(AdminApi);
  readonly object = input<string>();
  protected readonly events = signal<AuditEvent[]>([]);
  protected readonly next = signal<string | null>(null);
  protected readonly loading = signal(false);
  protected readonly error = signal<string | null>(null);

  constructor() {
    effect(() => {
      const object = this.object();
      this.events.set([]);
      this.next.set(null);
      void this.page(object);
    });
  }

  protected more(): void {
    const before = this.next();
    if (before) void this.page(this.object(), before);
  }

  private async page(object?: string, before?: string): Promise<void> {
    this.loading.set(true);
    this.error.set(null);
    try {
      const p = await this.api.audit({ object, before });
      this.events.update((es) => [...es, ...p.items]);
      this.next.set(p.next);
    } catch (err) {
      this.error.set(apiError(err).message);
    } finally {
      this.loading.set(false);
    }
  }

  protected detail(e: AuditEvent): [string, string][] {
    return Object.entries(e.detail ?? {}).map(([k, v]) => [k, typeof v === 'string' ? v : JSON.stringify(v)]);
  }
}
