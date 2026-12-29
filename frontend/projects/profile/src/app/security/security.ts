import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, HostListener, inject, signal } from '@angular/core';
import { apiError } from '../api-error';
import { GO_TO } from '../http';
import { Confirm, Icon, type IconName, Notice } from '@pico/pico-uikit';
import { type ConsentInfo, type DeviceSignInInfo, type RememberedInfo, SecurityApi, type SessionInfo } from './api';
import { Mfa } from './mfa';
import { describeUserAgent } from './user-agent';
import { t, type ProfileKey } from '../i18n/messages';

/** The scopes a connected app may hold, each with its icon and its name for the screen reader. */
const SCOPE_ICONS: readonly { scope: string; icon: IconName; label: ProfileKey }[] = [
  { scope: 'profile', icon: 'user', label: 'profile.nav.profile' },
  { scope: 'email', icon: 'mail', label: 'profile.security.scope_email' },
  { scope: 'groups', icon: 'users', label: 'profile.scope.groups' },
  { scope: 'offline_access', icon: 'refresh', label: 'profile.security.scope_offline' },
];

/**
 * Security: the multi-factor section, then the user's sign-ins (the browsers that remember them, then one session
 * per application and browser), then the applications the user connected (their consents), each revocable.
 */
@Component({
  selector: 'idp-security',
  imports: [Confirm, DatePipe, Icon, Mfa, Notice],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <h1 class="kit-page-title">{{ t('profile.nav.security') }}</h1>
        <idp-mfa (changed)="loadSessions()" />

    <section class="kit-card" aria-labelledby="sign-ins-title">
      <div class="kit-card-head"><h2 id="sign-ins-title">{{ t('profile.security.where_signed_in') }}</h2></div>
      <div class="kit-card-body">
        @if (sessionsError(); as e) {
          <div class="kit-card-pad"><kit-notice tone="bad"><span class="kit-visually-hidden">{{ t('profile.mfa.error_prefix') }}</span>{{ e }}</kit-notice></div>
        }
        @if (loaded() && remembered().length + sessions().length === 0) {
          <div class="kit-card-pad"><p class="muted">{{ t('profile.security.no_sign_ins') }}</p></div>
        }
        <ul class="kit-rows">
          @for (r of remembered(); track r.id) {
            <li class="kit-row">
              <div class="kit-row-chip">
                <span class="kit-label">{{ t('profile.security.remembered_browser') }}</span>
                @if (r.this_browser) { <span class="tag">{{ t('profile.security.this_browser') }}</span> }
                <div>{{ describe(r.user_agent) }}</div>
                <div class="kit-row-meta">{{ r.ip }} · {{ t('profile.security.until', { date: ((r.expires_at | date: 'medium') ?? '') }) }}</div>
              </div>
              <div class="kit-row-actions">
                <span class="row-menu">
                  <button type="button" class="kit-btn icon" aria-haspopup="menu" [attr.aria-expanded]="menuOf() === 'r-' + r.id"
                    [attr.aria-label]="describe(r.user_agent)" (click)="toggleMenu('r-' + r.id)"><kit-icon name="more" /></button>
                  @if (menuOf() === 'r-' + r.id) {
                    <div class="kit-menu" role="menu">
                      <kit-confirm [label]="r.this_browser ? t('profile.security.forget_this') : t('profile.security.forget')" [question]="t('profile.security.forget_q')"
                        [cancelLabel]="t('profile.common.cancel')" [confirmLabel]="r.this_browser ? t('profile.security.forget_this') : t('profile.security.forget')" icon="x"
                        [busy]="busy()" [name]="(r.this_browser ? t('profile.security.forget_this') : t('profile.security.forget')) + ' ' + describe(r.user_agent)"
                        (confirmed)="forget(r)" />
                    </div>
                  }
                </span>
              </div>
            </li>
          }
          @for (s of sessions(); track s.id) {
            <li class="kit-row">
              <div class="kit-row-chip">
                <span class="kit-label">{{ s.app_name || s.app }}</span>
                @if (s.this_browser) { <span class="tag">{{ t('profile.security.this_browser') }}</span> }
                <div>{{ describe(s.user_agent) }}</div>
                <div class="kit-row-meta">{{ s.ip }} · {{ t('profile.security.signed_in', { date: ((s.auth_time | date: 'medium') ?? '') }) }} · {{ t('profile.security.last_seen', { date: ((s.last_seen_at | date: 'medium') ?? '') }) }}</div>
              </div>
              <div class="kit-row-actions">
                <span class="row-menu">
                  <button type="button" class="kit-btn icon" aria-haspopup="menu" [attr.aria-expanded]="menuOf() === 's-' + s.id"
                    [attr.aria-label]="s.app_name || s.app" (click)="toggleMenu('s-' + s.id)"><kit-icon name="more" /></button>
                  @if (menuOf() === 's-' + s.id) {
                    <div class="kit-menu" role="menu">
                      <kit-confirm [label]="t('profile.security.end_session')" [question]="t('profile.security.end_app_q', { app: s.app_name || s.app })" [cancelLabel]="t('profile.common.cancel')"
                        [confirmLabel]="t('profile.security.end_session')" icon="x" [busy]="busy()" [name]="t('profile.security.end_session') + ' ' + (s.app_name || s.app)"
                        (confirmed)="end(s)" />
                    </div>
                  }
                </span>
              </div>
            </li>
          }
        </ul>
      </div>
    </section>

    @if (devices().length) {
      <section class="kit-card" aria-labelledby="devices-title">
        <div class="kit-card-head"><h2 id="devices-title">{{ t('profile.security.device_title') }}</h2></div>
        <div class="kit-card-body">
          @if (devicesError(); as e) {
            <div class="kit-card-pad"><kit-notice tone="bad"><span class="kit-visually-hidden">{{ t('profile.mfa.error_prefix') }}</span>{{ e }}</kit-notice></div>
          }
          <ul class="kit-rows">
            @for (d of devices(); track d.ref) {
              <li class="kit-row">
                <div class="kit-row-chip">
                  <span class="kit-label">{{ d.client_name }}</span>
                  <div class="kit-row-meta">{{ t('profile.security.device_allowed', { date: ((d.allowed | date: 'mediumDate') ?? '') }) }} · {{ t('profile.security.device_last_used', { date: ((d.last_used | date: 'medium') ?? '') }) }} · {{ t('profile.security.device_valid_until', { date: ((d.valid_until | date: 'mediumDate') ?? '') }) }}</div>
                </div>
                <div class="kit-row-actions">
                  <span class="row-menu">
                    <button type="button" class="kit-btn icon" aria-haspopup="menu" [attr.aria-expanded]="menuOf() === 'd-' + d.ref"
                      [attr.aria-label]="d.client_name" (click)="toggleMenu('d-' + d.ref)"><kit-icon name="more" /></button>
                    @if (menuOf() === 'd-' + d.ref) {
                      <div class="kit-menu" role="menu">
                        <kit-confirm [label]="t('profile.security.end_device')" [question]="t('profile.security.end_device_q', { app: d.client_name })" [cancelLabel]="t('profile.common.cancel')"
                          [confirmLabel]="t('profile.security.end_device')" icon="x" [busy]="busy()" [name]="t('profile.security.end_device') + ' ' + d.client_name"
                          (confirmed)="endDevice(d)" />
                      </div>
                    }
                  </span>
                </div>
              </li>
            }
          </ul>
        </div>
      </section>
    }

    <section class="kit-card" aria-labelledby="apps-title">
      <div class="kit-card-head"><h2 id="apps-title">{{ t('profile.security.connected_apps') }}</h2></div>
      <div class="kit-card-body">
        @if (consentsError(); as e) {
          <div class="kit-card-pad"><kit-notice tone="bad"><span class="kit-visually-hidden">{{ t('profile.mfa.error_prefix') }}</span>{{ e }}</kit-notice></div>
        }
        @if (consents(); as list) {
          @if (list.length) {
            <ul class="kit-rows">
              @for (c of list; track c.id) {
                <li class="kit-row">
                  @if (c.logo_url) {
                    <img [src]="c.logo_url" alt="" width="24" height="24" />
                  } @else {
                    <kit-icon name="app" />
                  }
                  <div class="kit-row-chip">
                    <span class="kit-label">{{ c.name }}</span>
                    <div class="kit-row-meta kit-row-meta-start">
                      @for (s of scopeIcons(c.scopes); track s.scope) { <kit-icon [name]="s.icon" [label]="s.label" /> }
                      <span>{{ t('profile.security.since', { date: ((c.granted_at | date: 'mediumDate') ?? '') }) }}</span>
                    </div>
                  </div>
                  <div class="kit-row-actions">
                    <span class="row-menu">
                      <button type="button" class="kit-btn icon" aria-haspopup="menu" [attr.aria-expanded]="menuOf() === 'c-' + c.id"
                        [attr.aria-label]="c.name" (click)="toggleMenu('c-' + c.id)"><kit-icon name="more" /></button>
                      @if (menuOf() === 'c-' + c.id) {
                        <div class="kit-menu" role="menu">
                          <kit-confirm [label]="t('profile.security.revoke')" [question]="t('profile.security.revoke_access_q', { name: c.name })" [cancelLabel]="t('profile.common.cancel')" [confirmLabel]="t('profile.security.revoke')"
                            icon="x" [busy]="busy()" [name]="t('profile.security.revoke') + ' ' + c.name" (confirmed)="revoke(c)" />
                        </div>
                      }
                    </span>
                  </div>
                </li>
              }
            </ul>
          } @else {
            <div class="kit-empty"><div class="kit-card-body-padded"><p>{{ t('profile.security.no_apps') }}</p></div></div>
          }
        }
      </div>
    </section>
  `,
  styles: `
    .tag {
      margin-inline-start: var(--space-2); padding: 0 var(--space-2); font-size: var(--font-size-xs); white-space: nowrap;
      color: var(--color-primary-text); background: var(--color-primary-subtle); border-radius: var(--radius-s);
    }
    .kit-row-meta-start { justify-content: flex-start; text-align: start; align-items: center; }
    .kit-row-meta kit-icon { width: var(--icon-size); height: var(--icon-size); }
    img { border-radius: var(--radius-s); }
  `,
})
export class Security {
  protected readonly t = t;
  private readonly api = inject(SecurityApi);
  private readonly go = inject(GO_TO);
  protected readonly describe = describeUserAgent;
  protected readonly remembered = signal<RememberedInfo[]>([]);
  protected readonly sessions = signal<SessionInfo[]>([]);
  protected readonly sessionsError = signal<string | null>(null);
  /** Set once the sign-ins have been read, so that "none" is not shown while they load. */
  protected readonly loaded = signal(false);
  /** The device sign-ins (with offline_access); the section shows only when there are some. */
  protected readonly devices = signal<DeviceSignInInfo[]>([]);
  protected readonly devicesError = signal<string | null>(null);
  protected readonly consents = signal<ConsentInfo[] | null>(null);
  protected readonly consentsError = signal<string | null>(null);
  protected readonly busy = signal(false);

  constructor() {
    void this.loadSessions();
    void this.loadDevices();
    void this.loadConsents();
  }

  protected scopeIcons(scopes: string[]) {
    return SCOPE_ICONS.filter((s) => scopes.includes(s.scope)).map((s) => ({ ...s, label: t(s.label) }));
  }

  /** The row whose action menu is open: 'r-<id>' for a remembered browser, 's-<id>' for a session. */
  protected readonly menuOf = signal<string | null>(null);

  protected toggleMenu(key: string): void {
    this.menuOf.update((k) => (k === key ? null : key));
  }

  @HostListener('document:click', ['$event'])
  protected closeMenu(e: Event): void {
    if (!(e.target as Element).closest?.('.row-menu')) this.menuOf.set(null);
  }

  /** Ends one session. The current one ends this browser's sign-in, so the page goes to sign in again. */
  protected async end(s: SessionInfo): Promise<void> {
    this.menuOf.set(null);
    this.busy.set(true);
    try {
      await this.api.endSession(s.id);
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

  /** Forgets a remembered sign-in; this browser's also ends its sessions here, so the page goes to sign in again. */
  protected async forget(r: RememberedInfo): Promise<void> {
    this.menuOf.set(null);
    this.busy.set(true);
    try {
      await this.api.forgetRemembered(r.id);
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

  /** Ends one device sign-in. Its device must sign in again with a new code; the sessions here stay. */
  protected async endDevice(d: DeviceSignInInfo): Promise<void> {
    this.menuOf.set(null);
    this.busy.set(true);
    try {
      await this.api.endDeviceSignIn(d.ref);
      await this.loadDevices();
    } catch (err) {
      this.devicesError.set(apiError(err).message);
    } finally {
      this.busy.set(false);
    }
  }

  /** Withdraws the consent to an application; its sessions stay. */
  protected async revoke(c: ConsentInfo): Promise<void> {
    this.menuOf.set(null);
    this.busy.set(true);
    try {
      await this.api.revokeConsent(c.id);
      await this.loadConsents();
    } catch (err) {
      this.consentsError.set(apiError(err).message);
    } finally {
      this.busy.set(false);
    }
  }

  protected async loadSessions(): Promise<void> {
    try {
      const [remembered, sessions] = await Promise.all([this.api.remembered(), this.api.sessions()]);
      this.remembered.set(remembered);
      this.sessions.set(sessions);
      this.sessionsError.set(null);
      this.loaded.set(true);
    } catch (err) {
      this.sessionsError.set(apiError(err).message);
    }
  }

  protected async loadDevices(): Promise<void> {
    try {
      this.devices.set(await this.api.deviceSignIns());
      this.devicesError.set(null);
    } catch (err) {
      this.devicesError.set(apiError(err).message);
    }
  }

  private async loadConsents(): Promise<void> {
    try {
      this.consents.set(await this.api.consents());
      this.consentsError.set(null);
    } catch (err) {
      this.consentsError.set(apiError(err).message);
    }
  }
}
