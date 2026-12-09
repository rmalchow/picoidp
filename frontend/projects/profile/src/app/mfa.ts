import { DatePipe, NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, output, signal } from '@angular/core';
import { Icon, apiError } from '@idp/kit';
import { MeApi, type MfaOverview, type PasskeyInfo } from './me-api';

/** Where an action was taken, so that its message shows next to it. */
type Part = 'totp' | 'passkeys' | 'codes';

/**
 * What an enrolment link of My profile asks the sign-in flow for: a new password, or proof (nothing
 * added, a held factor proved again). Second factors are added only where a sign-in asks for one.
 */
export type EnrolWish = 'password' | 'proof';

/** The sign-in flow's link that sets a password (or proves a held factor) and returns to the Security section. */
export function enrolLink(what: EnrolWish): string {
  return '/login?enrol=' + what + '&return=' + encodeURIComponent('/profile/security');
}

/** The text of the downloaded recovery codes file: one code per line. */
export function recoveryCodesText(codes: string[]): string {
  return codes.join('\n') + '\n';
}

/**
 * Whether removing what ('totp' or a passkey id) leaves the user without a factor of a method the
 * server's setting counts, so that the next sign-in asks to add one: only while a second factor is
 * required, the removed factor's method is among the server's, and nothing else held is.
 */
export function requiredBySetting(m: MfaOverview, what: string): boolean {
  if (!m.second_factor_required) return false;
  const on = (method: string) => m.second_factor_methods.includes(method);
  if (!on(what === 'totp' ? 'totp' : 'passkey')) return false;
  const totp = what !== 'totp' && !!m.totp;
  const passkeys = m.passkeys.some((p) => p.id !== what);
  return !(totp && on('totp')) && !(passkeys && on('passkey'));
}

/** Whether the overview's proof still lets this session remove, at now. */
export function provedAt(m: MfaOverview, now: number): boolean {
  return !!m.proved_until && Date.parse(m.proved_until) > now;
}

/**
 * Two-step sign-in in My profile: what the caller holds, one chip each, with removal and new
 * recovery codes after a recent proof. Second factors are added only in the sign-in flow.
 */
