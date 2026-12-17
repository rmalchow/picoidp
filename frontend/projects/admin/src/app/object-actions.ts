import { ChangeDetectionStrategy, Component, ElementRef, Injector, afterNextRender, computed, inject, input, output, signal } from '@angular/core';
import { Icon, apiError } from '@idp/shared';
import { AdminApi, type DirObject, type ListObj } from './admin-api';
import { type Key, T, t } from './i18n';
import { Action, Notices } from './notices';
import { Picker } from './picker';
import { can, displayName } from './rules';

type Mode = 'move' | 'disable' | 'enable' | 'approve';

const CONSEQUENCE: Record<DirObject['kind'], Key> = {
  folder: 'admin.action.consequence_folder',
  user: 'admin.action.consequence_user',
  group: 'admin.action.consequence_group',
  client: 'admin.action.consequence_client',
};

/** The dialogs' accessible names ("Move alice"). */
const LABEL: Record<Mode, Key> = { move: 'admin.action.label_move', disable: 'admin.action.label_disable', enable: 'admin.action.label_enable', approve: 'admin.action.label_approve' };

/**
 * The object header's ⋯ menu (design Decision 8): Disable or Enable a user (with `write`), Move (with
 * `admin`; the destination picked from the tree among folders with `create`) and Delete (with
 * `delete`, confirmed inline in the menu), the others confirmed in a small dialog. An opened dialog (or
 * the inline delete confirmation) takes the focus: its first field or its confirming button; Escape or
 * Cancel closes it and gives the focus back to what opened it.
 */
