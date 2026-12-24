import { autoClearNotice, noticeTone } from '../notices';
import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, TemplateRef, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Combobox, Confirm, DataCell, DataList, Notice, Toggle, type KitColumn } from '@pico/pico-uikit';
import { AdminApi, type AclEntry, type DirObject, type ListObj, type Permission, type Ref } from './admin-api';
import { type ChipObj, ObjectChip } from './object-chip';
import { displayName, grantable, revocable } from './rules';
import { type AdminKey, t } from '../i18n/messages';

/** The text key of each permission, as a literal so the catalogue can check it. */
const PERMISSION_KEYS = {
  read: 'admin.object_access.perm_read',
  write: 'admin.object_access.perm_write',
  members: 'admin.object_access.perm_members',
  create: 'admin.object_access.perm_create',
  delete: 'admin.common.delete',
  credentials: 'admin.object_access.perm_credentials',
  acl: 'admin.object_access.perm_acl',
  admin: 'admin.object_access.perm_admin',
} satisfies Record<Permission, AdminKey>;

/**
 * The Access tab, the Incoming view: who holds what on this object, and a form to grant a permission. An inherited
 * entry is revoked on its folder, so it has no revoke control here. Revoking asks first.
 */
@Component({
  selector: 'idp-object-access',
  imports: [Combobox, Confirm, DataCell, DataList, NgTemplateOutlet, Notice, ObjectChip, Toggle],
  changeDetection: ChangeDetectionStrategy.OnPush,
  styles: `
    /* The permission and the recursive toggle, one above the other, with room between them. */
    .perm { display: flex; flex-direction: column; align-items: flex-start; gap: var(--space-2); }
    /* The add form reads from the top: its cells start at the same line, whatever their height. */
    .add-row { align-items: start; }
    /* The buttons under the add form, at the bottom right, spanning all the columns. */
    .idp-access-foot { grid-column: 1 / -1; display: flex; justify-content: flex-end; gap: var(--space-2); }
  `,
  template: `
    <section class="kit-card">
      <div class="kit-card-head">
        <div class="kit-bar-start"><h2>{{ t('admin.object_access.incoming_title') }}</h2></div>
        <div class="kit-bar-end"><ng-container *ngTemplateOutlet="switchTpl()"></ng-container></div>
      </div>
      <div class="kit-card-body">
        @if (notice(); as n) { <div class="kit-card-pad"><kit-notice [tone]="n.tone">{{ n.text }}</kit-notice></div> }
        @if (loadError()) { <div class="kit-card-pad"><kit-notice tone="bad">{{ t('admin.object_access.load_failed') }}</kit-notice></div> }
        <kit-data-list [columns]="columns()" [label]="t('admin.pane.access')">
          @for (e of entries(); track e.id) {
            <div class="kit-row kit-data-row" role="row">
              <kit-data-cell [column]="cols().who">
                <idp-object-chip [obj]="chipOf(e.principal)" />
              </kit-data-cell>
              <kit-data-cell [column]="cols().permission">{{ word(e.permission) }}</kit-data-cell>
              <kit-data-cell [column]="cols().scope">
                <idp-object-chip [obj]="chipOf(e.target)" />
              </kit-data-cell>
              <kit-data-cell [column]="cols().revoke">
                @if (revocable(e)) {
                  <span class="kit-row-actions">
                    <kit-confirm [iconOnly]="true" icon="x" [label]="t('admin.object_access.revoke_named', { name: e.principal.name || e.principal.id.slice(0, 8) })"
                      [question]="t('admin.object_access.revoke_question')"
                      [cancelLabel]="t('admin.object_access.keep')" [confirmLabel]="t('admin.access.revoke')" (confirmed)="revoke(e)" />
                  </span>
                }
              </kit-data-cell>
            </div>
          } @empty {
            @if (!loading()) { <div class="kit-empty sm"><p>{{ t('admin.object_access.none') }}</p></div> }
          }
          @if (grantable().length) {
            <div class="kit-row kit-data-row add-row" role="row">
              <kit-data-cell [column]="cols().who">
                @if (picked(); as who) {
                  <idp-object-chip [obj]="who" />
                } @else {
                  <kit-combobox inputId="grant-who" [label]="t('admin.access.who')" [placeholder]="t('admin.object_access.principal_placeholder')" [listLabel]="t('admin.object_access.matches')"
                    [noMatch]="t('admin.rel.nothing_matches')" [clearLabel]="t('admin.ffield.clear_title')" [lookUp]="lookUp" [textOf]="textOf" [minLength]="0" [(query)]="query"
                    (picked)="picked.set($event)" (cleared)="picked.set(null)" />
                }
              </kit-data-cell>
              <kit-data-cell [column]="cols().permission">
                <div class="perm">
                  <select [attr.aria-label]="t('admin.object_access.permission')" [value]="permission()" (change)="permission.set(value($event))">
                    @for (p of grantable(); track p) {
                      <option [value]="p">{{ word(p) }}</option>
                    }
                  </select>
                  @if (obj().kind === 'folder') {
                    <kit-toggle [checked]="recursive()" (changed)="recursive.set($event)">{{ t('admin.object_access.recursive') }}</kit-toggle>
                  }
                </div>
              </kit-data-cell>
              <kit-data-cell [column]="cols().scope"><idp-object-chip [obj]="obj()" /></kit-data-cell>
              <kit-data-cell [column]="cols().revoke"></kit-data-cell>
            </div>
            @if (picked()) {
              <div class="kit-row kit-data-row add-row" role="row">
                <div class="idp-access-foot kit-form-foot">
                  <button type="button" class="kit-btn ghost" [disabled]="busy()" (click)="cancelGrant()">{{ t('admin.common.cancel') }}</button>
                  <button type="button" class="kit-btn primary" [disabled]="busy()" (click)="grant()">{{ t('admin.object_access.grant') }}</button>
                </div>
              </div>
            }
          }
        </kit-data-list>
      </div>
    </section>

  `,
})
export class ObjectAccess {
  protected readonly t = t;
  /** The columns, their labels in the current language. */
  protected readonly cols = computed(() => ({
    who: { key: 'who', label: t('admin.access.who'), width: 'minmax(12rem, 5fr)' } satisfies KitColumn,
    permission: { key: 'permission', label: t('admin.object_access.permission'), width: 'minmax(8rem, 2fr)' } satisfies KitColumn,
    scope: { key: 'scope', label: t('admin.object_access.scope'), width: 'minmax(12rem, 5fr)' } satisfies KitColumn,
    revoke: { key: 'revoke', label: '', width: '2.5rem', align: 'end' } satisfies KitColumn,
  }));
  protected readonly columns = computed<KitColumn[]>(() => {
    const c = this.cols();
    return [c.who, c.permission, c.scope, c.revoke];
  });
  private readonly api = inject(AdminApi);

