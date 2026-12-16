import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, input, signal } from '@angular/core';
import { type ApiError, Icon, Toggle, apiError } from '@idp/kit';
import {
  AdminApi, type ConfiguredField, type EffectivePolicy, type ListObj, type Enrolment, POLICY_FIELDS, type Policy, type PolicyField, type PolicyPatch, type PolicyValues,
  type Ref, SECOND_FACTOR_METHODS, type SecondFactor,
} from './admin-api';
import { Chip } from './chip';
import { FolderField } from './folder-field';
import { T, type Key, t } from './i18n';
import { Notices } from './notices';

type Section = 'sign-in' | 'admin' | 'sign-up';

const FIELDS: Record<Section, readonly PolicyField[]> = {
  'sign-in': ['passkey_first_factor', 'second_factor_required', 'second_factor_methods', 'second_factor_user_verification', 'mail_fallback'],
  admin: ['admin_second_factor_methods', 'admin_require_user_verification', 'admin_refuse_passkey_alone', 'admin_refuse_mail_fallback'],
  'sign-up': ['allow_signup', 'require_approval', 'signup_folder_id'],
};
/** The admin app's own switches. */
type AdminBool = 'admin_require_user_verification' | 'admin_refuse_passkey_alone' | 'admin_refuse_mail_fallback';
const HEADING: Record<Section, Key> = { 'sign-in': 'admin.policy.h_sign_in', admin: 'admin.policy.h_admin', 'sign-up': 'admin.policy.h_sign_up' };
const METHOD_LABEL: Record<SecondFactor, Key> = { totp: 'admin.policy.m_totp', passkey: 'admin.policy.m_passkey' };

/** The server's sign-in fields a "what gets in" table and the count follow. */
type SignIn = Pick<EffectivePolicy, 'passkey_first_factor' | 'second_factor_required' | 'second_factor_methods' | 'second_factor_user_verification' | 'mail_fallback'>;

/** One row of the "what gets in" table: ok gets in, no is sent on to add a second factor, off is switched off. */
export interface GetsIn {
  label: string;
  state: 'ok' | 'no' | 'off';
  text: string;
}

/** What gets in where an application adds nothing, one row per way of signing in, in the current language. */
export function getsIn(eff: SignIn): GetsIn[] {
  const row = (label: Key, on: boolean, text = '✓'): GetsIn => (on ? { label: t(label), state: 'ok', text } : { label: t(label), state: 'off', text: t('admin.policy.off') });
  const has = (m: SecondFactor) => eff.second_factor_methods.includes(m);
  return [
    eff.second_factor_required
      ? { label: t('admin.policy.password'), state: 'no', text: t('admin.policy.then_adds') }
      : { label: t('admin.policy.password'), state: 'ok', text: '✓' },
    row('admin.policy.row_totp', has('totp')),
    row('admin.policy.row_passkey', has('passkey'), eff.second_factor_user_verification ? t('admin.policy.with_uv') : '✓'),
    row('admin.policy.row_mail', eff.mail_fallback),
    row('admin.policy.row_alone', eff.passkey_first_factor),
  ];
}

/**
 * Whether users of an enrolment category get in under a setting without adding a factor: nothing
 * required, the mail code for those holding nothing that counts, or a held factor of a method.
 */
function meets(p: Pick<SignIn, 'second_factor_required' | 'second_factor_methods' | 'mail_fallback'>, cat: keyof Enrolment): boolean {
  const l = p.second_factor_methods;
  if (!p.second_factor_required || p.mail_fallback) return true;
  switch (cat) {
    case 'totp_only':
      return l.includes('totp');
    case 'passkey_only':
      return l.includes('passkey');
    case 'both':
      return l.includes('totp') || l.includes('passkey');
    case 'none':
      return false;
  }
}

