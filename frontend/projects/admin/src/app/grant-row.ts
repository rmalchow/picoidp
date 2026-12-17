import { ChangeDetectionStrategy, Component, ElementRef, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { Icon, Toggle, apiError } from '@idp/shared';
import { AdminApi, type DirObject, type ListObj, type Permission, type Ref } from './admin-api';
import { Chip } from './chip';
import { Notices } from './notices';
import { type Key, T, t } from './i18n';
import { Picker } from './picker';
import { type AccessView, PERMISSIONS, displayName, grantable, includedBy, toGrant, words } from './rules';

/**
 * The grant form as the last row of the Access grid (design Decision 10), aligned to its columns: the
 * object stands fixed on its side from the start — the target (right) in Incoming, the principal (left)
 * in Outgoing — and the other side is picked: a user, group or folder as principal, an object with `acl`
 * as target. Grant stays disabled until the entry is valid (problem()). Several permissions at once,
 * one POST each, each refusal reported.
 */
@Component({
  selector: 'idp-grant-row',
  imports: [Chip, Icon, Picker, T, Toggle],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'idp-acl-row idp-acl-grant', '(document:pointerdown)': 'outside($event)', '(keydown.escape)': 'choosing.set(false)' },
  template: `
    <div class="idp-acl-who">
      @if (view() === 'outgoing') {
        <idp-chip [obj]="obj()" [link]="false"><span class="kit-pill">{{ thisKind(obj().kind) | t }}</span></idp-chip>
      } @else if (other(); as o) {
        <idp-chip [obj]="o" [link]="false" />
        <button type="button" class="kit-btn icon" [title]="'admin.grant.pick_another' | t" [attr.aria-label]="'admin.grant.pick_another_of' | t: { name: name(o) }" (click)="unpick()"><kit-icon name="x" /></button>
      } @else {
        <idp-picker [label]="'admin.grant.to_label' | t" [placeholder]="'admin.grant.to_placeholder' | t" [kinds]="['user', 'group', 'folder']" [browsable]="false" (picked)="pick($event)" />
      }
    </div>
    <div class="idp-acl-may perms-cell">
      <span class="idp-pop">
        <button type="button" class="perm-btn" aria-haspopup="true" [attr.aria-expanded]="choosing()" [disabled]="!target()" (click)="choosing.set(!choosing())">
          <span>{{ ticked().length ? words(ticked()) : ('admin.grant.permissions' | t) }}</span>
          <kit-icon name="chevron-down" />
        </button>
        @if (choosing()) {
          <div class="kit-menu perms" role="group" [attr.aria-label]="'admin.grant.permissions' | t">
            @for (x of choices(); track x.p) {
              <label class="perm-opt" [class.implied]="!!includedBy(x.p, ticked())">
                <input type="checkbox" [checked]="ticked().includes(x.p)" [disabled]="!!includedBy(x.p, ticked())" (change)="tick(x.p, $event)" />
                <span>
                  <strong>{{ x.p }}</strong><span class="muted">{{ x.meaning }}</span>
                  @if (includedBy(x.p, ticked()); as by) { <em class="muted">{{ 'admin.grant.included_in' | t: { by } }}</em> }
                  @else if (x.includes) { <span class="muted"> · {{ x.includes }}</span> }
                </span>
              </label>
            } @empty {
              <p class="muted">{{ 'admin.grant.nothing' | t }}</p>
            }
          </div>
        }
      </span>
      @if (target()?.kind === 'folder') {
        <kit-toggle [checked]="recursive()" (changed)="recursive.set($event)">{{ 'admin.access.everything_below' | t }}</kit-toggle>
      }
    </div>
    <div class="idp-acl-arrow"><kit-icon name="arrow-right" /></div>
    <div class="idp-acl-on">
      @if (view() === 'incoming') {
        <idp-chip [obj]="obj()" [link]="false"><span class="kit-pill">{{ thisKind(obj().kind) | t }}</span></idp-chip>
      } @else if (other(); as o) {
        <idp-chip [obj]="o" [link]="false" />
        <button type="button" class="kit-btn icon" [title]="'admin.grant.pick_another' | t" [attr.aria-label]="'admin.grant.pick_another_of' | t: { name: name(o) }" (click)="unpick()"><kit-icon name="x" /></button>
      } @else {
        <idp-picker [label]="'admin.grant.on_label' | t" [placeholder]="'admin.grant.on_placeholder' | t" [kinds]="['folder', 'user', 'group', 'client']" need="acl" [browsable]="false"
          [refusal]="'admin.grant.refusal' | t" [emptyText]="'admin.grant.on_empty' | t" (picked)="pick($event)" />
      }
    </div>
    <div class="idp-acl-act"></div>
    @if (other() || ticked().length || errors().length) {
      <div class="kit-form-foot grant-foot">
        @for (e of errors(); track e) { <p class="kit-field-error">{{ e }}</p> }
        @if (problem(); as p) { <p class="muted hint">{{ p }}</p> }
        <button type="button" class="kit-btn ghost" (click)="reset()">{{ 'admin.common.cancel' | t }}</button>
        <button type="button" class="kit-btn primary" [disabled]="busy() || !!problem()" (click)="grant()">
          <kit-icon name="plus" /> {{ 'admin.grant.grant' | t }}
        </button>
      </div>
    }
  `,
  styles: `
    :host { row-gap: var(--space-2); align-items: start; }
    .idp-acl-who idp-picker, .idp-acl-on idp-picker { flex: 1 1 auto; }
    .hint { margin: 0 auto 0 0; font-size: var(--font-size-s); }
    .perms-cell { flex-direction: column; align-items: stretch; }
    .perm-btn { justify-content: space-between; width: 100%; font-weight: 400; }
    .perm-btn span { overflow: hidden; text-overflow: ellipsis; }
    .perms { left: 0; right: auto; width: 24rem; max-width: calc(100vw - 2rem); padding: var(--space-2); }
    .perm-opt { display: flex; gap: var(--space-2); align-items: flex-start; margin: 0; padding: var(--space-2); border-radius: var(--radius-m); color: var(--color-text); font-size: var(--font-size-s); font-weight: 400; cursor: pointer; }
    .perm-opt:hover { background: var(--color-surface-hover); }
    .perm-opt input { margin-top: 0.2rem; }
    .perm-opt strong { display: block; font-weight: 600; }
    .perm-opt.implied { color: var(--color-text-muted); cursor: default; }
    .grant-foot { grid-column: 1 / -1; }
    @media (max-width: 48rem) { .grant-foot { grid-area: auto; grid-column: 1 / -1; } }
  `,
})
export class GrantRow {
  protected readonly words = words;
  private readonly api = inject(AdminApi);
  private readonly notices = inject(Notices);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  readonly obj = input.required<DirObject>();
  readonly view = input.required<AccessView>();
  readonly granted = output<void>();
  /** The picked side: the principal (Incoming) or the target (Outgoing). */
  protected readonly other = signal<ListObj | null>(null);
  protected readonly ticked = signal<Permission[]>([]);
  protected readonly recursive = signal(false);
  protected readonly choosing = signal(false);
  protected readonly busy = signal(false);
  protected readonly errors = signal<string[]>([]);
  protected readonly includedBy = includedBy;
  /** "this folder", "this user", …: the object's own side, by kind. */
  protected thisKind(kind: string): Key {
    return `admin.access.this_${kind}` as Key;
  }
  protected readonly principal = computed<Ref | null>(() => (this.view() === 'incoming' ? this.other() : this.obj()));
  protected readonly target = computed<ListObj | null>(() => (this.view() === 'incoming' ? this.obj() : this.other()));
  /** Why the entry cannot be granted yet; null when it is a valid ACL entry. */
  protected readonly problem = computed<string | null>(() => {
    const p = this.principal();
    const o = this.target();
    if (!p || !o) return t(this.view() === 'incoming' ? 'admin.grant.pick_whom' : 'admin.grant.pick_what');
    if (p.kind === 'client') return t('admin.grant.no_client');
    const ok = grantable(o);
    if (!ok.length) return t('admin.grant.nothing_on', { name: displayName(o) });
    if (!this.ticked().length) return t('admin.grant.pick_one');
    if (this.ticked().some((x) => !ok.includes(x))) return t('admin.grant.may_not', { permissions: words(this.ticked().filter((x) => !ok.includes(x))), name: displayName(o) });
    if (this.recursive() && o.kind !== 'folder') return t('admin.grant.folder_only');
    return null;
  });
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

  protected name(o: Ref): string {
    return displayName(o);
  }

  protected unpick(): void {
    this.other.set(null);
    this.errors.set([]);
    if (this.view() === 'outgoing') {
      this.ticked.set([]);
      this.choosing.set(false);
    }
  }

  protected checked(e: Event): boolean {
    return (e.target as HTMLInputElement).checked;
  }

  protected pick(o: ListObj): void {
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
    if (!principal || !target || this.problem()) return;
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
        t(recursive ? 'admin.grant.granted_below' : 'admin.grant.granted', { permissions: words(done), target: displayName(target), principal: displayName(principal) }),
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
