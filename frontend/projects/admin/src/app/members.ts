import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, effect, inject, input, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Icon, apiError } from '@idp/kit';
import { AdminApi, type GroupObj, type Member, type Ref } from './admin-api';
import { Confirm } from './confirm';
import { Picker } from './picker';
import { KIND_ICON, can, fromLocalInput, toLocalInput } from './rules';

/** A group's Members: list; with `members` add (picker, expiry, note), renew and remove (design Decision 10). */
@Component({
  selector: 'idp-members',
  imports: [Confirm, DatePipe, Icon, Picker, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section class="kit-section">
      <div class="kit-section-head">
        <h2>Members</h2>
        @if (may() && !form()) {
          <button type="button" (click)="open(null)"><idp-icon name="plus" /> Add member</button>
        }
      </div>
      @if (error(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
      @if (form(); as f) {
        <div class="kit-form add">
          @if (f.member; as m) {
            <p>{{ f.renew ? 'Renew' : 'Add' }} <strong>{{ m.name }}</strong></p>
            <div><label for="m-exp">Expires (optional)</label><input id="m-exp" type="datetime-local" [value]="f.expires" (input)="patch({ expires: value($event) })" /></div>
            <div><label for="m-note">Note (optional)</label><input id="m-note" [value]="f.note" (input)="patch({ note: value($event) })" /></div>
            @if (formError(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
            <div class="kit-form-actions">
              <button type="button" class="primary" [disabled]="busy()" (click)="save()"><idp-icon name="check" /> Save</button>
              <button type="button" (click)="form.set(null)">Cancel</button>
            </div>
          } @else {
            <idp-picker label="User or group" [kinds]="['user', 'group']" (picked)="patch({ member: $event })" />
            <div class="kit-form-actions"><button type="button" (click)="form.set(null)">Cancel</button></div>
          }
        </div>
      }
      <table class="adm-table">
        <thead><tr><th>Member</th><th>Expires</th><th>Note</th>@if (may()) { <th></th> }</tr></thead>
        <tbody>
          @for (m of members(); track m.member.id) {
            <tr>
              <td><a [routerLink]="['/objects', m.member.id]"><idp-icon [name]="icon(m.member)" /> {{ m.member.name }}</a></td>
              <td>{{ m.expires_at ? (m.expires_at | date: 'medium') : 'never' }}</td>
              <td>{{ m.note }}</td>
              @if (may()) {
                <td class="actions">
                  <button type="button" (click)="open(m)">Renew</button>
                  <idp-confirm label="Remove" [busy]="busy()" [question]="'Remove ' + m.member.name + ' from ' + obj().name + '?'" (confirmed)="remove(m)" />
                  @if (rowError()?.id === m.member.id) { <div class="kit-field-error">{{ rowError()!.message }}</div> }
                </td>
              }
            </tr>
          } @empty {
            <tr><td colspan="4" class="muted">No members.</td></tr>
          }
        </tbody>
      </table>
    </section>
  `,
  styles: `.add { margin-bottom: var(--space-4); } .actions { display: flex; flex-wrap: wrap; gap: var(--space-2); }`,
})
export class Members {
  private readonly api = inject(AdminApi);
  readonly obj = input.required<GroupObj>();
  protected readonly members = signal<Member[]>([]);
  protected readonly busy = signal(false);
  protected readonly error = signal<string | null>(null);
  protected readonly formError = signal<string | null>(null);
  protected readonly rowError = signal<{ id: string; message: string } | null>(null);
  protected readonly form = signal<{ member: Ref | null; expires: string; note: string; renew: boolean } | null>(null);

  constructor() {
    effect(() => {
      const id = this.obj().id;
      untracked(() => void this.load(id));
    });
  }

  protected may(): boolean {
    return can(this.obj(), 'members');
  }

  protected icon(r: Ref) {
    return KIND_ICON[r.kind ?? 'user'];
  }

  protected value(e: Event): string {
    return (e.target as HTMLInputElement).value;
  }

  protected patch(p: Partial<{ member: Ref; expires: string; note: string }>): void {
    this.form.update((f) => (f ? { ...f, ...p } : f));
  }

  protected open(m: Member | null): void {
    this.formError.set(null);
    this.rowError.set(null);
    this.form.set(
      m
        ? { member: m.member, expires: toLocalInput(m.expires_at), note: m.note, renew: true }
        : { member: null, expires: '', note: '', renew: false },
    );
  }

  private async load(id: string): Promise<void> {
    try {
      this.error.set(null);
      this.members.set(await this.api.members(id));
    } catch (err) {
      this.error.set(apiError(err).message);
    }
  }

  protected async save(): Promise<void> {
    const f = this.form();
    if (!f?.member) return;
    this.busy.set(true);
    this.formError.set(null);
    try {
      await this.api.addMember(this.obj().id, f.member.id, fromLocalInput(f.expires), f.note);
      this.form.set(null);
      await this.load(this.obj().id);
    } catch (err) {
      const msg = apiError(err).message;
      if (f.renew) {
        this.form.set(null);
        this.rowError.set({ id: f.member.id, message: msg });
      } else this.formError.set(msg);
    } finally {
      this.busy.set(false);
    }
  }

  protected async remove(m: Member): Promise<void> {
    this.busy.set(true);
    this.rowError.set(null);
    try {
      await this.api.removeMember(this.obj().id, m.member.id);
      await this.load(this.obj().id);
    } catch (err) {
      this.rowError.set({ id: m.member.id, message: apiError(err).message });
    } finally {
      this.busy.set(false);
    }
  }
}
