import { ChangeDetectionStrategy, Component, computed, input, model } from '@angular/core';
import { ImageField, type DropRejection } from '@pico/pico-uikit';
import { type ClientObj } from './admin-api';
import { LogoPicker } from './logo-picker';
import { can } from './rules';
import { t } from '../i18n/messages';

/**
 * A client's app icon, as a control inside the attributes card: the saved icon in display; in edit, an image to pick or
 * drop, and Remove icon. The card's own Edit, Save and Cancel drive it: the picked file and the removal are staged here
 * (two-way `file` and `removing`) and the card sends them on Save. Only `write` on the client may change it.
 */
@Component({
  selector: 'idp-object-client-logo',
  imports: [ImageField, LogoPicker],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kit-image class="idp-icon-picture" size="compact" [src]="removing() ? null : obj().logo_url" [alt]="t('admin.logo.title')" [emptyText]="t('admin.logo.no_logo')"
      [editing]="editing() && canWrite()" [(file)]="file" [label]="t('admin.object_client_logo.label')" [dropLabel]="t('admin.object_client_logo.drop_label')"
      [hint]="t('admin.object_client_logo.hint')" [removePictureLabel]="t('admin.object_client_logo.remove_logo')" (removed)="removing.set(true)" [rejectedText]="rejected" />
    @if (editing() && canWrite()) { <idp-logo-picker (picked)="file.set($event)" /> }
    @if (editing() && obj().logo_url && !removing() && !file()) {
      <button type="button" class="kit-btn ghost" (click)="removing.set(true)">{{ t('admin.object_client_logo.remove_icon') }}</button>
    }
    @if (removing()) { <p class="kit-field-hint">{{ t('admin.object_client_logo.removed_on_save') }}</p> }
  `,
})
export class ObjectClientLogo {
  protected readonly t = t;
  /** The client shown, from the card. */
  readonly obj = input.required<ClientObj>();
  /** The card's edit state. */
  readonly editing = input(false);
  /** The image picked or dropped, uploaded on the card's Save. */
  readonly file = model<File | null>(null);
  /** Whether the icon is to be removed on the card's Save. */
  readonly removing = model(false);

  protected readonly canWrite = computed(() => can(this.obj(), 'write'));
  protected readonly rejected = (r: DropRejection) =>
    r.reason === 'type'
      ? t('admin.object_client_logo.rejected_type', { name: r.name })
      : t('admin.object_client_logo.rejected_size', { name: r.name, limit: r.limit });
}
