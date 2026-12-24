import { ChangeDetectionStrategy, Component, ElementRef, HostListener, computed, inject, input, output, signal, viewChild } from '@angular/core';
import { DatePipe } from '@angular/common';
import { Combobox, Confirm, Icon, showDialog } from '@pico/pico-uikit';
import { AdminApi, type DirObject, type Factors, type ListObj, type PasskeyInfo } from './admin-api';
import { t } from '../i18n/messages';
import { can, displayName } from './rules';

/** What the pane shows after an action: a tone and a sentence. */
export interface LifecycleNotice {
  tone: 'ok' | 'bad';
  text: string;
}

/**
 * The lifecycle actions of an object, in the page head's action bar: Disable or Enable a user (write), Move (admin, a
 * non-root object), and for a user the credential resets: delete the password (credentials, not the caller's own; the
 * object's password is known to be set), remove the second factors (credentials, with a factor), and remove the
 * picture (write, with a picture). Each one the server answers in place: `changed` carries the object as it now is.
 *
 * Moving asks for the destination folder and then for the object's name, typed: a move changes who can see the object,
 * so it is the strongest confirmation (UI-7). The others use the kit's confirm. No secret is shown or logged here.
 */
@Component({
  selector: 'idp-object-lifecycle',
  imports: [Combobox, Confirm, DatePipe, Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'idp-lifecycle' },
  template: `
    @if (section() === 'actions' && canToggle()) {
      @if (enabled()) {
        <span class="kit-field-hint">{{ disableQuestion() }}</span>
        <kit-confirm [label]="t('admin.action.disable')" icon="ban" [question]="disableQuestion()" [cancelLabel]="t('admin.object_lifecycle.keep')"
          [confirmLabel]="t('admin.action.disable')" [danger]="false" [busy]="busy()" (confirmed)="setEnabled(false)" />
      } @else {
        <span class="kit-field-hint">{{ enableQuestion() }}</span>
        <kit-confirm [label]="t('admin.action.enable')" icon="check" [question]="enableQuestion()" [cancelLabel]="t('admin.object_lifecycle.keep')"
          [confirmLabel]="t('admin.action.enable')" [danger]="false" [busy]="busy()" (confirmed)="setEnabled(true)" />
      }
    }
    @if (section() === 'actions' && canMove()) {
      <button type="button" class="kit-btn" [disabled]="busy()" (click)="openMove()"><kit-icon name="move" /> {{ t('admin.action.move_menu') }}</button>
    }
    @if (section() === 'credentials') {
      <div class="idp-cred-row">
        <div class="idp-cred-text">
          <span class="kit-label">{{ t('admin.object_lifecycle.password_label') }}</span>
          @if (hasPassword()) { <span class="kit-field-hint">{{ t('admin.object_lifecycle.set') }}</span> } @else { <span class="kit-note">{{ t('admin.object_lifecycle.unset') }}</span> }
        </div>
        @if (canDeletePassword()) {
          <span class="idp-row-menu">
            <button type="button" class="kit-btn icon" aria-haspopup="menu" [attr.aria-expanded]="menuOf() === 'password'"
              [attr.aria-label]="t('admin.object_lifecycle.actions_of', { name: t('admin.object_lifecycle.password_label') })" (click)="toggleMenu('password')"><kit-icon name="more" /></button>
            @if (menuOf() === 'password') {
              <div class="kit-menu" role="menu">
                <kit-confirm [label]="t('admin.user.disable_password')" icon="ban" [question]="passwordQuestion()" [cancelLabel]="t('admin.object_lifecycle.keep')"
                  [confirmLabel]="t('admin.action.disable')" [danger]="true" [busy]="busy()" (confirmed)="deletePassword()" />
              </div>
            }
          </span>
        }
      </div>
      <div class="idp-cred-row">
        <div class="idp-cred-text">
          <span class="kit-label">{{ t('admin.object_lifecycle.totp_label') }}</span>
          @if (totp()) { <span class="kit-field-hint">{{ t('admin.object_lifecycle.enrolled_on') }} {{ totpEnrolledAt() | date: 'mediumDate' }}</span> } @else { <span class="kit-note">{{ t('admin.object_lifecycle.unset') }}</span> }
        </div>
        @if (canManage() && totp()) {
          <span class="idp-row-menu">
            <button type="button" class="kit-btn icon" aria-haspopup="menu" [attr.aria-expanded]="menuOf() === 'totp'"
              [attr.aria-label]="t('admin.object_lifecycle.actions_of', { name: t('admin.object_lifecycle.totp_label') })" (click)="toggleMenu('totp')"><kit-icon name="more" /></button>
            @if (menuOf() === 'totp') {
              <div class="kit-menu" role="menu">
                <kit-confirm [label]="t('admin.common.remove')" icon="delete" [question]="totpQuestion()" [cancelLabel]="t('admin.object_lifecycle.keep')"
                  [confirmLabel]="t('admin.common.remove')" [danger]="true" [busy]="busy()" (confirmed)="removeTotp()" />
              </div>
            }
          </span>
        }
      </div>
      @if (canManage()) {
        @for (p of passkeys(); track p.id) {
          <div class="idp-cred-row">
            <div class="idp-cred-text">
              <span class="kit-label">{{ p.name }}</span>
              <span class="kit-field-hint">{{ t('admin.object_lifecycle.enrolled_on') }} {{ p.created_at | date: 'mediumDate' }}</span>
            </div>
            <span class="idp-row-menu">
              <button type="button" class="kit-btn icon" aria-haspopup="menu" [attr.aria-expanded]="menuOf() === p.id"
                [attr.aria-label]="t('admin.object_lifecycle.actions_of', { name: p.name })" (click)="toggleMenu(p.id)"><kit-icon name="more" /></button>
              @if (menuOf() === p.id) {
                <div class="kit-menu" role="menu">
                  <kit-confirm [label]="t('admin.common.remove')" icon="delete" [question]="passkeyQuestion(p)" [cancelLabel]="t('admin.object_lifecycle.keep')"
                    [confirmLabel]="t('admin.common.remove')" [danger]="true" [busy]="busy()" (confirmed)="removePasskey(p)" />
                </div>
              }
            </span>
          </div>
        } @empty {
          <div class="idp-cred-row">
            <div class="idp-cred-text"><span class="kit-label">{{ t('admin.object_lifecycle.passkey_label') }}</span><span class="kit-note">{{ t('admin.object_lifecycle.unset') }}</span></div>
          </div>
        }
      } @else {
        <div class="idp-cred-row">
          <div class="idp-cred-text">
            <span class="kit-label">{{ t('admin.object_lifecycle.passkey_label') }}</span>
            @if (passkeyCount() > 0) { <span class="kit-field-hint">{{ t('admin.object_lifecycle.registered', { count: passkeyCount() }) }}</span> } @else { <span class="kit-note">{{ t('admin.object_lifecycle.unset') }}</span> }
          </div>
        </div>
      }
    }

    @if (section() === 'actions' && canRemovePicture()) {
      <kit-confirm [label]="t('admin.user.remove_picture')" icon="delete" [question]="pictureQuestion()" [cancelLabel]="t('admin.object_lifecycle.keep')"
        [confirmLabel]="t('admin.common.remove')" [danger]="true" [busy]="busy()" (confirmed)="removePicture()" />
    }

    @if (section() === 'actions') {
    <dialog #moveDialog class="kit-dialog" [attr.aria-labelledby]="'idp-move-title'">
      <h2 id="idp-move-title">{{ t('admin.action.label_move', { name: name() }) }}</h2>
      <div class="move-form">
        <div class="kit-form-row split">
          <label class="kit-label" for="idp-move-folder">{{ t('admin.object_lifecycle.destination') }}<span class="kit-required" aria-hidden="true">*</span></label>
          <kit-combobox inputId="idp-move-folder" [label]="t('admin.object_lifecycle.destination')" [placeholder]="t('admin.list.search_folder')"
            [listLabel]="t('admin.title.folder')" [noMatch]="t('admin.object_lifecycle.folder_no_match')" [clearLabel]="t('admin.object_lifecycle.folder_clear')"
            [lookUp]="lookUp" [textOf]="textOf" [(query)]="query" [required]="true" (picked)="destination.set($event)" (cleared)="destination.set(null)" />
        </div>
        <div class="kit-form-row split">
          <label class="kit-label" for="idp-move-typed">{{ t('admin.object_lifecycle.typed_confirm', { name: name() }) }}<span class="kit-required" aria-hidden="true">*</span></label>
          <input id="idp-move-typed" type="text" autocomplete="off" required [value]="typed()" (input)="typed.set(value($event))" />
        </div>
      </div>
      <div class="kit-dialog-actions">
        <button type="button" class="kit-btn" (click)="dialog().nativeElement.close()">{{ t('admin.common.cancel') }}</button>
        <button type="button" class="kit-btn primary" [disabled]="!canConfirmMove() || busy()" (click)="move()">
          <kit-icon name="move" /> {{ t('admin.common.move') }}
        </button>
      </div>
    </dialog>
    }
  `,
  styles: `
    :host { display: contents; }
    /* A credential row: its title and explanation at the left, its action menu at the right, a rule between the rows. */
    .idp-cred-row { display: flex; align-items: center; justify-content: space-between; gap: var(--space-4); padding: var(--space-4) 0; border-top: 1px solid var(--color-border); }
    .idp-cred-row:first-of-type { border-top: 0; padding-top: 0; }
    .idp-cred-text { display: grid; gap: var(--space-1); min-width: 0; }
    .idp-cred-text .kit-field-hint { margin: 0; }
    /* The question inside the actions menu: the sentence above its two buttons. */
    .kit-dialog input { min-width: 0; }
    /* The move form: split rows, one label column. */
    .move-form { display: flex; flex-direction: column; gap: var(--space-3); }
    /* The combobox fills its column, its field and its picked item included (its host is inline by default). */
    .move-form kit-combobox { display: block; width: 100%; min-width: 0; }
    .move-form kit-combobox input { width: 100%; }
    /* The actions sit at the bottom right, Cancel before the primary action. */
    .kit-dialog-actions { justify-content: flex-end; }
  `,
})
export class ObjectLifecycle {
  protected readonly t = t;
  private readonly api = inject(AdminApi);

