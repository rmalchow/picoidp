import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Icon, apiError } from '@idp/kit';
import { AdminApi, type DirObject, type Memberships } from './admin-api';

/** A user's or group's Memberships: direct, then "also through nesting" (read-only; design Decision 10). */
@Component({
  selector: 'idp-memberships',
  imports: [DatePipe, Icon, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section class="kit-section">
      <h2>Direct memberships</h2>
      @if (error(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
      <table class="adm-table">
        <thead><tr><th>Group</th><th>Expires</th><th>Note</th></tr></thead>
        <tbody>
          @for (m of data()?.direct ?? []; track m.group.id) {
            <tr>
              <td><a [routerLink]="['/objects', m.group.id]"><idp-icon name="users" /> {{ m.group.name }}</a></td>
              <td>{{ m.expires_at ? (m.expires_at | date: 'medium') : 'never' }}</td>
              <td>{{ m.note }}</td>
            </tr>
          } @empty {
            <tr><td colspan="3" class="muted">None.</td></tr>
          }
        </tbody>
      </table>
      <h3>Also through nesting</h3>
      <ul class="adm-list">
        @for (g of nested(); track g.id) {
          <li><a [routerLink]="['/objects', g.id]"><idp-icon name="users" /> {{ g.name }}</a></li>
        } @empty {
          <li class="muted">None.</li>
        }
      </ul>
      <p class="muted">Memberships are changed on the group's Members section.</p>
    </section>
  `,
})
export class MembershipsView {
  private readonly api = inject(AdminApi);
  readonly obj = input.required<DirObject>();
  protected readonly data = signal<Memberships | null>(null);
  protected readonly error = signal<string | null>(null);
  protected readonly nested = computed(() => {
    const d = this.data();
    if (!d) return [];
    const direct = new Set(d.direct.map((m) => m.group.id));
    return d.all.filter((g) => !direct.has(g.id));
  });

  constructor() {
    effect(() => {
      const id = this.obj().id;
      untracked(() =>
        this.api.memberships(id).then(
          (d) => this.data.set(d),
          (err) => this.error.set(apiError(err).message),
        ),
      );
    });
  }
}
