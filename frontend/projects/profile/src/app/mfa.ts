import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, type ElementRef, computed, inject, output, signal, viewChild } from '@angular/core';
import { Digits, Icon, When, apiError, kt, showDialog } from '@idp/shared';
import { T, t } from './i18n';
import { MeApi, type MfaOverview, type TotpSetup } from './me-api';
import { createPasskey, getPasskey, passkeysSupported } from './webauthn';

/** The sign-in flow's link that changes (or sets) the password and returns to the Security section. */
export function passwordLink(): string {
  return '/login?enrol=password&return=' + encodeURIComponent('/profile/security');
}

/** What an inline form does: remove a factor ('totp' or a passkey id), add one, or issue new recovery codes. */
export type Action = { kind: 'remove'; what: string } | { kind: 'add'; what: 'totp' | 'passkey' } | { kind: 'codes' };

/** How the inline "Confirm it's you" proves: a held factor, or a mailed code for a user holding none. */
export type ProofMethod = 'totp' | 'passkey' | 'mail';

/**
 * The proof the inline form starts with: the factor the action does not concern when the user holds
 * both kinds (removing the authenticator app is confirmed with a passkey and the other way round),
 * else the one held; a mailed code without either. Passkeys only where the browser can use them.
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

/** Whether the overview's proof still lets this session add and remove, at now. */
export function provedAt(m: MfaOverview, now: number): boolean {
  return !!m.proved_until && Date.parse(m.proved_until) > now;
}

/**
 * Whether a adds the user's first second factor, which needs a mailed code even right after a
 * sign-in (profile-first-factor-mail): a password alone must not bind a factor.
 */
export function firstFactor(m: MfaOverview, a: Action): boolean {
  return a.kind === 'add' && !m.totp && m.passkeys.length === 0;
}

/** The mail code's alphabet: lower case, no 0 o 1 i l (mail-code-format design.md). */
const mailClean = (v: string): string => v.toLowerCase().replace(/[^23456789abcdefghjkmnpqrstuvwxyz]/g, '');

/**
 * Two-step sign-in in My profile: what the caller holds, one chip each. The authenticator app and
 * passkey rows add or remove, recovery codes get a new set, each in a form that opens under its row:
 * "Confirm it's you" first unless the session proved a factor within 5 minutes, then the action.
 */
