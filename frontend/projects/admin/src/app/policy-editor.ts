import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { type ApiError, Icon, Toggle, apiError } from '@idp/kit';
import {
  AdminApi, type BoolPolicyField, type ClientObj, type ClientPolicy, type DefaultPolicy, type DirObject, type EffectivePolicy,
  PASSKEY_FIELDS, POLICY_FIELDS, type PasskeyField, type PasskeyUse, type PolicyField, type PolicyPatch, type PolicyValues, type Ref,
} from './admin-api';
import { Chip } from './chip';
import { Confirm } from './confirm';
import { Notices } from './notices';
import { FolderField } from './folder-field';

type Section = 'strength' | 'signup';

const LABEL: Record<PolicyField, string> = {
  require_mfa: 'Require MFA', require_passkey: 'Require passkey',
  passkey_key_uv: 'Security key, PIN or biometrics', passkey_key: 'Security key, touch only',
  passkey_synced_uv: 'Synced passkey, PIN or biometrics', passkey_synced: 'Synced passkey, no verification',
  allow_signup: 'Allow sign-up', require_approval: 'Require approval', signup_folder_id: 'Sign-up folder',
};
const HELP: Partial<Record<PolicyField, string>> = {
  require_mfa: 'A password alone is not enough.', require_passkey: 'The second factor must be a passkey.',
  allow_signup: 'Shows a sign-up link on the sign-in page.', require_approval: 'New accounts wait for an administrator.',
  signup_folder_id: 'Where new accounts are created.',
};
const STRENGTH_BOOLS: readonly BoolPolicyField[] = ['require_mfa', 'require_passkey'];
const SIGNUP_BOOLS: readonly BoolPolicyField[] = ['allow_signup', 'require_approval'];
const FIELDS: Record<Section, readonly PolicyField[]> = {
  strength: [...STRENGTH_BOOLS, ...PASSKEY_FIELDS],
  signup: [...SIGNUP_BOOLS, 'signup_folder_id'],
};
const FOLDER = 'signup_folder_id';
const USES: readonly PasskeyUse[] = ['sign-in', 'second-factor', 'none'];
const USE_LABEL: Record<PasskeyUse, string> = { 'sign-in': 'Sign-in', 'second-factor': 'Second factor', none: 'Not accepted' };
const RANK: Record<PasskeyUse, number> = { none: 0, 'second-factor': 1, 'sign-in': 2 };
const CONFIRM = 'This applies to the administration at once. You may have to sign in again.';

/** A client's choice for a field: follow the default, or an own value. */
type Choice = 'default' | 'on' | 'off';

function valuesOf(p: DefaultPolicy | ClientPolicy | null): PolicyValues {
  const out = {} as Record<PolicyField, unknown>;
  for (const f of POLICY_FIELDS) out[f] = p?.[f] ?? null;
  return out as PolicyValues;
}

const onOff = (v: boolean) => (v ? 'On' : 'Off');

/**
 * <idp-policy-editor [client]="crm | null" [editable]="…">: the sign-in policy as two sections,
 * Sign-in strength and Sign-up (passkey-matrix design Decision 13), each with its own Edit / Save /
 * Cancel, one edited at a time, from one load. The default's policy for `null`, else the client's,
 * each client field following the default unless it holds an own value and the default lets it.
 * Outside editing every value is text; no control is drawn.
 */
