import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Icon, Notice, PageHead } from '@pico/pico-uikit';
import { type ChartLine, LineChart } from './line-chart';
import { total } from './rules';
import { type Statistics, ToolsApi } from './tools-api';
import { type AdminKey, t } from '../i18n/messages';

/** The periods of the view: hourly up to a week, daily (UTC days) beyond. */
export const PERIODS = [
  { key: '24h', labelKey: 'admin.stats_page.last_24_hours', bucket: 'hour' },
  { key: '7d', labelKey: 'admin.stats_page.last_7_days', bucket: 'hour' },
  { key: '30d', labelKey: 'admin.stats_page.last_30_days', bucket: 'day' },
  { key: '13m', labelKey: 'admin.stats_page.last_13_months', bucket: 'day' },
] as const;

/** The request of a period ending now: 24 hours, 7 days, 29 days (30 UTC days with today's) or 13 months. */
export function periodQuery(key: string, now: Date): { bucket: 'hour' | 'day'; from: string; to: string } {
  const p = PERIODS.find((x) => x.key === key) ?? PERIODS[0];
  const from = new Date(now);
  if (p.key === '24h') from.setTime(now.getTime() - 24 * 3600_000);
  else if (p.key === '7d') from.setTime(now.getTime() - 7 * 24 * 3600_000);
  else if (p.key === '30d') from.setTime(now.getTime() - 29 * 24 * 3600_000);
  else from.setUTCMonth(from.getUTCMonth() - 13);
  return { bucket: p.bucket, from: from.toISOString(), to: now.toISOString() };
}

/** The outcomes of the totals table, in its column order. */
export const OUTCOMES = [
  { key: 'success', labelKey: 'admin.stats_page.outcome_succeeded' },
  { key: 'failure', labelKey: 'admin.stats.f_failed' },
  { key: 'throttled', labelKey: 'admin.stats_page.outcome_refused' },
  { key: 'requested', labelKey: 'admin.stats.o_requested' },
  { key: 'mismatch', labelKey: 'admin.stats.o_mismatch' },
] as const;

/** The step names of the totals table. */
export const STEPS: Record<string, AdminKey> = {
  signin: 'admin.policy.h_sign_in',
  password: 'admin.step.password',
  passkey: 'admin.step.passkey',
  second_factor: 'admin.step.second_factor',
  code: 'admin.audit.factor.mail',
  password_reset: 'admin.step.password_reset',
  signup: 'admin.step.signup',
  resume: 'admin.stats_page.step_resume',
};

/** The card's four figures: each sums the series it covers. */
export const FIGURES = [
  { key: 'ok', labelKey: 'admin.stats_page.fig_signed_in', color: 'var(--tone-ok)', of: (m: string, a: string) => m === 'signin' && a === 'success' },
  { key: 'failed', labelKey: 'admin.stats.f_failed', color: 'var(--tone-bad)', of: (m: string, a: string) => (m === 'password' || m === 'passkey') && a === 'failure' },
  { key: 'mfa', labelKey: 'admin.stats.f_mfa', color: 'var(--tone-warn)', of: (m: string, a: string) => m === 'second_factor' && a === 'failure' },
  { key: 'refused', labelKey: 'admin.stats_page.fig_refused', color: 'var(--tone-info)', of: (_m: string, a: string) => a === 'throttled' },
] as const;

/** Each figure's values per bucket, as chart lines. */
export function figureLines(s: Statistics): ChartLine[] {
  const n = s.series[0]?.values.length ?? 0;
  return FIGURES.map((f) => {
    const values = new Array<number>(n).fill(0);
    for (const x of s.series) if (f.of(x.metric, x.action)) x.values.forEach((v, i) => (values[i] += v));
    return { label: t(f.labelKey), values, color: f.color };
  });
}

/** One row per step in the response's order, the period's total per outcome; null where the step has no such outcome. */
export function totals(s: Statistics): { step: string; label: string; cells: (number | null)[] }[] {
  const rows = new Map<string, Map<string, number>>();
  for (const x of s.series) {
    if (!rows.has(x.metric)) rows.set(x.metric, new Map());
    rows.get(x.metric)!.set(x.action, total(x.values));
  }
  return [...rows].map(([step, by]) => ({
    step,
    label: STEPS[step] ? t(STEPS[step]) : step,
    cells: OUTCOMES.map((o) => by.get(o.key) ?? null),
  }));
}

