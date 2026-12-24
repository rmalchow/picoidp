import { autoClearNotice, noticeTone } from '../notices';
import { ChangeDetectionStrategy, Component, OnInit, computed, inject, input, signal } from '@angular/core';
import { NgTemplateOutlet } from '@angular/common';
import { ObjectChip } from '../objects/object-chip';
import { Combobox, Icon, Notice, Toggle } from '@pico/pico-uikit';
import { displayName, failure } from './rules';
import { type ListObj, type Policy, type PolicyPatch, type PolicyValues, type SecondFactor, ToolsApi } from './tools-api';
import { type AdminKey, t } from '../i18n/messages';

type Section = 'sign-in' | 'admin' | 'sign-up';
type MethodsKey = 'second_factor_methods' | 'admin_second_factor_methods';
const METHODS: readonly SecondFactor[] = ['totp', 'passkey'];

/**
 * The server-wide sign-in policy, as three cards (Sign-in, Admin app, Sign-up). Each card has its own Edit, Save
 * and Cancel, one card edited at a time; every row is a label on the left and its controls on the right. Display
 * shows the same controls disabled. Fields fixed by the server's configuration are shown locked and never sent.
 * Writes need write on the root folder (`editable`); without it the cards are read only.
 */
@Component({
  selector: 'idp-policy-editor',
  imports: [Combobox, Icon, NgTemplateOutlet, Notice, ObjectChip, Toggle],
  changeDetection: ChangeDetectionStrategy.OnPush,
  styles: [`
    .idp-options { display: flex; flex-direction: row; flex-wrap: wrap; align-items: flex-start; gap: var(--space-3) var(--space-6); }
    .idp-options > .kit-choice { width: auto; }
    .idp-value { display: flex; flex-direction: column; gap: var(--space-4); min-width: 0; }
  `],
  template: `
    <div class="kit-stack">
    <ng-template #head let-sec="sec" let-title="title">
      <div class="kit-card-head">
        <div class="kit-bar-start"><h2>{{ title }}</h2></div>
        <div class="kit-bar-end kit-form-actions">
          @if (editing() === sec) {
            @if (dirty()) { <span class="kit-unsaved">{{ t('admin.policy_editor.unsaved') }}</span> }
            <button type="button" class="kit-btn ghost" [disabled]="busy()" (click)="cancel()">{{ t('admin.common.cancel') }}</button>
            <button type="button" class="kit-btn primary" [disabled]="busy() || !dirty()" (click)="save()">{{ t('admin.common.save') }}</button>
          } @else if (editable() && policy() && editing() === null) {
            <button type="button" class="kit-btn" (click)="startEdit(sec)"><kit-icon name="edit" /> {{ t('admin.common.edit') }}</button>
          }
        </div>
      </div>
    </ng-template>

    <section class="kit-card" [attr.aria-busy]="busy() || null" data-section="sign-in">
      <ng-container *ngTemplateOutlet="head; context: { sec: 'sign-in', title: t('admin.policy.h_sign_in') }" />
      <div class="kit-card-body-padded">
      <div class="kit-fieldset kit-form-section" role="group" [attr.aria-label]="t('admin.policy.h_sign_in')">
        @if (error(); as e) { <kit-notice tone="bad"><span class="kit-visually-hidden">{{ t('admin.policy_editor.error_prefix') }}</span>{{ e }}</kit-notice> }
        @if (notice(); as n) { <kit-notice tone="ok">{{ n }}</kit-notice> }
        @if (policy(); as p) {
          <div class="kit-form-row split">
            <div class="kit-form-label"><span class="kit-label">{{ t('admin.policy_editor.first_factor') }}</span></div>
            <div class="idp-value">
              <kit-toggle [checked]="true" [readonly]="true" [disabled]="true">{{ t('admin.policy_editor.password_always') }}</kit-toggle>
              <kit-toggle [checked]="on('passkey_first_factor')" [readonly]="!isEditing('sign-in') || locked(p, 'passkey_first_factor')" [disabled]="locked(p, 'passkey_first_factor')"
                (changed)="set('passkey_first_factor', $event)">{{ t('admin.policy_editor.passkey_first_factor') }}</kit-toggle>
              @if (locked(p, 'passkey_first_factor')) { <p class="kit-field-hint">{{ t('admin.policy_editor.fixed_by_server') }}</p> }
            </div>
          </div>
          <div class="kit-form-row split">
            <div class="kit-form-label"><span class="kit-label">{{ t('admin.policy_editor.second_factor') }}</span></div>
            <div class="idp-value">
              <kit-toggle [checked]="on('second_factor_required')" [readonly]="!isEditing('sign-in') || locked(p, 'second_factor_required')" [disabled]="locked(p, 'second_factor_required')"
                (changed)="set('second_factor_required', $event)">{{ t('admin.policy_editor.second_factor_required') }}</kit-toggle>
              <fieldset class="kit-fieldset idp-options">
                <legend class="kit-visually-hidden">{{ t('admin.policy_editor.second_factor_methods') }}</legend>
                @for (m of methods; track m) {
                  <label class="kit-choice"><input type="checkbox" [checked]="has('second_factor_methods', m)" [disabled]="!isEditing('sign-in') || locked(p, 'second_factor_methods')" (change)="toggleMethod('second_factor_methods', m)" /><span>{{ methodWord(m) }}</span></label>
                }
              </fieldset>
              <kit-toggle [checked]="on('second_factor_user_verification')" [readonly]="!isEditing('sign-in') || locked(p, 'second_factor_user_verification')" [disabled]="locked(p, 'second_factor_user_verification')"
                (changed)="set('second_factor_user_verification', $event)">{{ t('admin.policy_editor.passkey_counts_with_uv') }}</kit-toggle>
              <kit-toggle [checked]="on('mail_fallback')" [readonly]="!isEditing('sign-in') || locked(p, 'mail_fallback')" [disabled]="locked(p, 'mail_fallback')"
                (changed)="set('mail_fallback', $event)">{{ t('admin.policy_editor.mail_fallback') }}</kit-toggle>
              @if (locked(p, 'second_factor_required') || locked(p, 'second_factor_methods')) { <p class="kit-field-hint">{{ t('admin.policy_editor.fixed_by_server') }}</p> }
            </div>
          </div>
        }
      </div>
      </div>
    </section>

    <section class="kit-card" data-section="admin">
      <ng-container *ngTemplateOutlet="head; context: { sec: 'admin', title: t('admin.policy.h_admin') }" />
      <div class="kit-card-body-padded">
      <div class="kit-fieldset kit-form-section" role="group" [attr.aria-label]="t('admin.policy.h_admin')">
        @if (policy(); as p) {
          <div class="kit-form-row split">
            <div class="kit-form-label"><span class="kit-label">{{ t('admin.policy_editor.second_factor') }}</span></div>
            <div class="idp-value">
              <fieldset class="kit-fieldset idp-options">
                <legend class="kit-visually-hidden">{{ t('admin.policy_editor.second_factor_methods') }}</legend>
                @for (m of methods; track m) {
                  <label class="kit-choice"><input type="checkbox" [checked]="has('admin_second_factor_methods', m)" [disabled]="!isEditing('admin') || locked(p, 'admin_second_factor_methods')" (change)="toggleMethod('admin_second_factor_methods', m)" /><span>{{ methodWord(m) }}</span></label>
                }
              </fieldset>
              <p class="kit-field-hint">{{ t('admin.policy_editor.methods_admin_hint') }}</p>
            </div>
          </div>
          <div class="kit-form-row split">
            <div class="kit-form-label"><span class="kit-label">{{ t('admin.policy.m_passkey') }}</span></div>
            <div class="idp-value">
              <kit-toggle [checked]="on('admin_require_user_verification')" [readonly]="!isEditing('admin') || locked(p, 'admin_require_user_verification')" [disabled]="locked(p, 'admin_require_user_verification')"
                (changed)="set('admin_require_user_verification', $event)">{{ t('admin.policy_editor.admin_passkey_uv') }}</kit-toggle>
              <kit-toggle [checked]="on('admin_refuse_passkey_alone')" [readonly]="!isEditing('admin') || locked(p, 'admin_refuse_passkey_alone')" [disabled]="locked(p, 'admin_refuse_passkey_alone')"
                (changed)="set('admin_refuse_passkey_alone', $event)">{{ t('admin.policy_editor.admin_refuse_passkey') }}</kit-toggle>
            </div>
          </div>
          <div class="kit-form-row split">
            <div class="kit-form-label"><span class="kit-label">{{ t('admin.policy_editor.mailed_code') }}</span></div>
            <div class="idp-value">
              <kit-toggle [checked]="on('admin_refuse_mail_fallback')" [readonly]="!isEditing('admin') || locked(p, 'admin_refuse_mail_fallback')" [disabled]="locked(p, 'admin_refuse_mail_fallback')"
                (changed)="set('admin_refuse_mail_fallback', $event)">{{ t('admin.policy_editor.admin_refuse_mail') }}</kit-toggle>
            </div>
          </div>
        }
      </div>
      </div>
    </section>

    <section class="kit-card" data-section="sign-up">
      <ng-container *ngTemplateOutlet="head; context: { sec: 'sign-up', title: t('admin.policy.h_sign_up') }" />
      <div class="kit-card-body-padded">
      <div class="kit-fieldset kit-form-section" role="group" [attr.aria-label]="t('admin.policy.h_sign_up')">
        @if (policy(); as p) {
          <div class="kit-form-row split">
            <div class="kit-form-label"><span class="kit-label">{{ t('admin.policy.h_sign_up') }}</span></div>
            <div class="idp-value">
              <kit-toggle [checked]="on('allow_signup')" [readonly]="!isEditing('sign-up') || locked(p, 'allow_signup')" [disabled]="locked(p, 'allow_signup')"
                (changed)="set('allow_signup', $event)">{{ t('admin.policy_editor.allow_signup') }}</kit-toggle>
              <kit-toggle [checked]="on('require_approval')" [readonly]="!isEditing('sign-up') || locked(p, 'require_approval')" [disabled]="locked(p, 'require_approval')"
                (changed)="set('require_approval', $event)">{{ t('admin.policy_editor.signups_wait') }}</kit-toggle>
            </div>
          </div>
          <div class="kit-form-row split">
            <div class="kit-form-label">
              <label class="kit-label" for="policy-signup-folder">{{ t('admin.policy_editor.lands_in') }}</label>
              <p class="kit-field-hint">{{ t('admin.policy_editor.signup_folder_hint') }}</p>
            </div>
            <div class="idp-value">
              @if (isEditing('sign-up') && !locked(p, 'signup_folder_id')) {
                <kit-combobox class="kit-search" [label]="t('admin.policy.signup_folder')" inputId="policy-signup-folder" [placeholder]="t('admin.policy_editor.search_folder')"
                  [clearLabel]="t('admin.policy_editor.clear_signup_folder')" [noMatch]="t('admin.policy_editor.no_folder_match')" [minLength]="0" [lookUp]="lookUpFolders" [textOf]="folderText"
                  [(query)]="folderQuery" (picked)="pickFolder($event)" (cleared)="pickFolder(null)" />
              } @else {
                @if (signupFolder(); as f) { <idp-object-chip [obj]="f" /> } @else { <p class="kit-value">{{ folderLabel() }}</p> }
              }
              @if (locked(p, 'signup_folder_id')) { <p class="kit-field-hint">{{ t('admin.policy_editor.fixed_by_server') }}</p> }
            </div>
          </div>
        }
      </div>
      </div>
    </section>
    </div>
  `,
})
export class PolicyEditor implements OnInit {
  private readonly api = inject(ToolsApi);
  /** Whether the caller may change the setting (write on the root folder). */
  readonly editable = input(false);
  protected readonly t = t;
  /** Names of the folders seen so far, by id: the sign-up folder's name is shown, not its id. */
  protected readonly folderNames = signal<Record<string, string>>({});
  protected readonly folderQuery = signal('');
  /** The sign-up folder as an object, shown as a chip; null: the built-in folder, or not loaded. */
  protected readonly signupFolder = signal<ListObj | null>(null);
  protected readonly lookUpFolders = (q: string): Promise<ListObj[]> =>
    this.api.search(q, { kinds: ['folder'], limit: 10 }).then((p) => p.items);
  protected readonly folderText = (o: ListObj) => displayName(o);
  protected readonly methods = METHODS;
  protected readonly policy = signal<Policy | null>(null);
  /** The card being edited: at most one at a time. */
  protected readonly editing = signal<Section | null>(null);
  protected isEditing(sec: Section): boolean {
    return this.editing() === sec;
  }
  /** The draft: the effective values as the reader edits them. */
  protected readonly draft = signal<Record<string, unknown>>({});
  protected readonly busy = signal(false);
  protected readonly error = signal<string | null>(null);
  protected readonly notice = signal<string | null>(null);
  private readonly autoClear = autoClearNotice(this.notice, noticeTone);
  protected readonly dirty = computed(() => Object.keys(this.changed()).length > 0);
  private readonly original = signal<Record<string, unknown>>({});

