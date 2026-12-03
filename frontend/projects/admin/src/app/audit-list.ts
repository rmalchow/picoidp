import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, effect, inject, input, signal, untracked } from '@angular/core';
import { Icon } from '@idp/kit';
import { AdminApi, type AuditEvent, type Kind, type Ref } from './admin-api';
import { Chip } from './chip';
import { Paging } from './paging';

/** One line of an event's detail (design Decision 13). */
export interface DetailLine {
  key: string;
  /** Plain value; `title` the full value where it was shortened. */
  text?: string;
  title?: string;
  /** A change: from → to. */
  from?: string;
  to?: string;
  /** Referenced objects, shown as chips without links. */
  refs?: (Ref & { hint: Kind })[];
}

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const HINT: Record<string, Kind> = { group: 'group', user: 'user', member: 'user', principal: 'user', target: 'folder' };

function empty(v: unknown): boolean {
  return v == null || v === '' || (Array.isArray(v) && v.length === 0) || (typeof v === 'object' && !Array.isArray(v) && Object.keys(v as object).length === 0);
}

function isRef(v: unknown): v is Ref {
  return !!v && typeof v === 'object' && !Array.isArray(v) && 'id' in v && 'name' in v;
}

/** A value as text: an id shortened to 8 characters (the full id as title), JSON for structures. */
export function shown(v: unknown): { text: string; title?: string } {
  if (typeof v === 'string') return UUID.test(v) ? { text: v.slice(0, 8) + '…', title: v } : { text: v };
  if (v == null) return { text: '—' };
  if (typeof v === 'object') return { text: JSON.stringify(v) };
  return { text: String(v) };
}

/**
 * An event's detail as lines: one per field in the detail's order; references as chips; `changes` and
 * any other [old, new] pair as "old → new"; null, "", [] and {} dropped; ids shortened.
 */
export function detailLines(detail: Record<string, unknown> | null): DetailLine[] {
  const out: DetailLine[] = [];
  for (const [key, v] of Object.entries(detail ?? {})) {
    if (empty(v)) continue;
    if (key === 'changes' && typeof v === 'object' && !Array.isArray(v)) {
      for (const [k, pair] of Object.entries(v as Record<string, unknown>)) {
        if (Array.isArray(pair) && pair.length === 2) out.push({ key: k, from: shown(pair[0]).text, to: shown(pair[1]).text });
        else if (!empty(pair)) out.push({ key: k, ...shown(pair) });
      }
    } else if (isRef(v)) {
      out.push({ key, refs: [{ ...v, hint: v.kind ?? HINT[key] ?? 'folder' }] });
    } else if (Array.isArray(v) && v.every(isRef)) {
      out.push({ key, refs: v.map((r) => ({ ...r, hint: r.kind ?? HINT[key] ?? 'folder' })) });
    } else if (Array.isArray(v) && v.length === 2 && v.every((x) => x === null || typeof x !== 'object')) {
      out.push({ key, from: shown(v[0]).text, to: shown(v[1]).text });
    } else if (Array.isArray(v) && v.every((x) => typeof x !== 'object')) {
      out.push({ key, text: v.map((x) => shown(x).text).join(', ') });
    } else {
      out.push({ key, ...shown(v) });
    }
  }
  return out;
}

/**
 * Audit events, newest first, by the API's cursor (design Decision 13): Time | Actor | Action | Target
 * and a chevron opening the detail. With `object`: that object's events, without the Target column.
 */
