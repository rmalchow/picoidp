import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { AppLogo, GO_TO, Icon, type IconName, apiError } from '@idp/kit';
import { type ConsentInfo, MeApi, type RememberedInfo, type SessionInfo } from './me-api';
import { Mfa } from './mfa';
import { describeUserAgent } from './user-agent';

/** The consent page's rows, in its order: one icon per scope except openid, named as the row. */
const SCOPE_ICONS: readonly { scope: string; icon: IconName; label: string }[] = [
  { scope: 'profile', icon: 'user', label: 'Name, username and picture' },
  { scope: 'email', icon: 'mail', label: 'Email' },
  { scope: 'groups', icon: 'users', label: 'Groups' },
  { scope: 'offline_access', icon: 'rotate-cw', label: 'Stay signed in while you are away' },
];

/**
 * Security: what the user signs in with (password, two-step sign-in) and the user's sign-ins: the
 * browsers that remember them, then one session per application and browser; then the applications
 * the user allowed (their consents), each revocable.
 */
@Component({
  selector: 'idp-security',
  imports: [AppLogo, DatePipe, Icon, Mfa],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <h1 class="kit-page-title">Security</h1>
    <idp-mfa (changed)="loadSessions()" />

    <section class="kit-section">
      <h2>Sign-ins</h2>
      @if (sessionsError(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
      <ul class="sessions">
        @for (r of remembered(); track r.id) {
          <li class="remembered">
            <div>
              <strong>Remembered</strong>
              @if (r.this_browser) { <span class="tag">This browser</span> }
              <div>{{ describe(r.user_agent) }}</div>
              <div class="muted small">{{ r.ip }} · until {{ r.expires_at | date: 'mediumDate' }}</div>
            </div>
            <button type="button" (click)="forget(r)" [disabled]="busy()"><idp-icon name="x" /> {{ r.this_browser ? 'Forget this browser' : 'Forget' }}</button>
          </li>
        }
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

    <section class="kit-section">
      <h2>Allowed apps</h2>
      @if (consentsError(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
      @if (consents(); as list) {
        @if (list.length) {
          <ul class="sessions consents">
            @for (c of list; track c.id) {
              <li>
                <idp-app-logo [src]="c.logo_url" />
                <strong class="name">{{ c.name }}</strong>
                <span class="scopes">
                  @for (s of scopeIcons(c.scopes); track s.scope) { <idp-icon [name]="s.icon" [label]="s.label" /> }
                </span>
                <span class="muted small">since {{ c.granted_at | date: 'mediumDate' }}</span>
                @if (revoking() === c.id) {
                  <div class="confirm" role="group" [attr.aria-label]="'Revoke ' + c.name + '?'">
                    <span>Revoke {{ c.name }}?</span>
                    <div class="kit-form-actions">
                      <button type="button" class="danger" (click)="revoke(c)" [disabled]="busy()"><idp-icon name="x" /> Revoke</button>
                      <button type="button" (click)="revoking.set(null)">Cancel</button>
                    </div>
                  </div>
                } @else {
                  <button type="button" (click)="revoking.set(c.id)" [disabled]="busy()"><idp-icon name="x" /> Revoke</button>
                }
              </li>
            }
          </ul>
        } @else {
          <p class="muted">None</p>
        }
      }
    </section>
  `,
  styles: `
    .sessions { list-style: none; margin: 0; padding: 0; }
    .sessions li {
      display: flex; align-items: center; justify-content: space-between; gap: var(--space-3);
      padding: var(--space-3) 0; border-bottom: 1px solid var(--color-border);
    }
    .sessions li:last-child { border-bottom: 0; }
    .consents li { flex-wrap: wrap; --app-logo-size: 2rem; }
    .consents .name { flex: 1; }
    .scopes { display: inline-flex; gap: var(--space-2); color: var(--color-text-muted); }
    .confirm { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--space-3); width: 100%; }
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
  protected readonly remembered = signal<RememberedInfo[]>([]);
  protected readonly sessionsError = signal<string | null>(null);
  protected readonly busy = signal(false);
  protected readonly describe = describeUserAgent;
  protected readonly consents = signal<ConsentInfo[] | null>(null);
  protected readonly consentsError = signal<string | null>(null);
  /** The client id whose revocation awaits confirmation. */
  protected readonly revoking = signal<string | null>(null);

  constructor() {
    void this.loadSessions();
    void this.loadConsents();
  }

  protected scopeIcons(scopes: string[]) {
    return SCOPE_ICONS.filter((s) => scopes.includes(s.scope));
  }

  protected async revoke(c: ConsentInfo): Promise<void> {
    this.busy.set(true);
    try {
      await this.me.revokeConsent(c.id);
      this.revoking.set(null);
      await this.loadConsents();
    } catch (err) {
      this.consentsError.set(apiError(err).message);
    } finally {
      this.busy.set(false);
    }
  }

  private async loadConsents(): Promise<void> {
    try {
      this.consents.set(await this.me.consents());
      this.consentsError.set(null);
    } catch (err) {
      this.consentsError.set(apiError(err).message);
    }
  }

  protected async end(s: SessionInfo): Promise<void> {
    this.busy.set(true);
    try {
      await this.me.endSession(s.id);
      if (s.current) {
        this.go('/login?noresume=1');
        return;
      }
      await this.loadSessions();
    } catch (err) {
      this.sessionsError.set(apiError(err).message);
    } finally {
      this.busy.set(false);
    }
  }

  /** Forgets a remembered sign-in; this browser's ends its sessions here too, so on to sign in. */
  protected async forget(r: RememberedInfo): Promise<void> {
    this.busy.set(true);
    try {
      await this.me.forgetRemembered(r.id);
      if (r.this_browser) {
        this.go('/login?noresume=1');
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
      const [remembered, sessions] = await Promise.all([this.me.remembered(), this.me.sessions()]);
      this.remembered.set(remembered);
      this.sessions.set(sessions);
      this.sessionsError.set(null);
    } catch (err) {
      this.sessionsError.set(apiError(err).message);
    }
  }
}
