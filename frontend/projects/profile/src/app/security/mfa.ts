import { DatePipe, NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, DestroyRef, ElementRef, HostListener, computed, inject, output, signal, viewChild } from '@angular/core';
import { type IconName, CodeEntry, Icon, Notice, SecretPanel, showDialog } from '@pico/pico-uikit';
import { apiError } from '../api-error';
import { PasskeyPrompt } from '../widgets/passkey-prompt';
import { Qr } from '../widgets/qr';
import { type MfaOverview, SecurityApi, type TotpSetup } from './api';
import { createPasskey, getPasskey, passkeysSupported } from './webauthn';
import { t } from '../i18n/messages';

/** The sign-in flow's link that changes (or sets) the password and returns to the Security section. */
export function passwordLink(): string {
  return '/login?enrol=password&return=' + encodeURIComponent('/profile/security');
}

/** What an inline form does: remove a factor ('totp' or a passkey id), add one, or issue new recovery codes. */
export type Action = { kind: 'remove'; what: string } | { kind: 'add'; what: 'totp' | 'passkey' } | { kind: 'codes' };

/** How the inline "Confirm it's you" proves: a held factor, or a mailed code for a user holding none. */
export type ProofMethod = 'totp' | 'passkey' | 'mail';

/**
 * The proof the inline form starts with: the factor the action does not concern when the user holds both kinds
 * (removing the authenticator app is confirmed with a passkey and the other way round), else the one held; a mailed
 * code without either. Passkeys only where the browser can use them.
 */
export function defaultProof(m: MfaOverview, a: Action, passkeys: boolean): ProofMethod {
  const totp = !!m.totp;
  const keys = passkeys && m.passkeys.length > 0;
  if (!totp && !keys) return m.passkeys.length > 0 ? 'passkey' : 'mail';
  const about = a.kind === 'codes' ? null : a.what === 'totp' ? 'totp' : 'passkey';
  if (about === 'totp' && keys) return 'passkey';
  if (about === 'passkey' && totp) return 'totp';
  return totp ? 'totp' : 'passkey';
}

/** The row an action's form opens under. */
export function rowOf(a: Action): string {
  if (a.kind === 'codes') return 'codes';
  return a.kind === 'add' ? 'add-' + a.what : a.what;
}

/**
 * Whether removing what ('totp' or a passkey id) leaves the user without a factor of a method the server's setting
 * counts, so that the next sign-in asks to add one: only while a second factor is required, the removed factor's
 * method is among the server's, and nothing else held is.
 */
export function requiredBySetting(m: MfaOverview, what: string): boolean {
  if (!m.second_factor_required) return false;
  const on = (method: string) => m.second_factor_methods.includes(method);
  if (!on(what === 'totp' ? 'totp' : 'passkey')) return false;
  const totp = what !== 'totp' && !!m.totp;
  const passkeys = m.passkeys.some((p) => p.id !== what);
  return !(totp && on('totp')) && !(passkeys && on('passkey'));
}

/** Whether the overview's proof still lets this session add and remove, at `now`. */
export function provedAt(m: MfaOverview, now: number): boolean {
  return !!m.proved_until && Date.parse(m.proved_until) > now;
}

/**
 * Whether an action adds the user's first second factor, which needs a mailed code even right after a sign-in
 * (profile-first-factor-mail): a password alone must not bind a factor.
 */
export function firstFactor(m: MfaOverview, a: Action): boolean {
  return a.kind === 'add' && !m.totp && m.passkeys.length === 0;
}

/**
 * The multi-factor section: what the caller holds (password, authenticator app, passkeys, recovery codes). Each
 * change opens a form under its row: "Confirm it's you" first, unless the session proved a factor within the last
 * five minutes, then the action itself. The codes of a new set are shown once, by the recovery-codes widget.
 */
