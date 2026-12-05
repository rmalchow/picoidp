import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import type { Statistics } from './admin-api';
import { StatsCard, figureLines } from './stats-card';

function stats(over: Record<string, number[]> = {}, n = 25): Statistics {
  const all = [
    'signin/success', 'password/success', 'password/failure', 'password/throttled', 'passkey/success', 'passkey/failure', 'passkey/throttled',
    'second_factor/success', 'second_factor/failure', 'second_factor/throttled', 'email_code/success', 'email_code/failure', 'email_code/throttled',
    'password_reset/requested', 'password_reset/throttled', 'signup/throttled', 'signup_confirm/throttled', 'password_change/throttled',
  ];
  return {
    bucket: n === 25 ? 'hour' : 'day',
    from: '2026-12-04T16:00:00Z',
    to: '2026-12-05T17:00:00Z',
    series: all.map((k) => {
      const [metric, action] = k.split('/');
      return { metric, action, values: over[k] ?? new Array<number>(n).fill(0) };
    }),
  };
}

const at = (n: number, i: number, v: number) => Object.assign(new Array<number>(n).fill(0), { [i]: v });

describe('StatsCard', () => {
  it('sums the four figures from the series', () => {
    const lines = figureLines(stats({
      'signin/success': at(25, 24, 31),
      'password/failure': at(25, 3, 3),
      'passkey/failure': at(25, 4, 1),
      'second_factor/failure': at(25, 5, 1),
      'password/throttled': at(25, 6, 10),
      'signup/throttled': at(25, 6, 2),
    }));
    expect(lines.map((l) => [l.label, l.values.reduce((a, b) => a + b, 0)])).toEqual([
      ['Successful', 31], ['Failed', 4], ['Second factor failed', 1], ['Refused (429)', 12],
    ]);
    expect(lines[3].values[6]).toBe(12);
  });

  function render() {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    const http = TestBed.inject(HttpTestingController);
    const fixture = TestBed.createComponent(StatsCard);
    fixture.detectChanges();
    return { http, fixture, el: fixture.nativeElement as HTMLElement };
  }

  it('shows the last 24 hours with a chart and the way to the larger view', async () => {
    const { http, fixture, el } = render();
    http.expectOne('/api/statistics').flush(stats({ 'signin/success': at(25, 24, 31), 'password/failure': at(25, 2, 4) }));
    await fixture.whenStable();
    fixture.detectChanges();
    expect(el.querySelector('h2')!.textContent).toContain('last 24 hours');
    expect([...el.querySelectorAll('.fig')].map((f) => f.textContent!.trim())).toEqual(['31Successful', '4Failed', '0Second factor failed', '0Refused (429)']);
    expect(el.querySelectorAll('idp-line-chart polyline').length).toBe(4);
    expect(el.querySelector('a')!.getAttribute('href')).toBe('/statistics');
  });

  it('renders nothing when the statistics are refused', async () => {
    const { http, fixture, el } = render();
    http.expectOne('/api/statistics').flush({ error: 'forbidden' }, { status: 403, statusText: 'Forbidden' });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(el.querySelector('section')).toBeNull();
  });
});