@Component({
  selector: 'idp-audit-list',
  imports: [Chip, DatePipe, Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (paging.error(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
    <div class="ev-list" [class.no-target]="!!object()" role="list">
      <div class="ev ev-head" aria-hidden="true">
        <span>Time</span><span>Actor</span><span>Action</span>@if (!object()) { <span>Target</span> }<span></span>
      </div>
      @for (e of paging.items(); track e.id) {
        <div class="ev" role="listitem" [class.open]="open().has(e.id)">
          <span class="time" [title]="e.occurred_at | date: 'yyyy-MM-dd HH:mm:ss'">{{ e.occurred_at | date: 'yyyy-MM-dd HH:mm' }}</span>
          <span class="actor">
            @if (e.actor.id === null && !e.actor.deleted) {
              <span class="chip chip-compact sys"><span class="chip-ico"><idp-icon name="cog" /></span><span class="chip-name">{{ e.actor.name }}</span></span>
            } @else {
              <idp-chip [obj]="$any(e.actor)" />
            }
          </span>
          <span class="action"><code>{{ e.action }}</code></span>
          @if (!object()) { <span class="target"><idp-chip [obj]="e.target" /></span> }
          <span class="tog">
            <button type="button" class="icon-btn" [attr.aria-expanded]="open().has(e.id)" [attr.aria-label]="'Details of ' + e.action" title="Details" (click)="toggle(e.id)">
              <idp-icon [name]="open().has(e.id) ? 'chevron-down' : 'chevron-right'" />
            </button>
          </span>
          @if (open().has(e.id)) {
            <dl class="detail">
              @for (l of lines(e); track $index) {
                <dt>{{ l.key }}</dt>
                <dd>
                  @if (l.refs) {
                    @for (r of l.refs; track r.id) { <idp-chip size="inline" [obj]="r" [kindHint]="r.hint" [link]="false" /> }
                  } @else if (l.from !== undefined) {
                    <span>{{ l.from }}</span> <idp-icon class="arr" name="arrow-right" /> <span>{{ l.to }}</span>
                  } @else {
                    <span [attr.title]="l.title ?? null">{{ l.text }}</span>
                  }
                </dd>
              } @empty {
                <dd class="muted">No details.</dd>
              }
            </dl>
          }
        </div>
      } @empty {
        @if (!paging.loading()) { <div class="empty small"><p>No events yet.</p></div> }
      }
    </div>
    @if (paged() && paging.next()) {
      <div class="list-foot">
        <span></span>
        <button type="button" [disabled]="paging.loading()" (click)="paging.more()">Load more</button>
      </div>
    }
  `,
  styles: `
    .ev-list { --cols: 8.5rem minmax(0, 1fr) 9rem minmax(0, 1.2fr) 2rem; }
    .ev-list.no-target { --cols: 8.5rem minmax(0, 1fr) minmax(0, 1fr) 2rem; }
    .ev {
      display: grid; grid-template-columns: var(--cols); align-items: center; column-gap: var(--space-4);
      padding: var(--space-3) var(--space-5); border-top: 1px solid var(--color-border);
    }
    .ev:hover:not(.ev-head) { background: var(--color-surface-hover); }
    .ev.open { background: var(--color-surface-sunken); }
    .ev-head { border-top: 0; padding-top: 0; padding-bottom: var(--space-2); font-size: var(--font-size-xs); font-weight: 600;
      letter-spacing: 0.06em; text-transform: uppercase; color: var(--color-text-muted); }
    .time { white-space: nowrap; font-size: var(--font-size-s); color: var(--color-text-muted); font-variant-numeric: tabular-nums; }
    .action code { color: var(--color-text-muted); overflow-wrap: anywhere; }
    .actor, .target { min-width: 0; }
    .sys { align-items: center; }
    .sys .chip-ico { color: var(--color-text-muted); background: var(--color-surface-hover); }
    .sys .chip-name { color: var(--color-text-muted); }
    .tog { display: flex; justify-content: flex-end; }
    .detail {
      grid-column: 1 / -1; display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: var(--space-1) var(--space-4);
      margin: var(--space-3) 0 var(--space-1); padding: var(--space-3) var(--space-4);
      border-radius: var(--radius-m); background: var(--color-surface-raised); border: 1px solid var(--color-border); font-size: var(--font-size-s);
    }
    dt { color: var(--color-text-muted); }
    dd { margin: 0; display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-1) var(--space-3); overflow-wrap: anywhere; }
    .arr { color: var(--color-text-muted); }
    @media (max-width: 48rem) {
      .ev-head { display: none; }
      .ev, .ev-list.no-target .ev { grid-template-columns: minmax(0, 1fr) auto; grid-template-areas: 'time tog' 'action action' 'actor actor' 'target target'; row-gap: var(--space-1); padding: var(--space-3) var(--space-4); }
      .time { grid-area: time; } .tog { grid-area: tog; } .action { grid-area: action; } .actor { grid-area: actor; } .target { grid-area: target; }
    }
  `,
})
export class AuditList {
  private readonly api = inject(AdminApi);
  /** An object's id: its events only, without the Target column. */
  readonly object = input<string>();
  /** Page size; the API's default when unset. */
  readonly limit = input<number>();
  /** Whether further pages may be loaded. */
  readonly paged = input(true);
  protected readonly paging = new Paging<AuditEvent>();
  protected readonly open = signal<ReadonlySet<string>>(new Set());
  protected readonly lines = (e: AuditEvent) => detailLines(e.detail);

  constructor() {
    effect(() => {
      const object = this.object();
      const limit = this.limit();
      untracked(() => {
        this.open.set(new Set());
        void this.paging.load((before) => this.api.audit({ object, before, limit }));
      });
    });
  }

  protected toggle(id: string): void {
    this.open.update((s) => {
      const n = new Set(s);
      if (!n.delete(id)) n.add(id);
      return n;
    });
  }
}
