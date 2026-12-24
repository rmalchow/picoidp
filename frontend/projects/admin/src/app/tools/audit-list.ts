import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, OnInit, inject, input, signal } from '@angular/core';
import { Combobox, Notice, Pager, Paging, type Page } from '@pico/pico-uikit';
import { type AuditEvent, type ListObj, ToolsApi } from './tools-api';
import { displayName, localTime } from './rules';
import { t } from '../i18n/messages';

/** The period choices: a start time relative to now, or none. */
const PERIODS = [
  { key: 'any', labelKey: 'admin.audit.preset.any', hours: 0 },
  { key: '24h', labelKey: 'admin.audit_list.last_24_hours', hours: 24 },
  { key: '7d', labelKey: 'admin.audit_list.last_7_days', hours: 7 * 24 },
  { key: '30d', labelKey: 'admin.audit_list.last_30_days', hours: 30 * 24 },
] as const;

/** An action code in words: "membership.request" reads "Membership request". */
export function actionWords(code: string): string {
  const s = code.replace(/[._]/g, ' ').trim();
  return s.charAt(0).toUpperCase() + s.slice(1);
}

/** An actor as text: a reference's name, or the system's own words. */
function actorName(e: AuditEvent): string {
  const a = e.actor;
  if (!a.id) return a.name === 'anonymous' ? t('admin.audit.anonymous') : t('admin.audit_list.system');
  const name = displayName({ id: a.id, name: a.name, kind: a.kind, display_name: a.display_name });
  return a.deleted ? `${name} (${t('admin.audit.verb.delete')})` : name;
}

/** The detail of an event as lines: values as text, lists joined, structures as JSON; empty values dropped. */
export function detailLines(e: AuditEvent): { key: string; text: string }[] {
  const out: { key: string; text: string }[] = [];
  for (const [key, v] of Object.entries(e.detail ?? {})) {
    if (v == null || v === '' || (Array.isArray(v) && !v.length)) continue;
    const text = Array.isArray(v) ? v.map(String).join(', ') : typeof v === 'object' ? JSON.stringify(v) : String(v);
    out.push({ key: actionWords(key), text });
  }
  if (e.client_addr) out.push({ key: t('admin.audit.client_address'), text: e.client_addr });
  return out;
}

/**
 * The audit trail as rows: the directory's whole log on the audit page, or the newest few on the Overview
 * (`paged` false: the rows alone, the card is the caller's). Filters by actor, action and period, cursor paging.
 */