@Component({
  selector: 'idp-mfa',
  imports: [NgTemplateOutlet, Digits, Icon, T, When],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section class="kit-card">
      <div class="kit-card-head"><h2>{{ 'profile.mfa.heading' | t }}</h2></div>
      <div class="kit-card-body-padded">
      @if (loadError(); as e) { <p class="kit-notice bad" role="alert">{{ e }}</p> }

      @if (mfa(); as m) {
        <div class="bands">
          <div class="band">
            <div class="band-head">
              <div><strong>{{ 'profile.mfa.password' | t }}</strong><span class="muted small">&nbsp;· {{ (m.password ? 'profile.mfa.set' : 'profile.mfa.not_set') | t }}</span></div>
              <a class="ib" [href]="pwLink" [attr.aria-label]="(m.password ? 'profile.mfa.change_password' : 'profile.mfa.choose_password') | t" [title]="(m.password ? 'profile.mfa.change_password' : 'profile.mfa.choose_password') | t"><kit-icon name="edit" /></a>
            </div>
          </div>

          @if (m.totp || offers('totp')) {
            <div class="band">
              <div class="band-head">
                <strong>{{ 'profile.mfa.totp' | t }}</strong>
                <button type="button" class="ib" [attr.aria-label]="'profile.mfa.add_totp' | t" [title]="'profile.mfa.add_totp' | t" [class.hold]="!!m.totp || rowOpen() === 'add-totp'" (click)="start({ kind: 'add', what: 'totp' })" [disabled]="busy()"><kit-icon name="plus" /></button>
              </div>
              @if (rowOpen() === 'add-totp') { <ng-container [ngTemplateOutlet]="form" /> }
              @if (done()?.row === 'add-totp') { <ng-container [ngTemplateOutlet]="doneBox" /> }
              @if (m.totp; as tp) {
                <div class="item">
                  <div>{{ 'profile.mfa.totp_short' | t }}<span class="muted small">&nbsp;· {{ 'profile.mfa.second_factor' | t }} · {{ (tp.last_used_at ? 'profile.mfa.used' : 'profile.mfa.added') | t: { date: ((tp.last_used_at ?? tp.created_at) | when) } }}</span></div>
                  <button type="button" class="ib del" [attr.aria-label]="'profile.mfa.remove_totp' | t" [title]="'profile.common.remove' | t" [class.hold]="rowOpen() === 'totp'" (click)="start({ kind: 'remove', what: 'totp' })" [disabled]="busy()"><kit-icon name="delete" /></button>
                </div>
                @if (rowOpen() === 'totp') { <ng-container [ngTemplateOutlet]="form" /> }
              } @else if (rowOpen() !== 'add-totp') {
                <p class="item muted small">{{ 'profile.mfa.not_set_up' | t }}</p>
              }
            </div>
          }

          @if (m.passkeys.length || offers('passkey')) {
            <div class="band">
              <div class="band-head">
                <strong>{{ 'profile.mfa.passkeys' | t }}</strong>
                @if (offers('passkey')) {
                  <button type="button" class="ib" [attr.aria-label]="'profile.mfa.add_passkey' | t" [title]="'profile.mfa.add_passkey' | t" [class.hold]="rowOpen() === 'add-passkey'" (click)="start({ kind: 'add', what: 'passkey' })" [disabled]="busy() || !webauthn"><kit-icon name="plus" /></button>
                }
              </div>
              @if (rowOpen() === 'add-passkey') { <ng-container [ngTemplateOutlet]="form" /> }
              @if (done()?.row === 'add-passkey') { <ng-container [ngTemplateOutlet]="doneBox" /> }
              @for (p of m.passkeys; track p.id) {
                <div class="item">
                  <div>
                    {{ p.name }}
                    <span class="muted small">· {{ (p.two_factors ? 'profile.mfa.two_factors' : 'profile.mfa.second_factor') | t }} · {{ (p.last_used_at ? 'profile.mfa.used' : 'profile.mfa.added') | t: { date: ((p.last_used_at ?? p.created_at) | when) } }}</span>
                    @if (!p.two_factors && m.passkey_first_factor) { <div class="muted small">{{ 'profile.mfa.pin_hint' | t }}</div> }
                  </div>
                  <button type="button" class="ib del" [attr.aria-label]="'profile.mfa.remove_named' | t: { name: p.name }" [title]="'profile.common.remove' | t" [class.hold]="rowOpen() === p.id" (click)="start({ kind: 'remove', what: p.id })" [disabled]="busy()"><kit-icon name="delete" /></button>
                </div>
                @if (rowOpen() === p.id) { <ng-container [ngTemplateOutlet]="form" /> }
              } @empty {
                @if (rowOpen() !== 'add-passkey') { <p class="item muted small">{{ 'profile.common.none' | t }}</p> }
              }
            </div>
          }

          @if (hasFactor()) {
            <div class="band">
              <div class="band-head">
                <div><strong>{{ 'profile.mfa.codes' | t }}</strong><span class="muted small">&nbsp;· {{ 'profile.mfa.codes_left' | t: { n: m.recovery_codes } }}</span></div>
                <button type="button" class="ib" [attr.aria-label]="'profile.mfa.new_codes' | t" [title]="'profile.mfa.new_codes' | t" [class.hold]="rowOpen() === 'codes'" (click)="start({ kind: 'codes' })" [disabled]="busy()"><kit-icon name="recycle" /></button>
              </div>
              @if (rowOpen() === 'codes') { <ng-container [ngTemplateOutlet]="form" /> }
              @if (codes(); as c) {
                <div class="codes" role="status">
                  <p><strong>{{ 'profile.mfa.codes_lead' | t }}</strong> {{ 'profile.mfa.codes_text' | t }}</p>
                  <ul>@for (code of c; track code) { <li><code>{{ code }}</code></li> }</ul>
                  <div class="code-tools">
                    <button type="button" class="ib text" (click)="copy(c)"><kit-icon name="copy" /> {{ (copied() ? 'profile.mfa.copied' : 'profile.mfa.copy') | t }}</button>
                    <button type="button" class="ib text" (click)="download(c)"><kit-icon name="download" /> {{ 'profile.mfa.download' | t }}</button>
                  </div>
                  <div class="line">
                    <label class="stored grow"><input type="checkbox" [checked]="stored()" (change)="stored.set(checked($event))" /> {{ 'profile.mfa.saved_codes' | t }}</label>
                    <button type="button" class="kit-btn primary" [disabled]="!stored()" (click)="codes.set(null)"><kit-icon name="check" /> {{ 'profile.mfa.done' | t }}</button>
                  </div>
                </div>
              }
            </div>
          }
        </div>
      }
      </div>
    </section>

    <ng-template #doneBox>
      @if (done(); as d) { <p class="kit-notice ok done" role="status"><kit-icon name="check" /> {{ d.text }}</p> }
    </ng-template>

    <!-- The inline form under a row: "Confirm it's you", then the action: a label, then the
         field and the buttons on one line, links under it. -->
    <ng-template #form>
      @if (open(); as a) {
        <form class="inline" (submit)="submit($event)" [attr.aria-label]="formLabel(a)">
          @if (step() === 'prove') {
            <div class="form-head">
              <span class="mark" aria-hidden="true"><kit-icon [name]="method() === 'totp' ? 'smartphone' : method() === 'mail' ? 'mail' : 'passkey'" /></span>
              <p class="form-title">{{ 'profile.mfa.confirm' | t }}</p>
            </div>
            @if (method() === 'mail' && a.kind === 'add') { <p class="small muted">{{ 'profile.mfa.first_by_mail' | t }}</p> }
            @switch (method()) {
              @case ('passkey') {
                <div class="line"><span class="grow">{{ 'profile.mfa.with_passkey' | t }}</span><ng-container [ngTemplateOutlet]="buttons" [ngTemplateOutletContext]="{ $implicit: a }" /></div>
              }
              @default {
                <label for="proof-code">{{ (method() === 'mail' ? 'profile.mfa.code_mail' : 'profile.mfa.code_totp') | t }}</label>
                <div class="line">
                  @if (method() === 'mail') {
                    <!-- xxxx-xxxx, a letter first, as on the sign-in page (mail-code-format design.md). -->
                    <div class="code-pair">
                      <input #ca id="proof-code" class="code" name="code" placeholder="ab2c" autocomplete="one-time-code" autocapitalize="none" spellcheck="false" maxlength="9" required [value]="codeA" (input)="mailInput(ca, cb)" (paste)="mailPaste($event, ca, cb, true)" />
                      <span class="dash" aria-hidden="true">-</span>
                      <input #cb class="code" name="code2" [attr.aria-label]="'profile.mfa.code_last' | t" placeholder="d3ef" autocomplete="off" autocapitalize="none" spellcheck="false" maxlength="4" [value]="codeB" (input)="mailInput(ca, cb)" (paste)="mailPaste($event, ca, cb, false)" (keydown)="mailBack($event, ca, cb)" />
                    </div>
                  } @else {
                    <kit-digits inputId="proof-code" [label]="'profile.mfa.code_totp' | t" [boxLabel]="digitName" [required]="true" [(value)]="code" />
                  }
                  <span class="grow"></span><ng-container [ngTemplateOutlet]="buttons" [ngTemplateOutletContext]="{ $implicit: a }" />
                </div>
              }
            }
            @if (formError(); as e) { <p class="kit-notice bad" role="alert">{{ e }}</p> }
            @if (other(); as o) {
              <p class="small links"><a href="" (click)="switchTo($event, o)">{{ (o === 'passkey' ? 'profile.mfa.use_passkey' : 'profile.mfa.use_totp') | t }}</a></p>
            } @else if (method() === 'mail') {
              <p class="small links"><a href="" (click)="sendMail($event)">{{ 'profile.mfa.send_code' | t }}</a></p>
            }
          } @else {
            @switch (a.kind) {
              @case ('remove') {
                <div class="line">
                  <span class="grow">
                    {{ (a.what === 'totp' ? 'profile.mfa.remove_this_totp' : 'profile.mfa.remove_this_passkey') | t }}
                    @if (lastFactor()) { <span class="muted">{{ 'profile.mfa.codes_go' | t }}</span> }
                    @if (required(a.what)) { <strong>{{ 'profile.mfa.next_asks' | t }}</strong> }
                  </span>
                  <ng-container [ngTemplateOutlet]="buttons" [ngTemplateOutletContext]="{ $implicit: a }" />
                </div>
              }
              @case ('codes') {
                <div class="line"><span class="grow">{{ 'profile.mfa.replace_codes' | t }}</span><ng-container [ngTemplateOutlet]="buttons" [ngTemplateOutletContext]="{ $implicit: a }" /></div>
              }
              @case ('add') {
                @if (a.what === 'totp') {
                  @if (setup(); as t) {
                    <div class="totp">
                      <div class="qr-col">
                        <img class="qr" [src]="t.qr" [alt]="'profile.mfa.qr_alt' | t" width="164" height="164" />
                        <code class="key" [title]="'profile.mfa.key_title' | t">{{ grouped(t.secret) }}</code>
                      </div>
                      <div class="totp-side">
                        <label for="enrol-code">{{ 'profile.mfa.scan' | t }}</label>
                        <kit-digits inputId="enrol-code" [label]="'profile.mfa.code_totp' | t" [boxLabel]="digitName" [required]="true" [(value)]="code" />
                        <span class="grow"></span>
                        @if (formError(); as e) { <p class="kit-notice bad" role="alert">{{ e }}</p> }
                        <div class="line end"><ng-container [ngTemplateOutlet]="buttons" [ngTemplateOutletContext]="{ $implicit: a }" /></div>
                      </div>
                    </div>
                  } @else {
                    <div class="line"><span class="grow muted">{{ formError() ? '' : ('profile.mfa.preparing' | t) }}</span><ng-container [ngTemplateOutlet]="buttons" [ngTemplateOutletContext]="{ $implicit: a }" /></div>
                  }
                } @else {
                  <label for="enrol-name">{{ 'profile.mfa.passkey_name' | t }}</label>
                  <div class="line">
                    <input id="enrol-name" class="name" name="name" maxlength="64" required [value]="name" (input)="name = value($event)" />
                    <span class="grow"></span><ng-container [ngTemplateOutlet]="buttons" [ngTemplateOutletContext]="{ $implicit: a }" />
                  </div>
                }
              }
            }
            @if (formError() && !(a.kind === 'add' && a.what === 'totp' && setup())) { <p class="kit-notice bad" role="alert">{{ formError() }}</p> }
          }
        </form>
      }
    </ng-template>

    <ng-template #buttons let-a>
      <button type="button" (click)="close()">{{ 'profile.common.cancel' | t }}</button>
      @if (step() === 'prove') {
        <button type="submit" class="kit-btn primary" [disabled]="busy() || (method() === 'passkey' && !webauthn)"><kit-icon name="check" /> {{ 'profile.mfa.verify' | t }}</button>
      } @else if (a.kind === 'remove') {
        <button type="submit" class="kit-btn danger" [disabled]="busy()"><kit-icon name="delete" /> {{ 'profile.mfa.delete' | t }}</button>
      } @else if (a.kind === 'codes') {
        <button type="submit" class="kit-btn primary" [disabled]="busy()"><kit-icon name="recycle" /> {{ 'profile.mfa.new_set' | t }}</button>
      } @else {
        <button type="submit" class="kit-btn primary" [disabled]="busy() || (a.what === 'totp' && !setup())"><kit-icon name="plus" /> {{ 'profile.mfa.enrol' | t }}</button>
      }
    </ng-template>

    <!-- The hand-over to the browser's passkey prompt: shown from the click until the browser answers. -->
    <dialog #handover class="handover" tabindex="-1" aria-labelledby="handover-title" (cancel)="abortHandover($event)">
      <kit-icon name="passkey" />
      <p class="handover-title" id="handover-title">{{ handoverTitle() }}</p>
      <p class="muted">{{ 'profile.mfa.browser_asks' | t }}</p>
      <button type="button" (click)="abortHandover()">{{ 'profile.common.cancel' | t }}</button>
    </dialog>
  `,
  styles: `
    .band { padding: var(--space-4) 0 var(--space-2); border-bottom: 1px solid var(--color-border); }
    .band-head { margin-bottom: var(--space-1); }
    .band:last-child { border-bottom: 0; }
    .band-head, .item { display: flex; align-items: center; justify-content: space-between; gap: var(--space-3); }
    .item { padding: var(--space-1) 0; margin: 0; }
    /* Icon-only actions: no border, a tint on hover; the trash can turns red only on hover. */
    .ib {
      flex: none; display: inline-flex; align-items: center; justify-content: center;
      width: 2.25rem; height: 2.25rem; padding: 0; border: 0; border-radius: var(--radius-m);
      background: transparent; color: var(--color-link); cursor: pointer;
    }
    .ib:hover:not(:disabled) { background: var(--color-surface-hover); }
    .ib:disabled { opacity: 0.5; cursor: default; }
    .ib.del { color: var(--color-text-muted); }
    .ib.del:hover:not(:disabled) { color: var(--tone-bad); background: var(--tone-bad-bg); }
    .small { font-size: var(--font-size-s); }
    .tag {
      margin-inline-start: var(--space-2); padding: 0 var(--space-2); font-size: var(--font-size-xs); white-space: nowrap;
      color: var(--color-primary-text); background: var(--color-primary-subtle); border-radius: var(--radius-s);
    }
    /* A row's own buttons keep their place while its form is open, so that the row does not move. */
    .hold { visibility: hidden; }
    .done { width: 100%; margin: var(--space-2) 0 0; }
    .tag.is-inactive { color: var(--color-text-muted); background: var(--color-surface-hover); }
    .inline { padding: var(--space-2) 0 var(--space-3); }
    .inline p { margin: 0 0 var(--space-2); }
    .inline label { margin-bottom: var(--space-1); }
    .form-title { font-weight: 600; }
    /* The proof's icon in a tinted disc beside the title, as the sign-in pages show it beside their heading. */
    .form-head { display: flex; align-items: center; gap: var(--space-3); margin-bottom: var(--space-2); }
    .form-head .form-title { margin: 0; font-size: var(--font-size-l); }
    .mark {
      flex: none; display: flex; align-items: center; justify-content: center; width: 2.5rem; height: 2.5rem;
      border-radius: 50%; color: var(--color-primary-text); background: var(--color-primary-subtle); font-size: 1.125rem;
    }
    .line { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
    .line .grow, .totp-side .grow { flex: 1; }
    .line.end { justify-content: flex-end; }
    .inline input.name { max-width: 18rem; }
    .links { margin: var(--space-2) 0 0 !important; }
    .inline .kit-notice { margin: var(--space-2) 0 0; }
    dialog.handover {
      width: min(20rem, calc(100vw - 2rem)); padding: var(--space-5); text-align: center; color: var(--color-text);
      background: var(--color-surface); border: 1px solid var(--color-border); border-radius: var(--radius-l);
      box-shadow: var(--shadow-pop);
    }
    dialog.handover::backdrop { background: var(--color-scrim); }
    dialog.handover kit-icon { color: var(--color-link); font-size: 2.5rem; }
    .handover-title { margin: var(--space-3) 0 var(--space-1); font-weight: 600; font-size: var(--font-size-l); }
    dialog.handover button { width: 100%; justify-content: center; margin-top: var(--space-3); }
    .totp { display: flex; flex-wrap: wrap; align-items: stretch; gap: var(--space-4); }
    .totp-side { flex: 1; min-width: 14rem; display: flex; flex-direction: column; }
    .qr-col { display: flex; flex-direction: column; gap: var(--space-1); width: 164px; }
    .qr { width: 164px; height: 164px; max-width: none; image-rendering: pixelated; background: #fff; border-radius: var(--radius-s); }
    .key { font-size: var(--font-size-xs); color: var(--color-text-muted); overflow-wrap: anywhere; }
    /* A code field: large, monospaced, centred (as on the sign-in pages). The authenticator code is six boxes of one
       digit (kit-digits), the mail code two fields of four joined by a dash (totp-boxes design.md). */
    kit-digits { width: 17.5rem; max-width: 100%; }
    .inline input.code {
      max-width: 12rem; height: 3.25rem; padding-inline-start: calc(var(--space-3) + 0.4em);
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 1.5rem; letter-spacing: 0.4em; text-align: center;
    }
    .inline input.code::placeholder { color: var(--color-text-muted); opacity: 1; }
    .code-pair { display: flex; align-items: center; gap: var(--space-2); }
    .code-pair input.code { width: 8.5rem; text-transform: lowercase; }
    .code-pair .dash { font-size: 1.5rem; color: var(--color-text-muted); }
    .codes { padding: var(--space-2) 0; }
    .codes p { margin: 0 0 var(--space-2); }
    .code-tools { display: flex; gap: var(--space-1); margin-block: 0 var(--space-2); margin-inline: calc(-1 * var(--space-2)) 0; }
    .ib.text { width: auto; padding: 0 var(--space-2); gap: var(--space-1); }
    .stored { display: flex; align-items: center; gap: var(--space-2); margin: 0; font-weight: normal; }
    .stored { display: flex; align-items: center; gap: var(--space-2); margin: var(--space-3) 0 0; }
    .codes ul {
      list-style: none; margin: 0 0 var(--space-3); padding: 0;
      display: grid; grid-template-columns: repeat(auto-fill, minmax(9rem, 1fr)); gap: var(--space-1) var(--space-3);
    }
  `,
})
export class Mfa {
  /** The accessible name of one code box: its number (from 1) and the box count. */
  protected readonly digitName = (i: number, total: number) => kt('digits.digit', { i, total });
  private readonly me = inject(MeApi);
  /** A factor added or removed, or a new set of recovery codes: each ends the other sessions. */
  readonly changed = output<void>();
  protected readonly mfa = signal<MfaOverview | null>(null);
  protected readonly loadError = signal<string | null>(null);
  protected readonly busy = signal(false);
  /** The action whose form is open under its row, and its step. */
  protected readonly open = signal<Action | null>(null);
  protected readonly step = signal<'prove' | 'act'>('prove');
  protected readonly method = signal<ProofMethod>('totp');
  protected readonly setup = signal<TotpSetup | null>(null);
  protected readonly formError = signal<string | null>(null);
  private readonly handoverEl = viewChild<ElementRef<HTMLDialogElement>>('handover');
  protected readonly handoverTitle = signal(t('profile.mfa.use_your_passkey'));
  private handoverAbort: AbortController | null = null;
  /** The last mailed code's mail proof: what a first second factor's set-up needs (5 minutes). */
  private mailProof: string | null = null;
  /** A brief success line under the row of a factor just added. */
  protected readonly done = signal<{ row: string; text: string } | null>(null);
  private doneTimer?: ReturnType<typeof setTimeout>;
  protected readonly rowOpen = computed(() => {
    const a = this.open();
    return a ? rowOf(a) : null;
  });
  /** Recovery codes just issued: shown once, then dropped. */
  protected readonly codes = signal<string[] | null>(null);
  protected readonly copied = signal(false);
  /** "Yes, I stored these safely" is ticked for the codes shown. */
  protected readonly stored = signal(false);
  protected readonly hasFactor = computed(() => {
    const m = this.mfa();
    return !!m && (!!m.totp || m.passkeys.length > 0);
  });
  protected readonly lastFactor = computed(() => {
    const m = this.mfa();
    return !!m && (m.totp ? 1 : 0) + m.passkeys.length === 1;
  });
  protected readonly pwLink = passwordLink();
  protected readonly webauthn = passkeysSupported();
  protected name = '';
  protected code = '';
  /** The mail code's two halves. */
  protected codeA = '';
  protected codeB = '';

  constructor() {
    void this.load();
  }

  /** The mail code's two boxes, as code.js on the sign-in page: only the code's alphabet, no leading
   * digit (an authenticator code typed by mistake), on to the second box after four, a whole code
   * spread over both. */
  protected mailInput(a: HTMLInputElement, b: HTMLInputElement): void {
    const first = mailClean(a.value).replace(/^[0-9]+/, '');
    if (first.length > 4) {
      this.mailSpread(first + b.value, a, b);
      return;
    }
    this.codeA = a.value = first;
    this.codeB = b.value = mailClean(b.value);
    if (first.length === 4 && a.selectionStart === 4 && document.activeElement === a) b.focus();
  }

  protected mailPaste(e: ClipboardEvent, a: HTMLInputElement, b: HTMLInputElement, intoFirst: boolean): void {
    const text = e.clipboardData?.getData('text') ?? '';
    if (intoFirst || mailClean(text).length > 4) {
      e.preventDefault();
      this.mailSpread(intoFirst ? text : a.value + text, a, b);
    }
  }

  protected mailBack(e: KeyboardEvent, a: HTMLInputElement, b: HTMLInputElement): void {
    if (e.key === 'Backspace' && b.selectionStart === 0 && b.selectionEnd === 0) {
      e.preventDefault();
      this.codeA = a.value = a.value.slice(0, -1);
      a.focus();
    }
  }

  private mailSpread(text: string, a: HTMLInputElement, b: HTMLInputElement): void {
    const c = mailClean(text).replace(/^[0-9]+/, '').slice(0, 8);
    this.codeA = a.value = c.slice(0, 4);
    this.codeB = b.value = c.slice(4);
    (c.length >= 4 ? b : a).focus();
  }

  private clearCode(): void {
    this.code = this.codeA = this.codeB = '';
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

  /** Whether the server's setting offers adding a factor of method. */
  protected offers(method: 'totp' | 'passkey'): boolean {
    return !!this.mfa()?.second_factor_methods.includes(method);
  }

  protected formLabel(a: Action): string {
    return this.step() === 'prove' ? t('profile.mfa.confirm') : this.title(a);
  }

  protected title(a: Action): string {
    if (a.kind === 'codes') return t('profile.mfa.new_codes_title');
    if (a.kind === 'remove') return t(a.what === 'totp' ? 'profile.mfa.remove_totp' : 'profile.mfa.remove_passkey');
    return t(a.what === 'totp' ? 'profile.mfa.add_totp' : 'profile.mfa.add_passkey');
  }

  /** An authenticator key in groups of four, as it is easier to type. */
  protected grouped(secret: string): string {
    return secret.replace(/(.{4})(?=.)/g, '$1 ');
  }

  /** The other held factor the proof can switch to, if any. */
  protected other(): ProofMethod | null {
    const m = this.mfa();
    if (!m) return null;
    if (this.method() === 'totp' && this.webauthn && m.passkeys.length) return 'passkey';
    if (this.method() === 'passkey' && m.totp) return 'totp';
    return null;
  }

  /** Opens the form of a under its row: the proof first unless the session proved a factor lately. */
  protected start(a: Action): void {
    const m = this.mfa();
    if (!m) return;
    this.formError.set(null);
    this.clearCode();
    this.setup.set(null);
    this.open.set(a);
    if (this.proved() && (!firstFactor(m, a) || this.mailProof)) {
      void this.act();
      return;
    }
    this.step.set('prove');
    this.method.set(defaultProof(m, a, this.webauthn));
    if (this.method() === 'mail') void this.mail();
    if (this.method() === 'passkey' && !this.webauthn) {
      this.formError.set(t('profile.mfa.no_webauthn'));
    }
  }

  protected close(): void {
    this.open.set(null);
    this.setup.set(null);
    this.formError.set(null);
    this.clearCode();
  }

  protected switchTo(e: Event, m: ProofMethod): void {
    e.preventDefault();
    this.formError.set(null);
    this.clearCode();
    this.method.set(m);
  }

  protected sendMail(e: Event): void {
    e.preventDefault();
    void this.mail();
  }

  private async mail(): Promise<void> {
    try {
      await this.me.proofMail();
    } catch (err) {
      this.formError.set(apiError(err).message);
    }
  }

  /** Confirm (proof), then Delete, New set or Enrol: what the form's primary button does. */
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
        this.formError.set(t('profile.mfa.no_passkey_used'));
        return;
      }
      const x = apiError(err);
      if (x.error === 'proof_required') {
        this.reprove(a);
      } else if (x.error === 'expired' && a.kind === 'add' && a.what === 'totp') {
        // The set-up outlived its 5 minutes: a new key, to scan again.
        this.clearCode();
        await this.act();
        if (!this.formError()) this.formError.set(t('profile.mfa.qr_expired'));
        return;
      }
      this.formError.set(x.status ? x.message : t('profile.common.no_answer'));
    } finally {
      this.busy.set(false);
    }
  }

  /**
   * Runs fn, the browser's passkey prompt, behind the hand-over panel: shown from the click until
   * the browser answers; its Cancel (or Escape) aborts the prompt.
   */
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
      const c = await this.me.proofPasskey();
      const credential = await this.withHandover(t('profile.mfa.use_your_passkey'), (signal) => getPasskey(c.options, signal));
      await this.me.prove({ method: 'passkey', state: c.state, credential });
    } else {
      const p = await this.me.prove({ method: m, code: m === 'mail' ? `${this.codeA}-${this.codeB}` : this.code.trim() });
      this.mailProof = p.mail_proof ?? null;
    }
    this.clearCode();
  }

  /** The proof ran out meanwhile: confirm again. */
  private reprove(a: Action): void {
    this.mailProof = null;
    this.step.set('prove');
    this.setup.set(null);
    this.method.set(defaultProof(this.mfa()!, a, this.webauthn));
    if (this.method() === 'mail') void this.mail();
  }

  /** The action's step, after the proof: an authenticator app's set-up is fetched for it. */
  private async act(): Promise<void> {
    const a = this.open();
    if (!a) return;
    this.step.set('act');
    if (a.kind === 'add' && a.what === 'passkey') this.name = this.name || t('profile.mfa.passkey_default');
    if (a.kind === 'add' && a.what === 'totp') {
      try {
        this.setup.set(await this.me.totpSetup(this.mailProof ?? undefined));
      } catch (err) {
        const x = apiError(err);
        if (x.error === 'proof_required') this.reprove(a);
        this.formError.set(x.status ? x.message : t('profile.common.no_answer'));
      }
    }
  }

  private async perform(a: Action): Promise<void> {
    let codes: string[] = [];
    if (a.kind === 'remove') {
      await (a.what === 'totp' ? this.me.removeTotp() : this.me.removePasskey(a.what));
    } else if (a.kind === 'codes') {
      codes = await this.me.newRecoveryCodes();
    } else if (a.what === 'totp') {
      codes = await this.me.addTotp(this.setup()!.state, this.code.trim());
    } else {
      const c = await this.me.passkeySetup(this.mailProof ?? undefined);
      const credential = await this.withHandover(t('profile.mfa.create_passkey'), (signal) => createPasskey(c.options, signal));
      codes = (await this.me.addPasskey(this.name.trim(), c.state, credential)).recovery_codes;
    }
    this.close();
    if (a.kind === 'add') this.flash(rowOf(a), t(a.what === 'totp' ? 'profile.mfa.totp_added' : 'profile.mfa.passkey_added'));
    if (codes.length) {
      this.copied.set(false);
      this.stored.set(false);
      this.codes.set(codes);
    }
    this.changed.emit();
    await this.load();
  }

  /** Shows text under row for a few seconds. */
  private flash(row: string, text: string): void {
    clearTimeout(this.doneTimer);
    this.done.set({ row, text });
    this.doneTimer = setTimeout(() => this.done.set(null), 4000);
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

  private async load(): Promise<void> {
    try {
      this.mfa.set(await this.me.mfa());
      this.loadError.set(null);
    } catch (err) {
      this.loadError.set(apiError(err).message);
    }
  }
}