/** How many enabled users got in before and would not after, so that they need to add another factor. */
export function wouldNeed(before: Parameters<typeof meets>[0], after: Parameters<typeof meets>[0], e: Enrolment): number {
  let n = 0;
  for (const cat of ['totp_only', 'passkey_only', 'both', 'none'] as const) if (meets(before, cat) && !meets(after, cat)) n += e[cat] ?? 0;
  return n;
}

/** Two values of a field alike: lists by their items. */
function same(a: unknown, b: unknown): boolean {
  if (Array.isArray(a) && Array.isArray(b)) return a.length === b.length && a.every((x, i) => x === b[i]);
  return a === b;
}

function valuesOf(p: Policy | null): PolicyValues {
  const out = {} as Record<PolicyField, unknown>;
  for (const f of POLICY_FIELDS) out[f] = p?.[f] ?? null;
  return out as PolicyValues;
}

/**
 * <idp-policy-editor [editable]="…">: the server-wide sign-in setting (GET /api/policy) as three
 * sections, Sign-in (the server's floor: passkey alone, second factor required, its methods, user
 * verification, the mail fallback, with what gets in), Admin app (what the admin app adds) and Sign-up, each with its own
 * Edit / Save / Cancel, one edited at a time. The same controls show in reading (disabled) and
 * editing. A configured field shows its source and is never sent.
 */