  /** The object shown, from its page. */
  readonly obj = input.required<DirObject>();
  /** The object as it now is, after an action that changed it. */
  readonly changed = output<DirObject>();
  /** The outcome of an action, for the page's notice area. */
  readonly notice = output<LifecycleNotice>();
  /** Which actions this instance shows: the menu's ('actions') or the Credentials tab's ('credentials'). */
  readonly section = input<'actions' | 'credentials'>('actions');

  protected readonly dialog = viewChild.required<ElementRef<HTMLDialogElement>>('moveDialog');
  protected readonly busy = signal(false);
  /** The credential row whose action menu is open: 'password', 'totp' or a passkey's id. */
  protected readonly menuOf = signal<string | null>(null);
  protected readonly query = signal('');
  protected readonly destination = signal<ListObj | null>(null);
  protected readonly typed = signal('');

  protected readonly name = computed(() => displayName(this.obj()));
  protected readonly enabled = computed(() => (this.obj() as { enabled?: boolean }).enabled !== false);
  protected readonly self = computed(() => this.api.session()?.user.id === this.obj().id);
  protected readonly canToggle = computed(() => this.obj().kind === 'user' && can(this.obj(), 'write'));
  protected readonly canMove = computed(() => can(this.obj(), 'admin') && this.obj().folder_id !== null);
  protected readonly canDeletePassword = computed(() => {
    const hasPassword = (this.obj() as { has_password?: boolean }).has_password;
    return this.obj().kind === 'user' && can(this.obj(), 'credentials') && !this.self() && hasPassword !== false;
  });
  /** Credentials on the user: the details of each factor, and their removal. */
  protected readonly canManage = computed(() => this.obj().kind === 'user' && can(this.obj(), 'credentials'));
  protected readonly hasPassword = computed(() => (this.obj() as { has_password?: boolean }).has_password === true);
  protected readonly factors = computed<Factors | undefined>(() => (this.obj() as { factors?: Factors }).factors);
  protected readonly totp = computed(() => !!this.factors()?.totp);
  protected readonly totpEnrolledAt = computed(() => this.factors()?.totp_enrolled_at ?? null);
  protected readonly passkeys = computed<PasskeyInfo[]>(() => this.factors()?.passkey_list ?? []);
  protected readonly passkeyCount = computed(() => this.factors()?.passkeys ?? 0);
  protected readonly canRemovePicture = computed(() => {
    const o = this.obj();
    return o.kind === 'user' && can(o, 'write') && !!o.avatar_url;
  });
  protected readonly canConfirmMove = computed(() => !!this.destination() && this.typed().trim() === this.name());