@Component({
  selector: 'idp-policy-editor',
  imports: [Chip, Confirm, FolderField, Icon, NgTemplateOutlet, Toggle],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (loadError(); as e) {
      <section class="kit-section"><p class="kit-msg bad" role="alert">{{ e }}</p></section>
    }
    @if (loaded()) {
      @for (sec of sections; track sec) {
        <section class="kit-section" [attr.data-section]="sec">
          <div class="kit-section-head">
            <h2>{{ sec === 'strength' ? 'Sign-in strength' : 'Sign-up' }}</h2>
            @if (editable()) {
              <div class="kit-form-actions">
                @if (editing() === sec) {
                  @if (needsConfirm()) {
                    <idp-confirm label="Save" icon="check" [danger]="false" confirmLabel="Save" [busy]="busy()" [question]="confirmText" (confirmed)="send()" />
                  } @else {
                    <button type="submit" [attr.form]="uid + sec" class="primary" [disabled]="busy()"><idp-icon name="check" /> Save</button>
                  }
                  <button type="button" class="ghost" (click)="cancel()" [disabled]="busy()">Cancel</button>
                } @else if (editing() === null && !allConfigured(sec)) {
                  <button type="button" (click)="edit(sec)" [disabled]="busy()"><idp-icon name="edit" /> Edit</button>
                }
              </div>
            }
          </div>
          <p class="muted intro">
            @if (sec === 'strength') {
              @if (client(); as c) { What {{ c.client_id }} demands at sign-in. }
              @else { What applications and the administration demand at sign-in. The passkey table also applies to My profile. }
            } @else {
              Whether people can create their own account, and where it is created.
            }
          </p>
          @if (generalError() && errAt() === sec) { <p class="kit-msg bad" role="alert">{{ generalError() }}</p> }
          @if (sec === 'signup') {
            @if (signupClients().length) {
              <div class="kit-msg info signup-clients" role="status">
                <span>Users who sign up can sign in to:</span>
                @for (c of signupClients(); track c.id) { <idp-chip [obj]="c" size="inline" kindHint="client" /> }
              </div>
            }
            @if (noFolderWarning()) {
              <p class="kit-msg warn" role="alert">Sign-up is on, but there is no sign-up folder: nobody can sign up.</p>
            }
            @if (notAdmitted(); as w) { <p class="kit-msg warn" role="alert">{{ w }}</p> }
          }
          <form [id]="uid + sec" novalidate (submit)="save($event)">
            <div class="grid" [class.def]="!client()">
              @if (!client()) {
                <div class="row colhead" aria-hidden="true"><span></span><span></span>
                  <span class="ovr">Clients may override @if (configTag('overridable'); as t) { <span class="pill"><idp-icon name="lock" class="lock" />{{ t }}</span> }</span>
                </div>
              }
              @for (f of bools(sec); track f) {
                <div class="row" [attr.data-field]="f">
                  <div class="lbl"><span class="adm-label">{{ label[f] }}</span><span class="help muted">{{ help[f] }}</span></div>
                  <div class="val">
                    @if (implied(f)) {
                      <span class="text"><span class="v">On</span> <idp-icon name="lock" class="lock" /></span>
                      <span class="hint muted">Implied by Require passkey</span>
                    } @else if (configTag(f); as t) {
                      <span class="text"><span class="v">{{ boolText(f) }}</span> <span class="pill"><idp-icon name="lock" class="lock" />{{ t }}</span></span>
                    } @else if (locked(f)) {
                      <span class="text"><span class="v">{{ boolText(f) }}</span> <idp-icon name="lock" class="lock" /></span>
                    } @else if (editing() === sec) {
                      @if (client()) {
                        <fieldset class="seg">
                          <legend class="visually-hidden">{{ label[f] }}</legend>
                          @for (ch of choices; track ch) {
                            <label><input type="radio" [name]="uid + f" [checked]="choice(f) === ch" (change)="choose(f, ch)" />{{ choiceText(f, ch) }}</label>
                          }
                        </fieldset>
                      } @else {
                        <idp-toggle [checked]="form()[f] ?? false" [label]="label[f]" (changed)="setValue(f, $event)">{{ onOff(form()[f] ?? false) }}</idp-toggle>
                      }
                    } @else {
                      <span class="text"><span class="v">{{ boolText(f) }}</span></span>
                    }
                    @if (fieldError(f); as m) { <div class="kit-field-error" role="alert">{{ m }}</div> }
                  </div>
                  @if (!client()) { <div class="ovr"><ng-container [ngTemplateOutlet]="ovrCell" [ngTemplateOutletContext]="{ f, sec }" /></div> }
                  <ng-container [ngTemplateOutlet]="keptLine" [ngTemplateOutletContext]="{ f }" />
                </div>
              }
              @if (sec === 'signup') {
                <div class="row" data-field="signup_folder_id">
                  <div class="lbl"><span class="adm-label">{{ label.signup_folder_id }}</span><span class="help muted">{{ help.signup_folder_id }}</span></div>
                  <div class="val folder">
                    @if (editing() === sec && !locked(folder) && !configTag(folder)) {
                      @if (client()) {
                        <fieldset class="seg">
                          <legend class="visually-hidden">{{ label.signup_folder_id }}</legend>
                          <label><input type="radio" [name]="uid + folder" [checked]="!folderOwn()" (change)="setFolderOwn(false)" />Default ({{ folderName(defaults()?.signup_folder_id ?? null) }})</label>
                          <label><input type="radio" [name]="uid + folder" [checked]="folderOwn()" (change)="setFolderOwn(true)" />Own</label>
                        </fieldset>
                      }
                      @if (!client() || folderOwn()) {
                        <idp-folder-field label="Sign-up folder" need="create" refusal="You may not create users here"
                          [value]="form().signup_folder_id ? folderRef(form().signup_folder_id!) : null"
                          (picked)="setFolder($event)" (cleared)="clearFolder()" />
                      }
                    } @else {
                      <span class="text cur">
                        @if (folderShown(); as id) {
                          @if (folderRef(id); as r) { <idp-chip [obj]="r" size="compact" kindHint="folder" /> }
                          @else { <span class="v gone">Folder deleted</span> }
                        } @else {
                          <span class="v">None</span>
                        }
                        @if (source(folder); as s) { <span class="src muted">· {{ s }}</span> }
                        @if (configTag(folder); as t) { <span class="pill"><idp-icon name="lock" class="lock" />{{ t }}</span> }
                        @else if (locked(folder)) { <idp-icon name="lock" class="lock" /> }
                      </span>
                    }
                    @if (fieldError(folder); as m) { <div class="kit-field-error" role="alert">{{ m }}</div> }
                  </div>
                  @if (!client()) { <div class="ovr"><ng-container [ngTemplateOutlet]="ovrCell" [ngTemplateOutletContext]="{ f: folder, sec }" /></div> }
                  <ng-container [ngTemplateOutlet]="keptLine" [ngTemplateOutletContext]="{ f: folder }" />
                </div>
              }
            </div>
            @if (sec === 'strength') {
              <h3 class="pk-head">Which passkeys count</h3>
              <p class="help muted">Security key: the authenticator says its passkey cannot be copied (not verified by the idp). Synced: kept in a
                password manager or cloud account. A PIN or biometrics never makes a passkey count for less.</p>
              <div class="pk-wrap">
                <table class="pk">
                  <thead>
                    <tr>
                      <th scope="col"><span class="visually-hidden">Kind</span></th>
                      @if (client()) { <th scope="col">Default</th> }
                      @for (u of uses; track u) { <th scope="col">{{ useLabel[u] }}</th> }
                      @if (!client()) { <th scope="col" class="ovr">Clients may override</th> }
                    </tr>
                  </thead>
                  <tbody>
                    @for (f of passkeyFields; track f) {
                      <tr [attr.data-field]="f">
                        <th scope="row" class="adm-label">{{ label[f] }}
                          @if (fieldError(f); as m) { <div class="kit-field-error" role="alert">{{ m }}</div> }
                          <ng-container [ngTemplateOutlet]="keptLine" [ngTemplateOutletContext]="{ f }" />
                        </th>
                        @if (configTag(f) || locked(f)) {
                          <td [attr.colspan]="client() ? 4 : 3" class="fixed">
                            <span class="v">{{ useText(f) }}</span>
                            @if (configTag(f); as t) { <span class="pill"><idp-icon name="lock" class="lock" />{{ t }}</span> }
                            @else { <idp-icon name="lock" class="lock" /> }
                          </td>
                        } @else if (editing() === sec) {
                          @if (client()) {
                            <td><label class="cell"><input type="radio" [name]="uid + f" [checked]="form()[f] === null" [attr.aria-label]="label[f] + ': Default (' + useLabel[defaults()![f]] + ')'" (change)="setUse(f, null)" />{{ useLabel[defaults()![f]] }}</label></td>
                          }
                          @for (u of uses; track u) {
                            <td><label class="cell"><input type="radio" [name]="uid + f" [checked]="client() ? form()[f] === u : useOf(f) === u" [attr.aria-label]="label[f] + ': ' + useLabel[u]" (change)="setUse(f, u)" /></label></td>
                          }
                        } @else {
                          @if (client()) { <td class="muted">{{ useLabel[defaults()![f]] }}</td> }
                          @for (u of uses; track u) {
                            <td>@if (useOf(f) === u) { <idp-icon name="check" class="mark" [label]="useText(f)" /> }</td>
                          }
                        }
                        @if (!client()) { <td class="ovr"><ng-container [ngTemplateOutlet]="ovrCell" [ngTemplateOutletContext]="{ f, sec }" /></td> }
                      </tr>
                    }
                  </tbody>
                </table>
              </div>
            }
          </form>
        </section>
      }
    }

    <ng-template #ovrCell let-f="f" let-sec="sec">
      @if (editing() === sec && !configTag('overridable')) {
        <idp-toggle [checked]="overridable(f)" [label]="'Clients may override ' + labelOf(f)" (changed)="setOverridable(f, $event)">
          <span class="narrow">Clients may override</span>
        </idp-toggle>
      } @else {
        <span class="yn"><span class="narrow">Clients may override: </span>{{ overridable(f) ? 'Yes' : 'No' }}</span>
      }
    </ng-template>

    <!-- A locked field's kept own value (sign-in-policy design Decision 13). -->
    <ng-template #keptLine let-f="f">
      @if (kept(f); as k) {
        <div class="kept muted">
          <span>{{ client()!.client_id }}'s own value {{ k }} has no effect</span>
          @if (configTag(f); as t) {
            <span class="pill"><idp-icon name="lock" class="lock" />{{ t }}</span>
          } @else if (editable()) {
            <button type="button" class="ghost" [disabled]="busy()" [attr.aria-label]="'Clear ' + client()!.client_id + '\\'s own ' + labelOf(f)" (click)="clear(f)">Clear</button>
          }
        </div>
      }
    </ng-template>
  `,
  styles: `
    :host { display: flex; flex-direction: column; gap: var(--section-gap); }
    /* While the confirmation asks, its own Cancel is the only one. */
    idp-confirm.asking ~ button { display: none; }
    .intro { margin: calc(-1 * var(--space-2)) 0 var(--space-4); font-size: var(--font-size-s); }
    .grid { display: grid; grid-template-columns: minmax(9rem, 16rem) minmax(0, 1fr); gap: var(--space-3) var(--space-5); align-items: start; }
    .grid.def { grid-template-columns: minmax(9rem, 16rem) auto minmax(0, 1fr); }
    .row { display: contents; }
    .lbl { display: flex; flex-direction: column; min-height: var(--control-height); justify-content: center; }
    .lbl .adm-label { margin: 0; }
    .help { font-size: var(--font-size-xs); line-height: 1.4; margin: 0; }
    .colhead .ovr { font-size: var(--font-size-xs); color: var(--color-text-muted); min-height: 0; }
    .val { display: flex; flex-direction: column; gap: var(--space-1); min-height: var(--control-height); justify-content: center; }
    .val > idp-toggle { min-height: var(--control-height); }
    .ovr { display: flex; align-items: center; min-height: var(--control-height); }
    .text { display: inline-flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); font-size: var(--font-size-s); }
    .hint, .src { font-size: var(--font-size-xs); }
    .yn { font-size: var(--font-size-s); }
    idp-icon.lock { width: 1rem; height: 1rem; color: var(--color-text-muted); }
    /* A configured field's tag carries a lock (settings-provisioning design Decision 14). */
    .pill idp-icon.lock { width: 0.75rem; height: 0.75rem; margin-right: var(--space-1); vertical-align: -0.1em; }
    .colhead .pill { margin-left: var(--space-2); }
    .kept { grid-column: 2 / -1; display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); margin-top: calc(-1 * var(--space-2)); font-size: var(--font-size-xs); font-weight: 400; }
    .narrow { display: none; }
    .folder idp-folder-field { min-width: 16rem; }
    .signup-clients { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
    .pk-head { margin: var(--space-5) 0 var(--space-1); font-size: var(--font-size-m); }
    .pk-wrap { overflow-x: auto; margin-top: var(--space-3); }
    .pk { border-collapse: collapse; font-size: var(--font-size-s); }
    .pk th, .pk td { padding: var(--space-2) var(--space-3); text-align: center; vertical-align: middle; border-top: 1px solid var(--color-border); }
    .pk thead th { border-top: 0; font-size: var(--font-size-xs); font-weight: 500; color: var(--color-text-muted); white-space: nowrap; }
    .pk th[scope=row] { text-align: left; padding-left: 0; min-width: 14rem; }
    .pk td.fixed { text-align: left; }
    .pk td.fixed .v { margin-right: var(--space-2); }
    .pk .kept { margin-top: var(--space-1); }
    .pk .cell { display: inline-flex; align-items: center; gap: var(--space-2); cursor: pointer; }
    .pk idp-icon.mark { width: 1rem; height: 1rem; color: var(--color-primary); }
    @media (max-width: 40rem) {
      .grid, .grid.def { grid-template-columns: minmax(0, 1fr); row-gap: var(--space-1); }
      .colhead { display: none; }
      .narrow { display: inline; }
      .kept { grid-column: 1 / -1; margin-top: 0; }
      .pk thead .ovr, .pk td.ovr .narrow { display: none; }
    }
  `,
})
export class PolicyEditor {
  private readonly api = inject(AdminApi);
  private readonly notices = inject(Notices);
  private static seq = 0;
  /** The client whose policy is edited; null: the default policy. */
  readonly client = input<ClientObj | null>(null);
  readonly editable = input(false);
  protected readonly uid = `policy-${++PolicyEditor.seq}-`;
  protected readonly label = LABEL;
  protected readonly help = HELP;
  protected readonly sections: readonly Section[] = ['strength', 'signup'];
  protected readonly folder = FOLDER;
  protected readonly passkeyFields = PASSKEY_FIELDS;
  protected readonly uses = USES;
  protected readonly useLabel = USE_LABEL;
  protected readonly choices: readonly Choice[] = ['default', 'on', 'off'];
  protected readonly confirmText = CONFIRM;
  protected readonly onOff = onOff;

  /** Loading is keyed on this: another client's id resets the editor, late answers are dropped. */
  private readonly id = computed(() => this.client()?.id ?? null);
  protected readonly loaded = signal<DefaultPolicy | ClientPolicy | null>(null);
  protected readonly loadError = signal<string | null>(null);
  /** The section being edited; the other offers no Edit meanwhile. */
  protected readonly editing = signal<Section | null>(null);
  protected readonly busy = signal(false);
  private readonly error = signal<ApiError | null>(null);
  /** Where an error without a field shows. */
  protected readonly errAt = signal<Section>('strength');
  /** While editing: the own values (null: unset, or following the default), and the default's overridable fields. */
  private readonly draft = signal<PolicyValues | null>(null);
  private readonly ovrDraft = signal<PolicyField[] | null>(null);
  /** Folders picked while editing, so that their chips show before the answer names them. */
  private readonly picked = signal<Record<string, Ref>>({});
  /** A client's sign-up folder switched to Own while it has none: the picker shows, nothing is set yet. */
  private readonly folderOwnDraft = signal(false);

  protected readonly form = computed(() => this.draft() ?? valuesOf(this.loaded()));
  private readonly ovr = computed(() => this.ovrDraft() ?? (this.loaded() as DefaultPolicy | null)?.overridable ?? []);
  protected readonly generalError = computed(() => {
    const e = this.error();
    return e && !(POLICY_FIELDS as readonly string[]).includes(e.field ?? '') ? e.message : null;
  });
  /** What applies as loaded. */
  private readonly effective = computed<EffectivePolicy | null>(() => this.loaded()?.effective ?? null);
  /** On a client: what the default applies, the "Default" choice. */
  protected readonly defaults = computed<EffectivePolicy | null>(() => this.clientPolicy?.default ?? null);

  /**
   * Saving the default's strength with a requirement newly on or a passkey use lowered asks first
   * (passkey-matrix design Decision 13); sign-up does not (self-signup Decision 16).
   */
  protected readonly needsConfirm = computed(() => {
    if (this.client() || this.editing() !== 'strength') return false;
    const eff = this.effective()!;
    if (STRENGTH_BOOLS.some((f) => this.form()[f] === true && !eff[f])) return true;
    return PASSKEY_FIELDS.some((f) => RANK[this.useOf(f)] < RANK[eff[f]]);
  });

  /** Sign-up as it applies after the last save (the warnings follow the server's answer). */
  private readonly signupOn = computed(() => this.effective()?.allow_signup ?? false);
  private readonly effectiveFolder = computed(() => this.effective()?.signup_folder_id ?? null);
  protected readonly signupClients = computed(() => (this.signupOn() ? (this.loaded()?.signup_clients ?? []) : []));
  protected readonly noFolderWarning = computed(() => {
    const f = this.effectiveFolder();
    return this.signupOn() && (f === null || !this.loaded()?.refs?.[f]);
  });
  protected readonly notAdmitted = computed(() => {
    const cp = this.clientPolicy;
    const f = this.effectiveFolder();
    if (!cp || !this.signupOn() || cp.signup_admitted !== false || f === null) return null;
    const name = this.loaded()?.refs?.[f]?.name ?? 'The sign-up folder';
    return `${name} is not admitted under Who may sign in: users who sign up cannot sign in to ${this.client()!.client_id} until it or a folder above it is listed.`;
  });

  constructor() {
    effect(() => {
      const id = this.id();
      untracked(() => void this.load(id));
    });
  }

  private async load(id: string | null): Promise<void> {
    this.loaded.set(null);
    this.loadError.set(null);
    this.reset();
    this.busy.set(false);
    try {
      const p = await this.api.policy(id);
      if (id !== this.id()) return;
      this.loaded.set(p);
    } catch (err) {
      if (id !== this.id()) return;
      this.loadError.set(apiError(err).message);
    }
  }

  private reset(): void {
    this.editing.set(null);
    this.draft.set(null);
    this.ovrDraft.set(null);
    this.picked.set({});
    this.folderOwnDraft.set(false);
    this.error.set(null);
  }

  private get clientPolicy(): ClientPolicy | null {
    return this.client() ? (this.loaded() as ClientPolicy | null) : null;
  }

  protected labelOf(f: PolicyField): string {
    return LABEL[f];
  }

  protected bools(sec: Section): readonly BoolPolicyField[] {
    return sec === 'strength' ? STRENGTH_BOOLS : SIGNUP_BOOLS;
  }

  protected locked(f: PolicyField): boolean {
    return this.clientPolicy?.locked.includes(f) ?? false;
  }

  /** A boolean as it applies: on the default its own value (unset is off), on a client the own value or the default's. */
  private boolOf(f: BoolPolicyField): boolean {
    const own = this.form()[f];
    if (this.locked(f) || this.configTag(f) || this.editing() === null) return this.effective()![f];
    return own ?? (this.defaults()?.[f] ?? false);
  }

  /** Require MFA where Require passkey is on, as loaded or as being edited (Decision 13). */
  protected implied(f: BoolPolicyField): boolean {
    return f === 'require_mfa' && this.boolOf('require_passkey') && !this.boolOf('require_mfa');
  }

  /** Where a client's value comes from: "from default", "fixed by default", or nothing for its own. */
  protected source(f: PolicyField): string | null {
    if (!this.client() || this.configTag(f)) return null;
    if (this.locked(f)) return 'fixed by default';
    return this.form()[f] === null && !(f === FOLDER && this.folderOwn()) ? 'from default' : null;
  }

  protected boolText(f: BoolPolicyField): string {
    const s = this.source(f);
    return onOff(this.boolOf(f)) + (s ? ` · ${s}` : '');
  }

  protected choice(f: BoolPolicyField): Choice {
    const v = this.form()[f];
    return v === null ? 'default' : v ? 'on' : 'off';
  }

  protected choiceText(f: BoolPolicyField, ch: Choice): string {
    return ch === 'default' ? `Default (${onOff(this.defaults()?.[f] ?? false)})` : ch === 'on' ? 'On' : 'Off';
  }

  protected choose(f: BoolPolicyField, ch: Choice): void {
    this.clearFieldError(f);
    this.draft.set({ ...this.form(), [f]: ch === 'default' ? null : ch === 'on' });
  }

  protected setValue(f: BoolPolicyField, v: boolean): void {
    this.clearFieldError(f);
    this.draft.set({ ...this.form(), [f]: v });
  }

  /** A passkey use as it applies, as being edited where it is. */
  protected useOf(f: PasskeyField): PasskeyUse {
    if (this.locked(f) || this.configTag(f) || this.editing() !== 'strength') return this.effective()![f];
    const own = this.form()[f];
    if (own !== null) return own;
    return this.client() ? this.defaults()![f] : this.builtin(f);
  }

  /** The default's built-in use of a field (Decision 2), known from the answer while the field is unset. */
  private builtin(f: PasskeyField): PasskeyUse {
    const p = this.loaded()!;
    if (p[f] === null) return p.effective[f];
    return f.endsWith('_uv') ? 'sign-in' : 'second-factor';
  }

  protected useText(f: PasskeyField): string {
    const s = this.source(f);
    return USE_LABEL[this.useOf(f)] + (s ? `, ${s}` : '');
  }

  /** On a client `null` follows the default; on the default, choosing the built-in of an unset field keeps it unset. */
  protected setUse(f: PasskeyField, u: PasskeyUse | null): void {
    this.clearFieldError(f);
    const keep = !this.client() && u !== null && this.loaded()![f] === null && u === this.builtin(f);
    this.draft.set({ ...this.form(), [f]: keep ? null : u });
  }

  /** On a client: whether the sign-up folder is the client's own (or being picked as such). */
  protected folderOwn(): boolean {
    return !!this.client() && !this.locked(FOLDER) && (this.form().signup_folder_id !== null || this.folderOwnDraft());
  }

  protected setFolderOwn(on: boolean): void {
    this.clearFieldError(FOLDER);
    this.folderOwnDraft.set(on);
    const loaded = valuesOf(this.loaded()).signup_folder_id;
    this.draft.set({ ...this.form(), signup_folder_id: on ? (loaded ?? this.defaults()?.signup_folder_id ?? null) : null });
  }

  /** The folder the sign-up row shows outside editing: what applies; null: none. */
  protected folderShown(): string | null {
    return this.effectiveFolder();
  }

  protected folderName(id: string | null): string {
    if (id === null) return 'None';
    return this.folderRef(id)?.name ?? 'Folder deleted';
  }

  /** A folder's reference; none for a deleted folder. */
  protected folderRef(id: string): Ref | null {
    return this.picked()[id] ?? this.loaded()?.refs?.[id] ?? null;
  }

  protected setFolder(o: DirObject): void {
    this.clearFieldError(FOLDER);
    this.picked.set({ ...this.picked(), [o.id]: o as Ref });
    this.draft.set({ ...this.form(), signup_folder_id: o.id });
  }

  protected clearFolder(): void {
    this.clearFieldError(FOLDER);
    this.draft.set({ ...this.form(), signup_folder_id: null });
  }

  protected overridable(f: PolicyField): boolean {
    return this.ovr().includes(f);
  }

  protected setOverridable(f: PolicyField, on: boolean): void {
    const cur = this.ovr();
    this.ovrDraft.set(POLICY_FIELDS.filter((x) => (x === f ? on : cur.includes(x))));
  }

  /** A locked field's own value kept by the client, as text; null when none. */
  protected kept(f: PolicyField): string | null {
    const v = this.clientPolicy?.[f];
    if (!this.locked(f) || v == null) return null;
    if (typeof v === 'boolean') return onOff(v);
    if (f === FOLDER) return this.folderRef(v)?.name ?? 'a deleted folder';
    return USE_LABEL[v as PasskeyUse];
  }

  /** A configured field's tag, naming its source (settings-provisioning design Decision 14); null when not configured. */
  protected configTag(f: PolicyField | 'overridable'): string | null {
    const src = this.loaded()?.configured?.[f];
    if (!src) return null;
    return src === 'IDP_SETTINGS_FILE' ? 'Set by the settings file' : `Set by configuration (${src})`;
  }

  /** Every field of a section configured (on the default, its overridable list too): nothing to edit there. */
  protected allConfigured(sec: Section): boolean {
    const c = this.loaded()?.configured ?? {};
    return FIELDS[sec].every((f) => !!c[f]) && (!!this.client() || !!c.overridable);
  }

  protected fieldError(f: PolicyField): string | null {
    const e = this.error();
    return e?.field === f ? e.message : null;
  }

  private clearFieldError(f: PolicyField): void {
    if (this.error()?.field === f) this.error.set(null);
  }

  protected edit(sec: Section): void {
    this.error.set(null);
    this.draft.set(valuesOf(this.loaded()));
    this.ovrDraft.set([...this.ovr()]);
    this.editing.set(sec);
    this.errAt.set(sec);
  }

  protected cancel(): void {
    this.reset();
  }

  /** The edited section's fields that differ from the policy as loaded; overridable as the full list when it changed. */
  private body(sec: Section): PolicyPatch {
    const before = valuesOf(this.loaded());
    const out: Record<string, unknown> = {};
    for (const f of FIELDS[sec]) {
      if (this.locked(f) || this.configTag(f)) continue;
      if (this.form()[f] !== before[f]) out[f] = this.form()[f];
    }
    if (!this.client() && !this.configTag('overridable')) {
      const was = (this.loaded() as DefaultPolicy).overridable;
      const now = this.ovr();
      if (was.length !== now.length || was.some((x) => !now.includes(x))) out['overridable'] = [...now];
    }
    return out as PolicyPatch;
  }

  protected save(e: Event): void {
    e.preventDefault();
    if (this.needsConfirm()) return; // the Save button asks first
    void this.send();
  }

  protected async send(): Promise<void> {
    const sec = this.editing();
    if (this.busy() || !sec) return;
    this.notices.clear();
    this.error.set(null);
    const body = this.body(sec);
    if (Object.keys(body).length === 0) {
      this.cancel();
      return;
    }
    await this.write(body, sec, () => {
      this.cancel();
      const c = this.client();
      this.notices.say(c ? `Saved the sign-in policy of ${c.client_id}.` : 'Saved the default sign-in policy.');
    });
  }

  /** Clears a locked field's kept own value at once (sign-in-policy design Decision 13). */
  protected async clear(f: PolicyField): Promise<void> {
    if (this.busy()) return;
    this.notices.clear();
    this.error.set(null);
    await this.write({ [f]: null }, FIELDS.strength.includes(f) ? 'strength' : 'signup', () => {
      if (this.draft()) this.draft.set({ ...this.form(), [f]: null });
      this.notices.say(`Cleared ${this.client()!.client_id}'s own value of ${LABEL[f]}.`);
    });
  }

  private async write(body: PolicyPatch, sec: Section, done: () => void): Promise<void> {
    const id = this.id();
    this.busy.set(true);
    this.errAt.set(sec);
    try {
      const p = await this.api.patchPolicy(id, body);
      if (id !== this.id()) return;
      this.loaded.set(p);
      done();
    } catch (err) {
      if (id !== this.id()) return;
      this.error.set(apiError(err));
    } finally {
      if (id === this.id()) this.busy.set(false);
    }
  }
}
