import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Combobox, ComboboxOption, Icon, Pager, Paging, apiError, listOf } from '@idp/shared';
import { AdminApi, type AuditEvent, type Kind, type ListObj, type Ref, resolve } from './admin-api';
import { Chip } from './chip';
import { SHOWN } from './live-search';
import { type Key, T, t } from './i18n';
import { INSTANT, STEPS, displayName, localTime } from './rules';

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

/** A value as text: an id shortened to 8 characters (the full id as title), a time as local date and time, JSON for structures. */
export function shown(v: unknown): { text: string; title?: string } {
  if (typeof v === 'string' && UUID.test(v)) return { text: v.slice(0, 8) + '…', title: v };
  if (typeof v === 'string' && INSTANT.test(v)) return { text: localTime(v), title: v };
  if (typeof v === 'string') return { text: v };
  if (v == null) return { text: '—' };
  if (typeof v === 'object') return { text: JSON.stringify(v) };
  return { text: String(v) };
}

/** One side of a change: a list of plain values (an overridable list) as its names, an empty one as "none". */
function changeText(v: unknown): string {
  if (Array.isArray(v) && v.every((x) => x === null || typeof x !== 'object')) return v.length ? listOf(v.map((x) => shown(x).text), 'unit') : t('admin.audit.none');
  return shown(v).text;
}

/** A table whose property `code` reads t(keys[code]) when read: words by code in the current language; an unknown code is absent. */
function wordsOf(keys: Record<string, Key>): Record<string, string> {
  const o: Record<string, string> = {};
  for (const [code, key] of Object.entries(keys)) Object.defineProperty(o, code, { enumerable: true, get: () => t(key) });
  return o;
}

/** The coded values of sign-in events' details, in words (sign-in-statistics design Decision 12); others pass through. */
const WORDS: Record<string, Record<string, string>> = {
  step: STEPS,
  reason: wordsOf({
    unknown: 'admin.audit.reason.unknown', password: 'admin.audit.reason.password', inactive: 'admin.audit.reason.inactive',
    awaiting_approval: 'admin.audit.reason.awaiting_approval',
  }),
  factor: wordsOf({ totp: 'admin.audit.factor.totp', recovery: 'admin.audit.factor.recovery', passkey: 'admin.audit.factor.passkey', other: 'admin.audit.factor.other' }),
  by: wordsOf({ account: 'admin.audit.by.account', address: 'admin.audit.by.address' }),
};

/** A sign-in's factor kinds (the detail's `factors`), each in words (audit-factor-words). */
export const FACTOR_WORDS: Record<string, string> = wordsOf({
  password: 'admin.audit.factor.password', totp: 'admin.audit.factor.totp', recovery: 'admin.audit.factor.recovery', passkey: 'admin.audit.factor.passkey',
  passkey_alone: 'admin.audit.passkey_pin', mail: 'admin.audit.factor.mail',
});

/** A passkey answer's kind (the detail's `passkeys`): with user verification or touch only. */
function passkeyWords(kinds: string): string {
  return kinds.split(/[ ,]+/).filter(Boolean).every((k) => k.endsWith('-uv')) ? t('admin.audit.passkey_pin') : t('admin.audit.passkey_touch');
}

/**
 * A sign-in's methods (`amr`, older events' only record of how) in words: `pwd` Password, `otp`
 * Authenticator code, `hwk` after the password Passkey, alone Passkey with PIN or Passkey, touch only
 * by its `passkeys` kind, `mail` Code by mail; `mfa` adds nothing.
 */
function methodWords(amr: string, passkeys: unknown): string {
  const m = new Set(amr.split(' ').filter(Boolean));
  const out: string[] = [];
  if (m.has('pwd')) out.push(FACTOR_WORDS['password']);
  if (m.has('otp')) out.push(FACTOR_WORDS['totp']);
  if (m.has('hwk')) out.push(!m.has('pwd') && typeof passkeys === 'string' ? passkeyWords(passkeys) : FACTOR_WORDS['passkey']);
  if (m.has('mail')) out.push(FACTOR_WORDS['mail']);
  for (const x of m) if (!['pwd', 'otp', 'hwk', 'mail', 'mfa'].includes(x)) out.push(x);
  return out.join(' + ') || amr;
}

