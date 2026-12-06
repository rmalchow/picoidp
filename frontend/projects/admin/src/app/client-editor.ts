import { ChangeDetectionStrategy, Component, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { Icon } from '@idp/kit';
import { AdminApi, type ClientObj, type ClientPrincipal, type DirObject, type ListObj, type Resolved, resolved } from './admin-api';
import { debounced } from './debounce';
import { AttrForm } from './attr-form';
import { Chip } from './chip';
import { ClientLogo } from './client-logo';
import { Confirm } from './confirm';
import { CLIENT_FIELDS } from './fields';
import { Action, Notices } from './notices';
import { Pager } from './pager';
import { Paging } from './paging';
import { Picker } from './picker';
import { can, displayName } from './rules';


type PrincipalKind = ClientPrincipal['principal_kind'];
import { SecretBox } from './secret-box';

/**
 * A client's Attributes (design Decision 14): identity and protocol in one card, its logo, who may sign in (its
 * principals: users, groups and folders, each added or removed as its own operation; a paged list of principal
 * rows, newest first, each page resolved with one search, filterable by kind and text, object-query Decision 18),
 * secret rotation.
 */
@Component({
  selector: 'idp-client-editor',
  imports: [AttrForm, Chip, ClientLogo, Confirm, Icon, Pager, Picker, SecretBox],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <section class="kit-section">
      <idp-attr-form title="Identity and protocol" [obj]="obj()" [fields]="fields" [editable]="can(obj(), 'write')" (changed)="changed.emit($event)" />
    </section>
    <idp-client-logo [obj]="obj()" (changed)="changed.emit($event)" />
    <section class="card flush">
      <div class="kit-section-head">
        <h2>Who may sign in</h2>
      </div>
      <div class="toolbar">
        <div class="kit-search search-field">
          <idp-icon name="search" />
          <input type="search" maxlength="100" autocomplete="off" aria-label="Filter who may sign in" placeholder="Filter…" [value]="q()" (input)="type($event)" />
        </div>
        <select aria-label="Kind" (change)="setKind($event)">
          <option value="" [selected]="!kind()">All kinds</option>
          @for (k of kinds; track k) { <option [value]="k" [selected]="kind() === k">{{ kindLabel[k] }}</option> }
        </select>
        <idp-pager [paging]="paging" />
      </div>
      @if (paging.error() || error(); as e) { <p class="kit-msg bad card-pad" role="alert">{{ e }}</p> }
      <ul class="rows">
        @for (p of paging.items(); track p.row.principal_id) {
          <li class="row">
            <idp-chip [obj]="p.other" />
            @if (p.row.principal_kind === 'folder') { <span class="below-tag" title="Users in this folder and below"><idp-icon name="corner-down-right" /> below</span> }
            @if (can(obj(), 'write')) {
              <span class="row-actions">
                <idp-confirm [iconOnly]="true" icon="x" label="Remove" confirmLabel="Remove" [busy]="busy()" [question]="question(p)" (confirmed)="remove(p)" />
              </span>
            }
          </li>
        }
      </ul>
      @if (!paging.items().length && !paging.loading() && !paging.error()) {
        <div class="empty small">
          @if (filtered()) {
            <p>Nothing matches.</p>
          } @else {
            <span class="big-ico k-client"><idp-icon name="lock" /></span>
            <p>Nobody may sign in to {{ obj().name }} yet.</p>
          }
        </div>
      }
      @if (can(obj(), 'write')) {
        <div class="add-row">
          @if (adding(); as p) {
            <div class="form-row"><idp-chip [obj]="p" [link]="false" /></div>
            <div class="form-foot">
              <button type="button" class="ghost" (click)="adding.set(null)">Cancel</button>
              <button type="button" class="primary" [disabled]="busy()" (click)="add(p)"><idp-icon name="check" /> Add</button>
            </div>
          } @else {
            <idp-picker label="Add who may sign in: users, groups, folders" placeholder="Add…" [kinds]="['user', 'group', 'folder']" [listedIn]="{ principal_of: obj().id }" (picked)="adding.set($event)" />
          }
        </div>
      }
      @if (paging.items().length) {
        <div class="list-foot"><span>{{ paging.from() }}–{{ paging.to() }} of {{ paging.total() }}</span></div>
      }
      <p class="muted foot">Members of these groups, users listed here, and users in listed folders (and below) may sign in. An empty list admits nobody.</p>
    </section>
    @if (obj().confidential && can(obj(), 'credentials')) {
      <section class="kit-section">
        <div class="kit-section-head">
          <h2>Secret</h2>
          @if (!secret()) {
            <idp-confirm label="Rotate secret" icon="refresh" [danger]="false" confirmLabel="Rotate" [busy]="busy()" question="Rotate the secret? The current secret stops working at once." (confirmed)="rotate()" />
          }
        </div>
        @if (secretError(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
        @if (secret(); as s) {
          <idp-secret-box [secret]="s" doneLabel="Close" (done)="secret.set(null)" />
        } @else {
          <p class="muted">Rotating replaces the secret at once and shows the new one a single time.</p>
        }
      </section>
    }
  `,
  styles: `.toolbar { border-top: 0; padding-top: 0; } .toolbar select { width: auto; }
    .foot { margin: 0; padding: var(--space-3) var(--space-5) var(--space-4); font-size: var(--font-size-s); border-top: 1px solid var(--color-border); }`,
})
export class ClientEditor {
  private readonly api = inject(AdminApi);
  protected readonly notices = inject(Notices);
  readonly obj = input.required<ClientObj>();
  readonly changed = output<DirObject>();
  protected readonly fields = CLIENT_FIELDS;
  protected readonly can = can;
  private readonly action = new Action();
  protected readonly busy = this.action.busy;
  /** The principal picked in the add row, not yet added. */
  protected readonly adding = signal<ListObj | null>(null);
  protected readonly error = this.action.error;
  protected readonly secretError = signal<string | null>(null);
  private readonly debounce = debounced(() => this.reload());
  /** The rotated secret: in this component's memory only, gone when the view is left. */
  protected readonly secret = signal<string | null>(null);
  protected readonly paging = new Paging<Resolved<ClientPrincipal>>();
  protected readonly q = signal('');
  protected readonly kind = signal<'' | PrincipalKind>('');
  protected readonly kinds: PrincipalKind[] = ['user', 'group', 'folder'];
  protected readonly kindLabel: Record<PrincipalKind, string> = { user: 'Users', group: 'Groups', folder: 'Folders' };
  protected readonly filtered = computed(() => !!this.q().trim() || !!this.kind());
  private readonly id = computed(() => this.obj().id);

  constructor() {
    effect(() => {
      this.id();
      untracked(() => {
        this.q.set('');
        this.kind.set('');
        this.reload();
      });
    });
  }

  /** Back to page 1 of the principals with the current filters. */
  private reload(): Promise<void> {
    const id = this.id();
    const q = this.q().trim();
    const kind = this.kind();
    const kinds = kind ? [kind] : undefined;
    return this.paging.load(async (after, limit) =>
      resolved(this.api, await this.api.clientPrincipals(id, { q, kinds, after, limit }), (r) => ({ id: r.principal_id, kind: r.principal_kind })),
    );
  }

  protected type(e: Event): void {
    this.q.set((e.target as HTMLInputElement).value);
    this.debounce.call();
  }

  protected setKind(e: Event): void {
    this.kind.set((e.target as HTMLSelectElement).value as '' | PrincipalKind);
    void this.reload();
  }

  protected question(p: Resolved<ClientPrincipal>): string {
    const q = `Remove ${p.row.principal_kind} ${displayName(p.other)}?`;
    return !this.filtered() && this.paging.total() === 1 ? `${q} Nobody will be able to sign in to ${this.obj().name}.` : q;
  }

  protected add(p: ListObj): Promise<void> {
    return this.change(() => this.api.addClientPrincipal(this.obj().id, p.id), `${displayName(p)} may now sign in to ${this.obj().name}.`, true);
  }

  protected remove(p: Resolved<ClientPrincipal>): Promise<void> {
    return this.change(
      () => this.api.removeClientPrincipal(this.obj().id, p.row.principal_id),
      `Removed ${displayName(p.other)} from who may sign in to ${this.obj().name}.`,
      false,
    );
  }

  /** One add or remove; the client it answers with is shown, the principals reloaded (an addition, newest, from page 1). */
  private async change(op: () => Promise<ClientObj>, done: string, first: boolean): Promise<void> {
    await this.action.run(async () => {
      this.changed.emit(await op());
      this.adding.set(null);
      this.notices.say(done);
      void (first ? this.reload() : this.paging.reload());
    });
  }

  protected async rotate(): Promise<void> {
    this.secretError.set(null);
    await this.action.run(async () => {
      this.secret.set(await this.api.rotateSecret(this.obj().id));
      this.notices.say('Rotated the secret. Copy it now.');
    }, (m) => this.secretError.set(m));
  }
}