@Component({
  selector: 'idp-object-actions',
  imports: [Icon, Picker, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '(document:pointerdown)': 'outside($event)', '(keydown.escape)': 'dismiss()' },
  template: `
    @if (canMove() || canDelete() || canDisable()) {
      <span class="idp-pop">
        <button type="button" class="kit-btn icon" aria-haspopup="menu" [attr.aria-expanded]="menu()" [attr.aria-label]="'admin.action.more' | t" [title]="'admin.action.more' | t" (click)="menu.set(!menu()); mode.set(null); confirmDelete.set(false)">
          <kit-icon name="more" />
        </button>
        @if (menu()) {
          <div class="kit-menu" role="menu">
            @if (canDisable()) {
              @if (enabled()) { <button type="button" role="menuitem" (click)="open('disable')"><kit-icon name="ban" /> {{ 'admin.action.disable_menu' | t }}</button> }
              @else { <button type="button" role="menuitem" (click)="open('enable')"><kit-icon name="check" /> {{ 'admin.action.enable_menu' | t }}</button> }
            }
            @if (canMove()) { <button type="button" role="menuitem" (click)="open('move')"><kit-icon name="move" /> {{ 'admin.action.move_menu' | t }}</button> }
            @if (canDelete()) {
              @if (!confirmDelete()) {
                <button type="button" role="menuitem" class="danger" (click)="askDelete()"><kit-icon name="delete" /> {{ 'admin.common.delete' | t }}</button>
              } @else {
                <div class="inline-confirm" role="group" [attr.aria-label]="'admin.action.delete_name' | t: { name: name() }">
                  <p class="hint">{{ consequence() | t }}</p>
                  @if (error(); as e) { <p class="kit-notice bad" role="alert">{{ e }}</p> }
                  <div class="kit-row">
                    <button type="button" class="kit-btn danger confirm" [disabled]="busy()" (click)="remove()"><kit-icon name="delete" /> {{ 'admin.action.confirm_delete' | t }}</button>
                    <button type="button" class="kit-btn ghost" (click)="cancelDelete()">{{ 'admin.common.cancel' | t }}</button>
                  </div>
                </div>
              }
            }
          </div>
        }
        @if (mode(); as m) {
          <div class="kit-menu dialog" role="dialog" [attr.aria-label]="label(m)">
            @if (error(); as e) { <p class="kit-notice bad" role="alert">{{ e }}</p> }
            @if (m === 'disable' || m === 'enable') {
              <p>
                @if (m === 'disable') { <strong>{{ 'admin.action.disable_q' | t: { name: name() } }}</strong> {{ 'admin.action.disable_body' | t }} }
                @else { <strong>{{ 'admin.action.enable_q' | t: { name: name() } }}</strong> {{ (expired() ? 'admin.action.enable_body_expired' : 'admin.action.enable_body') | t }} }
              </p>
              <div class="kit-form-actions">
                <button type="button" [class]="m === 'disable' ? 'danger confirm' : 'primary'" [disabled]="busy()" (click)="setEnabled(m === 'enable')">
                  <kit-icon [name]="m === 'disable' ? 'ban' : 'check'" /> {{ (m === 'disable' ? 'admin.action.disable' : 'admin.action.enable') | t }}
                </button>
                <button type="button" class="kit-btn ghost" (click)="dismiss()">{{ 'admin.common.cancel' | t }}</button>
              </div>
            } @else if (m === 'approve') {
              <p><strong>{{ email() ? ('admin.action.approve_q_email' | t: { name: name(), email: email() }) : ('admin.action.approve_q' | t: { name: name() }) }}</strong> {{ 'admin.action.approve_body' | t }}</p>
              <div class="kit-form-actions">
                <button type="button" class="kit-btn primary" [disabled]="busy()" (click)="approve()"><kit-icon name="check" /> {{ 'admin.action.approve' | t }}</button>
                <button type="button" class="kit-btn ghost" (click)="dismiss()">{{ 'admin.common.cancel' | t }}</button>
              </div>
            } @else if (dest(); as d) {
              <p>@for (p of moveParts(d); track $index) {@if (p.strong) {<strong>{{ p.text }}</strong>} @else {<span>{{ p.text }}</span>}}</p>
              <div class="kit-form-actions">
                <button type="button" class="kit-btn primary" [disabled]="busy()" (click)="move(d)"><kit-icon name="move" /> {{ 'admin.common.move' | t }}</button>
                <button type="button" class="kit-btn ghost" (click)="dest.set(null)">{{ 'admin.action.choose_other' | t }}</button>
                <button type="button" class="kit-btn ghost" (click)="dismiss()">{{ 'admin.common.cancel' | t }}</button>
              </div>
            } @else {
              <p class="title">{{ 'admin.action.move_to' | t: { name: name() } }}</p>
              <idp-picker [label]="'admin.action.search_folders' | t" [kinds]="['folder']" need="create" [refusal]="'admin.action.move_refusal' | t" [browse]="true" [autofocus]="true" (picked)="pick($event)" />
              <div class="kit-form-actions end"><button type="button" class="kit-btn ghost" (click)="dismiss()">{{ 'admin.common.cancel' | t }}</button></div>
            }
          </div>
        }
      </span>
    }
  `,
  styles: `
    .dialog { width: 26rem; max-width: calc(100vw - 2rem); padding: var(--space-4); white-space: normal; }
    .dialog p { margin: 0 0 var(--space-3); }
    .title { font-weight: 600; }
    .inline-confirm { padding: var(--space-2) var(--space-3) var(--space-1); border-top: 1px solid var(--color-border); margin-top: var(--space-1); white-space: normal; }
    .inline-confirm .hint { margin: 0 0 var(--space-2); font-size: var(--font-size-s); color: var(--color-text-muted); }
    .inline-confirm .kit-notice { margin: 0 0 var(--space-2); }
    .inline-confirm .kit-row { display: flex; gap: var(--space-2); justify-content: flex-end; }
    .end { justify-content: flex-end; margin-top: var(--space-3); }
  `,
})
export class ObjectActions {
  private readonly api = inject(AdminApi);
  private readonly notices = inject(Notices);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly injector = inject(Injector);
  /** What had the focus when a dialog opened: it gets it back when the dialog closes. */
  private opener: HTMLElement | null = null;
  readonly obj = input.required<DirObject>();
  readonly changed = output<DirObject>();
  readonly deleted = output<void>();
  protected readonly canMove = computed(() => can(this.obj(), 'admin') && this.obj().folder_id !== null);
  protected readonly canDelete = computed(() => can(this.obj(), 'delete') && this.obj().folder_id !== null);
  protected readonly menu = signal(false);
  /** Delete is confirmed inline, in the menu: Delete turns into Confirm delete | Cancel. */
  protected readonly confirmDelete = signal(false);
  protected readonly mode = signal<Mode | null>(null);
  protected readonly canDisable = computed(() => this.obj().kind === 'user' && can(this.obj(), 'write'));
  protected readonly enabled = computed(() => (this.obj() as { enabled?: boolean }).enabled !== false);
  protected readonly expired = computed(() => {
    const o = this.obj() as { expires_at?: string | null };
    return !!o.expires_at && new Date(o.expires_at).getTime() < Date.now();
  });
  protected readonly email = computed(() => (this.obj() as { email?: string }).email ?? '');
  protected readonly dest = signal<ListObj | null>(null);
  private readonly action = new Action();
  protected readonly busy = this.action.busy;
  protected readonly error = this.action.error;
  protected readonly name = computed(() => displayName(this.obj()));
  protected readonly consequence = computed(() => CONSEQUENCE[this.obj().kind]);

