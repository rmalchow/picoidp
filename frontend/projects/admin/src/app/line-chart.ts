import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { language, listOf } from '@idp/shared';

/** One line of the chart: its values, one per bucket, and its colour (a CSS colour or variable). */
export interface ChartLine {
  label: string;
  values: readonly number[];
  color: string;
}

const W = 1000;

/**
 * The polyline points of values on a chart W wide and h high, scaled to max (at least 1); the top and
 * bottom keep 2 units free for the stroke.
 */
export function points(values: readonly number[], max: number, h: number): string {
  const n = values.length;
  const top = Math.max(max, 1);
  return values
    .map((v, i) => {
      const x = n === 1 ? W / 2 : (i / (n - 1)) * W;
      const y = h - 2 - (v / top) * (h - 4);
      return `${Math.round(x * 10) / 10},${Math.round(y * 10) / 10}`;
    })
    .join(' ');
}

/**
 * At most `count` evenly spread bucket indices with their labels: hours as local HH:mm (or the local day
 * over more than two days), days as UTC days (admin-ui "Dates in the browser's time zone"), written the
 * current language's way ("Dec 1", "08:30", "Dec 2026"; "1. Dez.", "08:30", "Dez. 2026").
 */
export function ticks(from: string, n: number, bucket: 'hour' | 'day', count = 5): { at: number; text: string }[] {
  if (n < 1) return [];
  const start = new Date(from).getTime();
  const size = bucket === 'hour' ? 3600_000 : 86400_000;
  const opts: Intl.DateTimeFormatOptions =
    bucket === 'hour' ? (n <= 48 ? { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' } : { month: 'short', day: 'numeric' })
    : n > 62 ? { month: 'short', year: 'numeric', timeZone: 'UTC' }
    : { month: 'short', day: 'numeric', timeZone: 'UTC' };
  const f = new Intl.DateTimeFormat(language(), opts);
  const fmt = (d: number) => f.format(d);
  const k = Math.min(count, n);
  const out: { at: number; text: string }[] = [];
  for (let j = 0; j < k; j++) {
    const i = k === 1 ? 0 : Math.round((j * (n - 1)) / (k - 1));
    out.push({ at: n === 1 ? 50 : (i / (n - 1)) * 100, text: fmt(start + i * size) });
  }
  return out;
}

/**
 * A small line chart as inline SVG (sign-in-statistics design Decision 10): one polyline per line, scaled to
 * the largest value, a baseline and a few time ticks. No points, no legend: the figures around it carry the colours.
 */
@Component({
  selector: 'idp-line-chart',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <svg [attr.viewBox]="'0 0 1000 ' + height()" preserveAspectRatio="none" [style.height.px]="height()" role="img" [attr.aria-label]="summary()">
      <line x1="0" x2="1000" [attr.y1]="height() - 1" [attr.y2]="height() - 1" class="base" vector-effect="non-scaling-stroke" />
      @for (l of lines(); track l.label) {
        <polyline [attr.points]="pts(l)" [style.stroke]="l.color" vector-effect="non-scaling-stroke" />
      }
    </svg>
    <div class="ticks" aria-hidden="true">
      @for (t of tickList(); track $index) { <span [style.left.%]="t.at" [class.first]="$first" [class.last]="$last && !$first">{{ t.text }}</span> }
    </div>
  `,
  styles: `
    :host { display: block; }
    svg { display: block; width: 100%; overflow: visible; }
    polyline { fill: none; stroke-width: 2; stroke-linejoin: round; stroke-linecap: round; }
    .base { stroke: var(--color-border); stroke-width: 1; }
    .ticks { position: relative; height: 1.4em; margin-top: var(--space-1); font-size: var(--font-size-xs); color: var(--color-text-muted); font-variant-numeric: tabular-nums; }
    .ticks span { position: absolute; top: 0; transform: translateX(-50%); white-space: nowrap; }
    .ticks span.first { transform: none; }
    .ticks span.last { transform: translateX(-100%); }
  `,
})
export class LineChart {
  readonly lines = input.required<readonly ChartLine[]>();
  /** The start of the first bucket (RFC 3339) and the bucket size, for the ticks. */
  readonly from = input.required<string>();
  readonly bucket = input<'hour' | 'day'>('hour');
  readonly height = input(80);

  private readonly max = computed(() => Math.max(1, ...this.lines().flatMap((l) => l.values)));
  protected readonly pts = (l: ChartLine) => points(l.values, this.max(), this.height());
  protected readonly tickList = computed(() => ticks(this.from(), this.lines()[0]?.values.length ?? 0, this.bucket()));
  protected readonly summary = computed(() =>
    listOf(this.lines().map((l) => `${l.label}: ${l.values.reduce((a, b) => a + b, 0)}`), 'unit'),
  );
}
