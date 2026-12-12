import { ChangeDetectionStrategy, Component, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { Icon, Pager, Paging, debounced } from '@idp/kit';
import { AdminApi, type ClientObj, type ClientPrincipal, type DirObject, type ListObj, type Resolved, resolved } from './admin-api';
import { AttrForm } from './attr-form';
import { Chip } from './chip';
import { ClientLogo } from './client-logo';
import { Confirm } from './confirm';
import { CLIENT_FIELDS } from './fields';
import { type Key, T, t } from './i18n';
import { Action, Notices } from './notices';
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
  imports: [AttrForm, Chip, ClientLogo, Confirm, Icon, Pager, Picker, SecretBox, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <section class="kit-section">
      <idp-attr-form [title]="'client.identity_protocol' | t" [obj]="obj()" [fields]="fields" [editable]="can(obj(), 'write')" (changed)="changed.emit($event)" />
    </section>
    <idp-client-logo [obj]="obj()" (changed)="changed.emit($event)" />
    <section class="card flush">
      <div class="kit-section-head">
        <h2>{{ 'client.who' | t }}</h2>
      </div>
      <div class="toolbar">
        <div class="kit-search search-field">
          <idp-icon name="search" />
          <input type="search" maxlength="100" autocomplete="off" [attr.aria-label]="'client.filter_who' | t" [placeholder]="'client.filter' | t" [value]="q()" (input)="type($event)" />
        </div>
        <select [attr.aria-label]="'client.kind' | t" (change)="setKind($event)">
          <option value="" [selected]="!kind()">{{ 'client.all_kinds' | t }}</option>
          @for (k of kinds; track k) { <option [value]="k" [selected]="kind() === k">{{ kindLabel[k] | t }}</option> }
        </select>
        <idp-pager [paging]="paging" />
      </div>
      @if (paging.error() || error(); as e) { <p class="kit-msg bad card-pad" role="alert">{{ e }}</p> }
      <ul class="rows">
        @for (p of paging.items(); track p.row.principal_id) {
          <li class="row">
            <idp-chip [obj]="p.other" />
            @if (p.row.principal_kind === 'folder') { <span class="below-tag" [title]="'client.below_title' | t"><idp-icon name="corner-down-right" /> {{ 'client.below' | t }}</span> }
            @if (can(obj(), 'write')) {
              <span class="row-actions">
                <idp-confirm [iconOnly]="true" icon="x" [label]="'common.remove' | t" [confirmLabel]="'common.remove' | t" [busy]="busy()" [question]="question(p)" (confirmed)="remove(p)" />
              </span>
            }
          </li>
        }
      </ul>
      @if (!paging.items().length && !paging.loading() && !paging.error()) {
        <div class="empty small">
          @if (filtered()) {
            <p>{{ 'client.nothing' | t }}</p>
          } @else {
            <span class="big-ico k-client"><idp-icon name="lock" /></span>
            <p>{{ 'client.nobody' | t: { name: obj().name } }}</p>
          }
        </div>
      }
      @if (can(obj(), 'write')) {
        <div class="add-row">
          @if (adding(); as p) {
            <div class="form-row"><idp-chip [obj]="p" [link]="false" /></div>
            <div class="form-foot">
              <button type="button" class="ghost" (click)="adding.set(null)">{{ 'common.cancel' | t }}</button>
              <button type="button" class="primary" [disabled]="busy()" (click)="add(p)"><idp-icon name="check" /> {{ 'common.add' | t }}</button>
            </div>
          } @else {
            <idp-picker [label]="'client.add_who' | t" [placeholder]="'attr.add_placeholder' | t" [kinds]="['user', 'group', 'folder']" [listedIn]="{ principal_of: obj().id }" (picked)="adding.set($event)" />
          }
        </div>
      }
      @if (paging.items().length) {
        <div class="list-foot"><span>{{ 'common.range' | t: { from: paging.from(), to: paging.to(), total: paging.total() ?? '' } }}</span></div>
      }
      <p class="muted foot">{{ 'client.foot' | t }}</p>
    </section>
    @if (obj().confidential && can(obj(), 'credentials')) {
      <section class="kit-section">
        <div class="kit-section-head">
          <h2>{{ 'client.secret' | t }}</h2>
          @if (!secret()) {
            <idp-confirm [label]="'client.rotate_secret' | t" icon="refresh" [danger]="false" [confirmLabel]="'client.rotate' | t" [busy]="busy()" [question]="'client.rotate_q' | t" (confirmed)="rotate()" />
          }
        </div>
        @if (secretError(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
        @if (secret(); as s) {
          <idp-secret-box [secret]="s" [doneLabel]="'common.close' | t" (done)="secret.set(null)" />
        } @else {
          <p class="muted">{{ 'client.rotate_hint' | t }}</p>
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
  protected readonly kindLabel: Record<PrincipalKind, Key> = { user: 'client.users', group: 'client.groups', folder: 'client.folders' };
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
    const q = t(`client.remove_${p.row.principal_kind}` as Key, { name: displayName(p.other) });
    return !this.filtered() && this.paging.total() === 1 ? t('client.remove_last', { question: q, client: this.obj().name }) : q;
  }

  protected add(p: ListObj): Promise<void> {
    return this.change(() => this.api.addClientPrincipal(this.obj().id, p.id), t('client.added', { name: displayName(p), client: this.obj().name }), true);
  }

  protected remove(p: Resolved<ClientPrincipal>): Promise<void> {
    return this.change(
      () => this.api.removeClientPrincipal(this.obj().id, p.row.principal_id),
      t('client.removed', { name: displayName(p.other), client: this.obj().name }),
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
      this.notices.say(t('client.rotated'));
    }, (m) => this.secretError.set(m));
  }
}
