import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { ColumnHead, Icon, apiError } from '@idp/shared';
import { type AclEntry, AdminApi, type DirObject, type Ref } from './admin-api';
import { Chip } from './chip';
import { GrantRow } from './grant-row';
import { Action, Notices } from './notices';
import { type Key, T, t } from './i18n';
import { type AccessView, PERMISSIONS, displayName, grantable, revocable } from './rules';

/** Incoming entries: those on the object first, then the inherited ones, nearest folder first. */
export function incomingOrder(entries: readonly AclEntry[]): AclEntry[] {
  const own = entries.filter((e) => !e.inherited);
  const up = entries.filter((e) => e.inherited);
  const depth = (e: AclEntry) => e.target.path?.length ?? 0;
  return [...own, ...up.map((e, i) => ({ e, i })).sort((a, b) => depth(b.e) - depth(a.e) || a.i - b.i).map((x) => x.e)];
}

/** Entries of one principal on one target, alike in recursion, inheritance and derivation: one row. */
export interface AclGroup {
  key: string;
  principal: Ref;
  target: Ref;
  via?: Ref;
  recursive: boolean;
  inherited: boolean;
  /** In the permissions' order. */
  entries: AclEntry[];
}

/** One row per principal and target (design Decision 10, run 2): in the order of each row's first entry. */
export function groupEntries(entries: readonly AclEntry[]): AclGroup[] {
  const order = PERMISSIONS.map((x) => x.p);
  const rows = new Map<string, AclGroup>();
  for (const e of entries) {
    const key = [e.principal.id, e.target.id, e.recursive, e.inherited, e.via?.id ?? ''].join('|');
    const g = rows.get(key);
    if (g) g.entries.push(e);
    else rows.set(key, { key, principal: e.principal, target: e.target, via: e.via, recursive: e.recursive, inherited: e.inherited, entries: [e] });
  }
  for (const g of rows.values()) g.entries.sort((a, b) => order.indexOf(a.permission) - order.indexOf(b.permission));
  return [...rows.values()];
}

/** The Incoming sections' order: the inherited rows first, then the rows granted here (each keeps its order). */
export function sectionOrder(groups: readonly AclGroup[]): AclGroup[] {
  return [...groups.filter((g) => g.inherited), ...groups.filter((g) => !g.inherited)];
}

/** "this folder", "this user", …: the object's own side in a row, by kind. */
export function thisKind(kind: string): Key {
  return `admin.access.this_${kind}` as Key;
}

/** The revoke question, naming everything; a derived entry says whom else it affects. */
export function revokeQuestion(e: AclEntry): string {
  const q = t(e.recursive ? 'admin.access.revoke_q_below' : 'admin.access.revoke_q', { permission: e.permission, target: displayName(e.target), principal: displayName(e.principal) });
  if (!e.via) return q;
  return `${q} ${t(e.via.kind === 'group' ? 'admin.access.affects_members' : 'admin.access.affects_folder', { name: displayName(e.via) })}`;
}

/**
 * The Access section (design Decision 10): Incoming (entries that apply to the object) and Outgoing
 * (entries naming it as principal, always also those through its groups and folders), one five-column
 * row per entry, the Incoming sections (inherited first, then granted here), and the grant row last.
 */