  /** "Move {name} to {folder}?" in the current language, the two names marked strong. */
  protected moveParts(d: ListObj): { text: string; strong: boolean }[] {
    const names: Record<string, string> = { '{name}': this.name(), '{folder}': displayName(d) };
    return t('admin.action.move_q')
      .split(/(\{name\}|\{folder\})/)
      .filter(Boolean)
      .map((s) => (s in names ? { text: names[s], strong: true } : { text: s, strong: false }));
  }

  protected label(m: Mode): string {
    return t(LABEL[m], { name: this.name() });
  }

  /** Opens a dialog; also from the header's state pill (Enable next to "Disabled") and a user's Approve… (user-attrs.ts). */
  open(m: Mode): void {
    // Nothing focused (the page itself, as after a click in Safari): no opener, the ⋯ button gets the focus back.
    const active = document.activeElement instanceof HTMLElement && document.activeElement !== document.body ? document.activeElement : null;
    // Chosen from the ⋯ menu, which closes now: the focus goes back to the ⋯ button.
    this.opener = active && this.host.contains(active) ? this.toggleButton() : active;
    this.menu.set(false);
    this.dest.set(null);
    this.error.set(null);
    this.mode.set(m);
    this.focusInto('.dialog input, .dialog .kit-btn.primary, .dialog .kit-btn.danger.confirm');
  }

  protected askDelete(): void {
    this.confirmDelete.set(true);
    this.error.set(null);
    this.focusInto('.inline-confirm button.confirm');
  }

  protected cancelDelete(): void {
    this.confirmDelete.set(false);
    this.focusInto('[role="menu"] button.danger');
  }

  protected pick(d: ListObj): void {
    this.dest.set(d);
    this.focusInto('.dialog .kit-btn.primary');
  }

  /** Escape or Cancel: closes the menu or dialog and gives the focus back to what opened it. */
  protected dismiss(): void {
    if (this.menu() || this.mode()) this.done();
  }

  /**
   * After the next render, focuses `el`, or the ⋯ button when that render removed it (Approve… or the
   * state pill, gone once the action succeeded), so the focus never falls back to the page.
   */
  private refocus(el: HTMLElement | null): void {
    afterNextRender(() => (el?.isConnected ? el : this.toggleButton())?.focus(), { injector: this.injector });
  }

  protected close(): void {
    this.menu.set(false);
    this.confirmDelete.set(false);
    this.mode.set(null);
  }

  /** Closes the menu or dialog (dismissed, or its action done), the focus going back to what opened it, not lost with it. */
  private done(): void {
    const back = this.mode() ? this.opener : this.toggleButton();
    this.close();
    this.refocus(back);
  }

  private toggleButton(): HTMLElement | null {
    return this.host.querySelector<HTMLElement>('.idp-pop > .kit-btn.icon');
  }

  /** After the next render: focuses the first element matching the selector. */
  private focusInto(selector: string): void {
    afterNextRender(() => this.host.querySelector<HTMLElement>(selector)?.focus(), { injector: this.injector });
  }

  protected outside(e: Event): void {
    if ((this.menu() || this.mode()) && !this.host.contains(e.target as Node)) this.close();
  }

  protected async move(d: ListObj): Promise<void> {
    await this.run(async () => {
      this.changed.emit(await this.api.move(this.obj().id, d.id));
      this.notices.say(t('admin.action.moved', { name: this.name(), folder: displayName(d) }));
    });
  }

  protected async setEnabled(on: boolean): Promise<void> {
    await this.run(async () => {
      this.changed.emit(await this.api.patch(this.obj().id, { enabled: on }));
      this.notices.say(t(on ? 'admin.action.enabled' : 'admin.action.disabled', { name: this.name() }));
    });
  }

  /** Approves a user awaiting approval (self-signup design Decision 16); approved meanwhile: reloaded. */
  protected async approve(): Promise<void> {
    const id = this.obj().id;
    const name = this.name();
    await this.run(async () => {
      try {
        const u = await this.api.approve(id);
        this.changed.emit(u);
        this.notices.say(t(u.active ? 'admin.action.approved_mail' : 'admin.action.approved', { name }));
      } catch (err) {
        if (apiError(err).status !== 409) throw err;
        try {
          this.changed.emit(await this.api.object(id));
        } catch {
          // the notice below still holds; the page shows what it had
        }
        this.notices.say(t('admin.action.not_awaiting', { name }));
      }
    });
  }

  protected async remove(): Promise<void> {
    const name = this.name();
    await this.run(async () => {
      await this.api.remove(this.obj().id);
      this.notices.carry(t('admin.action.deleted', { name }));
      this.deleted.emit();
    });
  }

  private async run(fn: () => Promise<void>): Promise<void> {
    if (await this.action.run(fn)) this.done();
  }
}
