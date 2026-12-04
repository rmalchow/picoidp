import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { type ApiError, Icon, Toggle, apiError } from '@idp/kit';
import {
  AdminApi, type BoolPolicyField, type ClientObj, type ClientPolicy, type DefaultPolicy, type DirObject, POLICY_FIELDS, type PolicyField,
  type PolicyPatch, type PolicyValues, type Ref,
} from './admin-api';
import { Chip } from './chip';
import { Confirm } from './confirm';
import { Notices } from './notices';
import { Picker } from './picker';

const LABEL: Record<PolicyField, string> = {
  require_mfa: 'Require MFA', require_passkey: 'Require passkey',
  allow_signup: 'Allow sign-up', require_approval: 'Require approval', signup_folder_id: 'Sign-up folder',
};
const BOOL_FIELDS: readonly BoolPolicyField[] = ['require_mfa', 'require_passkey', 'allow_signup', 'require_approval'];
const FOLDER = 'signup_folder_id';

/** The policy's own values: on the default `null` is the built-in off (no folder), on a client it follows the default. */
type Values = PolicyValues;

function valuesOf(p: DefaultPolicy | ClientPolicy | null): Values {
  return {
    require_mfa: p?.require_mfa ?? null, require_passkey: p?.require_passkey ?? null,
    allow_signup: p?.allow_signup ?? null, require_approval: p?.require_approval ?? null,
    signup_folder_id: p?.signup_folder_id ?? null,
  };
}

const onOff = (v: boolean) => (v ? 'On' : 'Off');

/**
 * <idp-policy-editor [client]="crm | null" [editable]="…">: the Sign-in section (sign-in-policy design
 * Decision 13), mirroring the theme editor: the default sign-in policy for `null`, else the client's,
 * each field following the default unless switched to Own and not locked by the default.
 */
