import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Icon } from '@idp/kit';
import { AdminApi, type Statistics } from './admin-api';
import { T, type Key, t } from './i18n';
import { type ChartLine, LineChart } from './line-chart';
import { PageHead } from './page-head';
import { STEPS } from './rules';
import { figureLines, total } from './stats-card';

/** The periods of the view (sign-in-statistics design Decision 11): hourly up to a week, daily (UTC days) beyond. */
export const PERIODS = [
  { key: '24h', label: 'stats.p_24h', bucket: 'hour' },
  { key: '7d', label: 'stats.p_7d', bucket: 'hour' },
  { key: '30d', label: 'stats.p_30d', bucket: 'day' },
  { key: '13m', label: 'stats.p_13m', bucket: 'day' },
] as const satisfies readonly { key: string; label: Key; bucket: 'hour' | 'day' }[];

/** The request of a period ending now: `from` reaches back 24 hours, 7 days, 29 days (30 UTC days with today's) or 13 months. */
export function periodQuery(key: string, now: Date): { bucket: 'hour' | 'day'; from: string; to: string } {
  const p = PERIODS.find((x) => x.key === key) ?? PERIODS[0];
  const from = new Date(now);
  if (p.key === '24h') from.setTime(now.getTime() - 24 * 3600_000);
  else if (p.key === '7d') from.setTime(now.getTime() - 7 * 24 * 3600_000);
  else if (p.key === '30d') from.setTime(now.getTime() - 29 * 24 * 3600_000);
  else from.setUTCMonth(from.getUTCMonth() - 13);
  return { bucket: p.bucket, from: from.toISOString(), to: now.toISOString() };
}

export const OUTCOMES = [
  { key: 'success', label: 'stats.o_success' },
  { key: 'failure', label: 'stats.o_failure' },
  { key: 'throttled', label: 'stats.o_throttled' },
  { key: 'requested', label: 'stats.o_requested' },
  { key: 'mismatch', label: 'stats.o_mismatch' },
] as const satisfies readonly { key: string; label: Key }[];

/** One row per step in the response's order, the period's total per outcome; null where the step has no such outcome. */
export function totals(s: Statistics): { step: string; label: string; cells: (number | null)[] }[] {
  const rows = new Map<string, Map<string, number>>();
  for (const x of s.series) {
    if (!rows.has(x.metric)) rows.set(x.metric, new Map());
    rows.get(x.metric)!.set(x.action, total(x.values));
  }
  return [...rows].map(([step, by]) => ({ step, label: STEPS[step] ?? step, cells: OUTCOMES.map((o) => by.get(o.key) ?? null) }));
}

/** /admin/statistics: the sign-in statistics over a chosen period, for instance administrators (the route's guard). */
@Component({
  selector: 'idp-stats-page',
  imports: [Icon, LineChart, PageHead, RouterLink, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <idp-page-head>
      <nav class="adm-crumbs" [attr.aria-label]="'stats.location' | t"><a routerLink="/">{{ 'stats.overview' | t }}</a><idp-icon class="sep" name="chevron-right" /><span aria-current="page">{{ 'stats.title' | t }}</span></nav>
      <div class="page-title"><span class="big-ico plain" aria-hidden="true"><idp-icon name="shield" /></span><h1>{{ 'stats.title' | t }}</h1></div>
      <p class="page-sub">{{ 'stats.sub' | t }}</p>
      <nav class="kit-tabs" [attr.aria-label]="'stats.period' | t">
        @for (p of periods; track p.key) {
          <a [routerLink]="[]" [queryParams]="{ period: p.key }" [class.active]="p.key === current()" [attr.aria-current]="p.key === current() ? 'page' : null">{{ p.label | t }}</a>
        }
      </nav>
    </idp-page-head>
    @if (error(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
    @if (stats(); as s) {
      <div class="kit-stack">
        <section class="card">
          <div class="legend">
            @for (l of lines(); track l.label) {
              <span><span class="swatch" [style.background]="l.color" aria-hidden="true"></span>{{ l.label }} <strong>{{ sum(l.values) }}</strong></span>
            }
          </div>
          <idp-line-chart [lines]="lines()" [from]="s.from" [bucket]="s.bucket" [height]="220" />
          @if (s.bucket === 'day') { <p class="note">{{ 'stats.utc_days' | t }}</p> }
        </section>
        <section class="card flush">
          <div class="kit-section-head"><h2>{{ 'stats.totals' | t }}</h2></div>
          <table class="totals">
            <thead><tr><th scope="col">{{ 'stats.step' | t }}</th>@for (o of outcomes; track o.key) { <th scope="col">{{ o.label | t }}</th> }</tr></thead>
            <tbody>
              @for (r of rows(); track r.step) {
                <tr><th scope="row">{{ r.label }}</th>@for (c of r.cells; track $index) { <td>{{ c ?? '–' }}</td> }</tr>
              }
            </tbody>
          </table>
        </section>
      </div>
    }
  `,
  styles: `
    .legend { display: flex; flex-wrap: wrap; gap: var(--space-2) var(--space-5); margin-bottom: var(--space-4); font-size: var(--font-size-s); color: var(--color-text-muted); }
    .legend strong { color: var(--color-text); font-variant-numeric: tabular-nums; }
    .swatch { display: inline-block; width: 0.75rem; height: 0.2rem; border-radius: 1px; margin-right: var(--space-2); vertical-align: middle; }
    .note { margin: var(--space-3) 0 0; font-size: var(--font-size-s); color: var(--color-text-muted); }
    .totals { width: 100%; border-collapse: collapse; font-size: var(--font-size-s); }
    .totals th, .totals td { padding: var(--space-2) var(--space-5); border-top: 1px solid var(--color-border); text-align: right; font-variant-numeric: tabular-nums; }
    .totals th[scope='row'], .totals thead th:first-child { text-align: left; font-weight: 500; }
    .totals thead th { border-top: 0; font-size: var(--font-size-xs); font-weight: 600; letter-spacing: 0.06em; text-transform: uppercase; color: var(--color-text-muted); }
  `,
})
export class StatsPage {
  private readonly api = inject(AdminApi);
  /** The query parameter `period`: 24h (the default), 7d, 30d or 13m. */
  readonly period = input<string>();
  protected readonly periods = PERIODS;
  protected readonly outcomes = OUTCOMES;
  protected readonly current = computed(() => PERIODS.find((p) => p.key === this.period())?.key ?? '24h');
  protected readonly stats = signal<Statistics | null>(null);
  protected readonly error = signal('');
  protected readonly lines = computed<ChartLine[]>(() => {
    const s = this.stats();
    return s ? figureLines(s) : [];
  });
  protected readonly rows = computed(() => {
    const s = this.stats();
    return s ? totals(s) : [];
  });
  protected readonly sum = total;
  /** The latest request: an answer to an earlier one (a period left before it arrived) is dropped. */
  private seq = 0;

  constructor() {
    effect(() => {
      const q = periodQuery(this.current(), new Date());
      untracked(() => {
        const n = ++this.seq;
        this.api.statistics(q).then(
          (s) => {
            if (n !== this.seq) return;
            this.error.set('');
            this.stats.set(s);
          },
          () => {
            if (n === this.seq) this.error.set(t('stats.load_failed'));
          },
        );
      });
    });
  }
}
