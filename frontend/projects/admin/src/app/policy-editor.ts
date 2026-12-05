import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { type ApiError, Icon, Toggle, apiError } from '@idp/kit';
import {
  AdminApi, type BoolPolicyField, type ClientObj, type ClientPolicy, type DefaultPolicy, type DirObject, type EffectivePolicy,
  PASSKEY_FIELDS, POLICY_FIELDS, type PasskeyField, type PasskeyUse, type PolicyField, type PolicyPatch, type PolicyValues, type Ref,
} from './admin-api';
import { Chip } from './chip';
import { Confirm } from './confirm';
import { FolderField } from './folder-field';
import { Notices } from './notices';
import { LEVEL_STEPS, PolicySwitch, StepBar, USE_STEPS } from './policy-controls';

type Section = 'strength' | 'signup';
/** Require MFA and Require passkey as one row (owner feedback, Decision 13): what a sign-in must include. */
type Level = 'password' | 'mfa' | 'passkey';
const LEVEL_FIELDS = ['require_mfa', 'require_passkey'] as const;

const LABEL: Record<PolicyField, string> = {
  require_mfa: 'Require MFA', require_passkey: 'Require passkey',
  passkey_key_uv: 'Security key, PIN or biometrics', passkey_key: 'Security key, touch only',
  passkey_synced_uv: 'Synced passkey, PIN or biometrics', passkey_synced: 'Synced passkey, no verification',
  allow_signup: 'Allow sign-up', require_approval: 'Require approval', signup_folder_id: 'Sign-up folder',
};
const LEVEL_LABEL = 'Required sign-in';
const SIGNUP_BOOLS: readonly BoolPolicyField[] = ['allow_signup', 'require_approval'];
const FIELDS: Record<Section, readonly PolicyField[]> = {
  strength: [...LEVEL_FIELDS, ...PASSKEY_FIELDS],
  signup: [...SIGNUP_BOOLS, 'signup_folder_id'],
};
const FOLDER = 'signup_folder_id';
const USE_RANK: Record<PasskeyUse, number> = { none: 0, 'second-factor': 1, 'sign-in': 2 };
const LEVEL_RANK: Record<Level, number> = { password: 0, mfa: 1, passkey: 2 };
const STEP_TEXT: Record<string, string> = Object.fromEntries([...USE_STEPS, ...LEVEL_STEPS].map((s) => [s.value, s.label]));
const CONFIRM = 'This applies to the administration at once. You may have to sign in again.';

function valuesOf(p: DefaultPolicy | ClientPolicy | null): PolicyValues {
  const out = {} as Record<PolicyField, unknown>;
  for (const f of POLICY_FIELDS) out[f] = p?.[f] ?? null;
  return out as PolicyValues;
}

const levelOf = (mfa: boolean, passkey: boolean): Level => (passkey ? 'passkey' : mfa ? 'mfa' : 'password');

/**
 * <idp-policy-editor [client]="crm | null" [editable]="…">: the sign-in policy as two sections,
 * Sign-in strength and Sign-up (passkey-matrix design Decision 13), each with its own Edit / Save /
 * Cancel, one edited at a time, from one load. The default's policy for `null`, else the client's.
 * The same controls show in reading (disabled) and editing (enabled), in the same places, so that
 * switching modes moves nothing (owner feedback of 2026-12-05): toggles for booleans, a filled bar
 * for Required sign-in and each passkey kind. A client page has a Default column (always disabled)
 * and a This client column whose controls also "follow the default" (an empty outline), or show a
 * lock where the default does not let clients override the row. Each section is laid out as bands,
 * explanation left, rows right, all rows on one column template (sign-in-panel-polish).
 */