@Component({
  selector: 'idp-access',
  imports: [ColumnHead, Chip, GrantRow, Icon, RouterLink, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <section class="kit-card">
      <div class="kit-card-head">
        <h2>{{ heading() | t }}</h2>
        <span class="heads">
          @if (views().length > 1) {
            <nav class="kit-seg" [attr.aria-label]="'admin.access.view' | t">
              <a [routerLink]="[]" [queryParams]="{ view: null }" [class.is-current]="current() === 'incoming'" [attr.aria-current]="current() === 'incoming' ? 'page' : null">{{ 'admin.access.incoming' | t }}</a>
              <a [routerLink]="[]" [queryParams]="{ view: 'outgoing' }" queryParamsHandling="merge" [class.is-current]="current() === 'outgoing'" [attr.aria-current]="current() === 'outgoing' ? 'page' : null">{{ 'admin.access.outgoing' | t }}</a>
            </nav>
          }
        </span>
      </div>
      @if (error(); as e) { <p class="kit-notice bad kit-card-pad" role="alert">{{ e }}</p> }
      <div class="kit-card-body-padded">
      <div class="idp-acl-grid" role="table" [attr.aria-label]="(current() === 'incoming' ? 'admin.access.incoming_entries' : 'admin.access.outgoing_entries') | t">
        @if (current() === 'outgoing') {
          <kit-column-head class="idp-acl-head" [labels]="headLabels()" />
        }
        @for (g of ordered(); track g.key; let i = $index) {
          @if (current() === 'incoming' && g.inherited && i === 0) {
            <div class="idp-acl-sep" role="row">{{ 'admin.access.inherited' | t }}</div>
            <kit-column-head class="idp-acl-head" [labels]="headLabels()" />
          }
          @if (current() === 'incoming' && !g.inherited && (i === 0 || ordered()[i - 1].inherited)) {
            <div class="idp-acl-sep" role="row">{{ 'admin.access.direct' | t }}</div>
            <kit-column-head class="idp-acl-head" [labels]="headLabels()" />
          }
          <div class="idp-acl-row" role="row">
            <div class="idp-acl-who" role="cell">
              @if (current() === 'incoming') {
                <idp-chip [obj]="g.principal" />
              } @else if (g.via; as via) {
                <idp-chip [obj]="via" />
              } @else {
                <idp-chip [obj]="obj()" [link]="false"><span class="kit-pill">{{ thisKind(obj().kind) | t }}</span></idp-chip>
              }
            </div>
            <div class="idp-acl-may" role="cell">
              @for (e of g.entries; track e.id) {
                <span class="kit-pill info">{{ e.permission }}
                  @if (current() === 'outgoing' || !e.inherited) {
                    @if (revocable(e)) {
                      <button type="button" [disabled]="busy()" [attr.aria-label]="'admin.access.revoke_from' | t: { permission: e.permission, name: name(e.principal) }" [title]="'admin.access.revoke' | t" (click)="asking.set(e.id)"><kit-icon name="x" /></button>
                    }
                  }
                </span>
              }
              @if (g.recursive) { <span class="idp-below-tag" [title]="'admin.access.everything_below' | t"><kit-icon name="corner-down-right" /> {{ 'admin.access.below' | t }}</span> }
            </div>
            <div class="idp-acl-arrow" aria-hidden="true"><kit-icon name="arrow-right" /></div>
            <div class="idp-acl-on" role="cell">
              @if (g.target.id === obj().id) { <idp-chip [obj]="obj()" [link]="false"><span class="kit-pill">{{ thisKind(obj().kind) | t }}</span></idp-chip> } @else { <idp-chip [obj]="g.target" /> }
            </div>
            <div class="idp-acl-act" role="cell"></div>
          </div>
          @for (e of g.entries; track e.id) {
            @if (asking() === e.id) {
              <div class="idp-acl-row confirm" role="row">
                <span class="kit-ask">
                  <span>{{ question(e) }}</span>
                  <button type="button" class="kit-btn danger" [disabled]="busy()" (click)="revoke(e)">{{ 'admin.access.revoke' | t }}</button>
                  <button type="button" class="kit-btn ghost" (click)="asking.set(null)">{{ 'admin.common.cancel' | t }}</button>
                </span>
              </div>
            }
            @if (rowError()?.id === e.id) { <div class="idp-acl-row confirm kit-field-error" role="row">{{ rowError()!.message }}</div> }
          }
        } @empty {
          @if (!loading() && current() === 'outgoing') {
            <div class="idp-acl-sep none" role="row">
              {{ (current() === 'incoming' ? 'admin.access.no_entries' : 'admin.access.no_outgoing') | t }}
            </div>
          }
        }
        @if (current() === 'incoming' && !direct().length) {
          <div class="idp-acl-sep" role="row">{{ 'admin.access.direct' | t }}</div>
          <kit-column-head class="idp-acl-head" [labels]="headLabels()" />
          <div class="idp-acl-sep none" role="row">{{ 'admin.access.direct_none' | t }}</div>
        }
        @if (mayGrant()) {
          <idp-grant-row [obj]="obj()" [view]="current()" (granted)="load()" />
        }
      </div>
      </div>
    </section>
    @if (current() === 'outgoing') {
      <p class="muted below">{{ 'admin.access.outgoing_note' | t }}</p>
    }
  `,
  styles: `
    /* The column heads are hidden on a narrow screen, where each row carries its own labels. */
    @media (max-width: 48rem) { .idp-acl-grid > .idp-acl-head { display: none; } }
    /* The grid sits in the card body, which insets it: its rows take no inset of their own. */
    .kit-card-body-padded .idp-acl-grid > * { padding-inline: 0; }
    .kit-card-body-padded .idp-acl-row + .idp-acl-row::before { left: 0; right: 0; }
    .confirm { display: block; background: var(--tone-bad-bg); }
    .confirm:hover { background: var(--tone-bad-bg); }
    .kit-ask { display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: var(--space-2); font-size: var(--font-size-s); }
    .kit-ask > span { flex: 1 1 16rem; }
    /* An empty list's line: italic, muted, in the list's own rhythm. */
    .none { text-transform: none; letter-spacing: 0; font-weight: 400; font-style: italic; color: var(--color-text-muted); font-size: var(--font-size-s); padding-bottom: var(--space-4); }
    .none::after { display: none; }
    .heads { display: flex; flex-wrap: wrap; gap: var(--space-2); }
    .below { margin: 0; padding: 0 var(--space-2); font-size: var(--font-size-s); }
  `,
})
export class Access {
  private readonly api = inject(AdminApi);
  private readonly notices = inject(Notices);
  readonly obj = input.required<DirObject>();
  /** The views the object offers (rules.accessViews). */
  readonly views = input.required<AccessView[]>();
  /** `?view=`: absent or unknown means the first offered view. */
  readonly view = input<string>();
  protected readonly current = computed<AccessView>(() =>
    this.view() === 'outgoing' && this.views().includes('outgoing') ? 'outgoing' : (this.views()[0] ?? 'incoming'),
  );
  protected readonly revocable = revocable;
  protected readonly question = revokeQuestion;
  protected readonly thisKind = thisKind;
  protected readonly heading = computed(() => `admin.access.${this.current() === 'incoming' ? 'who' : 'held'}_${this.obj().kind}` as Key);
  protected readonly entries = signal<AclEntry[]>([]);
  protected readonly groups = computed(() => groupEntries(this.entries()));
  /** Incoming: the inherited rows first, then the rows granted here; Outgoing: as listed. */
  protected readonly ordered = computed(() => (this.current() === 'incoming' ? sectionOrder(this.groups()) : this.groups()));
  protected readonly headLabels = computed(() => [t(this.current() === 'incoming' ? 'admin.access.who' : 'admin.access.through'), t('admin.access.may'), '', t('admin.access.on'), '']);
  protected readonly direct = computed(() => this.groups().filter((g) => !g.inherited));
  protected readonly loading = signal(false);
  protected readonly error = signal<string | null>(null);
  protected readonly rowError = signal<{ id: string; message: string } | null>(null);
  private readonly action = new Action();
  protected readonly busy = this.action.busy;
  protected readonly asking = signal<string | null>(null);
  protected readonly mayGrant = computed(() => (this.current() === 'incoming' ? grantable(this.obj()).length > 0 : true));
  private seq = 0;

  constructor() {
    effect(() => {
      this.obj().id;
      this.current();
      untracked(() => {
        this.entries.set([]);
        this.asking.set(null);
        this.rowError.set(null);
        void this.load();
      });
    });
  }

  protected name(o: Ref): string {
    return displayName(o);
  }

  async load(): Promise<void> {
    const id = this.obj().id;
    const view = this.current();
    const seq = ++this.seq;
    this.loading.set(true);
    this.error.set(null);
    try {
      const items = view === 'incoming' ? incomingOrder(await this.api.acl(id)) : await this.api.principalAcl(id);
      if (seq === this.seq) this.entries.set(items);
    } catch (err) {
      if (seq === this.seq) this.error.set(apiError(err).message);
    } finally {
      if (seq === this.seq) this.loading.set(false);
    }
  }

  protected async revoke(e: AclEntry): Promise<void> {
    this.rowError.set(null);
    await this.action.run(async () => {
      await this.api.revoke(e.target.id, e.id);
      this.asking.set(null);
      this.notices.say(t(e.recursive ? 'admin.access.revoked_below' : 'admin.access.revoked', { permission: e.permission, target: displayName(e.target), principal: displayName(e.principal) }));
      await this.load();
    }, (message) => this.rowError.set({ id: e.id, message }));
    this.asking.set(null);
  }
}