@Component({
  selector: 'idp-mfa',
  imports: [CodeEntry, DatePipe, Icon, Notice, NgTemplateOutlet, PasskeyPrompt, Qr, SecretPanel],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section class="kit-card" aria-labelledby="mfa-title">
      <div class="kit-card-head"><h2 id="mfa-title">{{ t('profile.mfa.multi_factor') }}</h2></div>
      <div class="kit-card-body-padded">
        @if (loadError(); as e) {
          <kit-notice tone="bad"><span class="kit-visually-hidden">{{ t('profile.mfa.error_prefix') }}</span>{{ e }}</kit-notice>
        }

        @if (mfa(); as m) {
          <div class="cred-group">
            <div class="cred-row">
              <div class="cred-text">
                <span class="kit-label">{{ t('profile.mfa.password') }}</span>
                @if (m.password) { <span class="kit-field-hint">{{ t('profile.mfa.set') }}</span> } @else { <span class="kit-note">{{ t('profile.mfa.unset') }}</span> }
              </div>
              <span class="row-menu">
                <button type="button" class="kit-btn icon" aria-haspopup="menu" [attr.aria-expanded]="menuOf() === 'password'"
                  [attr.aria-label]="t('profile.mfa.password')" (click)="toggleMenu('password')"><kit-icon name="more" /></button>
                @if (menuOf() === 'password') {
                  <div class="kit-menu" role="menu">
                    <a role="menuitem" [href]="passwordLink"><kit-icon name="edit" /> {{ m.password ? t('profile.mfa.change_password') : t('profile.mfa.choose_password') }}</a>
                  </div>
                }
              </span>
            </div>
          </div>

          <div class="cred-group">
            <div class="cred-row">
              <div class="cred-text">
                <span class="kit-label">{{ t('profile.mfa.totp') }}</span>
                @if (m.totp; as tp) {
                  <span class="kit-field-hint">{{ tp.last_used_at ? t('profile.mfa.used', { date: ((tp.last_used_at | date: 'mediumDate') ?? '') }) : t('profile.mfa.added', { date: ((tp.created_at | date: 'mediumDate') ?? '') }) }}</span>
                } @else {
                  <span class="kit-note">{{ t('profile.mfa.unset') }}</span>
                }
              </div>
              @if (m.totp || offers('totp')) {
                <span class="row-menu">
                  <button type="button" class="kit-btn icon" aria-haspopup="menu" [attr.aria-expanded]="menuOf() === 'totp'"
                    [attr.aria-label]="t('profile.mfa.totp')" (click)="toggleMenu('totp')"><kit-icon name="more" /></button>
                  @if (menuOf() === 'totp') {
                    <div class="kit-menu" role="menu">
                      @if (m.totp) {
                        <button type="button" role="menuitem" [disabled]="busy()" (click)="start({ kind: 'remove', what: 'totp' })"><kit-icon name="delete" /> {{ t('profile.mfa.remove_totp') }}</button>
                      } @else {
                        <button type="button" role="menuitem" [disabled]="busy()" (click)="start({ kind: 'add', what: 'totp' })"><kit-icon name="plus" /> {{ t('profile.mfa.add_totp') }}</button>
                      }
                    </div>
                  }
                </span>
              }
            </div>
            @if (rowOpen() === 'totp' || rowOpen() === 'add-totp') { <ng-container [ngTemplateOutlet]="form" /> }
            @if (flashText('add-totp'); as text) { <kit-notice tone="ok">{{ text }}</kit-notice> }
          </div>

          <div class="cred-group">
            <div class="cred-row">
              <div class="cred-text">
                <span class="kit-label">{{ t('profile.mfa.passkeys') }}</span>
                @if (m.passkeys.length === 0) { <span class="kit-note">{{ t('profile.mfa.unset') }}</span> }
              </div>
              @if (offers('passkey')) {
                <span class="row-menu">
                  <button type="button" class="kit-btn icon" aria-haspopup="menu" [attr.aria-expanded]="menuOf() === 'passkeys'"
                    [attr.aria-label]="t('profile.mfa.passkeys')" (click)="toggleMenu('passkeys')"><kit-icon name="more" /></button>
                  @if (menuOf() === 'passkeys') {
                    <div class="kit-menu" role="menu">
                      <button type="button" role="menuitem" [disabled]="busy() || !webauthn" (click)="start({ kind: 'add', what: 'passkey' })"><kit-icon name="plus" /> {{ t('profile.mfa.add_passkey') }}</button>
                    </div>
                  }
                </span>
              }
            </div>
            @if (rowOpen() === 'add-passkey') { <ng-container [ngTemplateOutlet]="form" /> }
            @if (flashText('add-passkey'); as text) { <kit-notice tone="ok">{{ text }}</kit-notice> }
          </div>
          @for (p of m.passkeys; track p.id) {
            <div class="cred-group">
              <div class="cred-row">
                <div class="cred-text">
                  <span class="kit-label">{{ p.name }}</span>
                  <span class="kit-field-hint">{{ p.two_factors ? t('profile.mfa.two_factors') : t('profile.mfa.second_factor') }} · {{ p.last_used_at ? t('profile.mfa.used', { date: ((p.last_used_at | date: 'mediumDate') ?? '') }) : t('profile.mfa.added', { date: ((p.created_at | date: 'mediumDate') ?? '') }) }}</span>
                  @if (!p.two_factors && m.passkey_first_factor) { <span class="kit-note">{{ t('profile.mfa.passkey_pin_hint') }}</span> }
                </div>
                <span class="row-menu">
                  <button type="button" class="kit-btn icon" aria-haspopup="menu" [attr.aria-expanded]="menuOf() === p.id"
                    [attr.aria-label]="t('profile.mfa.remove_named', { name: p.name })" (click)="toggleMenu(p.id)"><kit-icon name="more" /></button>
                  @if (menuOf() === p.id) {
                    <div class="kit-menu" role="menu">
                      <button type="button" role="menuitem" [disabled]="busy()" (click)="start({ kind: 'remove', what: p.id })"><kit-icon name="delete" /> {{ t('profile.mfa.remove_named', { name: p.name }) }}</button>
                    </div>
                  }
                </span>
              </div>
              @if (rowOpen() === p.id) { <ng-container [ngTemplateOutlet]="form" /> }
            </div>
          }

          @if (hasFactor()) {
            <div class="cred-group">
              <div class="cred-row">
                <div class="cred-text">
                  <span class="kit-label">{{ t('profile.mfa.codes') }}</span>
                  <span class="kit-field-hint">{{ t('profile.mfa.codes_left', { n: m.recovery_codes }) }}</span>
                </div>
                <span class="row-menu">
                  <button type="button" class="kit-btn icon" aria-haspopup="menu" [attr.aria-expanded]="menuOf() === 'codes'"
                    [attr.aria-label]="t('profile.mfa.codes')" (click)="toggleMenu('codes')"><kit-icon name="more" /></button>
                  @if (menuOf() === 'codes') {
                    <div class="kit-menu" role="menu">
                      <button type="button" role="menuitem" [disabled]="busy()" (click)="start({ kind: 'codes' })"><kit-icon name="recycle" /> {{ t('profile.mfa.get_new_codes') }}</button>
                    </div>
                  }
                </span>
              </div>
              @if (rowOpen() === 'codes') { <ng-container [ngTemplateOutlet]="form" /> }
              @if (codes(); as c) {
                <kit-secret [title]="t('profile.mfa.codes')" [note]="t('profile.mfa.codes_shown_once')" [values]="c" (saved)="codesSaved.set(true)" />
                <div class="cred-row end">
                  <button type="button" class="kit-btn primary" [disabled]="!codesSaved()" (click)="dismissCodes()">
                    <kit-icon name="check" /> {{ t('profile.mfa.done') }}
                  </button>
                </div>
              }
            </div>
          }
        }
      </div>
    </section>

    @if (mfa(); as m) {
      @if (offers('passkey') && webauthn && m.passkeys.length === 0 && !open()) {
        <idp-passkey-prompt [busy]="busy()" (start)="start({ kind: 'add', what: 'passkey' })" />
      }
    }

    <!-- The inline form under a row. "Confirm it's you" first, then the action. -->
    <ng-template #form>
      @if (open(); as a) {
        <form class="inline" (submit)="submit($event)" [attr.aria-label]="title(a)">
          @if (step() === 'prove') {
            <p class="form-title"><kit-icon [name]="proofIcon()" /> {{ t('profile.mfa.confirm') }}</p>
            @switch (method()) {
              @case ('passkey') { <p class="muted small">{{ t('profile.mfa.proof_with_passkey') }}</p> }
              @case ('totp') {
                <kit-code-entry [label]="t('profile.mfa.code_totp')" [groups]="[6]" (complete)="code.set($event)" />
@if (codeShown() && formError(); as e) { <p class="kit-field-error" role="alert">{{ e }}</p> }
              }
              @case ('mail') {
                @if (a.kind === 'add' && firstFactorNow()) { <p class="muted small">{{ t('profile.mfa.first_factor_by_mail') }}</p> }
                <kit-code-entry [label]="t('profile.mfa.code_mail')" [groups]="[4, 4]" [alpha]="true" (complete)="mailCode.set($event.toLowerCase())" />
@if (codeShown() && formError(); as e) { <p class="kit-field-error" role="alert">{{ e }}</p> }
              }
            }
          } @else {
            @switch (a.kind) {
              @case ('remove') {
                <p>{{ a.what === 'totp' ? t('profile.mfa.remove_totp_question') : t('profile.mfa.remove_this_passkey') }}
                  @if (lastFactor()) { <span class="muted">{{ t('profile.mfa.codes_stop_too') }}</span> }
                  @if (required(a.what)) { <strong>{{ t('profile.mfa.next_sign_in_asks') }}</strong> }
                </p>
              }
              @case ('codes') { <p>{{ t('profile.mfa.replace_codes_warning') }}</p> }
              @case ('add') {
                @if (a.what === 'totp') {
                  @if (setup(); as totp) {
                    <div class="enrol">
                      <idp-qr [value]="totp.qr" [secret]="totp.secret" />
                      <div class="enrol-side">
                        <p class="muted small">{{ t('profile.mfa.scan_six_digits') }}</p>
                        <kit-code-entry [label]="t('profile.mfa.code_totp')" [groups]="[6]" (complete)="code.set($event)" />
@if (codeShown() && formError(); as e) { <p class="kit-field-error" role="alert">{{ e }}</p> }
                      </div>
                    </div>
                  } @else {
                    <p class="muted small">{{ formError() ? '' : t('profile.mfa.preparing_set_up') }}</p>
                  }
                } @else {
                  <div class="kit-form-row split">
                    <label class="kit-label" for="enrol-name">{{ t('profile.mfa.passkey_name_for') }} <span class="kit-required" aria-hidden="true">*</span></label>
                    <input id="enrol-name" name="name" maxlength="64" required [value]="name()" (input)="name.set(value($event))" />
                  </div>
                }
              }
            }
          }

          @if (formError(); as e) {
            @if (!codeShown()) { <kit-notice tone="bad"><span class="kit-visually-hidden">{{ t('profile.mfa.error_prefix') }}</span>{{ e }}</kit-notice> }
          }

          <div class="form-actions">
            <button type="button" class="kit-btn ghost" (click)="close()">{{ t('profile.common.cancel') }}</button>
            @if (step() === 'prove') {
              @if (other(); as o) {
                <button type="button" class="kit-btn ghost" (click)="switchTo(o)">{{ o === 'passkey' ? t('profile.mfa.use_passkey') : t('profile.mfa.use_authenticator_instead') }}</button>
              } @else if (method() === 'mail') {
                <button type="button" class="kit-btn ghost" (click)="sendMail()">{{ t('profile.mfa.send_code') }}</button>
              }
              <button type="submit" class="kit-btn primary" [disabled]="busy() || !canProve()"><kit-icon name="check" /> {{ t('profile.mfa.verify') }}</button>
            } @else if (a.kind === 'remove') {
              <button type="submit" class="kit-btn danger" [disabled]="busy()"><kit-icon name="delete" /> {{ t('profile.mfa.delete') }}</button>
            } @else if (a.kind === 'codes') {
              <button type="submit" class="kit-btn primary" [disabled]="busy()"><kit-icon name="recycle" /> {{ t('profile.mfa.create_new_set') }}</button>
            } @else {
              <button type="submit" class="kit-btn primary" [disabled]="busy() || !canAdd(a)"><kit-icon name="plus" /> {{ t('profile.mfa.add') }}</button>
            }
          </div>
        </form>
      }
    </ng-template>

    <!-- The hand-over to the browser's passkey prompt: shown from the click until the browser answers. -->
    <dialog #handover class="kit-dialog" tabindex="-1" aria-labelledby="handover-title" (cancel)="abortHandover($event)">
      <h2 id="handover-title">{{ handoverTitle() }}</h2>
      <p class="muted">{{ t('profile.mfa.browser_asks_passkey') }}</p>
      <div class="kit-dialog-actions"><button type="button" class="kit-btn" (click)="abortHandover()">{{ t('profile.common.cancel') }}</button></div>
    </dialog>
  `,
  styles: `
    :host { display: block; }
    .cred-group { padding: var(--space-3) 0; border-top: 1px solid var(--color-border); }
    .cred-group:first-child { border-top: 0; padding-top: 0; }
    .cred-row { display: flex; align-items: center; justify-content: space-between; gap: var(--space-3); min-height: 2.25rem; }
    .cred-text { display: grid; gap: var(--space-1); min-width: 0; }
    .cred-text .kit-field-hint, .cred-text .kit-note { margin: 0; }
    .cred-row.end { justify-content: flex-end; }
    .muted { color: var(--color-text-muted); }
    .small { font-size: var(--font-size-s); }
    .form-title { display: flex; align-items: center; gap: var(--space-2); margin: var(--space-3) 0 var(--space-1); font-weight: 600; }
    .inline { display: flex; flex-direction: column; gap: var(--space-3); padding: var(--space-2) 0 var(--space-3); }
    .inline p { margin: 0; }
    .form-actions { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: var(--space-2); }
    .enrol { display: flex; flex-wrap: wrap; align-items: flex-start; gap: var(--space-4); }
    .enrol-side { display: flex; flex: 1; flex-direction: column; gap: var(--space-3); min-width: 14rem; }
    kit-icon { width: var(--icon-size); height: var(--icon-size); }
  `,
})
export class Mfa {
  protected readonly t = t;
  protected readonly passwordLink = passwordLink();
  protected readonly webauthn = passkeysSupported();
  private readonly api = inject(SecurityApi);
  private readonly destroyRef = inject(DestroyRef);
  private readonly handoverEl = viewChild<ElementRef<HTMLDialogElement>>('handover');

  /** A factor added or removed, or a new set of recovery codes: each ends the other sessions. */
  readonly changed = output<void>();

  protected readonly mfa = signal<MfaOverview | null>(null);
  protected readonly loadError = signal<string | null>(null);
  protected readonly busy = signal(false);
  /** The credential whose action menu is open: 'password', 'totp', 'passkeys', 'codes' or a passkey's id. */
  protected readonly menuOf = signal<string | null>(null);
  /** The action whose form is open under its row, and the form's step. */
  protected readonly open = signal<Action | null>(null);
  protected readonly step = signal<'prove' | 'act'>('prove');
  protected readonly method = signal<ProofMethod>('totp');
  protected readonly setup = signal<TotpSetup | null>(null);
  protected readonly formError = signal<string | null>(null);
  /** The authenticator digits, once all are typed: for the proof and for the set-up. */
  protected readonly code = signal('');
  /** The mailed code, eight characters without the hyphen, once all are typed. */
  protected readonly mailCode = signal('');
  protected readonly name = signal('');
  /** Recovery codes just issued: shown once, then dropped. */
  protected readonly codes = signal<string[] | null>(null);
  protected readonly codesSaved = signal(false);
  /** A short success line under the row of a change just made. */
  protected readonly done = signal<{ row: string; text: string } | null>(null);
  protected readonly handoverTitle = signal('');
  private handoverAbort: AbortController | null = null;
  /** The last mailed code's mail proof: what a first second factor's set-up needs (five minutes). */
  private mailProof: string | null = null;
  private doneTimer?: ReturnType<typeof setTimeout>;

  protected readonly rowOpen = computed(() => {
    const a = this.open();
    return a ? rowOf(a) : null;
  });
  protected readonly hasFactor = computed(() => {
    const m = this.mfa();
    return !!m && (!!m.totp || m.passkeys.length > 0);
  });
  protected readonly lastFactor = computed(() => {
    const m = this.mfa();
    return !!m && (m.totp ? 1 : 0) + m.passkeys.length === 1;
  });
  protected readonly firstFactorNow = computed(() => {
    const m = this.mfa();
    const a = this.open();
    return !!m && !!a && firstFactor(m, a);
  });
  /** Whether a code box is on screen, so that its error sits under it rather than in a notice. */
  protected readonly codeShown = computed(() => {
    const a = this.open();
    if (!a) return false;
    if (this.step() === 'prove') return this.method() !== 'passkey';
    return a.kind === 'add' && a.what === 'totp' && !!this.setup();
  });
  protected readonly proofIcon = computed<IconName>(() => (this.method() === 'totp' ? 'smartphone' : this.method() === 'mail' ? 'mail' : 'key'));
  protected readonly canProve = computed(() => {
    if (this.method() === 'passkey') return this.webauthn;
    return this.method() === 'totp' ? this.code().length === 6 : this.mailCode().length === 8;
  });

  constructor() {
    this.destroyRef.onDestroy(() => {
      clearTimeout(this.doneTimer);
      this.handoverAbort?.abort();
    });
    void this.load();
  }

  protected value(e: Event): string {
    return (e.target as HTMLInputElement).value;
  }

  protected offers(method: 'totp' | 'passkey'): boolean {
    return !!this.mfa()?.second_factor_methods.includes(method);
  }

  protected required(what: string): boolean {
    const m = this.mfa();
    return !!m && requiredBySetting(m, what);
  }

  /** Whether the form's Add button may be pressed: a set-up is fetched, the six digits typed, or a name given. */
  protected canAdd(a: Action): boolean {
    if (a.kind !== 'add') return true;
    return a.what === 'totp' ? !!this.setup() && this.code().length === 6 : this.name().trim().length > 0;
  }

  protected title(a: Action): string {
    if (a.kind === 'codes') return t('profile.mfa.new_codes_title');
    if (a.kind === 'remove') return a.what === 'totp' ? t('profile.mfa.remove_totp') : t('profile.mfa.remove_passkey_title');
    return a.what === 'totp' ? t('profile.mfa.add_totp') : t('profile.mfa.add_passkey');
  }

  /** The other held factor the proof can switch to, if any. */
  protected other(): ProofMethod | null {
    const m = this.mfa();
    if (!m) return null;
    if (this.method() === 'totp' && this.webauthn && m.passkeys.length) return 'passkey';
    if (this.method() === 'passkey' && m.totp) return 'totp';
    return null;
  }

  protected flashText(row: string): string | null {
    const d = this.done();
    return d && d.row === row ? d.text : null;
  }

  /** Opens the form of an action under its row: the proof first unless the session proved a factor lately. */
  protected toggleMenu(key: string): void {
    this.menuOf.update((k) => (k === key ? null : key));
  }

  @HostListener('document:click', ['$event'])
  protected closeMenu(e: Event): void {
    if (!(e.target as Element).closest?.('.row-menu')) this.menuOf.set(null);
  }

  protected start(a: Action): void {
    const m = this.mfa();
    if (!m) return;
    this.menuOf.set(null);
    this.formError.set(null);
    this.resetProof();
    this.setup.set(null);
    this.open.set(a);
    if (provedAt(m, Date.now()) && (!firstFactor(m, a) || this.mailProof)) {
      void this.act();
      return;
    }
    this.step.set('prove');
    this.method.set(defaultProof(m, a, this.webauthn));
    if (this.method() === 'mail') void this.sendMail();
    if (this.method() === 'passkey' && !this.webauthn) this.formError.set(t('profile.mfa.passkeys_unsupported'));
  }

  protected close(): void {
    this.open.set(null);
    this.setup.set(null);
    this.formError.set(null);
    this.resetProof();
  }

  protected switchTo(m: ProofMethod): void {
    this.formError.set(null);
    this.resetProof();
    this.method.set(m);
  }

  protected async sendMail(): Promise<void> {
    try {
      await this.api.proofMail();
    } catch (err) {
      this.formError.set(apiError(err).message);
    }
  }

  /** The form's primary button: the proof first, then the action (Delete, New set or Add). */
  protected async submit(e: Event): Promise<void> {
    e.preventDefault();
    const a = this.open();
    if (!a || this.busy()) return;
    this.busy.set(true);
    this.formError.set(null);
    try {
      if (this.step() === 'prove') {
        await this.prove();
        await this.load();
        this.busy.set(false);
        await this.act();
        return;
      }
      await this.perform(a);
    } catch (err) {
      if (err instanceof DOMException) {
        // The browser's passkey prompt was cancelled or refused.
        this.formError.set(t('profile.mfa.passkey_not_used'));
        return;
      }
      const x = apiError(err);
      if (x.error === 'proof_required') {
        this.reprove(a);
      } else if (x.error === 'expired' && a.kind === 'add' && a.what === 'totp') {
        // The set-up outlived its five minutes: a new key, to scan again.
        this.code.set('');
        await this.act();
        if (!this.formError()) this.formError.set(t('profile.mfa.set_up_expired'));
        return;
      }
      this.formError.set(x.status ? x.message : t('profile.mfa.no_server_answer'));
    } finally {
      this.busy.set(false);
    }
  }

  /** Runs `fn` (the browser's passkey prompt) behind the hand-over dialog, which its Cancel or Escape aborts. */
  private async withHandover<T>(title: string, fn: (signal: AbortSignal) => Promise<T>): Promise<T> {
    this.handoverTitle.set(title);
    this.handoverAbort = new AbortController();
    const d = this.handoverEl()?.nativeElement;
    if (d) showDialog(d);
    d?.focus(); // the panel, not Cancel: a held Enter must not cancel at once
    try {
      return await fn(this.handoverAbort.signal);
    } finally {
      d?.close();
      this.handoverAbort = null;
    }
  }

  protected abortHandover(e?: Event): void {
    e?.preventDefault();
    this.handoverAbort?.abort();
  }

  private async prove(): Promise<void> {
    const m = this.method();
    if (m === 'passkey') {
      const c = await this.api.proofPasskey();
      const credential = await this.withHandover(t('profile.mfa.use_your_passkey'), (signal) => getPasskey(c.options, signal));
      await this.api.prove({ method: 'passkey', state: c.state, credential });
    } else {
      const p = await this.api.prove({ method: m, code: m === 'mail' ? this.mailCode() : this.code() });
      this.mailProof = p.mail_proof ?? null;
    }
    this.resetProof();
  }

  /** The proof ran out meanwhile: confirm again. */
  private reprove(a: Action): void {
    const m = this.mfa();
    this.mailProof = null;
    this.step.set('prove');
    this.setup.set(null);
    this.resetProof();
    if (m) this.method.set(defaultProof(m, a, this.webauthn));
    if (this.method() === 'mail') void this.sendMail();
  }

  /** The action's own step, after the proof: an authenticator app's set-up is fetched for it. */
  private async act(): Promise<void> {
    const a = this.open();
    if (!a) return;
    this.step.set('act');
    if (a.kind === 'add' && a.what === 'passkey') this.name.set(this.name() || t('profile.mfa.passkey_default'));
    if (a.kind === 'add' && a.what === 'totp') {
      try {
        this.setup.set(await this.api.totpSetup(this.mailProof ?? undefined));
      } catch (err) {
        const x = apiError(err);
        if (x.error === 'proof_required') this.reprove(a);
        this.formError.set(x.status ? x.message : t('profile.mfa.no_server_answer'));
      }
    }
  }

  private async perform(a: Action): Promise<void> {
    let codes: string[] = [];
    if (a.kind === 'remove') {
      await (a.what === 'totp' ? this.api.removeTotp() : this.api.removePasskey(a.what));
    } else if (a.kind === 'codes') {
      codes = await this.api.newRecoveryCodes();
    } else if (a.what === 'totp') {
      codes = await this.api.addTotp(this.setup()!.state, this.code());
    } else {
      const c = await this.api.passkeySetup(this.mailProof ?? undefined);
      const credential = await this.withHandover(t('profile.mfa.create_passkey_title'), (signal) => createPasskey(c.options, signal));
      codes = (await this.api.addPasskey(this.name().trim(), c.state, credential)).recovery_codes;
    }
    this.close();
    if (a.kind === 'add') this.flash(rowOf(a), a.what === 'totp' ? t('profile.mfa.totp_added_notice') : t('profile.mfa.passkey_added_notice'));
    if (codes.length) {
      this.codesSaved.set(false);
      this.codes.set(codes);
    }
    this.changed.emit();
    await this.load();
  }

  /** The recovery codes leave the page: the one-time view is closed, and the codes with it. */
  protected dismissCodes(): void {
    this.codes.set(null);
    this.codesSaved.set(false);
  }

  /** Shows a line under the row for a few seconds. */
  private flash(row: string, text: string): void {
    clearTimeout(this.doneTimer);
    this.done.set({ row, text });
    this.doneTimer = setTimeout(() => this.done.set(null), 4000);
  }

  private resetProof(): void {
    this.code.set('');
    this.mailCode.set('');
  }

  private async load(): Promise<void> {
    try {
      this.mfa.set(await this.api.mfa());
      this.loadError.set(null);
    } catch (err) {
      this.loadError.set(apiError(err).message);
    }
  }
}
