import { ChangeDetectionStrategy, Component, HostListener, computed, inject, input, output, signal } from '@angular/core';
import { DatePipe } from '@angular/common';
import { Confirm, Icon } from '@pico/pico-uikit';
import { AdminApi, type DirObject, type SignInInfo } from './admin-api';
import { t } from '../i18n/messages';
import { displayName } from './rules';
import type { LifecycleNotice } from './object-lifecycle';

/**
 * The Credentials tab's "Sign-ins" group of a user (device-sign-ins, the administrator's part): every sign-in of the
 * user at an application that holds a refresh token, each ended by its own action, and "End all device sign-ins",
 * which names the numbers per application before it asks. Shown to an administrator with `credentials` on the user.
 */
@Component({
  selector: 'idp-object-sign-ins',
  imports: [Confirm, DatePipe, Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'idp-sign-ins' },
  template: `
    <div class="idp-cred-row idp-sign-ins-head">
      <div class="idp-cred-text"><span class="kit-label">{{ t('admin.sign_ins.title') }}</span></div>
      @if (devices().length) {
        <kit-confirm [label]="t('admin.sign_ins.revoke_devices')" icon="delete" [question]="devicesQuestion()" [cancelLabel]="t('admin.object_lifecycle.keep')"
          [confirmLabel]="t('admin.common.remove')" [danger]="true" [busy]="busy()" (confirmed)="endDevices()" />
      }
    </div>
    @if (loaded() && signIns().length === 0) {
      <div class="idp-cred-row"><div class="idp-cred-text"><span class="kit-note">{{ t('admin.sign_ins.none') }}</span></div></div>
    }
    @for (s of signIns(); track s.ref) {
      <div class="idp-cred-row">
        <div class="idp-cred-text">
          <span class="kit-label">{{ s.client_name }}</span>
          <span class="kit-field-hint">{{ kindLabel(s) }} · {{ t('admin.sign_ins.allowed', { date: ((s.allowed | date: 'mediumDate') ?? '') }) }} · {{ t('admin.sign_ins.last_used', { date: ((s.last_used | date: 'medium') ?? '') }) }} · {{ t('admin.sign_ins.valid_until', { date: ((s.valid_until | date: 'mediumDate') ?? '') }) }}</span>
        </div>
        <span class="idp-row-menu">
          <button type="button" class="kit-btn icon" aria-haspopup="menu" [attr.aria-expanded]="menuOf() === s.ref"
            [attr.aria-label]="s.client_name" (click)="toggleMenu(s.ref)"><kit-icon name="more" /></button>
          @if (menuOf() === s.ref) {
            <div class="kit-menu" role="menu">
              <kit-confirm [label]="t('admin.sign_ins.end')" icon="x" [question]="endQuestion(s)" [cancelLabel]="t('admin.object_lifecycle.keep')"
                [confirmLabel]="t('admin.sign_ins.end')" [danger]="true" [busy]="busy()" (confirmed)="endOne(s)" />
            </div>
          }
        </span>
      </div>
    }
  `,
  styles: `
    :host { display: contents; }
    .idp-sign-ins-head { align-items: center; }
  `,
})
export class ObjectSignIns {
  private readonly api = inject(AdminApi);
  protected readonly t = t;
  readonly obj = input.required<DirObject>();
  readonly notice = output<LifecycleNotice>();

  protected readonly busy = signal(false);
  protected readonly loaded = signal(false);
  protected readonly signIns = signal<SignInInfo[]>([]);
  /** The sign-in whose action menu is open, by reference. */
  protected readonly menuOf = signal<string | null>(null);

  protected readonly name = computed(() => displayName(this.obj()));
  protected readonly devices = computed(() => this.signIns().filter((s) => s.kind === 'device'));
  /** "End the device sign-ins of ana? picogit: 2, kubectl: 1" */
  protected readonly devicesQuestion = computed(() => {
    const counts = new Map<string, number>();
    for (const d of this.devices()) counts.set(d.client_name, (counts.get(d.client_name) ?? 0) + 1);
    const clients = [...counts].map(([n, c]) => `${n}: ${c}`).join(', ');
    return t('admin.sign_ins.revoke_devices_q', { name: this.name(), clients: clients + '.' });
  });

  constructor() {
    void this.load();
  }

  protected kindLabel(s: SignInInfo): string {
    return s.kind === 'device' ? t('admin.sign_ins.kind_device') : t('admin.sign_ins.kind_browser');
  }

  /** A browser row's question says what ending it does: the browser stays signed in. */
  protected endQuestion(s: SignInInfo): string {
    const q = t('admin.sign_ins.end_q', { name: this.name(), app: s.client_name });
    return s.kind === 'browser' ? `${q} ${t('admin.sign_ins.end_browser_note')}` : q;
  }

  @HostListener('document:click', ['$event'])
  protected closeMenu(e: Event): void {
    if (!(e.target as Element).closest?.('.idp-row-menu')) this.menuOf.set(null);
  }

  protected toggleMenu(key: string): void {
    this.menuOf.update((m) => (m === key ? null : key));
  }

  private async load(): Promise<void> {
    try {
      this.signIns.set(await this.api.userSignIns(this.obj().id));
    } catch {
      this.notice.emit({ tone: 'bad', text: t('admin.object_lifecycle.failed') });
    } finally {
      this.loaded.set(true);
    }
  }

  protected async endOne(s: SignInInfo): Promise<void> {
    this.menuOf.set(null);
    const name = this.name();
    await this.run(async () => {
      await this.api.endUserSignIn(this.obj().id, s.ref);
      this.notice.emit({ tone: 'ok', text: t('admin.sign_ins.ended_single', { name, app: s.client_name }) });
      await this.load();
    });
  }

  protected async endDevices(): Promise<void> {
    const name = this.name();
    await this.run(async () => {
      const res = await this.api.revokeDeviceSignIns(this.obj().id);
      this.notice.emit(
        res.total > 0
          ? { tone: 'ok', text: t('admin.sign_ins.ended', { n: res.total, name }) }
          : { tone: 'ok', text: t('admin.sign_ins.ended_none', { name }) },
      );
      await this.load();
    });
  }

  private async run(fn: () => Promise<void>): Promise<void> {
    this.busy.set(true);
    try {
      await fn();
    } catch {
      this.notice.emit({ tone: 'bad', text: t('admin.object_lifecycle.failed') });
    } finally {
      this.busy.set(false);
    }
  }
}
