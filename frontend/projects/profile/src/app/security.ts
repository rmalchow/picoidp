import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { AppLogo, GO_TO, Icon, type IconName, PageHead, When, apiError } from '@idp/shared';
import { type ConsentInfo, MeApi, type RememberedInfo, type SessionInfo } from './me-api';
import { Mfa } from './mfa';
import { type Key, T } from './i18n';
import { describeUserAgent } from './user-agent';

/** The consent page's rows, in its order: one icon per scope except openid, named as the row. */
const SCOPE_ICONS: readonly { scope: string; icon: IconName; label: Key }[] = [
  { scope: 'profile', icon: 'user', label: 'profile.scope.profile' },
  { scope: 'email', icon: 'mail', label: 'profile.scope.email' },
  { scope: 'groups', icon: 'users', label: 'profile.scope.groups' },
  { scope: 'offline_access', icon: 'rotate-cw', label: 'profile.scope.offline' },
];

/**
 * Security: what the user signs in with (password, two-step sign-in) and the user's sign-ins: the
 * browsers that remember them, then one session per application and browser; then the applications
 * the user allowed (their consents), each revocable.
 */
@Component({
  selector: 'idp-security',
  imports: [AppLogo, Icon, Mfa, PageHead, T, When],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <kit-page-head><div class="kit-page-heading"><span class="kit-big-ico plain" aria-hidden="true"><kit-icon name="shield" /></span><h1>{{ 'profile.nav.security' | t }}</h1></div></kit-page-head>
    <idp-mfa (changed)="loadSessions()" />

    <section class="kit-card">
      <div class="kit-card-head"><h2>{{ 'profile.security.sign_ins' | t }}</h2></div><div class="kit-card-body">
      @if (sessionsError(); as e) { <p class="kit-notice bad" role="alert">{{ e }}</p> }
      <ul class="sessions">
        @for (r of remembered(); track r.id) {
          <li class="remembered">
            <div>
              <strong>{{ 'profile.security.remembered' | t }}</strong>
              @if (r.this_browser) { <span class="tag">{{ 'profile.security.this_browser' | t }}</span> }
              <div>{{ describe(r.user_agent) }}</div>
              <div class="muted small">{{ r.ip }} · {{ 'profile.security.until' | t: { date: (r.expires_at | when) } }}</div>
            </div>
            <button type="button" (click)="forget(r)" [disabled]="busy()"><kit-icon name="x" /> {{ (r.this_browser ? 'profile.security.forget_this' : 'profile.security.forget') | t }}</button>
          </li>
        }
        @for (s of sessions(); track s.id) {
          <li>
            <div>
              <strong>{{ s.app_name || s.app }}</strong>
              @if (s.this_browser) { <span class="tag">{{ 'profile.security.this_browser' | t }}</span> }
              <div>{{ describe(s.user_agent) }}</div>
              <div class="muted small">{{ s.ip }} · {{ 'profile.security.signed_in' | t: { date: (s.auth_time | when: 'datetime') } }} · {{ 'profile.security.last_seen' | t: { date: (s.last_seen_at | when: 'datetime') } }}</div>
            </div>
            <button type="button" (click)="end(s)" [disabled]="busy()"><kit-icon name="x" /> {{ 'profile.security.end' | t }}</button>
          </li>
        }
      </ul>
    </div></section>

    <section class="kit-card">
      <div class="kit-card-head"><h2>{{ 'profile.security.allowed_apps' | t }}</h2></div><div class="kit-card-body">
      @if (consentsError(); as e) { <p class="kit-notice bad" role="alert">{{ e }}</p> }
      @if (consents(); as list) {
        @if (list.length) {
          <ul class="sessions consents">
            @for (c of list; track c.id) {
              <li>
                <kit-app-logo [src]="c.logo_url" />
                <strong class="name">{{ c.name }}</strong>
                <span class="scopes">
                  @for (s of scopeIcons(c.scopes); track s.scope) { <kit-icon [name]="s.icon" [label]="s.label | t" /> }
                </span>
                <span class="muted small">{{ 'profile.security.since' | t: { date: (c.granted_at | when) } }}</span>
                @if (revoking() === c.id) {
                  <div class="confirm" role="group" [attr.aria-label]="'profile.security.revoke_q' | t: { name: c.name }">
                    <span>{{ 'profile.security.revoke_q' | t: { name: c.name } }}</span>
                    <div class="kit-form-actions">
                      <button type="button" class="kit-btn danger" (click)="revoke(c)" [disabled]="busy()"><kit-icon name="x" /> {{ 'profile.security.revoke' | t }}</button>
                      <button type="button" (click)="revoking.set(null)">{{ 'profile.common.cancel' | t }}</button>
                    </div>
                  </div>
                } @else {
                  <button type="button" (click)="revoking.set(c.id)" [disabled]="busy()"><kit-icon name="x" /> {{ 'profile.security.revoke' | t }}</button>
                }
              </li>
            }
          </ul>
        } @else {
          <p class="muted">{{ 'profile.common.none' | t }}</p>
        }
      }
    </div></section>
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
      margin-inline-start: var(--space-2); padding: 0 var(--space-2); font-size: var(--font-size-xs); white-space: nowrap;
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