  ngOnInit(): void {
    void this.load();
  }

  private async load(): Promise<void> {
    try {
      const p = await this.api.policy();
      this.policy.set(p);
      this.original.set({ ...p.effective });
      const id = p.effective.signup_folder_id;
      if (id) {
        const found = await this.api.search('', { ids: [id], kinds: ['folder'], limit: 1 }).catch(() => null);
        const o = found?.items[0];
        if (o) {
          this.folderNames.update((n) => ({ ...n, [id]: displayName(o) }));
          this.signupFolder.set(o);
        }
      }
      this.error.set(null);
    } catch (err) {
      this.error.set(failure(err).message);
    }
  }

  /** The sign-up folder's name for display, or the built-in folder's words when none is set. */
  protected folderLabel(): string {
    const id = (this.editing() ? this.draft()['signup_folder_id'] : this.policy()?.effective.signup_folder_id) as string | null;
    if (!id) return t('admin.policy_editor.builtin_folder');
    return this.folderNames()[id] ?? id;
  }

  protected pickFolder(o: ListObj | null): void {
    if (o) this.folderNames.update((n) => ({ ...n, [o.id]: displayName(o) }));
    this.signupFolder.set(o);
    this.draft.update((d) => ({ ...d, signup_folder_id: o?.id ?? null }));
  }