/**
 * An event's detail as lines: one per field in the detail's order; references as chips; `changes` and
 * any other [old, new] pair as "old → new"; null, "", [] and {} dropped; ids shortened; the coded values
 * of sign-in events in words, the sign-in methods and factor kinds included; the client address, where
 * given, last.
 */
export function detailLines(detail: Record<string, unknown> | null, clientAddr?: string): DetailLine[] {
  const out: DetailLine[] = [];
  for (const [key, v] of Object.entries(detail ?? {})) {
    if (empty(v)) continue;
    if (key === 'factors' && typeof v === 'string') {
      out.push({ key, text: v.split(' ').filter(Boolean).map((k) => FACTOR_WORDS[k] ?? k).join(' + ') });
    } else if (key === 'amr' && typeof v === 'string') {
      out.push({ key, text: methodWords(v, detail?.['passkeys']) });
    } else if (key === 'passkeys' && typeof v === 'string') {
      out.push({ key, text: passkeyWords(v) });
    } else if (typeof v === 'string' && WORDS[key]?.[v]) {
      out.push({ key, text: WORDS[key][v] });
    } else if (key === 'changes' && typeof v === 'object' && !Array.isArray(v)) {
      for (const [k, pair] of Object.entries(v as Record<string, unknown>)) {
        if (Array.isArray(pair) && pair.length === 2) out.push({ key: k, from: changeText(pair[0]), to: changeText(pair[1]) });
        else if (!empty(pair)) out.push({ key: k, ...shown(pair) });
      }
    } else if (isRef(v)) {
      out.push({ key, refs: [{ ...v, hint: v.kind ?? HINT[key] ?? 'folder' }] });
    } else if (Array.isArray(v) && v.every(isRef)) {
      out.push({ key, refs: v.map((r) => ({ ...r, hint: r.kind ?? HINT[key] ?? 'folder' })) });
    } else if (Array.isArray(v) && v.length === 2 && v.every((x) => x === null || typeof x !== 'object')) {
      out.push({ key, from: shown(v[0]).text, to: shown(v[1]).text });
    } else if (Array.isArray(v) && v.every((x) => typeof x !== 'object')) {
      out.push({ key, text: listOf(v.map((x) => shown(x).text), 'unit') });
    } else {
      out.push({ key, ...shown(v) });
    }
  }
  if (clientAddr) out.push({ key: t('admin.audit.client_address'), text: clientAddr });
  return out;
}

/** The catalog key of each known code (audit.noun.<code>, audit.verb.<code>): an action's words, read where shown. */
function keysOf(prefix: string, codes: readonly string[]): Record<string, Key> {
  return Object.fromEntries(codes.map((c) => [c, `${prefix}.${c}` as Key]));
}
const NOUN = keysOf('admin.audit.noun', [
  'acl', 'membership', 'membership.request', 'user', 'group', 'folder', 'client',
  'client.principals', 'client.groups', 'client.secret',
  'user.avatar', 'user.email', 'user.password', 'user.password.reset', 'user.mfa',
  'directory', 'policy', 'theme', 'consent', 'signin', 'signin.code', 'user.signin',
  'device',
]);
const VERB = keysOf('admin.audit.verb', [
  'create', 'delete', 'update', 'move', 'add', 'remove', 'expire',
  'grant', 'revoke', 'set', 'rotate', 'request', 'bootstrap',
  'principals', 'groups', 'approve', 'verified', 'withdraw', 'decline',
  'success', 'failure', 'throttled', 'send', 'mail',
]);
const PLUS = new Set(['create', 'add', 'grant', 'set', 'bootstrap', 'approve', 'verified']);
const MINUS = new Set(['delete', 'remove', 'revoke', 'expire', 'decline', 'withdraw']);
/** Actions that are an event of their own and the noun of longer ones: "membership.request" is "Membership requested". */
const OWN_VERB = new Set(['membership.request']);

/** An action code as words with a tone: "membership.add" is "Membership added", +. */
export function actionLabel(action: string): { text: string; tone: '+' | '-' | '' } {
  const parts = action.split('.');
  const verb = parts.at(-1) ?? action;
  const noun = NOUN[action] && !OWN_VERB.has(action) ? action : parts.slice(0, -1).join('.');
  const nounKey = NOUN[noun] ?? NOUN[parts[0]];
  const name = nounKey ? t(nounKey) : parts[0];
  const text = t('admin.audit.label', { noun: name, verb: VERB[verb] ? t(VERB[verb]) : verb.replace(/_/g, ' ') });
  return { text, tone: PLUS.has(verb) ? '+' : MINUS.has(verb) ? '-' : '' };
}

