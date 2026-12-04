import { ChangeDetectionStrategy, Component, ElementRef, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { Icon, Toggle, apiError } from '@idp/kit';
import { AdminApi, type DirObject, type Permission, type Ref } from './admin-api';
import { Chip } from './chip';
import { Notices } from './notices';
import { Picker } from './picker';
import { type AccessView, PERMISSIONS, displayName, grantable, includedBy, toGrant, words } from './rules';

/**
 * The grant form as the last row of the Access grid (design Decision 10), an add row: first only the
 * pick — Incoming fixes the target to the object and picks the principal; Outgoing fixes the principal
 * and picks a target among objects with `acl` — then permissions, Cancel and Grant. Several permissions
 * at once, one POST each, each refusal reported.
 */
@Component({
  selector: 'idp-grant-row',
  imports: [Chip, Icon, Picker, Toggle],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'acl-row acl-grant', '(document:pointerdown)': 'outside($event)', '(keydown.escape)': 'choosing.set(false)' },
  template: `
    @if (!other()) {
      <div class="grant-pick">
        @if (view() === 'incoming') {
          <idp-picker label="Grant to a user, group or folder" placeholder="Add…" [kinds]="['user', 'group', 'folder']" [browsable]="false" (picked)="pick($event)" />
        } @else {
          <idp-picker label="Grant on a folder, user, group or client" placeholder="Add…" [kinds]="['folder', 'user', 'group', 'client']" need="acl" [browsable]="false"
            refusal="You do not administer access here" emptyText="Nothing whose access you administer." (picked)="pick($event)" />
        }
      </div>
    } @else {
      <div class="acl-who">
        @if (view() === 'incoming') { <idp-chip [obj]="other()!" [link]="false" /> } @else { <span class="acl-self">directly</span> }
      </div>
      <div class="acl-may perms-cell">
        <span class="pop">
          <button type="button" class="perm-btn" aria-haspopup="true" [attr.aria-expanded]="choosing()" (click)="choosing.set(!choosing())">
            <span>{{ ticked().length ? ticked().join(', ') : 'Permissions' }}</span>
            <idp-icon name="chevron-down" />
          </button>
          @if (choosing()) {
            <div class="pop-menu perms" role="group" aria-label="Permissions">
              @for (x of choices(); track x.p) {
                <label class="perm-opt" [class.implied]="!!includedBy(x.p, ticked())">
                  <input type="checkbox" [checked]="ticked().includes(x.p)" [disabled]="!!includedBy(x.p, ticked())" (change)="tick(x.p, $event)" />
                  <span>
                    <strong>{{ x.p }}</strong><span class="muted">{{ x.meaning }}</span>
                    @if (includedBy(x.p, ticked()); as by) { <em class="muted"> · included in {{ by }}</em> }
                    @else if (x.includes) { <span class="muted"> · {{ x.includes }}</span> }
                  </span>
                </label>
              } @empty {
                <p class="muted">You may not grant anything here.</p>
              }
            </div>
          }
        </span>
        @if (target()?.kind === 'folder') {
          <idp-toggle [checked]="recursive()" (changed)="recursive.set($event)">Also everything below</idp-toggle>
        }
      </div>
      <div class="acl-arrow"><idp-icon name="arrow-right" /></div>
      <div class="acl-on">
        @if (view() === 'outgoing') { <idp-chip [obj]="other()!" [link]="false" /> } @else { <span class="acl-self">this {{ obj().kind }}</span> }
      </div>
      <div class="acl-act"></div>
      <div class="form-foot grant-foot">
        @for (e of errors(); track e) { <p class="kit-field-error">{{ e }}</p> }
        <button type="button" class="ghost" (click)="reset()">Cancel</button>
        <button type="button" class="primary" [disabled]="busy() || !ticked().length" (click)="grant()">
          <idp-icon name="plus" /> Grant
        </button>
      </div>
    }
  `,
  styles: `
    :host { row-gap: var(--space-2); align-items: start; }
    .grant-pick { grid-column: 1 / -1; max-width: 28rem; }
    .perms-cell { flex-direction: column; align-items: stretch; }
    .perm-btn { justify-content: space-between; width: 100%; font-weight: 400; }
    .perm-btn span { overflow: hidden; text-overflow: ellipsis; }
    .perms { left: 0; right: auto; width: 24rem; max-width: calc(100vw - 2rem); padding: var(--space-2); }
    .perm-opt { display: flex; gap: var(--space-2); align-items: flex-start; margin: 0; padding: var(--space-2); border-radius: var(--radius-m); color: var(--color-text); font-size: var(--font-size-s); font-weight: 400; cursor: pointer; }
    .perm-opt:hover { background: var(--color-surface-hover); }
    .perm-opt input { margin-top: 0.2rem; }
    .perm-opt strong { display: block; font-weight: 600; }
    .perm-opt.implied { opacity: 0.55; cursor: default; }
    .grant-foot { grid-column: 1 / -1; }
    @media (max-width: 48rem) { .grant-foot, .grant-pick { grid-area: auto; grid-column: 1 / -1; } }
  `,
})
export class GrantRow {
  private readonly api = inject(AdminApi);
  private readonly notices = inject(Notices);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  readonly obj = input.required<DirObject>();
  readonly view = input.required<AccessView>();
  readonly granted = output<void>();
  /** The picked side: the principal (Incoming) or the target (Outgoing). */
  protected readonly other = signal<DirObject | null>(null);
  protected readonly ticked = signal<Permission[]>([]);
  protected readonly recursive = signal(false);
  protected readonly choosing = signal(false);
  protected readonly busy = signal(false);
  protected readonly errors = signal<string[]>([]);
  protected readonly includedBy = includedBy;
  protected readonly principal = computed<Ref | null>(() => (this.view() === 'incoming' ? this.other() : this.obj()));
  protected readonly target = computed<DirObject | null>(() => (this.view() === 'incoming' ? this.obj() : this.other()));
  protected readonly choices = computed(() => {
    const t = this.target();
    const ok = t ? grantable(t) : [];
    return PERMISSIONS.filter((x) => ok.includes(x.p));
  });