  protected on(key: keyof PolicyValues): boolean {
    return !!(this.editing() ? this.draft()[key] : this.policy()?.effective[key]);
  }

  protected has(key: MethodsKey, m: SecondFactor): boolean {
    const list = (this.editing() ? this.draft()[key] : this.policy()?.effective[key]) as SecondFactor[] | undefined;
    return !!list?.includes(m);
  }

  protected locked(p: Policy, key: string): boolean {
    return !!p.configured[key as keyof Policy['configured']];
  }

  protected methodWord(m: SecondFactor): string {
    return m === 'totp' ? t('admin.policy.m_totp') : t('admin.policy.m_passkey');
  }

  protected set(key: keyof PolicyValues, v: boolean): void {
    this.draft.update((d) => ({ ...d, [key]: v }));
  }

  protected toggleMethod(key: MethodsKey, m: SecondFactor): void {
    const list = (this.draft()[key] as SecondFactor[] | undefined) ?? [];
    const next = list.includes(m) ? list.filter((x) => x !== m) : [...list, m];
    this.draft.update((d) => ({ ...d, [key]: METHODS.filter((x) => next.includes(x)) }));
  }

  /** The fields whose draft differs from what applies; only these are sent. */
  private changed(): PolicyPatch {
    const out: Record<string, unknown> = {};
    const d = this.draft();
    const o = this.original();
    for (const k of Object.keys(d)) {
      if (JSON.stringify(d[k]) !== JSON.stringify(o[k])) out[k] = d[k];
    }
    return out as PolicyPatch;
  }

  protected startEdit(sec: Section): void {
    this.notice.set(null);
    this.draft.set({ ...this.original() });
    this.editing.set(sec);
  }

  protected cancel(): void {
    this.draft.set({});
    this.editing.set(null);
  }

  protected async save(): Promise<void> {
    const body = this.changed();
    this.busy.set(true);
    this.error.set(null);
    try {
      const p = await this.api.patchPolicy(body);
      this.policy.set(p);
      this.original.set({ ...p.effective });
      this.draft.set({});
      this.editing.set(null);
      this.notice.set(t('admin.policy_editor.saved'));
    } catch (err) {
      this.error.set(failure(err).message);
    } finally {
      this.busy.set(false);
    }
  }
}