@Component({
  selector: 'idp-policy-editor',
  imports: [Chip, Confirm, Icon, Picker, Toggle],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="kit-section-head">
      <h2>Sign-in</h2>
      @if (editable() && loaded()) {
        <div class="kit-form-actions">
          @if (editing()) {
            @if (needsConfirm()) {
              <idp-confirm label="Save" icon="check" [danger]="false" confirmLabel="Save" [busy]="busy()"
                question="This applies to the administration at once. You may have to sign in again." (confirmed)="send()" />
            } @else {
              <button type="submit" [attr.form]="uid" class="primary" [disabled]="busy()"><idp-icon name="check" /> Save</button>
            }
            <button type="button" class="ghost" (click)="cancel()" [disabled]="busy()">Cancel</button>
          } @else if (!allConfigured()) {
            <button type="button" (click)="edit()" [disabled]="busy()"><idp-icon name="edit" /> Edit</button>
          }
        </div>
      }
    </div>
    @if (loadError(); as e) {
      <p class="kit-msg bad" role="alert">{{ e }}</p>
    } @else if (generalError(); as e) {
      <p class="kit-msg bad" role="alert">{{ e }}</p>
    }
    @if (loaded()) {
      <div class="muted intro">
        @if (client(); as c) {
          <p>How strongly users must sign in to {{ c.client_id }}. A field not switched to Own follows the default.</p>
        } @else {
          <p>How strongly users must sign in to applications. My profile is never affected.
            Switching a requirement on applies to the administration at once.</p>
        }
        <p>A passkey is a second factor: requiring one also requires two-step sign-in.</p>
        <p>Users who sign up hold what the sign-up folder and the folders above it hold.</p>
      </div>
      @if (signupClients().length) {
        <div class="kit-msg info signup-clients" role="status">
          <span>Users who sign up can sign in to:</span>
          @for (c of signupClients(); track c.id) { <idp-chip [obj]="c" size="inline" kindHint="client" /> }
        </div>
      }
      @if (noFolderWarning()) {
        <p class="kit-msg warn" role="alert">Sign-up is on, but there is no sign-up folder: nobody can sign up.</p>
      }
      @if (notAdmitted(); as w) {
        <p class="kit-msg warn" role="alert">{{ w }}</p>
      }
      <form [id]="uid" novalidate (submit)="save($event)">
        <div class="adm-rowgrid" [class.plain]="!client()">
          @if (!client()) {
            <div class="row colhead"><span></span><span></span><span></span><span class="act"><span aria-hidden="true">Clients may override</span>
              @if (configTag('overridable'); as t) { <span class="pill"><idp-icon name="lock" class="lock" />{{ t }}</span> }</span></div>
          }
          @for (f of boolFields; track f) {
            <div class="row">
              <span class="adm-label lbl">{{ label[f] }}</span>
              @if (client()) {
                <div class="sw">
                  @if (locked(f)) {
                    <span class="lock" title="Locked by the default"><idp-icon name="lock" /></span>
                  } @else if (configTag(f); as t) {
                    <span class="lock" [title]="t"><idp-icon name="lock" /></span>
                  } @else {
                    <idp-toggle [checked]="isOwn(f)" [readonly]="!editing()" [label]="'Own ' + label[f].toLowerCase()" (changed)="setOwn(f, $event)">Own</idp-toggle>
                  }
                </div>
              }
              <div class="val">
                @if (locked(f) || configTag(f)) {
                  <span class="fixed">{{ onOff(shown(f)) }}</span>
                } @else {
                  <idp-toggle [checked]="shown(f)" [readonly]="!editing() || !isOwn(f)" [label]="label[f]" (changed)="setValue(f, $event)">{{ onOff(shown(f)) }}</idp-toggle>
                }
                @if (fieldError(f); as m) { <div class="kit-field-error" role="alert">{{ m }}</div> }
              </div>
              <div class="tag">
                @for (t of tags(f); track t) { <span class="pill">{{ t }}</span> }
              </div>
              <div class="act">
                @if (!client()) {
                  <idp-toggle [checked]="overridable(f)" [readonly]="!editing() || !!configTag('overridable')" [label]="'Clients may override ' + label[f]" (changed)="setOverridable(f, $event)">
                    <span class="narrow">Clients may override</span>
                  </idp-toggle>
                }
              </div>
              <!-- A locked field's kept own value: a line of its own below the value, so it never squeezes the row. -->
              @if (kept(f); as k) {
                <div class="kept muted">
                  <span>{{ client()!.client_id }}'s own value {{ k }} has no effect</span>
                  @if (configTag(f); as t) {
                    <span class="pill"><idp-icon name="lock" class="lock" />{{ t }}</span>
                  } @else if (editable()) {
                    <button type="button" class="ghost" [disabled]="busy()" [attr.aria-label]="'Clear ' + client()!.client_id + '\\'s own ' + label[f]" (click)="clear(f)">Clear</button>
                  }
                </div>
              }
            </div>
          }
          <div class="row">
            <span class="adm-label lbl">{{ label.signup_folder_id }}</span>
            @if (client()) {
              <div class="sw">
                @if (locked(folder)) {
                  <span class="lock" title="Locked by the default"><idp-icon name="lock" /></span>
                } @else if (configTag(folder); as t) {
                  <span class="lock" [title]="t"><idp-icon name="lock" /></span>
                } @else {
                  <idp-toggle [checked]="isOwn(folder)" [readonly]="!editing()" [label]="'Own sign-up folder'" (changed)="setOwn(folder, $event)">Own</idp-toggle>
                }
              </div>
            }
            <div class="val folder">
              <span class="cur">
                @if (folderShown(); as id) {
                  @if (folderRef(id); as r) { <idp-chip [obj]="r" size="compact" kindHint="folder" /> }
                  @else { <span class="muted gone">Folder deleted</span> }
                } @else {
                  <span class="fixed">None</span>
                }
              </span>
              @if (editing() && !locked(folder) && !configTag(folder) && isOwn(folder)) {
                <div class="pick">
                  <idp-picker label="Select folder" placeholder="Select folder…" [kinds]="['folder']" need="create"
                    refusal="You may not create users here" [browse]="true" (picked)="setFolder($event)" />
                  @if (!client() && form().signup_folder_id !== null) {
                    <button type="button" class="ghost" (click)="clearFolder()">Clear</button>
                  }
                </div>
              }
              @if (fieldError(folder); as m) { <div class="kit-field-error" role="alert">{{ m }}</div> }
            </div>
            <div class="tag">
              @for (t of tags(folder); track t) { <span class="pill">{{ t }}</span> }
            </div>
            <div class="act">
              @if (!client()) {
                <idp-toggle [checked]="overridable(folder)" [readonly]="!editing() || !!configTag('overridable')" [label]="'Clients may override ' + label.signup_folder_id" (changed)="setOverridable(folder, $event)">
                  <span class="narrow">Clients may override</span>
                </idp-toggle>
              }
            </div>
            @if (kept(folder); as k) {
              <div class="kept muted">
                <span>{{ client()!.client_id }}'s own value {{ k }} has no effect</span>
                @if (configTag(folder); as t) {
                  <span class="pill"><idp-icon name="lock" class="lock" />{{ t }}</span>
                } @else if (editable()) {
                  <button type="button" class="ghost" [disabled]="busy()" [attr.aria-label]="'Clear ' + client()!.client_id + '\\'s own ' + label.signup_folder_id" (click)="clear(folder)">Clear</button>
                }
              </div>
            }
          </div>
        </div>
      </form>
    }
  `,
  styles: `
    /* The shared grid gives the value column the slack, for the theme's text boxes; here the values are
       toggles, so the tag sits beside them and the slack goes last. */
    @media (min-width: 40.0625rem) {
      .adm-rowgrid { grid-template-columns: 9rem auto auto minmax(0, 1fr) auto; }
      /* The default: label, value, tag, then the "Clients may override" column right after them, its
         toggles under its heading; the slack goes after it, not between the value and its switch. */
      .adm-rowgrid.plain { grid-template-columns: 9rem auto auto minmax(0, 1fr); }
      .adm-rowgrid.plain .act { justify-content: flex-start; padding-left: var(--space-5); }
    }
    /* While the confirmation asks, its own Cancel is the only one. */
    idp-confirm.asking ~ button { display: none; }
    .intro { margin: calc(-1 * var(--space-2)) 0 var(--space-4); font-size: var(--font-size-s); p { margin: 0; } }
    .colhead .act { font-size: var(--font-size-xs); color: var(--color-text-muted); min-height: 0; }
    .val { display: flex; flex-direction: column; gap: var(--space-1); min-height: var(--control-height); }
    .val > idp-toggle { min-height: var(--control-height); }
    .sw { display: flex; align-items: center; min-height: var(--control-height); }
    .lock { display: inline-flex; color: var(--color-text-muted); idp-icon { width: 1rem; height: 1rem; } }
    /* A configured field's tag carries a lock (settings-provisioning design Decision 14). */
    .pill idp-icon.lock { width: 0.75rem; height: 0.75rem; margin-right: var(--space-1); vertical-align: -0.1em; }
    .colhead .pill { margin-left: var(--space-2); }
    .fixed { font-size: var(--font-size-s); line-height: var(--control-height); }
    .kept { grid-column: 3 / -1; display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); margin-top: calc(-1 * var(--space-2)); font-size: var(--font-size-xs); }
    .narrow { display: none; }
    .folder .pick { display: flex; gap: var(--space-2); align-items: flex-start; idp-picker { min-width: 16rem; } }
    .gone { font-size: var(--font-size-s); line-height: var(--control-height); }
    .signup-clients { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
    @media (max-width: 40rem) {
      .colhead { display: none; }
      .narrow { display: inline; }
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
  protected readonly boolFields = BOOL_FIELDS;
  protected readonly folder = FOLDER;
  protected readonly onOff = onOff;

  /** Loading is keyed on this: another client's id resets the editor, late answers are dropped. */
  private readonly id = computed(() => this.client()?.id ?? null);
  protected readonly loaded = signal<DefaultPolicy | ClientPolicy | null>(null);
  protected readonly loadError = signal<string | null>(null);
  protected readonly editing = signal(false);
  protected readonly busy = signal(false);
  private readonly error = signal<ApiError | null>(null);
  /** While editing: the own values (null: unset, or following the default), and the default's overridable fields. */
  private readonly draft = signal<Values | null>(null);
  private readonly ovrDraft = signal<PolicyField[] | null>(null);
  /** Folders picked while editing, so that their chips show before the answer names them. */
  private readonly picked = signal<Record<string, Ref>>({});
  /** A client's sign-up folder switched to Own while none applies: the picker shows, nothing is set yet. */
  private readonly folderOwn = signal(false);

  protected readonly form = computed(() => this.draft() ?? valuesOf(this.loaded()));
  private readonly ovr = computed(() => this.ovrDraft() ?? (this.loaded() as DefaultPolicy | null)?.overridable ?? []);
  protected readonly generalError = computed(() => {
    const e = this.error();
    return e && !(POLICY_FIELDS as readonly string[]).includes(e.field ?? '') ? e.message : null;
  });

  /**
   * Saving the default with a requirement newly switched on asks first (design Decision 13); sign-up
   * does not (self-signup Decision 16): it locks nobody out, and the notice says what it opens.
   */
  protected readonly needsConfirm = computed(() => {
    if (this.client() || !this.editing()) return false;
    const before = valuesOf(this.loaded());
    return (['require_mfa', 'require_passkey'] as const).some((f) => this.form()[f] === true && before[f] !== true);
  });

  /** Sign-up as it applies after the last save (the warnings follow the server's answer). */
  private readonly signupOn = computed(() => {
    const p = this.loaded();
    if (!p) return false;
    return this.client() ? (p as ClientPolicy).effective.allow_signup : p.allow_signup === true;
  });
  private readonly effectiveFolder = computed(() => {
    const p = this.loaded();
    if (!p) return null;
    return this.client() ? (p as ClientPolicy).effective.signup_folder_id : p.signup_folder_id;
  });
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
    this.editing.set(false);
    this.draft.set(null);
    this.ovrDraft.set(null);
    this.picked.set({});
    this.folderOwn.set(false);
    this.error.set(null);
  }

  private get clientPolicy(): ClientPolicy | null {
    return this.client() ? (this.loaded() as ClientPolicy | null) : null;
  }

  protected locked(f: PolicyField): boolean {
    return this.clientPolicy?.locked.includes(f) ?? false;
  }

  /** On a client: whether the field holds an own value (a locked field never counts as own). */
  protected isOwn(f: PolicyField): boolean {
    return !this.client() || (!this.locked(f) && (this.form()[f] !== null || (f === FOLDER && this.folderOwn())));
  }

  /** The value a row shows: the own value, else what applies (the default's, or the built-in off). */
  protected shown(f: BoolPolicyField): boolean {
    const cp = this.clientPolicy;
    if (cp && !this.isOwn(f)) return cp.effective[f];
    return this.form()[f] ?? false;
  }

  /** The folder the sign-up row shows: the own one, else the effective one; null: none. */
  protected folderShown(): string | null {
    const cp = this.clientPolicy;
    if (cp && !this.isOwn(FOLDER)) return cp.effective.signup_folder_id;
    return this.form().signup_folder_id;
  }

  /** A folder's reference; none for a deleted folder. */
  protected folderRef(id: string): Ref | null {
    return this.picked()[id] ?? this.loaded()?.refs?.[id] ?? null;
  }

  protected setFolder(o: DirObject): void {
    if (this.error()?.field === FOLDER) this.error.set(null);
    this.picked.set({ ...this.picked(), [o.id]: o as Ref });
    this.draft.set({ ...this.form(), signup_folder_id: o.id });
  }

  protected clearFolder(): void {
    if (this.error()?.field === FOLDER) this.error.set(null);
    this.draft.set({ ...this.form(), signup_folder_id: null });
  }

  protected overridable(f: PolicyField): boolean {
    return this.ovr().includes(f);
  }

  /** A locked field's own value kept by the client, as "On"/"Off" or the folder's name; null when none. */
  protected kept(f: PolicyField): string | null {
    const v = this.clientPolicy?.[f];
    if (!this.locked(f) || v == null) return null;
    if (typeof v === 'boolean') return onOff(v);
    return this.folderRef(v)?.name ?? 'a deleted folder';
  }

  /** A configured field's tag, naming its source (settings-provisioning design Decision 14); null when not configured. */
  protected configTag(f: PolicyField | 'overridable'): string | null {
    const src = this.loaded()?.configured?.[f];
    if (!src) return null;
    return src === 'IDP_SETTINGS_FILE' ? 'Set by the settings file' : `Set by configuration (${src})`;
  }

  /** Every field configured (on the default, its overridable list too): nothing to edit. */
  protected readonly allConfigured = computed(() => {
    const c = this.loaded()?.configured ?? {};
    return POLICY_FIELDS.every((f) => !!c[f]) && (!!this.client() || !!c.overridable);
  });

  protected tags(f: PolicyField): string[] {
    const out: string[] = [];
    const conf = this.configTag(f);
    if (this.client() && this.locked(f)) {
      out.push('Locked by the default'); // a configured own value shows on its kept line
    } else if (conf) {
      out.push(conf);
    } else if (!this.client()) {
      if (this.form()[f] === null) out.push('Built-in');
    } else if (!this.isOwn(f)) {
      out.push('Default');
    }
    if (f === 'require_mfa' && !this.shown('require_mfa') && this.shown('require_passkey')) out.push('Implied by passkey');
    return out;
  }

  protected fieldError(f: PolicyField): string | null {
    const e = this.error();
    return e?.field === f ? e.message : null;
  }

  protected edit(): void {
    this.error.set(null);
    this.draft.set(valuesOf(this.loaded()));
    this.ovrDraft.set([...this.ovr()]);
    this.editing.set(true);
  }

  protected cancel(): void {
    this.reset();
  }

  /** On: the own value as loaded, or else what applied until now; off: follow the default. */
  protected setOwn(f: PolicyField, on: boolean): void {
    if (this.error()?.field === f) this.error.set(null);
    const loaded = valuesOf(this.loaded())[f];
    if (f === FOLDER) this.folderOwn.set(on);
    this.draft.set({ ...this.form(), [f]: on ? (loaded ?? this.clientPolicy!.effective[f]) : null });
  }

  protected setValue(f: BoolPolicyField, v: boolean): void {
    if (this.error()?.field === f) this.error.set(null);
    this.draft.set({ ...this.form(), [f]: v });
  }

  protected setOverridable(f: PolicyField, on: boolean): void {
    const cur = this.ovr();
    this.ovrDraft.set(POLICY_FIELDS.filter((x) => (x === f ? on : cur.includes(x))));
  }

  /** The fields that differ from the policy as loaded; overridable as the full list when it changed. */
  private body(): PolicyPatch {
    const before = valuesOf(this.loaded());
    const out: PolicyPatch = {};
    for (const f of POLICY_FIELDS) {
      if (this.locked(f) || this.configTag(f)) continue;
      if (this.form()[f] !== before[f]) (out as Record<PolicyField, boolean | string | null>)[f] = this.form()[f];
    }
    if (!this.client() && !this.configTag('overridable')) {
      const was = (this.loaded() as DefaultPolicy).overridable;
      const now = this.ovr();
      if (was.length !== now.length || was.some((x) => !now.includes(x))) out.overridable = [...now];
    }
    return out;
  }

  protected save(e: Event): void {
    e.preventDefault();
    if (this.needsConfirm()) return; // the Save button asks first
    void this.send();
  }

  protected async send(): Promise<void> {
    if (this.busy()) return;
    this.notices.clear();
    this.error.set(null);
    const body = this.body();
    if (Object.keys(body).length === 0) {
      this.cancel();
      return;
    }
    await this.write(body, () => {
      this.cancel();
      const c = this.client();
      this.notices.say(c ? `Saved the sign-in policy of ${c.client_id}.` : 'Saved the default sign-in policy.');
    });
  }

  /** Clears a locked field's kept own value at once (design Decision 13). */
  protected async clear(f: PolicyField): Promise<void> {
    if (this.busy()) return;
    this.notices.clear();
    this.error.set(null);
    await this.write({ [f]: null }, () => {
      if (this.draft()) this.draft.set({ ...this.form(), [f]: null });
      this.notices.say(`Cleared ${this.client()!.client_id}'s own value of ${LABEL[f]}.`);
    });
  }

  private async write(body: PolicyPatch, done: () => void): Promise<void> {
    const id = this.id();
    this.busy.set(true);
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