@Component({
  selector: 'idp-policy-editor',
  imports: [Chip, Confirm, FolderField, Icon, NgTemplateOutlet, PolicySwitch, StepBar, Toggle],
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
              <!-- One box of fixed size for Edit and for Save / Cancel: switching modes moves nothing. -->
              <div class="kit-form-actions actions">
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
          <form [id]="uid + sec" novalidate (submit)="save($event)">
            @if (sec === 'strength') {
              <!-- Band: Required sign-in, titled by the section's heading (sign-in-panel-polish Decision 1). -->
              <div class="band">
                <div class="expl muted">
                  <p>@if (client(); as c) { What {{ c.client_id }} demands at sign-in. } @else { What applications and the administration demand at sign-in. }
                    Password: any sign-in is enough. TOTP: a second factor, the code of an authenticator app after the password; a passkey
                    used as second factor or a recovery code counts as well, and so does a passkey with PIN or biometrics that signs in alone.
                    Passkey: a passkey, after the password or, with PIN or biometrics, alone.</p>
                </div>
                <div class="ctl">
                  <ng-container [ngTemplateOutlet]="msgs" [ngTemplateOutletContext]="{ sec }" />
                  <ng-container [ngTemplateOutlet]="head" [ngTemplateOutletContext]="{ pill: true, steps: levelSteps }" />
                  <!-- Required sign-in: require_mfa and require_passkey as one bar. -->
                  <div class="row" data-field="level">
                    <div class="lbl">
                      <span class="adm-label">{{ levelLabel }}</span>
                      @for (t of levelTags(); track t) { <span><span class="pill"><idp-icon name="lock" class="lock" />{{ t }}</span></span> }
                    </div>
                    @if (client()) {
                      <div class="cell"><idp-step-bar [steps]="levelSteps" [value]="defaultsLevel()" [label]="levelLabel + ', default'" [disabled]="true" /></div>
                      <div class="cell val">
                        <idp-step-bar class="own" [steps]="levelSteps" [value]="ownLevel()" [label]="levelLabel" [followable]="true" [locked]="levelLocked()"
                          [disabled]="!levelEditable()" (changed)="setLevel($any($event))" />
                        <ng-container [ngTemplateOutlet]="errs" [ngTemplateOutletContext]="{ fs: levelFields }" />
                      </div>
                    } @else {
                      <div class="cell val">
                        <idp-step-bar [steps]="levelSteps" [value]="defaultLevel()" [label]="levelLabel" [disabled]="!levelEditable()" (changed)="setLevel($any($event))" />
                        <ng-container [ngTemplateOutlet]="errs" [ngTemplateOutletContext]="{ fs: levelFields }" />
                      </div>
                      <div class="cell">
                        <idp-toggle [checked]="levelOverridable()" [label]="'Clients may override ' + levelLabel" [readonly]="!ovrEditable(sec)"
                          (changed)="setLevelOverridable($event)" />
                      </div>
                    }
                    @if (levelKept(); as k) { <ng-container [ngTemplateOutlet]="keptLine" [ngTemplateOutletContext]="{ k, fs: levelFields, name: levelLabel }" /> }
                  </div>
                </div>
              </div>

              <div class="band">
                <div class="expl muted">
                  <h3>Which passkeys count</h3>
                  <p>Security key: the authenticator says its passkey cannot be copied (not verified by the idp). Synced: kept in a
                    password manager or cloud account. Sign-in: the passkey signs in alone. Second factor: only after the password.
                    A PIN or biometrics never makes a passkey count for less.@if (!client()) { This table also applies to My profile. }</p>
                </div>
                <div class="ctl">
                  <ng-container [ngTemplateOutlet]="head" [ngTemplateOutletContext]="{ pill: false, steps: useSteps }" />
                  @for (f of passkeyFields; track f) {
                    <div class="row" [attr.data-field]="f">
                      <ng-container [ngTemplateOutlet]="lbl" [ngTemplateOutletContext]="{ f }" />
                      @if (client()) {
                        <div class="cell"><idp-step-bar [steps]="useSteps" [value]="defaults()![f]" [label]="label[f] + ', default'" [disabled]="true" /></div>
                        <div class="cell val">
                          <idp-step-bar class="own" [steps]="useSteps" [value]="form()[f]" [label]="label[f]" [followable]="true" [locked]="locked(f)"
                            [disabled]="!editableField(f, sec)" (changed)="setUse(f, $any($event))" />
                          <ng-container [ngTemplateOutlet]="errs" [ngTemplateOutletContext]="{ fs: [f] }" />
                        </div>
                      } @else {
                        <div class="cell val">
                          <idp-step-bar [steps]="useSteps" [value]="useOf(f)" [label]="label[f]" [disabled]="!editableField(f, sec)" (changed)="setUse(f, $any($event))" />
                          <ng-container [ngTemplateOutlet]="errs" [ngTemplateOutletContext]="{ fs: [f] }" />
                        </div>
                        <div class="cell"><ng-container [ngTemplateOutlet]="ovrCell" [ngTemplateOutletContext]="{ f, sec }" /></div>
                      }
                      @if (kept(f); as k) { <ng-container [ngTemplateOutlet]="keptLine" [ngTemplateOutletContext]="{ k, fs: [f], name: label[f] }" /> }
                    </div>
                  }
                  @if (oneFactorWarning(); as w) { <p class="kit-msg warn span" role="status" data-warn="one-factor-sign-in">{{ w }}</p> }
                </div>
              </div>
            } @else {
              <!-- Band: Sign-up, titled by the section's heading. -->
              <div class="band">
                <div class="expl muted">
                  <p>Whether people can create their own account, and where it is created. Allow sign-up shows a sign-up link on the
                    sign-in page; with Require approval, new accounts wait for an administrator; the sign-up folder is where they are created.</p>
                </div>
                <div class="ctl">
                  <ng-container [ngTemplateOutlet]="msgs" [ngTemplateOutletContext]="{ sec }" />
                  <ng-container [ngTemplateOutlet]="head" [ngTemplateOutletContext]="{ pill: true, steps: null }" />
                  @for (f of signupBools; track f) {
                    <div class="row" [attr.data-field]="f">
                      <ng-container [ngTemplateOutlet]="lbl" [ngTemplateOutletContext]="{ f }" />
                      @if (client()) {
                        <div class="cell"><idp-toggle [checked]="defaults()![f]" [label]="label[f] + ', default'" [readonly]="true" /></div>
                        <div class="cell val">
                          <idp-policy-switch [value]="form()[f]" [label]="label[f]" [locked]="locked(f)" [disabled]="!editableField(f, sec)" (changed)="setBool(f, $event)" />
                          <ng-container [ngTemplateOutlet]="errs" [ngTemplateOutletContext]="{ fs: [f] }" />
                        </div>
                      } @else {
                        <div class="cell val">
                          <idp-toggle [checked]="defaultBool(f)" [label]="label[f]" [readonly]="!editableField(f, sec)" (changed)="setBool(f, $event)" />
                          <ng-container [ngTemplateOutlet]="errs" [ngTemplateOutletContext]="{ fs: [f] }" />
                        </div>
                        <div class="cell"><ng-container [ngTemplateOutlet]="ovrCell" [ngTemplateOutletContext]="{ f, sec }" /></div>
                      }
                      @if (kept(f); as k) { <ng-container [ngTemplateOutlet]="keptLine" [ngTemplateOutletContext]="{ k, fs: [f], name: label[f] }" /> }
                    </div>
                  }
                  <div class="row" data-field="signup_folder_id">
                    <ng-container [ngTemplateOutlet]="lbl" [ngTemplateOutletContext]="{ f: folder }" />
                    @if (client()) {
                      <div class="cell folder">
                        <idp-folder-field label="Default sign-up folder" [readonly]="true" [value]="folderRef(defaults()!.signup_folder_id)"
                          [placeholder]="defaults()!.signup_folder_id ? 'Folder deleted' : 'None'" />
                      </div>
                    }
                    <div class="cell val folder">
                      <div class="line">
                        <idp-folder-field label="Sign-up folder" need="create" refusal="You may not create users here"
                          [readonly]="!editableField(folder, sec)" [value]="locked(folder) ? null : folderRef(form().signup_folder_id)"
                          [placeholder]="folderPlaceholder(sec)" (picked)="setFolder($event)" (cleared)="setFolderNone()" />
                        @if (locked(folder)) { <idp-icon name="lock" class="lock" aria-hidden="true" /> }
                      </div>
                      <ng-container [ngTemplateOutlet]="errs" [ngTemplateOutletContext]="{ fs: [folder] }" />
                    </div>
                    @if (!client()) { <div class="cell"><ng-container [ngTemplateOutlet]="ovrCell" [ngTemplateOutletContext]="{ f: folder, sec }" /></div> }
                    @if (kept(folder); as k) { <ng-container [ngTemplateOutlet]="keptLine" [ngTemplateOutletContext]="{ k, fs: [folder], name: label[folder] }" /> }
                  </div>
                </div>
              </div>
            }
          </form>
        </section>
      }
    }

    <!-- At the top of a band's controls, across its columns (Decision 5): a save error without a field; on Sign-up its note and warnings. -->
    <ng-template #msgs let-sec="sec">
      @if (generalError() && errAt() === sec) { <p class="kit-msg bad span" role="alert">{{ generalError() }}</p> }
      @if (sec === 'signup') {
        @if (signupClients().length) {
          <div class="kit-msg info signup-clients span" role="status">
            <span>Users who sign up can sign in to:</span>
            @for (c of signupClients(); track c.id) { <idp-chip [obj]="c" size="inline" kindHint="client" /> }
          </div>
        }
        @if (noFolderWarning()) {
          <p class="kit-msg warn span" role="alert">Sign-up is on, but there is no sign-up folder: nobody can sign up.</p>
        }
        @if (notAdmitted(); as w) { <p class="kit-msg warn span" role="alert">{{ w }}</p> }
      }
    </ng-template>

    <!-- A band's one header row (Decision 3): column titles and, over a bar column, its step names (Decision 4), all
         bottom-aligned on one line; the configured-overridable pill once per section, in its first band. -->
    <ng-template #head let-pill="pill" let-steps="steps">
      <div class="row colhead" aria-hidden="true">
        <span class="c0"></span>
        @if (client()) {
          <span class="ch"><span class="adm-label cap">Default</span><ng-container [ngTemplateOutlet]="scale" [ngTemplateOutletContext]="{ steps, own: false }" /></span>
          <span class="ch"><span class="adm-label cap">This client</span><ng-container [ngTemplateOutlet]="scale" [ngTemplateOutletContext]="{ steps, own: true }" /></span>
        } @else {
          <span class="ch"><ng-container [ngTemplateOutlet]="scale" [ngTemplateOutletContext]="{ steps, own: false }" /></span>
          <span class="ch">Clients may override @if (pill && configTag('overridable'); as t) { <span class="pill"><idp-icon name="lock" class="lock" />{{ t }}</span> }</span>
        }
      </div>
    </ng-template>

    <ng-template #scale let-steps="steps" let-own="own">
      @if (steps) { <span class="scale" [class.own]="own">@for (s of steps; track s.value) { <span>{{ s.label }}</span> }</span> }
    </ng-template>

    <!-- A row's label and a configured field's tag (settings-provisioning design Decision 14). -->
    <ng-template #lbl let-f="f">
      <div class="lbl">
        <span class="adm-label">{{ labelOf(f) }}</span>
        @if (configTag(f); as t) { <span><span class="pill"><idp-icon name="lock" class="lock" />{{ t }}</span></span> }
      </div>
    </ng-template>

    <!-- Default page: the same toggle in both modes, disabled outside editing or when configured. -->
    <ng-template #ovrCell let-f="f" let-sec="sec">
      <idp-toggle [checked]="overridable(f)" [label]="'Clients may override ' + labelOf(f)" [readonly]="!ovrEditable(sec)" (changed)="setOverridable([f], $event)" />
    </ng-template>

    <ng-template #errs let-fs="fs">
      @for (f of fs; track f) { @if (fieldError(f); as m) { <div class="kit-field-error" role="alert">{{ m }}</div> } }
    </ng-template>

    <!-- A locked row's kept own value (sign-in-policy design Decision 13), in both modes. -->
    <ng-template #keptLine let-k="k" let-fs="fs" let-name="name">
      <div class="kept muted">
        <span>{{ client()!.client_id }}'s own value {{ k }} has no effect</span>
        @if (anyConfigured(fs); as t) {
          <span class="pill"><idp-icon name="lock" class="lock" />{{ t }}</span>
        } @else if (editable()) {
          <button type="button" class="ghost" [disabled]="busy()" [attr.aria-label]="'Clear ' + client()!.client_id + '\\'s own ' + name" (click)="clear(fs)">Clear</button>
        }
      </div>
    </ng-template>
  `,
  styles: `
    /* The panel's own width decides when the bands stack (Decision 6); one control column template for every band (Decision 3). */
    /* Column 3 starts --follow wider than column 2 and grows with it, so that a client's own bar (column 3 less its
       "use default" outline) is always as wide as the Default bar (owner feedback of 15:45). */
    :host { display: flex; flex-direction: column; gap: var(--section-gap); container-type: inline-size; --bar-max: 16rem;
      --follow: calc(1.5rem + var(--space-2));
      --bar-cols: minmax(0, var(--bar-max)) minmax(var(--follow), calc(var(--bar-max) + var(--follow)));
      --policy-cols: minmax(10rem, 1fr) var(--bar-cols); }
    /* While the confirmation asks, its own Cancel is the only one. */
    idp-confirm.asking ~ button { display: none; }
    /* Edit and Save / Cancel share one box of fixed size (owner feedback, Decision 13). */
    .actions { min-width: 12rem; min-height: var(--control-height); justify-content: flex-end; align-items: center; }
    form { display: flex; flex-direction: column; gap: var(--space-6); }
    /* A band: its explanation in the left third, its rows in the right two thirds (Decision 1). */
    .band { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 2fr); gap: var(--space-5); align-items: start; }
    .expl { font-size: var(--font-size-s); line-height: 1.5; }
    .expl p { margin: 0; }
    .expl h3 { margin: 0 0 var(--space-1); font-size: var(--font-size-m); color: var(--color-text); }
    /* Tracks sized from the width alone: nothing changes width between reading and editing; no inner scrolling. */
    .ctl { display: grid; grid-template-columns: var(--policy-cols); gap: var(--space-3) var(--space-4); align-content: start; align-items: start; }
    .span { grid-column: 1 / -1; margin: 0; }
    .row { display: contents; }
    .lbl { display: flex; flex-direction: column; align-items: flex-start; gap: 2px; min-height: var(--control-height); justify-content: center; min-width: 0; }
    .lbl .adm-label { margin: 0; }
    /* One header row: titles and step names sit on the row's bottom line (owner feedback of 15:42). */
    .colhead .ch { align-self: end; font-size: var(--font-size-xs); color: var(--color-text-muted); }
    .colhead .ch > span:not(.scale):not(.pill) { display: block; margin-bottom: var(--space-1); }
    /* A client page's group captions: the row-label font, each underlined across its own column; the column gap
       leaves a gap between the two rules (owner decision of 15:50). */
    .colhead .cap { margin: 0 0 var(--space-1); padding-bottom: 2px; border-bottom: 1px solid var(--color-border-strong); }
    .colhead .pill { margin-left: var(--space-2); }
    .scale { display: flex; gap: 2px; width: 100%; max-width: var(--bar-max); }
    .scale > span { flex: 1 1 0; min-width: 0; text-align: center; line-height: 1.2; }
    /* A client's own bar and its legend: as wide as the Default's, plus the "use default" outline after it. */
    idp-step-bar.own { max-width: calc(var(--bar-max) + var(--follow)); }
    .scale.own { max-width: calc(var(--bar-max) + var(--follow)); padding-right: var(--follow); box-sizing: border-box; }
    .cell { display: flex; flex-direction: column; align-items: flex-start; justify-content: center; gap: var(--space-1); min-height: var(--control-height); min-width: 0; }
    .cell > idp-toggle, .cell > idp-policy-switch, .cell > idp-step-bar { min-height: var(--control-height); }
    .line { display: flex; align-items: center; gap: var(--space-2); width: 100%; }
    idp-icon.lock { width: 1rem; height: 1rem; color: var(--color-text-muted); }
    .pill idp-icon.lock { width: 0.75rem; height: 0.75rem; margin-right: var(--space-1); vertical-align: -0.1em; }
    .kept { grid-column: 2 / -1; display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); margin-top: calc(-1 * var(--space-2)); font-size: var(--font-size-xs); font-weight: 400; }
    .folder { width: 100%; }
    .folder idp-folder-field { flex: 1 1 auto; min-width: 0; width: 100%; }
    .signup-clients { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
    /* Narrow panel: the explanation above its rows, each label above its row, the two control columns below it, headed as when wide. */
    @container (max-width: 52rem) {
      .band { grid-template-columns: minmax(0, 1fr); gap: var(--space-3); }
      .ctl { grid-template-columns: var(--bar-cols); row-gap: var(--space-2); }
      .lbl { grid-column: 1 / -1; min-height: 0; }
      .colhead .c0 { display: none; }
      .kept { grid-column: 1 / -1; margin-top: 0; }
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
  protected readonly levelLabel = LEVEL_LABEL;
  protected readonly levelFields = LEVEL_FIELDS;
  protected readonly levelSteps = LEVEL_STEPS;
  protected readonly useSteps = USE_STEPS;
  protected readonly sections: readonly Section[] = ['strength', 'signup'];
  protected readonly signupBools = SIGNUP_BOOLS;
  protected readonly folder = FOLDER;
  protected readonly passkeyFields = PASSKEY_FIELDS;
  protected readonly confirmText = CONFIRM;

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

  protected readonly form = computed(() => this.draft() ?? valuesOf(this.loaded()));
  private readonly ovr = computed(() => this.ovrDraft() ?? (this.loaded() as DefaultPolicy | null)?.overridable ?? []);
  protected readonly generalError = computed(() => {
    const e = this.error();
    return e && !(POLICY_FIELDS as readonly string[]).includes(e.field ?? '') ? e.message : null;
  });
  /** What applies as loaded. */
  private readonly effective = computed<EffectivePolicy | null>(() => this.loaded()?.effective ?? null);
  /** On a client: what the default applies, the Default column. */
  protected readonly defaults = computed<EffectivePolicy | null>(() => this.clientPolicy?.default ?? null);

  /** Required sign-in on the default page, as being edited. */
  protected readonly defaultLevel = computed<Level>(() => levelOf(this.defaultBool('require_mfa'), this.defaultBool('require_passkey')));
  /** On a client: the default's Required sign-in, the Default column. */
  protected readonly defaultsLevel = computed<Level>(() => levelOf(this.defaults()?.require_mfa ?? false, this.defaults()?.require_passkey ?? false));
  /** A client's own Required sign-in: null where it sets neither field (follows the default). */
  protected readonly ownLevel = computed<Level | null>(() => {
    const v = this.form();
    if (v.require_mfa === null && v.require_passkey === null) return null;
    const d = this.defaults();
    return levelOf(v.require_mfa ?? d?.require_mfa ?? false, v.require_passkey ?? d?.require_passkey ?? false);
  });
  /**
   * What applies as shown, live while editing: a client's own value where it sets one and may,
   * else the default's (passkey-signin-mfa: the warning reflects what applies).
   */
  private readonly shownLevel = computed<Level>(() => {
    if (!this.client()) return this.defaultLevel();
    const [mfa, passkey] = LEVEL_FIELDS.map((f) => this.shown(f));
    return levelOf(mfa, passkey);
  });
  private shown<F extends 'require_mfa' | 'require_passkey' | PasskeyField>(f: F): EffectivePolicy[F] {
    const d = this.defaults()![f];
    return this.locked(f) ? d : ((this.form()[f] as EffectivePolicy[F] | null) ?? d);
  }
  private shownUse(f: PasskeyField): PasskeyUse {
    return this.client() ? this.shown(f) : this.useOf(f);
  }
  /**
   * A kind without PIN or biometrics at Sign-in while two-step sign-in is required: such a passkey
   * alone is one factor, so the passkey sign-in asks for user verification there
   * (passkey-signin-mfa design Decision 1). Null when it does not apply.
   */
  protected readonly oneFactorWarning = computed<string | null>(() => {
    if (this.shownLevel() === 'password') return null;
    const kinds = (['passkey_key', 'passkey_synced'] as const).filter((f) => this.shownUse(f) === 'sign-in');
    if (!kinds.length) return null;
    return `${kinds.map((f) => LABEL[f]).join(' and ')} at Sign-in: such a passkey alone can't meet two-step sign-in, so users with one`
      + ' must use it with its PIN or biometrics, or sign in with their password first.';
  });

  /** The row is one unit: locked where the default does not let clients override either field. */
  protected readonly levelLocked = computed(() => LEVEL_FIELDS.some((f) => this.locked(f)));
  protected readonly levelTags = computed(() => [...new Set(LEVEL_FIELDS.map((f) => this.configTag(f)).filter((t): t is string => !!t))]);
  protected readonly levelOverridable = computed(() => LEVEL_FIELDS.every((f) => this.ovr().includes(f)));

  /**
   * Saving the default's strength with Required sign-in raised or a passkey use lowered asks first
   * (passkey-matrix design Decision 13); sign-up does not (self-signup Decision 16).
   */
  protected readonly needsConfirm = computed(() => {
    if (this.client() || this.editing() !== 'strength') return false;
    const eff = this.effective()!;
    if (LEVEL_RANK[this.defaultLevel()] > LEVEL_RANK[levelOf(eff.require_mfa, eff.require_passkey)]) return true;
    return PASSKEY_FIELDS.some((f) => USE_RANK[this.useOf(f)] < USE_RANK[eff[f]]);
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
    this.error.set(null);
  }

  private get clientPolicy(): ClientPolicy | null {
    return this.client() ? (this.loaded() as ClientPolicy | null) : null;
  }

  protected labelOf(f: PolicyField): string {
    return LABEL[f];
  }

  protected locked(f: PolicyField): boolean {
    return this.clientPolicy?.locked.includes(f) ?? false;
  }

  /** A field this edit may change: its section is edited, and it is neither locked nor configured. */
  protected editableField(f: PolicyField, sec: Section): boolean {
    return this.editing() === sec && !this.locked(f) && !this.configTag(f);
  }

  protected levelEditable(): boolean {
    return LEVEL_FIELDS.every((f) => this.editableField(f, 'strength'));
  }

  protected ovrEditable(sec: Section): boolean {
    return this.editing() === sec && !this.configTag('overridable');
  }

  /** The draft with fields set; on the default, false where the field is unset as loaded keeps it unset (it is false then). */
  private set(values: Partial<Record<PolicyField, unknown>>): void {
    const loaded = valuesOf(this.loaded());
    const next = { ...this.form() } as Record<PolicyField, unknown>;
    for (const [f, v] of Object.entries(values) as [PolicyField, unknown][]) {
      this.clearFieldError(f);
      next[f] = !this.client() && v === false && loaded[f] === null ? null : v;
    }
    this.draft.set(next as PolicyValues);
  }

  /** A boolean on the default page: its own value; unset is off. */
  protected defaultBool(f: BoolPolicyField): boolean {
    return this.configTag(f) ? this.effective()![f] : (this.form()[f] ?? false);
  }

  /** A toggle or a client's switch: on a client null follows the default again. */
  protected setBool(f: BoolPolicyField, v: boolean | null): void {
    this.set({ [f]: v });
  }

  /**
   * Required sign-in chosen: Password is neither field, TOTP require_mfa, Passkey both
   * (owner feedback, Decision 13; storage unchanged). On a client null sets neither (follows the
   * default); a level sets both, so that it does not depend on the default's.
   */
  protected setLevel(l: Level | null): void {
    if (l === null) this.set({ require_mfa: null, require_passkey: null });
    else this.set({ require_mfa: l !== 'password', require_passkey: l === 'passkey' });
  }

  /** "Clients may override" of the combined row names both fields. */
  protected setLevelOverridable(on: boolean): void {
    this.setOverridable(LEVEL_FIELDS, on);
  }

  /** A passkey use as it applies on the default page, as being edited. */
  protected useOf(f: PasskeyField): PasskeyUse {
    if (this.configTag(f)) return this.effective()![f];
    return this.form()[f] ?? this.builtin(f);
  }

  /** The default's built-in use of a field (Decision 2), known from the answer while the field is unset. */
  private builtin(f: PasskeyField): PasskeyUse {
    const p = this.loaded()!;
    if (p[f] === null) return p.effective[f];
    return f.endsWith('_uv') ? 'sign-in' : 'second-factor';
  }

  /** On a client `null` follows the default; on the default, choosing the built-in of an unset field keeps it unset. */
  protected setUse(f: PasskeyField, u: PasskeyUse | null): void {
    const keep = !this.client() && u !== null && this.loaded()![f] === null && u === this.builtin(f);
    this.set({ [f]: keep ? null : u });
  }

  /** What the own folder field says without a folder to show. */
  protected folderPlaceholder(sec: Section): string {
    if (this.locked(FOLDER)) return 'Locked to default';
    if (this.form().signup_folder_id !== null) return 'Folder deleted';
    if (this.client()) return 'Use default';
    return this.editing() === sec ? 'No folder selected' : 'None';
  }

  /** A folder's reference; none for no folder or a deleted one. */
  protected folderRef(id: string | null): Ref | null {
    return id === null ? null : (this.picked()[id] ?? this.loaded()?.refs?.[id] ?? null);
  }

  protected setFolder(o: DirObject): void {
    this.picked.set({ ...this.picked(), [o.id]: o as Ref });
    this.set({ signup_folder_id: o.id });
  }

  /** × on the field: the default has no folder; a client follows the default's again. */
  protected setFolderNone(): void {
    this.set({ signup_folder_id: null });
  }

  protected overridable(f: PolicyField): boolean {
    return this.ovr().includes(f);
  }

  protected setOverridable(fs: readonly PolicyField[], on: boolean): void {
    const cur = this.ovr();
    this.ovrDraft.set(POLICY_FIELDS.filter((x) => (fs.includes(x) ? on : cur.includes(x))));
  }

  /** A locked field's own value kept by the client, as text; null when none. */
  protected kept(f: PolicyField): string | null {
    const v = this.clientPolicy?.[f];
    if (!this.locked(f) || v == null) return null;
    if (typeof v === 'boolean') return v ? 'On' : 'Off';
    if (f === FOLDER) return this.folderRef(v)?.name ?? 'a deleted folder';
    return STEP_TEXT[v];
  }

  /**
   * Required sign-in's own value kept by the client while the row is locked, as text; null when
   * none, or when an own value sits on a field the default does let clients override (a list naming
   * only one of the two, which only the API or the settings file can write): that value does apply.
   */
  protected levelKept(): string | null {
    const cp = this.clientPolicy;
    if (!cp || !this.levelLocked() || (cp.require_mfa === null && cp.require_passkey === null)) return null;
    if (LEVEL_FIELDS.some((f) => cp[f] !== null && !this.locked(f))) return null;
    const d = cp.default;
    return STEP_TEXT[levelOf(cp.require_mfa ?? d.require_mfa, cp.require_passkey ?? d.require_passkey)];
  }

  /** A configured field's tag, naming its source (settings-provisioning design Decision 14); null when not configured. */
  protected configTag(f: PolicyField | 'overridable'): string | null {
    const src = this.loaded()?.configured?.[f];
    if (!src) return null;
    return src === 'IDP_SETTINGS_FILE' ? 'Set by the settings file' : `Set by configuration (${src})`;
  }

  protected anyConfigured(fs: readonly PolicyField[]): string | null {
    return fs.map((f) => this.configTag(f)).find((t) => !!t) ?? null;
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

  /** Clears a locked row's kept own values at once (sign-in-policy design Decision 13). */
  protected async clear(fs: readonly PolicyField[]): Promise<void> {
    if (this.busy()) return;
    this.notices.clear();
    this.error.set(null);
    const cp = this.clientPolicy!;
    const body: Record<string, null> = {};
    for (const f of fs) if (cp[f] !== null) body[f] = null;
    const sec: Section = FIELDS.strength.includes(fs[0]) ? 'strength' : 'signup';
    await this.write(body as PolicyPatch, sec, () => {
      if (this.draft()) this.draft.set({ ...this.form(), ...body });
      const name = fs.length > 1 ? LEVEL_LABEL : LABEL[fs[0]];
      this.notices.say(`Cleared ${this.client()!.client_id}'s own value of ${name}.`);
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