@Component({
  selector: 'idp-policy-editor',
  imports: [Chip, FolderField, Icon, NgTemplateOutlet, T, Toggle],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (loadError(); as e) {
      <section class="kit-card"><p class="kit-notice bad" role="alert">{{ e }}</p></section>
    }
    @if (loaded()) {
      @for (sec of sections; track sec) {
        <section class="kit-card" [attr.data-section]="sec">
          <div class="kit-card-head">
            <h2>{{ heading[sec] | t }}</h2>
            @if (editable()) {
              <div class="kit-form-actions actions">
                @if (editing() === sec) {
                  <button type="submit" [attr.form]="uid + sec" class="kit-btn primary" [disabled]="busy()"><idp-icon name="check" /> {{ 'admin.common.save' | t }}</button>
                  <button type="button" class="kit-btn ghost" (click)="cancel()" [disabled]="busy()">{{ 'admin.common.cancel' | t }}</button>
                } @else if (editing() === null && !allConfigured(sec)) {
                  <button type="button" (click)="edit(sec)" [disabled]="busy()"><idp-icon name="edit" /> {{ 'admin.common.edit' | t }}</button>
                }
              </div>
            }
          </div>
          <form [id]="uid + sec" novalidate (submit)="save($event)">
            @if (generalError() && errAt() === sec) { <p class="kit-notice bad" role="alert">{{ generalError() }}</p> }
            @if (sec === 'sign-in') {
              <div class="setting">
                <span class="lbl">{{ 'admin.policy.first_factor' | t }}</span>
                <div class="opts thirds">
                  <idp-toggle [checked]="true" [readonly]="true" [label]="'admin.policy.password' | t">{{ 'admin.policy.password' | t }} <span class="muted small">{{ 'admin.policy.always' | t }}</span></idp-toggle>
                  <span class="field" data-field="passkey_first_factor">
                    <idp-toggle [checked]="shown().passkey_first_factor" [label]="'admin.policy.passkey_alone' | t" [readonly]="!editableField('passkey_first_factor')"
                      (changed)="set({ passkey_first_factor: $event })">{{ 'admin.policy.passkey_alone' | t }}</idp-toggle>
                    @if (configTag('passkey_first_factor'); as t) { <span class="kit-pill"><idp-icon name="lock" class="lock" />{{ t }}</span> }
                    @if (fieldError('passkey_first_factor'); as m) { <div class="kit-field-error" role="alert">{{ m }}</div> }
                  </span>
                </div>
              </div>
              <div class="setting" data-field="second_factor_methods">
                <span class="lbl">{{ 'admin.policy.second_factor' | t }}</span>
                <div class="col">
                  <div class="opts thirds">
                    <span class="field" data-field="second_factor_required">
                      <idp-toggle [checked]="shown().second_factor_required" [label]="'admin.policy.required' | t" [readonly]="!editableField('second_factor_required')"
                        (changed)="set({ second_factor_required: $event })">{{ 'admin.policy.required' | t }}</idp-toggle>
                    </span>
                    @for (m of methods; track m) {
                      <idp-toggle [checked]="shown().second_factor_methods.includes(m)" [label]="methodLabel[m] | t" [readonly]="!editableField('second_factor_methods')"
                        (changed)="setFactor(m, $event)">{{ methodLabel[m] | t }}</idp-toggle>
                    }
                    <span class="field" data-field="second_factor_user_verification">
                      <idp-toggle [checked]="shown().second_factor_user_verification" [label]="'admin.policy.uv' | t"
                        [readonly]="!editableField('second_factor_user_verification')" (changed)="set({ second_factor_user_verification: $event })">{{ 'admin.policy.uv' | t }}</idp-toggle>
                    </span>
                    <span class="field" data-field="mail_fallback">
                      <idp-toggle [checked]="shown().mail_fallback" [label]="'admin.policy.mail_fallback' | t" [readonly]="!editableField('mail_fallback')"
                        (changed)="set({ mail_fallback: $event })">{{ 'admin.policy.mail_fallback' | t }}</idp-toggle>
                    </span>
                    @for (f of signInTags; track f) {
                      @if (configTag(f); as t) { <span class="kit-pill"><idp-icon name="lock" class="lock" />{{ t }}</span> }
                    }
                  </div>
                  @if (needing(); as n) {
                    <p class="kit-notice warn would-need" role="status">{{ 'admin.policy.would_need' | t: { n } }}</p>
                  }
                  @for (f of signInTags; track f) {
                    @if (fieldError(f); as m) { <div class="kit-field-error" role="alert">{{ m }}</div> }
                  }
                </div>
              </div>
              <table class="who">
                <thead><tr><th>{{ 'admin.policy.signing_in_with' | t }}</th><th><span class="visually-hidden">{{ 'admin.policy.gets_in' | t }}</span></th></tr></thead>
                <tbody>
                  @for (r of table(); track r.label) {
                    <tr [attr.data-state]="r.state"><td>{{ r.label }}</td><td [class]="r.state">{{ r.text }}</td></tr>
                  }
                </tbody>
              </table>
              @if (editing() === 'sign-in') { <ng-container [ngTemplateOutlet]="wayBack" /> }
            } @else if (sec === 'admin') {
              <div class="setting" data-field="admin_require_second_factor">
                <span class="lbl">{{ 'admin.policy.second_factor' | t }}</span>
                <div class="col">
                  <div class="opts thirds">
                    <idp-toggle [checked]="shown().admin_require_second_factor" [readonly]="true" [label]="'admin.policy.admin_label' | t: { label: ('admin.policy.required' | t) }">{{ 'admin.policy.required' | t }}</idp-toggle>
                    @for (m of methods; track m) {
                      @if (adminMethodOff(m); as why) {
                        <span [attr.title]="why"><idp-toggle [checked]="false" [disabled]="true" [label]="'admin.policy.admin_why' | t: { label: (methodLabel[m] | t), why }">{{ methodLabel[m] | t }}</idp-toggle></span>
                      } @else {
                        <idp-toggle [checked]="shown().admin_second_factor_methods.includes(m)" [label]="'admin.policy.admin_label' | t: { label: (methodLabel[m] | t) }"
                          [readonly]="!editableField('admin_second_factor_methods')" (changed)="setAdminFactor(m, $event)">{{ methodLabel[m] | t }}</idp-toggle>
                      }
                    }
                    @for (b of adminBools; track b.f) {
                      <span class="field" [attr.data-field]="b.f">
                        @if (adminForced(b.f); as w) {
                          <span [attr.title]="w.why"><idp-toggle [checked]="w.on" [disabled]="true" [label]="'admin.policy.admin_why' | t: { label: (b.label | t), why: w.why }">{{ b.label | t }}</idp-toggle></span>
                        } @else {
                          <idp-toggle [checked]="shown()[b.f]" [label]="'admin.policy.admin_label' | t: { label: (b.label | t) }" [readonly]="!editableField(b.f)" (changed)="setBool(b.f, $event)">{{ b.label | t }}</idp-toggle>
                        }
                      </span>
                    }
                    @for (f of adminTags; track f) {
                      @if (configTag(f); as t) { <span class="kit-pill"><idp-icon name="lock" class="lock" />{{ t }}</span> }
                    }
                  </div>
                  @for (f of adminTags; track f) {
                    @if (fieldError(f); as m) { <div class="kit-field-error" role="alert">{{ m }}</div> }
                  }
                </div>
              </div>
              @if (editing() === 'admin') { <ng-container [ngTemplateOutlet]="wayBack" /> }
            } @else {
              @if (signupClients().length) {
                <div class="kit-notice info signup-clients" role="status">
                  <span>{{ 'admin.policy.signup_clients' | t }}</span>
                  @for (c of signupClients(); track c.id) { <idp-chip [obj]="c" size="inline" kindHint="client" /> }
                </div>
              }
              @if (noFolderWarning()) {
                <p class="kit-notice warn" role="alert">{{ 'admin.policy.no_folder' | t }}</p>
              }
              @for (f of signupBools; track f.f) {
                <div class="setting" [attr.data-field]="f.f">
                  <span class="lbl">{{ f.label | t }}</span>
                  <div class="opts">
                    <idp-toggle [checked]="shown()[f.f]" [label]="f.label | t" [readonly]="!editableField(f.f)" (changed)="setBool(f.f, $event)" />
                    @if (configTag(f.f); as t) { <span class="kit-pill"><idp-icon name="lock" class="lock" />{{ t }}</span> }
                    @if (fieldError(f.f); as m) { <div class="kit-field-error" role="alert">{{ m }}</div> }
                  </div>
                </div>
              }
              <div class="setting folder" data-field="signup_folder_id">
                <span class="lbl">{{ 'admin.policy.land_in' | t }}</span>
                <div class="opts">
                  <idp-folder-field [label]="'admin.policy.signup_folder' | t" need="create" [refusal]="'admin.policy.no_create' | t"
                    [readonly]="!editableField('signup_folder_id')" [value]="folderRef(shown().signup_folder_id)"
                    [placeholder]="folderPlaceholder()" (picked)="setFolder($event)" (cleared)="set({ signup_folder_id: null })" />
                  @if (configTag('signup_folder_id'); as t) { <span class="kit-pill"><idp-icon name="lock" class="lock" />{{ t }}</span> }
                  @if (fieldError('signup_folder_id'); as m) { <div class="kit-field-error" role="alert">{{ m }}</div> }
                </div>
              </div>
            }
          </form>
        </section>
      }
    }
    <ng-template #wayBack>
      <p class="muted way-back">{{ 'admin.policy.way_back' | t: { first: 'IDP_SETTING_SECOND_FACTOR_METHODS', second: 'IDP_SETTING_ADMIN_SECOND_FACTOR_METHODS' } }}</p>
    </ng-template>
  `,
  styles: `
    :host { display: flex; flex-direction: column; gap: var(--section-gap); }
    .actions { min-width: 12rem; min-height: var(--control-height); justify-content: flex-end; align-items: center; }
    form { display: flex; flex-direction: column; align-items: flex-start; gap: var(--space-3); }
    form > .kit-notice { align-self: stretch; margin: 0; }
    /* One grid for the whole section: the labels take the first third, everything else starts at the
       same line, the table's "Gets in" column included. */
    .setting { display: grid; grid-template-columns: calc(100% / 3) minmax(0, 1fr); align-items: start; row-gap: var(--space-2); align-self: stretch; }
    .lbl { font-weight: 600; font-size: var(--font-size-s); padding: 0.1rem var(--space-3) 0 0; }
    /* The sign-in toggles in three equal columns, so both rows line up. */
    .opts.thirds { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--space-2) var(--space-3); }
    .opts.thirds > .kit-pill { grid-column: 1 / -1; justify-self: start; }
    .opts, .field { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2) var(--space-5); }
    .field { gap: var(--space-2) var(--space-3); }
    .col { display: flex; flex-direction: column; gap: var(--space-1); }
    .opts > .kit-field-error, .field > .kit-field-error, .col > .kit-field-error { flex: 1 1 100%; margin: 0; }
    .would-need { margin: var(--space-1) 0 0; }
    .small, .way-back { font-size: var(--font-size-s); }
    .way-back { margin: 0; }
    table.who { border-collapse: collapse; table-layout: fixed; width: 100%; align-self: stretch; font-size: var(--font-size-s); }
    table.who th, table.who td { padding: var(--space-2) var(--space-3) var(--space-2) 0; border-bottom: 1px solid var(--color-border); text-align: left; }
    table.who th:first-child { width: calc(100% / 3); }
    /* A rule between the toggles and the table. */
    table.who { border-top: 1px solid var(--color-border); margin-top: var(--space-2); }
    table.who thead th { padding-top: var(--space-4); }
    table.who th { font-size: var(--font-size-xs); text-transform: uppercase; letter-spacing: 0.05em; color: var(--color-text-muted); font-weight: 600; }
    td.ok { color: var(--color-primary-text); font-weight: 700; }
    td.no { color: var(--color-danger); font-weight: 700; }
    td.is-inactive { color: var(--color-text-muted); }
    .setting.folder .opts { max-width: 36rem; flex-wrap: nowrap; }
    .folder idp-folder-field { flex: 1 1 16rem; min-width: 0; }
    @media (max-width: 40rem) {
      .setting { grid-template-columns: minmax(0, 1fr); gap: var(--space-2); }
      .opts.thirds { grid-template-columns: minmax(0, 1fr); }
    }
    .signup-clients { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
    idp-icon.lock { width: 0.75rem; height: 0.75rem; margin-right: var(--space-1); vertical-align: -0.1em; color: var(--color-text-muted); }
  `,
})
export class PolicyEditor {
  private readonly api = inject(AdminApi);
  private readonly notices = inject(Notices);
  private static seq = 0;
  readonly editable = input(false);
  protected readonly uid = `policy-${++PolicyEditor.seq}-`;
  protected readonly sections: readonly Section[] = ['sign-in', 'admin', 'sign-up'];
  protected readonly heading = HEADING;
  protected readonly methods = SECOND_FACTOR_METHODS;
  protected readonly methodLabel = METHOD_LABEL;
  /** The fields of the Second factor rows whose lock pills and errors show below their toggles. */
  protected readonly signInTags: readonly PolicyField[] = ['second_factor_required', 'second_factor_methods', 'second_factor_user_verification', 'mail_fallback'];
  protected readonly adminTags: readonly ConfiguredField[] = [
    'admin_require_second_factor', 'admin_second_factor_methods', 'admin_require_user_verification', 'admin_refuse_passkey_alone', 'admin_refuse_mail_fallback',
  ];
  protected readonly adminBools = [
    { f: 'admin_require_user_verification', label: 'admin.policy.uv' },
    { f: 'admin_refuse_passkey_alone', label: 'admin.policy.refuse_alone' },
    { f: 'admin_refuse_mail_fallback', label: 'admin.policy.refuse_mail' },
  ] as const satisfies readonly { f: AdminBool; label: Key }[];
  protected readonly signupBools = [
    { f: 'allow_signup', label: 'admin.policy.signup_open' },
    { f: 'require_approval', label: 'admin.policy.needs_approval' },
  ] as const satisfies readonly { f: PolicyField; label: Key }[];

  protected readonly loaded = signal<Policy | null>(null);
  protected readonly loadError = signal<string | null>(null);
  /** The section being edited; the other offers no Edit meanwhile. */
  protected readonly editing = signal<Section | null>(null);
  protected readonly busy = signal(false);
  private readonly error = signal<ApiError | null>(null);
  /** Where an error without a field shows. */
  protected readonly errAt = signal<Section>('sign-in');
  /** While editing: the own values (null: unset, the built-in). */
  private readonly draft = signal<PolicyValues | null>(null);
  /** Folders picked while editing, so that their chips show before the answer names them. */
  private readonly picked = signal<Record<string, Ref>>({});

  protected readonly form = computed(() => this.draft() ?? valuesOf(this.loaded()));
  /** What applies as shown: an own value where set and not configured, else what the answer says applies. */
  protected readonly shown = computed<EffectivePolicy>(() => {
    const eff = this.loaded()!.effective;
    const v = this.form();
    const out = { ...eff } as Record<PolicyField, unknown>;
    for (const f of POLICY_FIELDS) if (!this.configTag(f) && v[f] !== null) out[f] = v[f];
    return out as unknown as EffectivePolicy;
  });
  /** The "what gets in" table, following the switches while editing. */
  protected readonly table = computed(() => getsIn(this.shown()));
  /** While editing sign-in: how many users would need another factor, as against the setting as loaded; 0 shows nothing. */
  protected readonly needing = computed(() => {
    const p = this.loaded();
    if (this.editing() !== 'sign-in' || !p?.enrolment) return 0;
    return wouldNeed(p.effective, this.shown(), p.enrolment);
  });
  protected readonly generalError = computed(() => {
    const e = this.error();
    return e && !(POLICY_FIELDS as readonly string[]).includes(e.field ?? '') ? e.message : null;
  });

  /** Sign-up as it applies after the last save (the warnings follow the server's answer). */
  private readonly signupOn = computed(() => this.loaded()?.effective.allow_signup ?? false);
  protected readonly signupClients = computed(() => (this.signupOn() ? (this.loaded()?.signup_clients ?? []) : []));
  protected readonly noFolderWarning = computed(() => {
    const f = this.loaded()?.effective.signup_folder_id ?? null;
    return this.signupOn() && (f === null || !this.loaded()?.refs?.[f]);
  });

  constructor() {
    void this.load();
  }

  private async load(): Promise<void> {
    try {
      this.loaded.set(await this.api.policy());
    } catch (err) {
      this.loadError.set(apiError(err).message);
    }
  }

  private reset(): void {
    this.editing.set(null);
    this.draft.set(null);
    this.picked.set({});
    this.error.set(null);
  }

  /** A configured field's tag, the same whichever source fixed it; null when not configured. */
  protected configTag(f: ConfiguredField): string | null {
    if (!this.loaded()?.configured?.[f]) return null;
    return t('admin.settings.configured');
  }

  /** A field this edit may change: its section is edited, and it is not configured. */
  protected editableField(f: PolicyField): boolean {
    return this.editing() !== null && FIELDS[this.editing()!].includes(f) && !this.configTag(f);
  }

  protected allConfigured(sec: Section): boolean {
    return FIELDS[sec].every((f) => !!this.configTag(f));
  }

  /** The draft with fields set; the value that applies while unset as loaded keeps it unset (the built-in). */
  protected set(values: PolicyPatch): void {
    const p = this.loaded()!;
    const next = { ...this.form() } as Record<PolicyField, unknown>;
    for (const [f, v] of Object.entries(values) as [PolicyField, unknown][]) {
      if (this.error()?.field === f) this.error.set(null);
      next[f] = v !== null && p[f] === null && same(v, p.effective[f]) ? null : v;
    }
    this.draft.set(next as PolicyValues);
  }

  /** A second-factor switch: the shown list with the method on or off, in canonical order. */
  protected setFactor(m: SecondFactor, on: boolean): void {
    const cur = this.shown().second_factor_methods;
    this.set({ second_factor_methods: SECOND_FACTOR_METHODS.filter((x) => (x === m ? on : cur.includes(x))) });
  }

  /** An admin app method switch; none on means the server's. */
  protected setAdminFactor(m: SecondFactor, on: boolean): void {
    const cur = this.shown().admin_second_factor_methods;
    this.set({ admin_second_factor_methods: SECOND_FACTOR_METHODS.filter((x) => (x === m ? on : cur.includes(x))) });
  }

  protected setBool(f: 'allow_signup' | 'require_approval' | AdminBool, v: boolean): void {
    this.set({ [f]: v });
  }

  /** Why the admin app cannot count method m: the server does not offer it (as the setting is shown); null when it can. */
  protected adminMethodOff(m: SecondFactor): string | null {
    return this.shown().second_factor_methods.includes(m) ? null : t('admin.policy.why_not_offered');
  }

  /** An admin app switch the server's setting decides: its value and why; null when it is the admin app's own. */
  protected adminForced(f: AdminBool): { on: boolean; why: string } | null {
    const s = this.shown();
    switch (f) {
      case 'admin_require_user_verification':
        return s.second_factor_user_verification ? { on: true, why: t('admin.policy.why_required') } : null;
      case 'admin_refuse_passkey_alone':
        return s.passkey_first_factor ? null : { on: false, why: t('admin.policy.why_no_alone') };
      case 'admin_refuse_mail_fallback':
        return s.mail_fallback ? null : { on: false, why: t('admin.policy.why_not_offered') };
    }
  }

  protected folderPlaceholder(): string {
    if (this.shown().signup_folder_id !== null) return t('admin.policy.folder_deleted');
    return t(this.editing() === 'sign-up' ? 'admin.policy.no_folder_selected' : 'admin.common.none');
  }

  /** A folder's reference; none for no folder or a deleted one. */
  protected folderRef(id: string | null): Ref | null {
    return id === null ? null : (this.picked()[id] ?? this.loaded()?.refs?.[id] ?? null);
  }

  protected setFolder(o: ListObj): void {
    this.picked.set({ ...this.picked(), [o.id]: o as Ref });
    this.set({ signup_folder_id: o.id });
  }

  protected fieldError(f: ConfiguredField): string | null {
    const e = this.error();
    return e?.field === f ? e.message : null;
  }

  protected edit(sec: Section): void {
    this.reset();
    this.draft.set(valuesOf(this.loaded()));
    this.editing.set(sec);
    this.errAt.set(sec);
  }

  protected cancel(): void {
    this.reset();
  }

  /** The edited section's fields that differ from the setting as loaded; configured ones never. */
  private body(sec: Section): PolicyPatch {
    const before = valuesOf(this.loaded());
    const out: Record<string, unknown> = {};
    for (const f of FIELDS[sec]) if (!this.configTag(f) && !same(this.form()[f], before[f])) out[f] = this.form()[f];
    return out as PolicyPatch;
  }

  protected async save(e: Event): Promise<void> {
    e.preventDefault();
    const sec = this.editing();
    if (this.busy() || !sec) return;
    this.notices.clear();
    this.error.set(null);
    const body = this.body(sec);
    if (Object.keys(body).length === 0) {
      this.cancel();
      return;
    }
    this.busy.set(true);
    try {
      this.loaded.set(await this.api.patchPolicy(body));
      this.cancel();
      this.notices.say(t('admin.policy.saved'));
    } catch (err) {
      this.error.set(apiError(err));
    } finally {
      this.busy.set(false);
    }
  }
}
