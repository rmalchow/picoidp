import { ChangeDetectionStrategy, Component, computed, inject, input, output, signal } from '@angular/core';
import { Icon, apiError } from '@idp/kit';
import { AdminApi, type DirObject } from './admin-api';
import { Confirm } from './confirm';
import { Picker } from './picker';
import { can } from './rules';

const CONSEQUENCE: Record<DirObject['kind'], string> = {
  folder: 'It must be empty.',
  user: 'Their sessions and sign-ins end.',
  group: 'Its memberships and access entries go with it.',
  client: 'Applications using it can no longer sign in.',
};

/** Move (with `admin`, destination from the picker) and delete (with `delete`), each confirmed. */
@Component({
  selector: 'idp-object-actions',
  imports: [Confirm, Icon, Picker],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (canMove() || canDelete()) {
      <section class="kit-section">
        <h2>Move or delete</h2>
        @if (error(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
        <div class="kit-form-actions">
          @if (canMove()) {
            @if (!moving()) {
              <button type="button" (click)="moving.set(true); dest.set(null)"><idp-icon name="move" /> Move</button>
            }
          }
          @if (canDelete()) {
            <idp-confirm label="Delete" icon="delete" [busy]="busy()" [question]="deleteQuestion()" (confirmed)="remove()" />
          }
        </div>
        @if (moving()) {
          <div class="move">
            @if (dest(); as d) {
              <div class="kit-form-actions">
                <idp-confirm label="Move to {{ d.name }}" icon="move" [danger]="false" [busy]="busy()" [question]="'Move ' + obj().name + ' to ' + d.name + '?'" (confirmed)="move(d)" />
                <button type="button" (click)="dest.set(null)">Choose another folder</button>
                <button type="button" (click)="moving.set(false)">Cancel</button>
              </div>
            } @else {
              <idp-picker label="Destination folder" [kinds]="['folder']" (picked)="dest.set($event)" />
              <p><button type="button" (click)="moving.set(false)">Cancel</button></p>
            }
          </div>
        }
      </section>
    }
  `,
  styles: `.move { margin-top: var(--space-3); max-width: 28rem; }`,
})
export class ObjectActions {
  private readonly api = inject(AdminApi);
  readonly obj = input.required<DirObject>();
  readonly changed = output<DirObject>();
  readonly deleted = output<void>();
  protected readonly canMove = computed(() => can(this.obj(), 'admin') && this.obj().folder_id !== null);
  protected readonly canDelete = computed(() => can(this.obj(), 'delete') && this.obj().folder_id !== null);
  protected readonly moving = signal(false);
  protected readonly dest = signal<DirObject | null>(null);
  protected readonly busy = signal(false);
  protected readonly error = signal<string | null>(null);
  protected readonly deleteQuestion = computed(() => `Delete the ${this.obj().kind} ${this.obj().name}? ${CONSEQUENCE[this.obj().kind]}`);

  protected async move(d: DirObject): Promise<void> {
    await this.run(async () => {
      this.changed.emit(await this.api.move(this.obj().id, d.id));
      this.moving.set(false);
    });
  }

  protected async remove(): Promise<void> {
    await this.run(async () => {
      await this.api.remove(this.obj().id);
      this.deleted.emit();
    });
  }

  private async run(fn: () => Promise<void>): Promise<void> {
    this.busy.set(true);
    this.error.set(null);
    try {
      await fn();
    } catch (err) {
      this.error.set(apiError(err).message);
    } finally {
      this.busy.set(false);
    }
  }
}
