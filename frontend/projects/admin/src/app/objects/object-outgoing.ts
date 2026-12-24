import { autoClearNotice, noticeTone } from '../notices';
import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, TemplateRef, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Confirm, DataCell, DataList, Notice, type KitColumn } from '@pico/pico-uikit';
import { AdminApi, type AclEntry, type DirObject, type Permission, type Ref } from './admin-api';
import { type AdminKey, t } from '../i18n/messages';
import { type ChipObj, ObjectChip } from './object-chip';
import { revocable } from './rules';

/** The word of each permission in the list. */
const PERMISSION_KEYS: Record<Permission, AdminKey> = {
  read: 'admin.object_outgoing.perm_read',
  write: 'admin.object_outgoing.perm_write',
  members: 'admin.object_outgoing.perm_members',
  create: 'admin.object_outgoing.perm_create',
  delete: 'admin.common.delete',
  credentials: 'admin.object_outgoing.perm_credentials',
  acl: 'admin.object_outgoing.perm_acl',
  admin: 'admin.object_outgoing.perm_admin',
};

/**
 * The Outgoing view of the Access tab: the entries that name this object as the principal, on the objects whose access
 * the caller manages. Each row says where the permission applies. Revoking asks first; an inherited entry has no
 * revoke control (it is revoked on its folder).
 */
@Component({
  selector: 'idp-object-outgoing',
  imports: [Confirm, DataCell, DataList, NgTemplateOutlet, Notice, ObjectChip],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section class="kit-card">
      <div class="kit-card-head">
        <div class="kit-bar-start"><h2>{{ t('admin.object_outgoing.title') }}</h2></div>
        <div class="kit-bar-end"><ng-container *ngTemplateOutlet="switchTpl()"></ng-container></div>
      </div>
      <div class="kit-card-body">
        @if (notice(); as n) { <div class="kit-card-pad"><kit-notice [tone]="n.tone">{{ n.text }}</kit-notice></div> }
        @if (loadError()) { <div class="kit-card-pad"><kit-notice tone="bad">{{ t('admin.object_outgoing.load_failed') }}</kit-notice></div> }
        <kit-data-list [columns]="columns()" [label]="t('admin.object_outgoing.table_label')">
          @for (e of entries(); track e.id) {
            <div class="kit-row kit-data-row" role="row">
              <kit-data-cell [column]="cols().on"><idp-object-chip [obj]="chipOf(e.target)" /></kit-data-cell>
              <kit-data-cell [column]="cols().permission">{{ permissionWord(e.permission) }}</kit-data-cell>
              <kit-data-cell [column]="cols().scope"><idp-object-chip [obj]="scopeOf(e)" /></kit-data-cell>
              <kit-data-cell [column]="cols().revoke">
                @if (revocable(e)) {
                  <span class="kit-row-actions">
                    <kit-confirm [iconOnly]="true" [label]="t('admin.object_outgoing.revoke_name', { name: targetName(e) })"
                      [question]="t('admin.object_outgoing.revoke_question')" [cancelLabel]="t('admin.object_outgoing.keep')"
                      [confirmLabel]="t('admin.access.revoke')" (confirmed)="revoke(e)" />
                  </span>
                }
              </kit-data-cell>
            </div>
          } @empty {
            @if (!loading()) { <div class="kit-empty sm"><p>{{ t('admin.object_outgoing.none') }}</p></div> }
          }
        </kit-data-list>
      </div>
    </section>
  `,
})
export class ObjectOutgoing {
  protected readonly t = t;
  protected readonly cols = computed(() => ({
    on: { key: 'on', label: t('admin.access.on'), width: 'minmax(10rem, 5fr)' } satisfies KitColumn,
    permission: { key: 'permission', label: t('admin.object_outgoing.permission'), width: 'minmax(8rem, 2fr)' } satisfies KitColumn,
    scope: { key: 'scope', label: t('admin.object_outgoing.scope'), width: 'minmax(10rem, 5fr)' } satisfies KitColumn,
    revoke: { key: 'revoke', label: '', width: '2.5rem', align: 'end' } satisfies KitColumn,
  }));
  protected readonly columns = computed<KitColumn[]>(() => [this.cols().on, this.cols().permission, this.cols().scope, this.cols().revoke]);
  private readonly api = inject(AdminApi);

  /** The object shown, from its page: the principal of the entries listed. */
  readonly obj = input.required<DirObject>();
  /** The Incoming / Outgoing switch, shown at the header's right (the page provides it). */
  readonly switchTpl = input<TemplateRef<unknown> | null>(null);

  protected readonly entries = signal<AclEntry[]>([]);
  protected readonly loading = signal(true);
  protected readonly loadError = signal(false);
  protected readonly notice = signal<{ tone: 'ok' | 'bad'; text: string } | null>(null);
  private readonly autoClear = autoClearNotice(this.notice, noticeTone);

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
      const items = await this.api.principalAcl(id);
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

  /** The object the entry applies to, by its name (a folder root is shown as the directory). */
  protected targetName(e: AclEntry): string {
    return e.target.name ?? e.target.id.slice(0, 8);
  }

  /** A reference as the chip shows it, as a user when its kind is not sent. */
  protected chipOf(r: Ref): ChipObj {
    return { ...r, kind: r.kind ?? 'user' };
  }

  /** Where the permission applies: the folder an inherited entry comes from, else the target itself. */
  protected scopeOf(e: AclEntry): ChipObj {
    const from = e.inherited ? e.target.path?.at(-1) : undefined;
    return from ? { id: from.id, name: from.name, kind: 'folder' } : this.chipOf(e.target);
  }

  /** A permission as the list words it. */
  protected permissionWord(p: Permission): string {
    return t(PERMISSION_KEYS[p]);
  }

  protected async revoke(e: AclEntry): Promise<void> {
    try {
      await this.api.revoke(e.target.id, e.id);
      this.notice.set({ tone: 'ok', text: t('admin.object_outgoing.revoked') });
      await this.load(this.obj().id);
    } catch {
      this.notice.set({ tone: 'bad', text: t('admin.object_outgoing.revoke_failed') });
    }
  }
}
