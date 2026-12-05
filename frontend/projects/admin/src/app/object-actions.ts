import { ChangeDetectionStrategy, Component, ElementRef, Injector, afterNextRender, computed, inject, input, output, signal } from '@angular/core';
import { Icon, apiError } from '@idp/kit';
import { AdminApi, type DirObject } from './admin-api';
import { Notices } from './notices';
import { Picker } from './picker';
import { can, displayName } from './rules';

type Mode = 'move' | 'disable' | 'enable' | 'approve';

const CONSEQUENCE: Record<DirObject['kind'], string> = {
  folder: 'It must be empty.',
  user: 'Their sessions and sign-ins end.',
  group: 'Its members and access entries go with it.',
  client: 'Applications using it can no longer sign in.',
};

/**
 * The object header's ⋯ menu (design Decision 8): Disable or Enable a user (with `write`), Move (with
 * `admin`; the destination picked from the tree among folders with `create`) and Delete (with
 * `delete`, confirmed inline in the menu), the others confirmed in a small dialog. An opened dialog (or
 * the inline delete confirmation) takes the focus: its first field or its confirming button; Escape or
 * Cancel closes it and gives the focus back to what opened it.
 */
@Component({
  selector: 'idp-object-actions',
  imports: [Icon, Picker],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '(document:pointerdown)': 'outside($event)', '(keydown.escape)': 'dismiss()' },
  template: `
    @if (canMove() || canDelete() || canDisable()) {
      <span class="pop">
        <button type="button" class="icon-btn" aria-haspopup="menu" [attr.aria-expanded]="menu()" aria-label="More actions" title="More actions" (click)="menu.set(!menu()); mode.set(null); confirmDelete.set(false)">
          <idp-icon name="more" />
        </button>
        @if (menu()) {
          <div class="pop-menu" role="menu">
            @if (canDisable()) {
              @if (enabled()) { <button type="button" role="menuitem" (click)="open('disable')"><idp-icon name="ban" /> Disable…</button> }
              @else { <button type="button" role="menuitem" (click)="open('enable')"><idp-icon name="check" /> Enable…</button> }
            }
            @if (canMove()) { <button type="button" role="menuitem" (click)="open('move')"><idp-icon name="move" /> Move…</button> }
            @if (canDelete()) {
              @if (!confirmDelete()) {
                <button type="button" role="menuitem" class="danger" (click)="askDelete()"><idp-icon name="delete" /> Delete</button>
              } @else {
                <div class="inline-confirm" role="group" [attr.aria-label]="'Delete ' + name()">
                  <p class="hint">{{ consequence() }}</p>
                  @if (error(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
                  <div class="row">
                    <button type="button" class="danger confirm" [disabled]="busy()" (click)="remove()"><idp-icon name="delete" /> Confirm delete</button>
                    <button type="button" class="ghost" (click)="cancelDelete()">Cancel</button>
                  </div>
                </div>
              }
            }
          </div>
        }
        @if (mode(); as m) {
          <div class="pop-menu dialog" role="dialog" [attr.aria-label]="label(m)">
            @if (error(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
            @if (m === 'disable' || m === 'enable') {
              <p>
                @if (m === 'disable') { <strong>Disable the user {{ name() }}?</strong> They can no longer sign in, and their sessions end. }
                @else { <strong>Enable the user {{ name() }}?</strong> They can sign in again@if (expired()) {, once their expiry is moved}. }
              </p>
              <div class="kit-form-actions">
                <button type="button" [class]="m === 'disable' ? 'danger confirm' : 'primary'" [disabled]="busy()" (click)="setEnabled(m === 'enable')">
                  <idp-icon [name]="m === 'disable' ? 'ban' : 'check'" /> {{ m === 'disable' ? 'Disable' : 'Enable' }}
                </button>
                <button type="button" class="ghost" (click)="dismiss()">Cancel</button>
              </div>
            } @else if (m === 'approve') {
              <p><strong>Approve {{ name() }}@if (email(); as e) { ({{ e }})}?</strong> They can then sign in to every application that admits their folder.</p>
              <div class="kit-form-actions">
                <button type="button" class="primary" [disabled]="busy()" (click)="approve()"><idp-icon name="check" /> Approve</button>
                <button type="button" class="ghost" (click)="dismiss()">Cancel</button>
              </div>
            } @else if (dest(); as d) {
              <p>Move <strong>{{ name() }}</strong> to <strong>{{ folderName(d) }}</strong>?</p>
              <div class="kit-form-actions">
                <button type="button" class="primary" [disabled]="busy()" (click)="move(d)"><idp-icon name="move" /> Move</button>
                <button type="button" class="ghost" (click)="dest.set(null)">Choose another folder</button>
                <button type="button" class="ghost" (click)="dismiss()">Cancel</button>
              </div>
            } @else {
              <p class="title">Move {{ name() }} to…</p>
              <idp-picker label="Search folders…" [kinds]="['folder']" need="create" refusal="You may not move objects here" [browse]="true" [autofocus]="true" (picked)="pick($event)" />
              <div class="kit-form-actions end"><button type="button" class="ghost" (click)="dismiss()">Cancel</button></div>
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
    .inline-confirm .kit-msg { margin: 0 0 var(--space-2); }
    .inline-confirm .row { display: flex; gap: var(--space-2); justify-content: flex-end; }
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
  protected readonly dest = signal<DirObject | null>(null);
  protected readonly busy = signal(false);
  protected readonly error = signal<string | null>(null);
  protected readonly name = computed(() => displayName(this.obj()));
  protected readonly consequence = computed(() => CONSEQUENCE[this.obj().kind]);

  protected folderName(f: DirObject): string {
    return displayName(f);
  }

  protected label(m: Mode): string {
    return `${m[0].toUpperCase()}${m.slice(1)} ${this.name()}`;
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
    this.focusInto('.dialog input, .dialog button.primary, .dialog button.confirm');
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

  protected pick(d: DirObject): void {
    this.dest.set(d);
    this.focusInto('.dialog button.primary');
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
    return this.host.querySelector<HTMLElement>('.pop > .icon-btn');
  }

  /** After the next render: focuses the first element matching the selector. */
  private focusInto(selector: string): void {
    afterNextRender(() => this.host.querySelector<HTMLElement>(selector)?.focus(), { injector: this.injector });
  }

  protected outside(e: Event): void {
    if ((this.menu() || this.mode()) && !this.host.contains(e.target as Node)) this.close();
  }

  protected async move(d: DirObject): Promise<void> {
    await this.run(async () => {
      this.changed.emit(await this.api.move(this.obj().id, d.id));
      this.notices.say(`Moved ${this.name()} to ${displayName(d)}.`);
    });
  }

  protected async setEnabled(on: boolean): Promise<void> {
    await this.run(async () => {
      this.changed.emit(await this.api.patch(this.obj().id, { enabled: on }));
      this.notices.say(`${on ? 'Enabled' : 'Disabled'} ${this.name()}.`);
    });
  }

  /** Approves a user awaiting approval (self-signup design Decision 16); approved meanwhile: reloaded. */
  protected async approve(): Promise<void> {
    const id = this.obj().id;
    const name = this.name();
    this.notices.clear();
    this.busy.set(true);
    this.error.set(null);
    try {
      const u = await this.api.approve(id);
      this.changed.emit(u);
      this.notices.say(u.active ? `Approved ${name}. They have been sent an email.` : `Approved ${name}.`);
      this.done();
    } catch (err) {
      const e = apiError(err);
      if (e.status !== 409) {
        this.error.set(e.message);
        return;
      }
      try {
        this.changed.emit(await this.api.object(id));
      } catch {
        // the notice below still holds; the page shows what it had
      }
      this.notices.say(`${name} is no longer awaiting approval.`);
      this.done();
    } finally {
      this.busy.set(false);
    }
  }

  protected async remove(): Promise<void> {
    const name = this.name();
    await this.run(async () => {
      await this.api.remove(this.obj().id);
      this.notices.carry(`Deleted ${name}.`);
      this.deleted.emit();
    });
  }

  private async run(fn: () => Promise<void>): Promise<void> {
    this.notices.clear();
    this.busy.set(true);
    this.error.set(null);
    try {
      await fn();
      this.done();
    } catch (err) {
      this.error.set(apiError(err).message);
    } finally {
      this.busy.set(false);
    }
  }
}
