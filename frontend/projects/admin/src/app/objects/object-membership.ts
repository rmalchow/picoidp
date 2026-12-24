import { ChangeDetectionStrategy, Component, ElementRef, input, output, signal, viewChild } from '@angular/core';
import { showDialog } from '@pico/pico-uikit';
import { t } from '../i18n/messages';
import { EXPIRY_PRESETS, ExpiryChoice, ExpiryPreset, expiryAt } from './expiry-presets';

/** The membership a dialog acts on: its group and its user (ids), the name the dialog shows, and the note it keeps. */
export interface MembershipTarget {
  groupId: string;
  userId: string;
  name: string;
  note: string;
}

/** A renewal the person confirmed: the new expiry as an API time. */
export interface MembershipRenewal {
  target: MembershipTarget;
  expiresAt: string | null;
  note: string;
}

/**
 * The two dialogs of a membership list's row menu: Renew (a new expiry counted from now, by preset) and Remove (asks
 * first). The dialogs only ask; the list does the API call when they confirm (`renewed`, `removed`).
 */
@Component({
  selector: 'idp-membership-dialogs',
  imports: [ExpiryChoice],
  changeDetection: ChangeDetectionStrategy.OnPush,
  styles: `
    :host { display: contents; }
    .idp-renew-pick { display: flex; flex-direction: column; gap: var(--space-3); }
    .idp-renew-pick > .kit-label { margin: 0; }
    .kit-dialog-actions { justify-content: flex-end; }
  `,
  template: `
    <dialog #renewDialog class="kit-dialog" aria-labelledby="idp-renew-title">
      <h2 id="idp-renew-title">{{ t('admin.rel.renew_of', { name: target()?.name ?? '' }) }}</h2>
      <div class="idp-renew-pick">
        <span class="kit-label">{{ t('admin.expiry.new_expiry') }}</span>
        <idp-expiry-choice [options]="presets" variant="segments" [label]="t('admin.expiry.new_expiry')" [(value)]="renewPick" />
      </div>
      <div class="kit-dialog-actions">
        <button type="button" class="kit-btn" (click)="renewRef().nativeElement.close()">{{ t('admin.common.cancel') }}</button>
        @if (renewPick()) {
          <button type="button" class="kit-btn primary" (click)="confirmRenew()">{{ t('admin.rel.renew') }}</button>
        }
      </div>
    </dialog>

    <dialog #removeDialog class="kit-dialog" aria-labelledby="idp-remove-title">
      <h2 id="idp-remove-title">{{ removeQuestion() }}</h2>
      <div class="kit-dialog-actions">
        <button type="button" class="kit-btn" (click)="removeRef().nativeElement.close()">{{ t('admin.object_groups.keep') }}</button>
        <button type="button" class="kit-btn danger" (click)="confirmRemove()">{{ t('admin.common.remove') }}</button>
      </div>
    </dialog>
  `,
})
export class MembershipDialogs {
  protected readonly t = t;
  /** The presets a renewal offers: every expiring one. */
  protected readonly presets = EXPIRY_PRESETS;

  /** The question the remove dialog asks, in the list's words. */
  readonly removeQuestion = input.required<string>();
  /** The person confirmed a renewal: the list saves it. */
  readonly renewed = output<MembershipRenewal>();
  /** The person confirmed a removal: the list removes the user from the group. */
  readonly removed = output<MembershipTarget>();

  protected readonly renewRef = viewChild.required<ElementRef<HTMLDialogElement>>('renewDialog');
  protected readonly removeRef = viewChild.required<ElementRef<HTMLDialogElement>>('removeDialog');
  protected readonly target = signal<MembershipTarget | null>(null);
  protected readonly renewPick = signal<ExpiryPreset | null>(null);

  /** Opens the renew dialog for a membership, with no preset chosen. */
  openRenew(target: MembershipTarget): void {
    this.target.set(target);
    this.renewPick.set(null);
    showDialog(this.renewRef().nativeElement);
  }

  /** Opens the remove dialog for a membership. */
  openRemove(target: MembershipTarget): void {
    this.target.set(target);
    showDialog(this.removeRef().nativeElement);
  }

  protected confirmRenew(): void {
    const target = this.target();
    const p = this.renewPick();
    if (!target || !p) return;
    this.renewRef().nativeElement.close();
    this.renewed.emit({ target, expiresAt: expiryAt(p), note: target.note });
  }

  protected confirmRemove(): void {
    const target = this.target();
    if (!target) return;
    this.removeRef().nativeElement.close();
    this.removed.emit(target);
  }
}