@Component({
  selector: 'idp-mfa',
  imports: [DatePipe, NgTemplateOutlet, Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section class="kit-section">
      <div class="kit-section-head"><h2>How you sign in</h2></div>
      @if (loadError(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }

      @if (codes(); as c) {
        <div class="codes" role="status">
          <p><strong>Your recovery codes.</strong> Each works once, in place of your phone or key if you lose it. Save them now: they will not be shown again.</p>
          <ul>@for (code of c; track code) { <li><code>{{ code }}</code></li> }</ul>
          <div class="kit-form-actions">
            <button type="button" (click)="copy(c)"><idp-icon name="copy" /> {{ copied() ? 'Copied' : 'Copy' }}</button>
            <button type="button" (click)="download(c)"><idp-icon name="download" /> Download</button>
          </div>
          <label class="stored"><input type="checkbox" [checked]="stored()" (change)="stored.set(checked($event))" /> Yes, I stored these safely</label>
          <div class="kit-form-actions">
            <button type="button" class="primary" [disabled]="!stored()" (click)="codes.set(null)"><idp-icon name="check" /> I have saved them</button>
          </div>
        </div>
      }

      @if (mfa(); as m) {
        <ul class="rows">
          <li>
            <div>
              <strong>Password</strong>
              <span class="tag">{{ m.password ? 'set' : 'not set' }}</span>
            </div>
            <div class="kit-form-actions">
              <a class="button" [href]="link('password')"><idp-icon name="key" /> {{ m.password ? 'Change password' : 'Choose a password' }}</a>
            </div>
          </li>

          @if (m.totp; as t) {
            <li>
              <div>
                <strong>Authenticator app</strong>
                <span class="tag">second factor</span>
                <div class="muted small">set up {{ t.created_at | date: 'mediumDate' }}</div>
              </div>
              @if (confirming() !== 'totp') {
                <div class="kit-form-actions">
                  <button type="button" class="danger" (click)="ask('totp')" [disabled]="busy()"><idp-icon name="delete" /> Remove</button>
                </div>
              }
              @if (fault()?.part === 'totp') { <ng-container [ngTemplateOutlet]="faultBox" /> }
              @if (confirming() === 'totp') { <ng-container [ngTemplateOutlet]="confirmBox" [ngTemplateOutletContext]="{ $implicit: 'totp' }" /> }
            </li>
          }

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
                  <span class="tag">{{ p.two_factors ? 'two factors' : 'second factor' }}</span>
                  <div class="muted small">
                    passkey, added {{ p.created_at | date: 'mediumDate' }}
                    @if (p.last_used_at) { · used {{ p.last_used_at | date: 'mediumDate' }} }
                  </div>
                  @if (!p.two_factors && m.passkey_first_factor) { <div class="muted small">To sign in with this key alone, give it a PIN.</div> }
                </div>
                @if (confirming() !== p.id) {
                  <div class="kit-form-actions">
                    <button type="button" (click)="openRename(p)" [disabled]="busy()"><idp-icon name="edit" /> Rename</button>
                    <button type="button" class="danger" (click)="ask(p.id)" [disabled]="busy()"><idp-icon name="delete" /> Remove</button>
                  </div>
                }
              }
              @if (fault()?.part === 'passkeys' && faultFor() === p.id) { <ng-container [ngTemplateOutlet]="faultBox" /> }
              @if (confirming() === p.id) { <ng-container [ngTemplateOutlet]="confirmBox" [ngTemplateOutletContext]="{ $implicit: p.id }" /> }
            </li>
          }

          @if (hasFactor()) {
            <li>
              <div>
                <strong>Recovery codes</strong>
                <span class="tag">{{ m.recovery_codes }} left</span>
                <div class="muted small">Each works once if you lose your phone or key. A new set replaces the old one.</div>
              </div>
              <div class="kit-form-actions">
                <button type="button" (click)="newCodes()" [disabled]="busy()"><idp-icon name="key" /> New set</button>
              </div>
              @if (fault()?.part === 'codes') { <ng-container [ngTemplateOutlet]="faultBox" /> }
            </li>
          }
        </ul>
        <p class="muted small foot">We'll ask you to sign in again first, then bring you back here.</p>
      }
    </section>

    <ng-template #faultBox>
      @if (fault(); as f) {
        <div class="kit-msg bad" role="alert">
          @if (f.proof) {
            Confirm it's you first: your passkey or authenticator code.
            <a [href]="link('proof')">Confirm it's you</a>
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
          @if (required(what)) { <strong>Your next sign-in to an application asks you to add one.</strong> }
          @if (!proved()) { <br />Confirm it's you first: your passkey or authenticator code. }
        </span>
        <div class="kit-form-actions">
          @if (proved()) {
            <button type="button" class="danger" (click)="remove(what)" [disabled]="busy()"><idp-icon name="delete" /> Remove</button>
          } @else {
            <a class="button danger" [href]="link('proof')">Confirm it's you</a>
          }
          <button type="button" (click)="confirming.set(null)">Cancel</button>
        </div>
      </div>
    </ng-template>
  `,
  styles: `
    .rows { list-style: none; margin: 0; padding: 0; }
    .rows li {
      display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--space-3);
      padding: var(--space-3) 0; border-bottom: 1px solid var(--color-border);
    }
    .rows li:last-child { border-bottom: 0; }
    .rename { display: flex; flex-wrap: wrap; gap: var(--space-2); align-items: center; }
    .small { font-size: var(--font-size-s); }
    .tag {
      margin-left: var(--space-2); padding: 0 var(--space-2); font-size: var(--font-size-xs);
      color: var(--color-primary-text); background: var(--color-primary-subtle); border-radius: var(--radius-s);
    }
    .foot { margin-top: var(--space-3); }
    .confirm {
      display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--space-3);
      width: 100%; margin-top: var(--space-2);
    }
    .codes {
      margin-bottom: var(--space-3); padding: var(--space-3);
      border: 1px solid var(--color-border-strong); border-radius: var(--radius-m);
    }
    .codes p { margin: 0 0 var(--space-2); }
    .stored { display: flex; align-items: center; gap: var(--space-2); margin: var(--space-3) 0 0; }
    .codes ul {
      list-style: none; margin: 0 0 var(--space-3); padding: 0;
      display: grid; grid-template-columns: repeat(auto-fill, minmax(9rem, 1fr)); gap: var(--space-1) var(--space-3);
    }
  `,
})
export class Mfa {
  private readonly me = inject(MeApi);
  /** A removal or a new set of recovery codes, which ends the other sessions. */
  readonly changed = output<void>();
  protected readonly mfa = signal<MfaOverview | null>(null);
  protected readonly loadError = signal<string | null>(null);
  protected readonly busy = signal(false);
  protected readonly renaming = signal<string | null>(null);
  /** 'totp' or a passkey id whose removal awaits confirmation. */
  protected readonly confirming = signal<string | null>(null);
  /** Recovery codes just issued: shown once, then dropped. */
  protected readonly codes = signal<string[] | null>(null);
  protected readonly copied = signal(false);
  /** "Yes, I stored these safely" is ticked for the codes shown. */
  protected readonly stored = signal(false);
  protected readonly fault = signal<{ part: Part; message: string; proof: boolean } | null>(null);
  /** The passkey a passkeys fault belongs to. */
  protected readonly faultFor = signal<string | null>(null);
  protected readonly hasFactor = computed(() => {
    const m = this.mfa();
    return !!m && (!!m.totp || m.passkeys.length > 0);
  });
  protected readonly lastFactor = computed(() => {
    const m = this.mfa();
    return !!m && (m.totp ? 1 : 0) + m.passkeys.length === 1;
  });
  protected readonly link = enrolLink;
  protected name = '';

  constructor() {
    void this.load();
  }

  protected value(e: Event): string {
    return (e.target as HTMLInputElement).value;
  }

  protected checked(e: Event): boolean {
    return (e.target as HTMLInputElement).checked;
  }

  protected proved(): boolean {
    const m = this.mfa();
    return !!m && provedAt(m, Date.now());
  }

  protected required(what: string): boolean {
    const m = this.mfa();
    return !!m && requiredBySetting(m, what);
  }

  protected ask(what: string): void {
    this.fault.set(null);
    this.confirming.set(what);
  }

  protected openRename(p: PasskeyInfo): void {
    this.fault.set(null);
    this.name = p.name;
    this.renaming.set(p.id);
  }

  protected rename(e: Event, p: PasskeyInfo): Promise<void> {
    e.preventDefault();
    return this.run('passkeys', p.id, async () => {
      await this.me.renamePasskey(p.id, this.name);
      this.renaming.set(null);
    });
  }

  protected remove(what: string): Promise<void> {
    return this.run(what === 'totp' ? 'totp' : 'passkeys', what, async () => {
      await (what === 'totp' ? this.me.removeTotp() : this.me.removePasskey(what));
      this.confirming.set(null);
      this.changed.emit();
    });
  }

  protected newCodes(): Promise<void> {
    return this.run('codes', null, async () => {
      const codes = await this.me.newRecoveryCodes();
      this.copied.set(false);
      this.stored.set(false);
      this.codes.set(codes);
      this.changed.emit();
    });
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

  /** Runs an action of part (for the passkey id when given), shows its failure there, and reloads the overview afterwards. */
  private async run(part: Part, id: string | null, fn: () => Promise<void>): Promise<void> {
    this.busy.set(true);
    this.fault.set(null);
    this.faultFor.set(id);
    try {
      await fn();
    } catch (err) {
      const a = apiError(err);
      this.confirming.set(null);
      this.fault.set({ part, message: a.message, proof: a.error === 'proof_required' });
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