@Component({
  selector: 'idp-audit-list',
  imports: [Combobox, NgTemplateOutlet, Notice, Pager],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (paged()) {
      <section class="kit-card" [attr.aria-busy]="paging.loading() || null">
        <div class="kit-card-head">
          <div class="kit-bar-start">
            <div class="kit-filters">
            <kit-combobox class="kit-search" [label]="t('admin.audit.actor')" [placeholder]="t('admin.audit_list.any_person')" [clearLabel]="t('admin.audit_list.clear_actor')"
              [noMatch]="t('admin.audit_list.no_person')" [minLength]="0" [lookUp]="lookUpActors" [textOf]="actorText" [(query)]="actorQuery"
              (picked)="pickActor($event)" (cleared)="pickActor(null)" />
            <kit-combobox class="kit-search" [label]="t('admin.audit.action')" [placeholder]="t('admin.audit.action_placeholder')" [clearLabel]="t('admin.audit_list.clear_action')"
              [noMatch]="t('admin.audit.no_action')" [minLength]="0" [lookUp]="lookUpActions" [textOf]="actionText"
              (picked)="pickAction($event)" (cleared)="pickAction('')" />
            <select [attr.aria-label]="t('admin.stats.period')" (change)="pickPeriod(value($event))">
              @for (p of periods; track p.key) { <option [value]="p.key" [selected]="p.key === period()">{{ t(p.labelKey) }}</option> }
            </select>
            </div>
          </div>
          <div class="kit-bar-end"><kit-pager [paging]="paging" /></div>
        </div>
        <div class="kit-card-body">
          <ng-container [ngTemplateOutlet]="rows" />
        </div>
      </section>
    } @else {
      <ng-container [ngTemplateOutlet]="rows" />
    }

    <ng-template #rows>
      @if (error(); as e) { <div class="kit-card-pad"><kit-notice tone="bad"><span class="kit-visually-hidden">{{ t('admin.audit_list.error_prefix') }}</span>{{ e }}</kit-notice></div> }
      @if (paging.items().length) {
        <ul class="kit-rows">
          @for (e of paging.items(); track e.id) {
            <li class="kit-row audit-row">
              <div class="audit-main">
                <span class="when">{{ time(e.occurred_at) }}</span>
                <span class="who">{{ actorOf(e) }}</span>
                <span class="what">{{ words(e.action) }}</span>
                <span class="target">{{ targetOf(e) }}</span>
              </div>
              @if (detailLines(e).length) {
                <button type="button" class="kit-btn ghost" [attr.aria-expanded]="isOpen(e.id)" [attr.aria-controls]="id + '-' + e.id"
                  (click)="toggle(e.id)">{{ isOpen(e.id) ? t('admin.audit_list.hide_details') : t('admin.audit.details') }}</button>
              }
              @if (isOpen(e.id)) {
                <dl class="detail" [id]="id + '-' + e.id">
                  @for (d of detailLines(e); track d.key) { <dt>{{ d.key }}</dt><dd>{{ d.text }}</dd> }
                </dl>
              }
            </li>
          }
        </ul>
      } @else if (!paging.loading() && !error()) {
        <div class="kit-empty"><p>{{ t('admin.audit_list.no_events') }}</p></div>
      }
      @if (paged() && paging.items().length) {
        <div class="kit-list-foot"><span>{{ paging.from() }}–{{ paging.to() }}</span></div>
      }
    </ng-template>
  `,
  styles: `
    .audit-main { display: grid; grid-template-columns: minmax(7rem, auto) minmax(8rem, 1fr) minmax(8rem, 1fr) minmax(8rem, 1fr); gap: var(--space-1) var(--space-4); align-items: baseline; min-width: 0; flex: 1; }
    .when { color: var(--color-text-muted); font-size: var(--font-size-s); white-space: nowrap; font-variant-numeric: tabular-nums; }
    .who, .what, .target { min-width: 0; overflow-wrap: anywhere; }
    .target { color: var(--color-text-muted); }
    .audit-row { flex-wrap: wrap; }
    .detail { flex-basis: 100%; margin: var(--space-2) 0 0; display: grid; grid-template-columns: max-content 1fr; gap: var(--space-1) var(--space-4); font-size: var(--font-size-s); }
    .detail dt { color: var(--color-text-muted); }
    .detail dd { margin: 0; overflow-wrap: anywhere; }
    /* The filters are whole fields of one width: they wrap field by field, the pager stays at the end of the first line. */
    .kit-filters > * { flex: 1 1 11rem; min-width: 0; max-width: 16rem; }
    @media (max-width: 64rem) { .audit-main { grid-template-columns: minmax(0, 1fr); } }
  `,
})
export class AuditList implements OnInit {
  private static seq = 0;
  private readonly api = inject(ToolsApi);
  /** Shows the events of one object only. */
  readonly object = input<string>();
  /** The newest rows to show when not paged. */
  readonly limit = input<number>();
  /** Whether the list is the whole audit page, with its filters and pager in a card. */
  readonly paged = input(true);

  protected readonly t = t;
  protected readonly periods = PERIODS;
  protected readonly id = `audit-${++AuditList.seq}`;
  protected paging = new Paging<AuditEvent>();
  protected readonly actions = signal<string[]>([]);
  protected readonly action = signal('');
  protected readonly period = signal<(typeof PERIODS)[number]['key']>('any');
  protected readonly actor = signal<ListObj | null>(null);
  protected readonly actorQuery = signal('');
  protected readonly error = signal<string | null>(null);
  private readonly open = signal<ReadonlySet<string>>(new Set());
  protected readonly time = localTime;
  protected readonly words = actionWords;
  protected readonly detailLines = detailLines;
  protected readonly actorText = (o: ListObj) => displayName(o);
  /** The actions whose words contain the text, so that a long list is searched rather than scrolled. */
  protected readonly lookUpActions = (q: string): Promise<string[]> => {
    const needle = q.trim().toLowerCase();
    return Promise.resolve(this.actions().filter((a) => !needle || this.words(a).toLowerCase().includes(needle)));
  };
  protected readonly actionText = (a: string): string => this.words(a);
  protected readonly lookUpActors = (q: string): Promise<ListObj[]> =>
    this.api.search(q, { kinds: ['user'], inactive: true, limit: 10 }).then((p) => p.items);

  protected readonly value = (e: Event): string => (e.target as HTMLSelectElement).value;

  ngOnInit(): void {
    // Inputs are read here, not in a field initialiser: the page size is the limit (the Overview's newest rows).
    this.paging = new Paging<AuditEvent>(this.limit() ?? 25);
    void this.paging.load((after, limit) => this.fetch(after, limit));
    if (this.paged()) {
      this.api.auditActions().then((a) => this.actions.set(a), () => undefined);
    }
  }

  private fetch(after: string | undefined, limit: number): Promise<Page<AuditEvent>> {
    const p = PERIODS.find((x) => x.key === this.period());
    const since = p && p.hours ? new Date(Date.now() - p.hours * 3600_000).toISOString() : undefined;
    return this.api
      .audit({ object: this.object(), actor: this.actor()?.id, action: this.action() || undefined, since, before: after, limit })
      .then(
        (page) => {
          this.error.set(null);
          return page;
        },
        (err) => {
          this.error.set(t('admin.audit_list.load_failed'));
          throw err;
        },
      );
  }

  protected actorOf(e: AuditEvent): string {
    return actorName(e);
  }

  protected targetOf(e: AuditEvent): string {
    if (!e.target) return '—';
    const t0 = e.target;
    return t0.deleted
      ? `${displayName(t0)} (${t('admin.audit.verb.delete')})`
      : displayName({ id: t0.id, name: t0.name, kind: t0.kind, display_name: t0.display_name });
  }

  protected isOpen(id: string): boolean {
    return this.open().has(id);
  }

  protected toggle(id: string): void {
    this.open.update((s) => {
      const next = new Set(s);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  }

  protected pickActor(o: ListObj | null): void {
    this.actor.set(o);
    this.reload();
  }

  protected pickAction(code: string | null): void {
    code ??= '';
    this.action.set(code);
    this.reload();
  }

  protected pickPeriod(key: string): void {
    this.period.set(key as (typeof PERIODS)[number]['key']);
    this.reload();
  }

  private reload(): void {
    this.open.set(new Set());
    void this.paging.load();
  }
}