  protected readonly disableQuestion = computed(() => t('admin.object_lifecycle.disable_question', { name: this.name() }));
  protected readonly enableQuestion = computed(() => t('admin.object_lifecycle.enable_question', { name: this.name() }));
  protected readonly passwordQuestion = computed(() => t('admin.user.disable_password_q', { name: this.name() }));
  protected readonly totpQuestion = computed(() => t('admin.user.remove_totp_q', { name: this.name() }));
  protected passkeyQuestion(p: PasskeyInfo): string {
    return t('admin.user.remove_passkey_q', { name: this.name(), passkey: p.name });
  }
  protected readonly pictureQuestion = computed(() => t('admin.user.remove_picture_q', { name: this.name() }));

  protected readonly lookUp = (q: string) => this.api.search(q, { kinds: ['folder'], permission: 'create', limit: 10 }).then((p) => p.items);
  protected readonly textOf = (o: ListObj): string => displayName(o);

  protected value(e: Event): string {
    return (e.target as HTMLInputElement).value;
  }

  protected toggleMenu(key: string): void {
    this.menuOf.update((m) => (m === key ? null : key));
  }
  @HostListener('document:click', ['$event'])
  protected closeMenu(e: Event): void {
    if (!(e.target as Element).closest?.('.idp-row-menu')) this.menuOf.set(null);
  }
  /** Opens the move dialog with nothing chosen yet. */
  protected openMove(): void {
    this.destination.set(null);
    this.query.set('');
    this.typed.set('');
    showDialog(this.dialog().nativeElement);
  }

