import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { GO_TO, Icon, apiError } from '@idp/kit';
import { MeApi, type SessionInfo } from './me-api';
import { Mfa } from './mfa';
import { describeUserAgent } from './user-agent';

/** Security: password change, two-step sign-in and the user's own sessions. */
@Component({
  selector: 'idp-security',
  imports: [DatePipe, Icon, Mfa],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <section class="kit-section">
      <h2>Password</h2>
      @if (pwDone()) { <p class="kit-msg ok" role="status">Your password has been changed. Your other sessions and applications' long-lived sign-ins have ended.</p> }
      @if (!pwOpen()) {
        <button type="button" (click)="openPassword()"><idp-icon name="key" /> Change password</button>
      } @else {
        @if (pwError(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
        <form class="kit-form" (submit)="changePassword($event)">
          <div>
            <label for="current">Current password</label>
            <input id="current" type="password" autocomplete="current-password" required (input)="current = value($event)" />
          </div>
          <div>
            <label for="new">New password</label>
            <input id="new" type="password" autocomplete="new-password" required (input)="next = value($event)" />
          </div>
          <div>
            <label for="repeat">Repeat the new password</label>
            <input id="repeat" type="password" autocomplete="new-password" required (input)="repeat = value($event)" />
          </div>
          <div class="kit-form-actions">
            <button type="submit" class="primary" [disabled]="busy()">Change password</button>
            <button type="button" (click)="pwOpen.set(false)">Cancel</button>
          </div>
        </form>
      }
    </section>

    <idp-mfa />

    <section class="kit-section">
      <h2>Sessions</h2>
      @if (sessionsError(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
      <ul class="sessions">
        @for (s of sessions(); track s.id) {
          <li>
            <div>
              <strong>{{ describe(s.user_agent) }}</strong>
              @if (s.current) { <span class="tag">This session</span> }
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
  protected readonly pwOpen = signal(false);
  protected readonly pwDone = signal(false);
  protected readonly pwError = signal<string | null>(null);
  protected current = '';
  protected next = '';
  protected repeat = '';
  protected readonly describe = describeUserAgent;

  constructor() {
    void this.loadSessions();
  }

  protected value(e: Event): string {
    return (e.target as HTMLInputElement).value;
  }

  protected openPassword(): void {
    this.pwDone.set(false);
    this.pwError.set(null);
    this.current = this.next = this.repeat = '';
    this.pwOpen.set(true);
  }

  protected async changePassword(e: Event): Promise<void> {
    e.preventDefault();
    if (this.next !== this.repeat) {
      this.pwError.set('The two new passwords differ.');
      return;
    }
    this.busy.set(true);
    this.pwError.set(null);
    try {
      await this.me.changePassword(this.current, this.next);
      this.pwOpen.set(false);
      this.pwDone.set(true);
      await this.loadSessions();
    } catch (err) {
      const a = apiError(err);
      this.pwError.set(
        a.error === 'wrong_password'
          ? 'The current password is wrong.'
          : a.error === 'throttled'
            ? `Too many attempts. Try again in ${a.retryAfter ?? 60} seconds.`
            : a.message,
      );
    } finally {
      this.busy.set(false);
    }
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

  private async loadSessions(): Promise<void> {
    try {
      this.sessions.set(await this.me.sessions());
      this.sessionsError.set(null);
    } catch (err) {
      this.sessionsError.set(apiError(err).message);
    }
  }
}
