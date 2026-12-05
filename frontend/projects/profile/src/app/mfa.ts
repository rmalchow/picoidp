import { DatePipe, NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { GO_TO, Icon, apiError } from '@idp/kit';
import { MeApi, type MfaOverview, type PasskeyInfo, type TotpSetup } from './me-api';
import { createPasskey, passkeysSupported } from './webauthn';

/** Where an action was taken, so that its message shows next to it. */
type Part = 'totp' | 'passkeys' | 'codes';

/** The text of the downloaded recovery codes file: one code per line. */
export function recoveryCodesText(codes: string[]): string {
  return codes.join('\n') + '\n';
}

/** A base32 secret in groups of four, for typing. */
export function groupSecret(secret: string): string {
  return secret.match(/.{1,4}/g)?.join(' ') ?? '';
}

/** Two-step sign-in: authenticator app, passkeys and recovery codes of the caller. */
@Component({
  selector: 'idp-mfa',
  imports: [DatePipe, NgTemplateOutlet, Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section class="kit-section">
      <div class="kit-section-head"><h2>Two-step sign-in</h2></div>
      @if (loadError(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }

      @if (codes(); as c) {
        <div class="codes" role="status">
          <p><strong>Your recovery codes.</strong> Each works once, in place of your second factor. Save them now: they will not be shown again.</p>
          <ul>@for (code of c; track code) { <li><code>{{ code }}</code></li> }</ul>
          <div class="kit-form-actions">
            <button type="button" (click)="copy(c)"><idp-icon name="copy" /> {{ copied() ? 'Copied' : 'Copy' }}</button>
            <button type="button" (click)="download(c)"><idp-icon name="download" /> Download</button>
            <button type="button" class="primary" (click)="codes.set(null)"><idp-icon name="check" /> I have saved them</button>
          </div>
        </div>
      }

      @if (mfa(); as m) {
        <div class="factor">
          <div class="kit-section-head">
            <h3>Authenticator app</h3>
            <div class="kit-form-actions">
              @if (m.totp) {
                @if (confirming() !== 'totp') {
                  <button type="button" class="danger" (click)="ask('totp')" [disabled]="busy()"><idp-icon name="delete" /> Remove</button>
                }
              } @else if (!setup()) {
                <button type="button" (click)="beginTotp()" [disabled]="busy()"><idp-icon name="shield" /> Set up</button>
              }
            </div>
          </div>
          @if (fault()?.part === 'totp') { <ng-container [ngTemplateOutlet]="faultBox" /> }
          @if (m.totp) {
            <p class="muted">Set up {{ m.totp.created_at | date: 'mediumDate' }}.</p>
            @if (confirming() === 'totp') { <ng-container [ngTemplateOutlet]="confirmBox" [ngTemplateOutletContext]="{ $implicit: 'totp' }" /> }
          } @else if (setup(); as s) {
            <div class="setup">
              <img [src]="s.qr" width="200" height="200" alt="QR code for your authenticator app" />
              <form class="kit-form" (submit)="confirmTotp($event, s)">
                <p>Scan the code with your authenticator app, or enter this key: <code class="secret">{{ group(s.secret) }}</code></p>
                <div>
                  <label for="totp-code">Code from the app</label>
                  <input id="totp-code" inputmode="numeric" autocomplete="one-time-code" required (input)="code = value($event)" />
                </div>
                <div class="kit-form-actions">
                  <button type="submit" class="primary" [disabled]="busy()">Confirm</button>
                  <button type="button" (click)="setup.set(null)">Cancel</button>
                </div>
              </form>
            </div>
          } @else {
            <p class="muted">Not set up.</p>
          }
        </div>

        <div class="factor">
          <div class="kit-section-head">
            <h3>Passkeys</h3>
            @if (!adding() && !passkeysOff()) {
              <div class="kit-form-actions">
                <button type="button" (click)="openAdd()" [disabled]="busy() || !supported"><idp-icon name="passkey" /> Add a passkey</button>
              </div>
            }
          </div>
          <p class="muted">Which passkeys count, and whether they sign you in on their own, depends on this server's settings.</p>
          @if (!supported) { <p class="muted">This browser cannot create passkeys.</p> }
          @if (fault()?.part === 'passkeys') { <ng-container [ngTemplateOutlet]="faultBox" /> }
          @if (adding()) {
            <form class="kit-form" (submit)="addPasskey($event)">
              <div>
                <label for="passkey-name">Name</label>
                <input id="passkey-name" maxlength="64" required [value]="name" (input)="name = value($event)" />
              </div>
              <div class="kit-form-actions">
                <button type="submit" class="primary" [disabled]="busy()">Add</button>
                <button type="button" (click)="adding.set(false)">Cancel</button>
              </div>
            </form>
          }
          @if (m.passkeys.length === 0) { <p class="muted">None.</p> }
          <ul class="rows">
            @for (p of m.passkeys; track p.id) {
              <li>
                @if (renaming() === p.id) {
                  <form class="rename" (submit)="rename($event, p)">
                    <label class="visually-hidden" [for]="'rename-' + p.id">Name</label>
                    <input [id]="'rename-' + p.id" maxlength="64" required [value]="p.name" (input)="name = value($event)" />
                    <button type="submit" class="primary" [disabled]="busy()"><idp-icon name="check" /> Save</button>
                    <button type="button" (click)="renaming.set(null)">Cancel</button>
                  </form>
                } @else {
                  <div>
                    <strong>{{ p.name }}</strong>
                    <div class="muted small">
                      added {{ p.created_at | date: 'mediumDate' }}
                      @if (p.last_used_at) { · used {{ p.last_used_at | date: 'mediumDate' }} }
                    </div>
                  </div>
                  @if (confirming() !== p.id) {
                    <div class="kit-form-actions">
                      <button type="button" (click)="openRename(p)" [disabled]="busy()"><idp-icon name="edit" /> Rename</button>
                      <button type="button" class="danger" (click)="ask(p.id)" [disabled]="busy()"><idp-icon name="delete" /> Remove</button>
                    </div>
                  }
                }
                @if (confirming() === p.id) { <ng-container [ngTemplateOutlet]="confirmBox" [ngTemplateOutletContext]="{ $implicit: p.id }" /> }
              </li>
            }
          </ul>
        </div>

        <div class="factor">
          <div class="kit-section-head">
            <h3>Recovery codes</h3>
            @if (hasFactor()) {
              <div class="kit-form-actions">
                <button type="button" (click)="newCodes()" [disabled]="busy()"><idp-icon name="key" /> Generate new codes</button>
              </div>
            }
          </div>
          @if (fault()?.part === 'codes') { <ng-container [ngTemplateOutlet]="faultBox" /> }
          <p class="muted">
            @if (hasFactor()) { {{ m.recovery_codes }} of 10 left. A new set replaces the old one. }
            @else { Issued with your first second factor. }
          </p>
        </div>
      }
    </section>

    <ng-template #faultBox>
      @if (fault(); as f) {
        <div class="kit-msg bad" role="alert">
          @if (f.reauth) {
            For your security, sign in again to change this.
            <button type="button" (click)="signInAgain()">Sign in again</button>
          } @else {
            {{ f.message }}
          }
        </div>
      }
    </ng-template>

    <ng-template #confirmBox let-what>
      <div class="confirm" role="group" aria-label="Confirm removal">
        <span>
          Remove this {{ what === 'totp' ? 'authenticator app' : 'passkey' }}?
          @if (lastFactor()) { It is your last second factor: your recovery codes go too. }
        </span>
        <div class="kit-form-actions">
          <button type="button" class="danger" (click)="remove(what)" [disabled]="busy()"><idp-icon name="delete" /> Remove</button>
          <button type="button" (click)="confirming.set(null)">Cancel</button>
        </div>
      </div>
    </ng-template>
  `,
  styles: `
    h3 { margin: 0; font-size: var(--font-size-m); }
    .factor { padding: var(--space-3) 0; border-top: 1px solid var(--color-border); }
    .factor:first-of-type { border-top: 0; }
    .factor p { margin: var(--space-2) 0 0; }
    .rows { list-style: none; margin: 0; padding: 0; }
    .rows li {
      display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--space-3);
      padding: var(--space-3) 0; border-bottom: 1px solid var(--color-border);
    }
    .rows li:last-child { border-bottom: 0; }
    .rename { display: flex; flex-wrap: wrap; gap: var(--space-2); align-items: center; }
    .small { font-size: var(--font-size-s); }
    .setup { display: flex; flex-wrap: wrap; gap: var(--space-4); align-items: flex-start; margin-top: var(--space-3); }
    .setup img { image-rendering: pixelated; background: #fff; border-radius: var(--radius-s); }
    .secret { overflow-wrap: anywhere; }
    .confirm {
      display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--space-3);
      width: 100%; margin-top: var(--space-2);
    }
    .codes {
      margin-bottom: var(--space-3); padding: var(--space-3);
      border: 1px solid var(--color-border-strong); border-radius: var(--radius-m);
    }
    .codes p { margin: 0 0 var(--space-2); }
    .codes ul {
      list-style: none; margin: 0 0 var(--space-3); padding: 0;
      display: grid; grid-template-columns: repeat(auto-fill, minmax(9rem, 1fr)); gap: var(--space-1) var(--space-3);
    }
  `,
})
export class Mfa {
  private readonly me = inject(MeApi);
  private readonly go = inject(GO_TO);
  protected readonly supported = passkeysSupported();
  protected readonly mfa = signal<MfaOverview | null>(null);
  protected readonly loadError = signal<string | null>(null);
  protected readonly busy = signal(false);
  protected readonly setup = signal<TotpSetup | null>(null);
  protected readonly adding = signal(false);
  protected readonly renaming = signal<string | null>(null);
  /** 'totp' or a passkey id whose removal awaits confirmation. */
  protected readonly confirming = signal<string | null>(null);
  /** Recovery codes just issued: shown once, then dropped. */
  protected readonly codes = signal<string[] | null>(null);
  protected readonly copied = signal(false);
  protected readonly fault = signal<{ part: Part; message: string; reauth: boolean } | null>(null);
  /** The server accepts no passkey at all (passkey-matrix design Decision 14): no Add, the list stays. */
  protected readonly passkeysOff = signal(false);
  protected readonly hasFactor = computed(() => {
    const m = this.mfa();
    return !!m && (!!m.totp || m.passkeys.length > 0);
  });
  protected readonly lastFactor = computed(() => {
    const m = this.mfa();
    return !!m && (m.totp ? 1 : 0) + m.passkeys.length === 1;
  });
  protected readonly group = groupSecret;
  protected code = '';
  protected name = '';

  constructor() {
    void this.load();
  }

  protected value(e: Event): string {
    return (e.target as HTMLInputElement).value;
  }

  protected ask(what: string): void {
    this.fault.set(null);
    this.confirming.set(what);
  }

  protected signInAgain(): void {
    this.go('/login?return=' + encodeURIComponent('/profile/security'));
  }

  protected beginTotp(): Promise<void> {
    return this.run('totp', async () => {
      this.code = '';
      this.setup.set(await this.me.beginTotp());
    });
  }

  protected confirmTotp(e: Event, s: TotpSetup): Promise<void> {
    e.preventDefault();
    return this.run('totp', async () => {
      this.shown(await this.me.confirmTotp(s.state, this.code));
      this.setup.set(null);
    });
  }

  protected openAdd(): void {
    this.fault.set(null);
    this.name = 'Passkey';
    this.adding.set(true);
  }

  protected addPasskey(e: Event): Promise<void> {
    e.preventDefault();
    return this.run('passkeys', async () => {
      const { options, state } = await this.me.passkeyOptions();
      let credential: unknown;
      try {
        credential = await createPasskey(options);
      } catch {
        throw new Error('No passkey was created. Some security keys need a PIN set first.');
      }
      const r = await this.me.addPasskey(this.name, state, credential);
      this.shown(r.recovery_codes);
      this.adding.set(false);
    });
  }

  protected openRename(p: PasskeyInfo): void {
    this.fault.set(null);
    this.name = p.name;
    this.renaming.set(p.id);
  }

  protected rename(e: Event, p: PasskeyInfo): Promise<void> {
    e.preventDefault();
    return this.run('passkeys', async () => {
      await this.me.renamePasskey(p.id, this.name);
      this.renaming.set(null);
    });
  }

  protected remove(what: string): Promise<void> {
    return this.run(what === 'totp' ? 'totp' : 'passkeys', async () => {
      await (what === 'totp' ? this.me.removeTotp() : this.me.removePasskey(what));
      this.confirming.set(null);
    });
  }

  protected newCodes(): Promise<void> {
    return this.run('codes', async () => this.shown(await this.me.newRecoveryCodes()));
  }

  protected async copy(codes: string[]): Promise<void> {
    await navigator.clipboard.writeText(recoveryCodesText(codes));
    this.copied.set(true);
  }

  protected download(codes: string[]): void {
    const url = URL.createObjectURL(new Blob([recoveryCodesText(codes)], { type: 'text/plain' }));
    const a = document.createElement('a');
    a.href = url;
    a.download = 'idp-recovery-codes.txt';
    a.click();
    URL.revokeObjectURL(url);
  }

  private shown(codes: string[]): void {
    if (codes.length > 0) {
      this.copied.set(false);
      this.codes.set(codes);
    }
  }

  /** Runs an action of part, shows its failure there, and reloads the overview afterwards. */
  private async run(part: Part, fn: () => Promise<void>): Promise<void> {
    this.busy.set(true);
    this.fault.set(null);
    try {
      await fn();
    } catch (err) {
      const a = apiError(err);
      const message =
        err instanceof Error && !('status' in err)
          ? err.message
          : a.error === 'wrong_code'
            ? 'The code is wrong. Check the time on your device and try the next code.'
            : a.error === 'invalid_state'
              ? 'This took too long. Please start again.'
              : a.error === 'passkey_failed'
                ? 'The passkey could not be verified.'
                : a.error === 'passkeys_off'
                  ? 'Passkeys are turned off on this server.'
                  : a.message;
      if (a.error === 'passkeys_off') {
        this.passkeysOff.set(true);
        this.adding.set(false);
      }
      this.fault.set({ part, message, reauth: a.error === 'reauth_required' });
    } finally {
      await this.load();
      this.busy.set(false);
    }
  }

  private async load(): Promise<void> {
    try {
      this.mfa.set(await this.me.mfa());
      this.loadError.set(null);
    } catch (err) {
      this.loadError.set(apiError(err).message);
    }
  }
}
