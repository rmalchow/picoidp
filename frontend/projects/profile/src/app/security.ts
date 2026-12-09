import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { GO_TO, Icon, apiError } from '@idp/kit';
import { MeApi, type SessionInfo } from './me-api';
import { Mfa } from './mfa';
import { describeUserAgent } from './user-agent';

/**
 * Security: what the user signs in with (password, two-step sign-in) and the user's sign-ins, one
 * per application and browser.
 */
@Component({
  selector: 'idp-security',
  imports: [DatePipe, Icon, Mfa],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <idp-mfa (changed)="loadSessions()" />

    <section class="kit-section">
      <h2>Sign-ins</h2>
      @if (sessionsError(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
      <ul class="sessions">
        @for (s of sessions(); track s.id) {
          <li>
            <div>
              <strong>{{ s.app_name || s.app }}</strong>
              @if (s.this_browser) { <span class="tag">This browser</span> }
              <div>{{ describe(s.user_agent) }}</div>
              <div class="muted small">{{ s.ip }} · signed in {{ s.auth_time | date: 'medium' }} · last seen {{ s.last_seen_at | date: 'medium' }}</div>
            </div>
            <button type="button" (click)="end(s)" [disabled]="busy()"><idp-icon name="x" /> End</button>
          </li>
        }
      </ul>
    </section>
  `,
  styles: `
    .sessions { list-style: none; margin: 0; padding: 0; }
    .sessions li {
      display: flex; align-items: center; justify-content: space-between; gap: var(--space-3);
      padding: var(--space-3) 0; border-bottom: 1px solid var(--color-border);
    }
    .sessions li:last-child { border-bottom: 0; }
    .small { font-size: var(--font-size-s); }
    .tag {
      margin-left: var(--space-2); padding: 0 var(--space-2); font-size: var(--font-size-xs);
      color: var(--color-primary-text); background: var(--color-primary-subtle); border-radius: var(--radius-s);
    }
  `,
})
export class Security {
  private readonly me = inject(MeApi);
  private readonly go = inject(GO_TO);
  protected readonly sessions = signal<SessionInfo[]>([]);
  protected readonly sessionsError = signal<string | null>(null);
  protected readonly busy = signal(false);
  protected readonly describe = describeUserAgent;

  constructor() {
    void this.loadSessions();
  }

  protected async end(s: SessionInfo): Promise<void> {
    this.busy.set(true);
    try {
      await this.me.endSession(s.id);
      if (s.current) {
        this.go('/login');
        return;
      }
      await this.loadSessions();
    } catch (err) {
      this.sessionsError.set(apiError(err).message);
    } finally {
      this.busy.set(false);
    }
  }

  protected async loadSessions(): Promise<void> {
    try {
      this.sessions.set(await this.me.sessions());
      this.sessionsError.set(null);
    } catch (err) {
      this.sessionsError.set(apiError(err).message);
    }
  }
}