function refName(v: unknown): string {
  return isRef(v) ? displayName(v as Ref) : typeof v === 'string' ? v : '';
}

/** What an event did to its target, in a few words: "+ nina" for a membership added, "+ create for hr" for a grant. */
export function subject(e: Pick<AuditEvent, 'action' | 'detail'>): string {
  const d = e.detail ?? {};
  const { tone } = actionLabel(e.action);
  const sign = tone === '-' ? '−' : '+';
  if (e.action.startsWith('membership.')) return d['member'] ? `${tone === '-' ? '−' : '+'} ${refName(d['member'])}` : '';
  if (e.action.startsWith('acl.')) return d['permission'] ? t('admin.audit.subject_acl', { sign, permission: String(d['permission']), name: refName(d['principal']) }) : '';
  if (e.action === 'client.principals' || e.action === 'client.groups') {
    const names = (k: string) => (Array.isArray(d[k]) ? (d[k] as unknown[]).map(refName).filter(Boolean) : []);
    return listOf([...names('added').map((n) => '+ ' + n), ...names('removed').map((n) => '− ' + n)], 'unit');
  }
  return '';
}

/** The time presets; `label` a catalog key. */
const PRESETS = [
  { key: 'any', label: 'admin.audit.preset.any', hours: 0 },
  { key: '24h', label: 'admin.audit.preset.24h', hours: 24 },
  { key: '7d', label: 'admin.audit.preset.7d', hours: 24 * 7 },
  { key: '30d', label: 'admin.audit.preset.30d', hours: 24 * 30 },
] as const;

/** The audit query's start: a preset reaches back from now; "any" is open. */
export function range(preset: string, now: Date): { since?: string } {
  const p = PRESETS.find((x) => x.key === preset);
  return p?.hours ? { since: new Date(now.getTime() - p.hours * 3600_000).toISOString() } : {};
}

/**
 * Audit events, newest first, in numbered pages by the API's cursor (design Decision 13): Time | Actor | Action | Target
 * and a chevron opening the detail. With `object`: that object's events, without the Target column.
 *
 * On the whole log (`paged`) the toolbar filters the trail by actor (a combobox over the people, groups and clients
 * the search finds), by action (a combobox over the actions the API knows, typed to filter) and by time; the cursor
 * pager sits at its right end, and a clear slot appears while a filter is set. The filters are the page's URL
 * parameters (`actor`, `action`, `period`, `from`, `to`): the inputs carry them in, and a change navigates with them,
 * so a page reached by its address shows the filtered trail. Changing a filter returns to the first page.
 */