  /** The object shown, from its page. */
  readonly obj = input.required<DirObject>();
  /** The Incoming / Outgoing switch, shown at the header's right (the page provides it). */
  readonly switchTpl = input<TemplateRef<unknown> | null>(null);

  protected readonly entries = signal<AclEntry[]>([]);
  protected readonly loading = signal(true);
  protected readonly loadError = signal(false);
  protected readonly notice = signal<{ tone: 'ok' | 'bad'; text: string } | null>(null);
  private readonly autoClear = autoClearNotice(this.notice, noticeTone);
  protected readonly grantable = computed(() => grantable(this.obj()));
  protected readonly query = signal('');
  protected readonly picked = signal<ListObj | null>(null);
  protected readonly permission = signal<Permission>('read');
  protected readonly recursive = signal(false);
  protected readonly busy = signal(false);

  protected readonly lookUp = (q: string) => this.api.search(q, { limit: 10 }).then((p) => p.items);
  protected readonly textOf = (o: ListObj): string => displayName(o);

  constructor() {
    effect(() => {
      const id = this.obj().id;
      untracked(() => void this.load(id));
    });
  }

  private async load(id: string): Promise<void> {
    this.loading.set(true);
    this.loadError.set(false);
    try {
      const items = await this.api.acl(id);
      if (id === this.obj().id) this.entries.set(items);
    } catch {
      this.loadError.set(true);
    } finally {
      this.loading.set(false);
    }
  }

  protected revocable(e: AclEntry): boolean {
    return revocable(e);
  }

  /** A reference as the chip shows it: an entry's principal or target, as a user when its kind is not sent. */
  protected chipOf(r: Ref): ChipObj {
    return { ...r, kind: r.kind ?? 'user' };
  }

  /** A permission's name in the current language. */
  protected word(p: Permission): string {
    return t(PERMISSION_KEYS[p]);
  }

  protected value(e: Event): Permission {
    return (e.target as HTMLSelectElement).value as Permission;
  }

  /** Drops the picked principal, so the add row goes back to the search. */
  protected cancelGrant(): void {
    this.picked.set(null);
    this.query.set('');
  }

  protected async grant(): Promise<void> {
    const who = this.picked();
    if (!who || this.busy()) return;
    this.busy.set(true);
    try {
      // "Also below" is a folder's: an object has nothing below it.
      await this.api.grant(this.obj().id, who.id, this.permission(), this.recursive() && this.obj().kind === 'folder');
      this.picked.set(null);
      this.query.set('');
      this.notice.set({ tone: 'ok', text: t('admin.object_access.granted', { name: displayName(who), permission: this.word(this.permission()) }) });
      await this.load(this.obj().id);
    } catch {
      this.notice.set({ tone: 'bad', text: t('admin.object_access.grant_failed') });
    } finally {
      this.busy.set(false);
    }
  }

  protected async revoke(e: AclEntry): Promise<void> {
    try {
      await this.api.revoke(this.obj().id, e.id);
      this.notice.set({ tone: 'ok', text: t('admin.object_access.revoked') });
      await this.load(this.obj().id);
    } catch {
      this.notice.set({ tone: 'bad', text: t('admin.object_access.revoke_failed') });
    }
  }

}
