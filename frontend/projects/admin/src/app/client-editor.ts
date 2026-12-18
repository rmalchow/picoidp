import { ChangeDetectionStrategy, Component, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { Icon, Pager, Paging, apiError, debounced } from '@idp/shared';
import { AdminApi, type ClientObj, type ClientPrincipal, type DirObject, type ListObj, type Resolved, resolved } from './admin-api';
import { AttrForm } from './attr-form';
import { Chip } from './chip';
import { ClientLogo } from './client-logo';
import { Confirm } from '@idp/shared';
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
    <section class="kit-card"><div class="kit-card-body">
      <idp-attr-form [title]="'admin.client.identity_protocol' | t" [obj]="obj()" [fields]="fields" [editable]="can(obj(), 'write')" (changed)="changed.emit($event)" />
    </div></section>
    <idp-client-logo [obj]="obj()" (changed)="changed.emit($event)" />
    <section class="kit-card" [attr.aria-busy]="paging.loading() || null">
      <div class="kit-card-head">
        <h2>{{ 'admin.client.who' | t }}</h2>
      </div><div class="kit-card-body">
      <div class="kit-toolbar">
        <div class="kit-bar-start">
        <div class="kit-search kit-search-field">
          <kit-icon name="search" />
          <input type="search" maxlength="100" autocomplete="off" [attr.aria-label]="'admin.client.filter_who' | t" [placeholder]="'admin.client.filter' | t" [value]="q()" (input)="type($event)" />
        </div>
        <select [attr.aria-label]="'admin.client.kind' | t" (change)="setKind($event)">
          <option value="" [selected]="!kind()">{{ 'admin.client.all_kinds' | t }}</option>
          @for (k of kinds; track k) { <option [value]="k" [selected]="kind() === k">{{ kindLabel[k] | t }}</option> }
        </select>
        </div>
        <div class="kit-bar-end"><kit-pager [paging]="paging" /></div>
      </div>
      @if (paging.error() || error(); as e) { <p class="kit-notice bad kit-card-pad" role="alert">{{ text(e) }}</p> }
      <ul class="kit-rows">
        @for (p of paging.items(); track p.row.principal_id) {
          <li class="kit-row">
            <idp-chip [obj]="p.other" />
            @if (p.row.principal_kind === 'folder') { <span class="idp-below-tag" [title]="'admin.client.below_title' | t"><kit-icon name="corner-down-right" /> {{ 'admin.client.below' | t }}</span> }
            @if (can(obj(), 'write')) {
              <span class="kit-row-actions">
                <kit-confirm [cancelLabel]="'admin.common.cancel' | t" [iconOnly]="true" icon="x" [label]="'admin.common.remove' | t" [confirmLabel]="'admin.common.remove' | t" [busy]="busy()" [question]="question(p)" (confirmed)="remove(p)" />
              </span>
            }
          </li>
        }
      </ul>
      @if (!paging.items().length && !paging.loading() && !paging.error()) {
        <div class="kit-empty small">
          @if (filtered()) {
            <p>{{ 'admin.client.nothing' | t }}</p>
          } @else {
            <span class="kit-big-ico kit-k-client"><kit-icon name="lock" /></span>
            <p>{{ 'admin.client.nobody' | t: { name: obj().name } }}</p>
          }
        </div>
      }
      @if (can(obj(), 'write')) {
        <div class="kit-add-row">
          @if (adding(); as p) {
            <div class="kit-form-row"><idp-chip [obj]="p" [link]="false" /></div>
            <div class="kit-form-foot">
              <button type="button" class="kit-btn ghost" (click)="adding.set(null)">{{ 'admin.common.cancel' | t }}</button>
              <button type="button" class="kit-btn primary" [disabled]="busy()" (click)="add(p)"><kit-icon name="check" /> {{ 'admin.common.add' | t }}</button>
            </div>
          } @else {
            <idp-picker [label]="'admin.client.add_who' | t" [placeholder]="'admin.attr.add_placeholder' | t" [kinds]="['user', 'group', 'folder']" [listedIn]="{ principal_of: obj().id }" (picked)="adding.set($event)" />
          }
        </div>
      }
      @if (paging.items().length) {
        <div class="kit-list-foot"><span>{{ 'admin.common.range' | t: { from: paging.from(), to: paging.to(), total: paging.total() ?? '' } }}</span></div>
      }
      <p class="muted foot">{{ 'admin.client.foot' | t }}</p>
    </div></section>
    @if (obj().confidential && can(obj(), 'credentials')) {
      <section class="kit-card">
        <div class="kit-card-head">
          <h2>{{ 'admin.client.secret' | t }}</h2>
          @if (!secret()) {
            <kit-confirm [cancelLabel]="'admin.common.cancel' | t" [label]="'admin.client.rotate_secret' | t" icon="refresh" [danger]="false" [confirmLabel]="'admin.client.rotate' | t" [busy]="busy()" [question]="'admin.client.rotate_q' | t" (confirmed)="rotate()" />
          }
        </div>
        @if (secretError(); as e) { <p class="kit-notice bad" role="alert">{{ e }}</p> }
        <div class="kit-card-body-padded">
          @if (secret(); as s) {
            <idp-secret-box [secret]="s" [doneLabel]="'admin.common.close' | t" (done)="secret.set(null)" />
          } @else {
            <p class="muted">{{ 'admin.client.rotate_hint' | t }}</p>
          }
        </div>
      </section>
    }
  `,
  styles: `.kit-toolbar { border-top: 0; padding-top: 0; } .kit-toolbar select { width: auto; }
    .foot { margin: 0; padding: var(--space-3) var(--space-5) var(--space-4); font-size: var(--font-size-s); border-top: 1px solid var(--color-border); }`,
})
export class ClientEditor {
  /** An error of the paging (an ApiError) or of an action (its text). */
  protected text(e: unknown): string {
    return typeof e === 'string' ? e : apiError(e).message;
  }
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
  protected readonly kindLabel: Record<PrincipalKind, Key> = { user: 'admin.client.users', group: 'admin.client.groups', folder: 'admin.client.folders' };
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
    const q = t(`admin.client.remove_${p.row.principal_kind}` as Key, { name: displayName(p.other) });
    return !this.filtered() && this.paging.total() === 1 ? t('admin.client.remove_last', { question: q, client: this.obj().name }) : q;
  }

  protected add(p: ListObj): Promise<void> {
    return this.change(() => this.api.addClientPrincipal(this.obj().id, p.id), t('admin.client.added', { name: displayName(p), client: this.obj().name }), true);
  }

  protected remove(p: Resolved<ClientPrincipal>): Promise<void> {
    return this.change(
      () => this.api.removeClientPrincipal(this.obj().id, p.row.principal_id),
      t('admin.client.removed', { name: displayName(p.other), client: this.obj().name }),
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
      this.notices.say(t('admin.client.rotated'));
    }, (m) => this.secretError.set(m));
  }
}