@Component({
  selector: 'idp-audit-list',
  imports: [Chip, Combobox, ComboboxOption, DatePipe, Icon, Pager, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  // The list is the audit card's whole body: the card is busy while a page loads.
  host: { '[attr.aria-busy]': 'paging.loading() || null' },
  template: `
    @if (paged()) {
      <div class="kit-toolbar">
        <div class="kit-bar-start">
        <div class="kit-filters"><span class="kit-filters-title">{{ 'admin.list.filters' | t }}</span>
        <kit-combobox
          class="kit-search actor"
          [label]="'admin.audit.actor' | t"
          [placeholder]="'admin.audit.actor_placeholder' | t"
          [lookUp]="lookUpActors"
          [textOf]="actorName"
          [query]="actorText()"
          [noMatch]="'admin.audit.no_actor' | t"
          [errorText]="errorText"
          (queryChange)="actorTyped($event)"
          [clearLabel]="'admin.list.clear' | t"
          (picked)="setParams({ actor: $event.id })"
          (cleared)="actorTyped('')"
        >
          <ng-template kitComboboxOption let-o><idp-chip [obj]="o" [link]="false" /></ng-template>
        </kit-combobox>
        <kit-combobox
          class="kit-search action"
          [label]="'admin.audit.action' | t"
          [placeholder]="'admin.audit.action_placeholder' | t"
          [minLength]="0"
          [lookUp]="lookUpActions"
          [textOf]="actionName"
          [query]="actionText()"
          [noMatch]="'admin.audit.no_action' | t"
          [errorText]="errorText"
          (queryChange)="actionTyped($event)"
          [clearLabel]="'admin.list.clear' | t"
          (picked)="setParams({ action: $event })"
          (cleared)="actionTyped('')"
        />
        <div class="range" role="group" [attr.aria-label]="'admin.audit.time' | t">
          <label class="visually-hidden" [for]="id + '-when'">{{ 'admin.audit.time_range' | t }}</label>
          <select [id]="id + '-when'" (change)="choose($event)">
            @for (p of presets; track p.key) { <option [value]="p.key" [selected]="preset() === p.key">{{ p.label | t }}</option> }
          </select>
        </div>
        @if (filtered()) {
          <button type="button" class="kit-btn ghost clear" (click)="clearAll()">{{ 'admin.audit.clear' | t }}</button>
        }
        </div>
        </div>
        <div class="kit-bar-end"><kit-pager [paging]="paging" /></div>
      </div>
    }
    @if (paging.error(); as e) { <p class="kit-notice bad" role="alert">{{ apiError(e).message }}</p> }
    <div class="idp-ev-list" [class.no-target]="!!object()" role="list">
      <div class="idp-ev ev-head" aria-hidden="true">
        <span></span><span>{{ 'admin.audit.time' | t }}</span><span>{{ 'admin.audit.actor' | t }}</span><span>{{ 'admin.audit.action' | t }}</span>@if (!object()) { <span>{{ 'admin.audit.target' | t }}</span> }
      </div>
      @for (e of paging.items(); track e.id) {
        <div class="idp-ev" role="listitem" [class.open]="open().has(e.id)">
          <span class="tog">
            <button type="button" class="kit-btn icon" [attr.aria-expanded]="open().has(e.id)" [attr.aria-label]="'admin.audit.details_of' | t: { action: label(e).text }" [title]="'admin.audit.details' | t" (click)="toggle(e.id)">
              <kit-icon name="chevron-right" />
            </button>
          </span>
          <span class="time" [title]="e.occurred_at | date: 'yyyy-MM-dd HH:mm:ss'">{{ e.occurred_at | date: 'yyyy-MM-dd HH:mm' }}</span>
          <span class="actor">
            @if (e.actor.id === null && e.actor.name === 'anonymous') {
              <span class="anon">{{ 'admin.audit.anonymous' | t }}</span>
            } @else if (e.actor.id === null && !e.actor.deleted) {
              <span class="kit-chip kit-chip-compact sys"><span class="kit-chip-ico"><kit-icon name="cog" /></span><span class="kit-chip-name">{{ e.actor.name }}</span></span>
            } @else {
              <idp-chip [obj]="$any(e.actor)" [showPath]="false" />
            }
          </span>
          <span class="action">
            @if (label(e); as a) { <span class="tag" [class]="'tag t' + (a.tone === '+' ? 'p' : a.tone === '-' ? 'm' : 'n')"><span class="dot" aria-hidden="true"></span>{{ a.text }}</span> }
          </span>
          @if (!object()) {
            <span class="target"><span class="arrow" aria-hidden="true">→</span>@if (e.target) { <idp-chip [obj]="e.target" [showPath]="false" /> } @else { <span class="none" [title]="'admin.audit.no_target' | t">—</span> }@if (subj(e); as x) { <span class="subj">{{ x }}</span> }</span>
          } @else if (subj(e); as x) {
            <span class="target"><span class="subj">{{ x }}</span></span>
          }
          @if (open().has(e.id)) {
            <dl class="detail">
              @for (l of lines(e); track $index) {
                <dt>{{ l.key }}</dt>
                <dd>
                  @if (l.refs) {
                    @for (r of l.refs; track r.id) { <idp-chip size="inline" [obj]="r" [kindHint]="r.hint" [link]="false" /> }
                  } @else if (l.from !== undefined) {
                    <span>{{ l.from }}</span> <kit-icon class="arr" name="arrow-right" /> <span>{{ l.to }}</span>
                  } @else {
                    <span [attr.title]="l.title ?? null">{{ l.text }}</span>
                  }
                </dd>
              } @empty {
                <dd class="muted">{{ 'admin.audit.no_details' | t }}</dd>
              }
            </dl>
          }
        </div>
      } @empty {
        @if (!paging.loading()) { <div class="kit-empty small"><p>{{ (paging.hasPrev() || paging.hasNext() ? 'admin.audit.none_on_page' : ranged() ? 'admin.audit.none_in_time' : 'admin.audit.none_yet') | t }}</p></div> }
      }
    </div>
  `,
  styles: `
    :host { display: block; position: relative; }
    /* Three parts in one row (ui.md 4.8.3): the filters, the clear slot, then the pager at the right end; the row wraps only when narrow (4.5.2). */
    .kit-search.actor, .kit-search.action { flex: 0 1 13rem; min-width: 8rem; }
    .range { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
    .range input { width: 9.5rem; }
    .range select { width: 8.5rem; }
    .clear { font-size: var(--font-size-s); }
    .idp-ev-list { --cols: 2rem 8.5rem minmax(0, 1fr) 11rem minmax(0, 1.3fr); }
    .idp-ev-list.no-target { --cols: 2rem 8.5rem minmax(0, 1fr) 11rem minmax(0, 1fr); }
    /* The summary line is the first grid row with its own minimum height: opening the detail (a second
       row) must not shrink it, as a min-height on the whole row did, which made the line jump. */
    .idp-ev {
      display: grid; grid-template-columns: var(--cols); grid-template-rows: minmax(2.5rem, auto); align-items: center; column-gap: var(--space-4);
      padding: var(--space-1) var(--space-5); border-top: 1px solid var(--color-border);
    }
    .target { display: flex; align-items: center; flex-wrap: wrap; gap: var(--space-1) var(--space-2); }
    .arrow { display: none; color: var(--color-text-muted); }
    .subj { color: var(--color-text-muted); font-size: var(--font-size-s); }
    .tag { display: inline-flex; align-items: center; gap: var(--space-2); font-size: var(--font-size-s); font-weight: 500; }
    .dot { width: 0.45rem; height: 0.45rem; border-radius: 50%; background: var(--color-text-muted); flex: none; }
    .tp .dot { background: var(--tone-ok); } .tm .dot { background: var(--tone-bad); }
    .idp-ev:hover:not(.ev-head) { background: var(--color-surface-hover); }
    .idp-ev.open { background: var(--color-surface-sunken); }
    /* The column heads: equal air above and below their line, sized to the text (not the row's minimum). */
    .ev-head { border-top: 0; grid-template-rows: auto; padding-top: var(--space-3); padding-bottom: var(--space-3); font-size: var(--font-size-xs); font-weight: 600;
      letter-spacing: 0.06em; text-transform: uppercase; color: var(--color-text-muted); }
    .time { white-space: nowrap; font-size: var(--font-size-s); color: var(--color-text-muted); font-variant-numeric: tabular-nums; }
    .actor, .target { min-width: 0; }
    .sys { align-items: center; }
    .sys .kit-chip-ico { color: var(--color-text-muted); background: var(--color-surface-hover); }
    .sys .kit-chip-name { color: var(--color-text-muted); }
    .anon, .none { color: var(--color-text-muted); font-size: var(--font-size-s); }
    .tog { display: flex; margin-left: calc(-1 * var(--space-2)); }
    .tog kit-icon { transition: transform var(--transition-fast); }
    .tog [aria-expanded='true'] kit-icon { transform: rotate(90deg); }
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
      .idp-ev, .idp-ev-list.no-target .idp-ev { grid-template-columns: auto auto minmax(0, 1fr); grid-template-rows: none; grid-template-areas: 'tog action time' '. actor actor' '. target target'; column-gap: var(--space-3); row-gap: var(--space-1); padding: var(--space-2) var(--space-4); }
      .time { grid-area: time; text-align: right; } .tog { grid-area: tog; } .action { grid-area: action; } .actor { grid-area: actor; } .target { grid-area: target; }
      .arrow { display: inline; }
    }
  `,
})
export class AuditList {
  protected readonly apiError = apiError;
  private readonly api = inject(AdminApi);
  /** An object's id: its events only, without the Target column. */
  readonly object = input<string>();
  /** The first page size; the pager's default when unset. */
  readonly limit = input<number>();
  /** Whether the pager and the filters are shown (the whole log); the overview and an object's log show neither. */
  readonly paged = input(true);
  /** The filters in force: the actor's id, the action's code, the period (a key of PRESETS). Held here, never in the URL. */
  protected readonly actorId = signal('');
  protected readonly actionCode = signal('');
  protected readonly periodKey = signal('any');
  protected readonly paging = new Paging<AuditEvent>();
  protected readonly open = signal<ReadonlySet<string>>(new Set());
  protected readonly lines = (e: AuditEvent) => detailLines(e.detail, e.client_addr);
  protected readonly label = (e: AuditEvent) => actionLabel(e.action);
  protected readonly subj = subject;

  private static seq = 0;
  protected readonly id = `audit-${++AuditList.seq}`;
  protected readonly presets = PRESETS;
  /** The period in force: a preset key, `any` when the URL names none the list knows. */
  protected readonly preset = computed(() => (PRESETS.some((p) => p.key === this.periodKey()) ? this.periodKey() : 'any'));
  protected readonly ranged = computed(() => this.preset() !== 'any');
  protected readonly filtered = computed(() => !!this.actorId() || !!this.actionCode() || this.preset() !== 'any');
  /** The texts of the actor and action fields: the picked name or action, what is typed. */
  protected readonly actorText = signal('');
  protected readonly actionText = signal('');
  protected readonly actorName = (o: ListObj) => displayName(o);
  protected readonly actionName = (code: string) => actionLabel(code).text;
  protected readonly errorText = (e: unknown) => apiError(e).message;
  private actionCodes?: Promise<string[]>;

  constructor() {
    effect(() => {
      const object = this.object();
      const limit = this.limit();
      const actor = this.actorId();
      const action = this.actionCode();
      const { since } = range(this.preset(), new Date());
      untracked(() => {
        this.open.set(new Set());
        if (limit) this.paging.size.set(limit);
        void this.paging.load((before, limit) => this.api.audit({ object, actor, action, before, since, limit }));
      });
    });
    effect(() => {
      const id = this.actorId();
      untracked(() => void this.showActor(id));
    });
    effect(() => {
      const code = this.actionCode();
      untracked(() => this.actionText.set(code ? actionLabel(code).text : ''));
    });
  }

  /** The people, groups and clients the search finds, for the actor field; inactive ones too. */
  protected readonly lookUpActors = (q: string): Promise<ListObj[]> =>
    this.api.search(q, { kinds: ['user', 'group', 'client'], inactive: true, limit: SHOWN }).then((r) => r.items);

  /** The actions the API knows, filtered by the typed text (by code or by words); an empty text lists all. */
  protected readonly lookUpActions = (q: string): Promise<string[]> => {
    this.actionCodes ??= this.api.auditActions().catch((e: unknown) => {
      this.actionCodes = undefined;
      throw e;
    });
    const needle = q.trim().toLowerCase();
    return this.actionCodes.then((codes) =>
      codes.filter((c) => !needle || c.includes(needle) || actionLabel(c).text.toLowerCase().includes(needle)),
    );
  };

  /** The range select: a preset, or any time. */
  protected choose(e: Event): void {
    const key = (e.target as HTMLSelectElement).value;
    this.setParams({ period: key === 'any' ? null : key });
  }

  /** The text of the actor field changed by the reader: emptied, the actor filter ends. */
  protected actorTyped(text: string): void {
    this.actorText.set(text);
    if (!text.trim() && this.actorId()) this.setParams({ actor: null });
  }

  protected actionTyped(text: string): void {
    this.actionText.set(text);
    if (!text.trim() && this.actionCode()) this.setParams({ action: null });
  }

  /** The clear slot: every filter reset, the fields emptied. */
  protected clearAll(): void {
    this.actorText.set('');
    this.actionText.set('');
    this.setParams({ actor: null, action: null, period: null });
  }

  /** Sets filters in place (null clears one); the trail reloads from the first page. */
  protected setParams(p: Record<string, string | null>): void {
    if ('actor' in p) this.actorId.set(p['actor'] ?? '');
    if ('action' in p) this.actionCode.set(p['action'] ?? '');
    if ('period' in p) this.periodKey.set(p['period'] ?? 'any');
  }

  /** The actor field shows the name of the actor in the URL; an actor the caller cannot read shows its short id. */
  private async showActor(id: string): Promise<void> {
    if (!id) {
      this.actorText.set('');
      return;
    }
    const found = (await resolve(this.api, [id]).catch(() => new Map<string, ListObj>())).get(id);
    if (this.actorId() === id) this.actorText.set(found ? displayName(found) : shown(id).text);
  }

  protected toggle(id: string): void {
    this.open.update((s) => {
      const n = new Set(s);
      if (!n.delete(id)) n.add(id);
      return n;
    });
  }
}