  protected async move(): Promise<void> {
    const d = this.destination();
    if (!d || !this.canConfirmMove()) return;
    const name = this.name();
    const folder = displayName(d);
    this.dialog().nativeElement.close();
    await this.run(async () => {
      this.changed.emit(await this.api.move(this.obj().id, d.id));
      this.notice.emit({ tone: 'ok', text: t('admin.action.moved', { name, folder }) });
    }, t('admin.object_lifecycle.move_failed'));
  }

  protected async setEnabled(on: boolean): Promise<void> {
    const name = this.name();
    await this.run(async () => {
      this.changed.emit(await this.api.patch(this.obj().id, { enabled: on }));
      this.notice.emit({ tone: 'ok', text: on ? t('admin.action.enabled', { name }) : t('admin.action.disabled', { name }) });
    });
  }

  protected async deletePassword(): Promise<void> {
    const name = this.name();
    await this.run(async () => {
      await this.api.deletePassword(this.obj().id);
      this.changed.emit(await this.api.object(this.obj().id));
      this.notice.emit({ tone: 'ok', text: t('admin.user.password_disabled', { name }) });
    });
  }

  protected async removeTotp(): Promise<void> {
    const name = this.name();
    await this.run(async () => {
      await this.api.removeTotp(this.obj().id);
      this.changed.emit(await this.api.object(this.obj().id));
      this.notice.emit({ tone: 'ok', text: t('admin.user.totp_removed', { name }) });
    });
  }

  protected async removePasskey(p: PasskeyInfo): Promise<void> {
    const name = this.name();
    await this.run(async () => {
      await this.api.removePasskey(this.obj().id, p.id);
      this.changed.emit(await this.api.object(this.obj().id));
      this.notice.emit({ tone: 'ok', text: t('admin.user.passkey_removed', { name, passkey: p.name }) });
    });
  }

  protected async removePicture(): Promise<void> {
    const name = this.name();
    await this.run(async () => {
      await this.api.removeAvatar(this.obj().id);
      this.changed.emit(await this.api.object(this.obj().id));
      this.notice.emit({ tone: 'ok', text: t('admin.user.picture_removed', { name }) });
    });
  }

  /** Runs one change: busy while it runs; a failure is said in the notice, never with the request's detail. */
  private async run(fn: () => Promise<void>, failed: string = t('admin.object_lifecycle.failed')): Promise<void> {
    this.busy.set(true);
    try {
      await fn();
    } catch {
      this.notice.emit({ tone: 'bad', text: failed });
    } finally {
      this.busy.set(false);
    }
  }
}
