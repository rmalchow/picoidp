import { TestBed } from '@angular/core/testing';
import { LineChart, points, ticks } from './line-chart';

describe('LineChart', () => {
  it('scales the values to the largest, the baseline at the bottom', () => {
    expect(points([0, 5, 10], 10, 64)).toBe('0,62 500,32 1000,2');
    expect(points([0, 0], 0, 64)).toBe('0,62 1000,62'); // nothing counted: a flat line on the baseline
    expect(points([3], 3, 64)).toBe('500,2');
  });

  it('labels hours in local time and days as UTC days', () => {
    const h = ticks('2026-12-04T16:00:00Z', 25, 'hour');
    expect(h.length).toBe(5);
    expect(h[0].at).toBe(0);
    expect(h[4].at).toBe(100);
    const local = new Date('2026-12-04T16:00:00Z');
    expect(h[0].text).toBe(`${String(local.getHours()).padStart(2, '0')}:${String(local.getMinutes()).padStart(2, '0')}`);
    const d = ticks('2026-11-05T00:00:00Z', 30, 'day');
    expect(d[0].text).toBe('Nov 5');
    expect(d[4].text).toBe('Dec 4');
    expect(ticks('2025-11-05T00:00:00Z', 396, 'day')[0].text).toBe('Nov 2025');
    expect(ticks('2026-12-05T00:00:00Z', 0, 'hour')).toEqual([]);
  });

  it('draws one polyline per line in its colour', () => {
    const fixture = TestBed.createComponent(LineChart);
    fixture.componentRef.setInput('lines', [
      { label: 'Successful', values: [1, 2, 3], color: 'var(--tone-ok)' },
      { label: 'Failed', values: [0, 1, 0], color: 'var(--tone-bad)' },
    ]);
    fixture.componentRef.setInput('from', '2026-12-05T14:00:00Z');
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const lines = el.querySelectorAll('polyline');
    expect(lines.length).toBe(2);
    expect(lines[0].getAttribute('points')).toBe('0,52.7 500,27.3 1000,2');
    expect(el.querySelector('svg')!.getAttribute('aria-label')).toBe('Successful: 6, Failed: 1');
    expect(el.querySelectorAll('.ticks span').length).toBe(3);
  });
});