  constructor() {
    effect(() => {
      this.obj();
      this.view();
      untracked(() => this.reset());
    });
  }

  protected reset(): void {
    this.other.set(null);
    this.ticked.set([]);
    this.recursive.set(this.view() === 'incoming' && this.obj().kind === 'folder');
    this.choosing.set(false);
    this.errors.set([]);
  }

  protected checked(e: Event): boolean {
    return (e.target as HTMLInputElement).checked;
  }

  protected pick(o: DirObject): void {
    this.other.set(o);
    if (this.view() === 'outgoing') {
      const ok = grantable(o);
      this.ticked.update((t) => t.filter((p) => ok.includes(p)));
      this.recursive.set(o.kind === 'folder');
    }
  }

  protected tick(p: Permission, e: Event): void {
    const on = this.checked(e);
    this.ticked.update((t) => (on ? [...t.filter((x) => x !== p), p] : t.filter((x) => x !== p)));
  }

  protected outside(e: Event): void {
    if (this.choosing() && !this.host.querySelector('.perms-cell')?.contains(e.target as Node)) this.choosing.set(false);
  }

  protected async grant(): Promise<void> {
    const principal = this.principal();
    const target = this.target();
    if (!principal || !target) return;
    const perms = toGrant(this.ticked());
    const recursive = target.kind === 'folder' && this.recursive();
    this.notices.clear();
    this.choosing.set(false);
    this.busy.set(true);
    this.errors.set([]);
    const done: Permission[] = [];
    const failed: string[] = [];
    for (const p of perms) {
      try {
        await this.api.grant(target.id, principal.id, p, recursive);
        done.push(p);
      } catch (err) {
        failed.push(`${p}: ${apiError(err).message}`);
      }
    }
    this.busy.set(false);
    if (done.length) {
      this.notices.say(
        `Granted ${words(done)}${recursive ? ' (and below)' : ''} on ${displayName(target)} to ${displayName(principal)}.`,
      );
      this.granted.emit();
    }
    if (failed.length) {
      this.errors.set(failed);
      this.ticked.update((t) => t.filter((p) => !done.includes(p)));
    } else {
      this.reset();
    }
  }
}
