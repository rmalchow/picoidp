import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { type ApiError, Icon, Toggle, apiError } from '@idp/kit';
import { AdminApi, type ClientObj, type ClientPolicy, type DefaultPolicy, POLICY_FIELDS, type PolicyField, type PolicyPatch } from './admin-api';
import { Confirm } from './confirm';
import { Notices } from './notices';

const LABEL: Record<PolicyField, string> = { require_mfa: 'Require MFA', require_passkey: 'Require passkey' };

/** The policy's own values: on the default `null` is the built-in off, on a client it follows the default. */
type Values = Record<PolicyField, boolean | null>;

function valuesOf(p: DefaultPolicy | ClientPolicy | null): Values {
  return { require_mfa: p?.require_mfa ?? null, require_passkey: p?.require_passkey ?? null };
}

const onOff = (v: boolean) => (v ? 'On' : 'Off');

/**
 * <idp-policy-editor [client]="crm | null" [editable]="…">: the Sign-in section (sign-in-policy design
 * Decision 13), mirroring the theme editor: the default sign-in policy for `null`, else the client's,
 * each field following the default unless switched to Own and not locked by the default.
 */
@Component({
  selector: 'idp-policy-editor',
  imports: [Confirm, Icon, Toggle],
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
          } @else {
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
      </div>
      <form [id]="uid" novalidate (submit)="save($event)">
        <div class="adm-rowgrid" [class.plain]="!client()">
          @if (!client()) {
            <div class="row colhead" aria-hidden="true"><span></span><span></span><span></span><span class="act">Clients may override</span></div>
          }
          @for (f of fields; track f) {
            <div class="row">
              <span class="adm-label lbl">{{ label[f] }}</span>
              @if (client()) {
                <div class="sw">
                  @if (locked(f)) {
                    <span class="lock" title="Locked by the default"><idp-icon name="lock" /></span>
                  } @else {
                    <idp-toggle [checked]="isOwn(f)" [readonly]="!editing()" [label]="'Own ' + label[f].toLowerCase()" (changed)="setOwn(f, $event)">Own</idp-toggle>
                  }
                </div>
              }
              <div class="val">
                @if (locked(f)) {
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
                  <idp-toggle [checked]="overridable(f)" [readonly]="!editing()" [label]="'Clients may override ' + label[f]" (changed)="setOverridable(f, $event)">
                    <span class="narrow">Clients may override</span>
                  </idp-toggle>
                }
              </div>
              <!-- A locked field's kept own value: a line of its own below the value, so it never squeezes the row. -->
              @if (kept(f); as k) {
                <div class="kept muted">
                  <span>{{ client()!.client_id }}'s own value {{ k }} has no effect</span>
                  @if (editable()) {
                    <button type="button" class="ghost" [disabled]="busy()" [attr.aria-label]="'Clear ' + client()!.client_id + '\\'s own ' + label[f]" (click)="clear(f)">Clear</button>
                  }
                </div>
              }
            </div>
          }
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
    .fixed { font-size: var(--font-size-s); line-height: var(--control-height); }
    .kept { grid-column: 3 / -1; display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); margin-top: calc(-1 * var(--space-2)); font-size: var(--font-size-xs); }
    .narrow { display: none; }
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
  protected readonly fields = POLICY_FIELDS;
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

  protected readonly form = computed(() => this.draft() ?? valuesOf(this.loaded()));
  private readonly ovr = computed(() => this.ovrDraft() ?? (this.loaded() as DefaultPolicy | null)?.overridable ?? []);
  protected readonly generalError = computed(() => {
    const e = this.error();
    return e && !(POLICY_FIELDS as readonly string[]).includes(e.field ?? '') ? e.message : null;
  });

  /** Saving the default with a requirement newly switched on asks first (design Decision 13). */
  protected readonly needsConfirm = computed(() => {
    if (this.client() || !this.editing()) return false;
    const before = valuesOf(this.loaded());
    return POLICY_FIELDS.some((f) => this.form()[f] === true && before[f] !== true);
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
    return !this.client() || (!this.locked(f) && this.form()[f] !== null);
  }

  /** The value a row shows: the own value, else what applies (the default's, or the built-in off). */
  protected shown(f: PolicyField): boolean {
    const cp = this.clientPolicy;
    if (cp && !this.isOwn(f)) return cp.effective[f];
    return this.form()[f] ?? false;
  }

  protected overridable(f: PolicyField): boolean {
    return this.ovr().includes(f);
  }

  /** A locked field's own value kept by the client, as "On"/"Off"; null when none. */
  protected kept(f: PolicyField): string | null {
    const v = this.clientPolicy?.[f];
    return this.locked(f) && v != null ? onOff(v) : null;
  }

  protected tags(f: PolicyField): string[] {
    const out: string[] = [];
    if (!this.client()) {
      if (this.form()[f] === null) out.push('Built-in');
    } else if (this.locked(f)) {
      out.push('Locked by the default');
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
    this.draft.set({ ...this.form(), [f]: on ? (loaded ?? this.clientPolicy!.effective[f]) : null });
  }

  protected setValue(f: PolicyField, v: boolean): void {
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
      if (this.locked(f)) continue;
      if (this.form()[f] !== before[f]) out[f] = this.form()[f];
    }
    if (!this.client()) {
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
