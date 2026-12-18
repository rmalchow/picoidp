import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Icon } from '@idp/shared';
import { AdminApi, type Statistics } from './admin-api';
import { T, type Key, t } from './i18n';
import { type ChartLine, LineChart } from './line-chart';

/** A figure of the card: the series it sums ("metric/action", or "*\/throttled" for every refusal). */
interface Figure {
  key: string;
  label: Key;
  color: string;
  of: (metric: string, action: string) => boolean;
}

/** The card's four figures (sign-in-statistics design Decision 10). */
export const FIGURES: readonly Figure[] = [
  { key: 'ok', label: 'admin.stats.f_ok', color: 'var(--tone-ok)', of: (m, a) => m === 'signin' && a === 'success' },
  { key: 'failed', label: 'admin.stats.f_failed', color: 'var(--tone-bad)', of: (m, a) => (m === 'password' || m === 'passkey') && a === 'failure' },
  { key: 'mfa', label: 'admin.stats.f_mfa', color: 'var(--tone-warn)', of: (m, a) => m === 'second_factor' && a === 'failure' },
  { key: 'refused', label: 'admin.stats.o_throttled', color: 'var(--tone-info)', of: (_m, a) => a === 'throttled' },
];

/** Each figure's values per bucket: the sum of the series it covers; the labels in the current language. */
export function figureLines(s: Statistics): ChartLine[] {
  const n = s.series[0]?.values.length ?? 0;
  return FIGURES.map((f) => {
    const values = new Array<number>(n).fill(0);
    for (const x of s.series) if (f.of(x.metric, x.action)) x.values.forEach((v, i) => (values[i] += v));
    return { label: t(f.label), values, color: f.color };
  });
}

export const total = (values: readonly number[]): number => values.reduce((a, b) => a + b, 0);

/**
 * The Overview's sign-in card: the last 24 hours' successful and failed sign-ins, second-factor failures and
 * throttle refusals, a chart per hour, and the way to /statistics. Renders nothing when the statistics cannot be
 * read (403 for anyone but an instance administrator, or any error).
 */
@Component({
  selector: 'idp-stats-card',
  imports: [Icon, LineChart, RouterLink, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (stats(); as s) {
      <section class="kit-card stats">
        <div class="kit-card-head">
          <h2>{{ 'admin.stats.card_title' | t }}</h2>
          <a routerLink="/statistics" class="kit-btn ghost">{{ 'admin.stats.details' | t }} <kit-icon name="arrow-right" /></a>
        </div><div class="kit-card-body-padded">
        <div class="figures">
          @for (l of lines(); track l.label) {
            <div class="fig"><span class="n" [style.color]="l.color">{{ sum(l.values) }}</span><span class="l">{{ l.label }}</span></div>
          }
        </div>
        <idp-line-chart [lines]="lines()" [from]="s.from" bucket="hour" [height]="64" />
      </div></section>
    }
  `,
  styles: `
    .figures { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: var(--space-4); margin-bottom: var(--space-4); }
    .fig { display: flex; flex-direction: column; }
    .n { font-size: var(--font-size-2xl); font-weight: 600; line-height: 1.1; font-variant-numeric: tabular-nums; }
    .l { color: var(--color-text-muted); font-size: var(--font-size-s); }
    @media (max-width: 48rem) { .figures { grid-template-columns: 1fr 1fr; } }
  `,
})
export class StatsCard {
  private readonly api = inject(AdminApi);
  protected readonly stats = signal<Statistics | null>(null);
  /** Computed, so that the labels follow a language switch. */
  protected readonly lines = computed<ChartLine[]>(() => {
    const s = this.stats();
    return s ? figureLines(s) : [];
  });
  protected readonly sum = total;

  constructor() {
    this.api.statistics().then(
      (s) => this.stats.set(s),
      () => undefined, // not for this caller, or not available: no card
    );
  }
}