/** /statistics?period=: the sign-in statistics over a chosen period, for whoever holds admin on the root folder (the route's guard). */
@Component({
  selector: 'idp-stats-page',
  imports: [Icon, LineChart, Notice, PageHead, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kit-page-head>
      <nav class="kit-crumbs" [attr.aria-label]="t('admin.stats_page.breadcrumb')"><ol><li><a routerLink="/">{{ t('admin.nav.overview') }}</a></li><li><span aria-current="page">{{ t('admin.stats.title') }}</span></li></ol></nav>
      <div class="kit-page-heading"><span class="kit-big-ico kit-plain" aria-hidden="true"><kit-icon name="shield" /></span><h1>{{ t('admin.stats.title') }}</h1></div>
      <p class="kit-page-sub">{{ t('admin.stats_page.sub') }}</p>
      <nav class="kit-tabs" [attr.aria-label]="t('admin.stats.period')">
        @for (p of periods; track p.key) {
          <a [routerLink]="[]" [queryParams]="{ period: p.key }" [class.is-active]="p.key === current()" [attr.aria-current]="p.key === current() ? 'page' : null">{{ t(p.labelKey) }}</a>
        }
      </nav>
      <div class="kit-ph-notice">
        @if (error(); as e) { <kit-notice tone="bad"><span class="kit-visually-hidden">{{ t('admin.stats_page.error_prefix') }}</span>{{ e }}</kit-notice> }
      </div>
    </kit-page-head>

    @if (stats(); as s) {
      <div class="kit-stack">
        <section class="kit-card">
          <div class="kit-card-body-padded">
            <div class="legend">
              @for (l of lines(); track l.label) {
                <span><span class="swatch" [style.background]="l.color" aria-hidden="true"></span>{{ l.label }} <strong>{{ sum(l.values) }}</strong></span>
              }
            </div>
            <idp-line-chart [lines]="lines()" [from]="s.from" [bucket]="s.bucket" [height]="220" />
            @if (s.bucket === 'day') { <p class="note">{{ t('admin.stats.utc_days') }}</p> }
          </div>
        </section>
        <section class="kit-card">
          <div class="kit-card-head"><div class="kit-bar-start"><h2>{{ t('admin.stats_page.totals') }}</h2></div></div>
          <div class="kit-card-body">
            <table class="kit-table">
              <thead>
                <tr><th scope="col">{{ t('admin.stats.step') }}</th>@for (o of outcomes; track o.key) { <th scope="col">{{ t(o.labelKey) }}</th> }</tr>
              </thead>
              <tbody>
                @for (r of rows(); track r.step) {
                  <tr><th scope="row">{{ r.label }}</th>@for (c of r.cells; track $index) { <td class="num">{{ c ?? '–' }}</td> }</tr>
                }
              </tbody>
            </table>
          </div>
        </section>
      </div>
    }
  `,
  styles: `
    .legend { display: flex; flex-wrap: wrap; gap: var(--space-2) var(--space-5); margin-bottom: var(--space-4); font-size: var(--font-size-s); color: var(--color-text-muted); }
    .legend strong { color: var(--color-text); font-variant-numeric: tabular-nums; }
    .swatch { display: inline-block; width: 0.75rem; height: 0.2rem; border-radius: 1px; margin-right: var(--space-2); vertical-align: middle; }
    .note { margin: var(--space-3) 0 0; font-size: var(--font-size-s); color: var(--color-text-muted); }
    .num { text-align: end; font-variant-numeric: tabular-nums; }
  `,
})
export class StatsPage {
  private readonly api = inject(ToolsApi);
  /** The query parameter `period`: 24h (the default), 7d, 30d or 13m. */
  readonly period = input<string>();
  protected readonly t = t;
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
  /** The latest request: an answer to an earlier period is dropped. */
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
            if (n === this.seq) this.error.set(t('admin.stats.load_failed'));
          },
        );
      });
    });
  }
}
