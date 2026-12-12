import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { AdminApi, type DirObject, type Permission, type Statistics } from './admin-api';
import { routes } from './app.routes';
import { periodQuery, totals } from './stats-page';

const SERIES = ['signin/success', 'password/success', 'password/failure', 'password/throttled', 'password_reset/requested', 'password_reset/throttled'];

function stats(over: Record<string, number[]> = {}, n = 25): Statistics {
  return {
    bucket: n === 25 ? 'hour' : 'day',
    from: '2026-12-04T16:00:00Z',
    to: '2026-12-05T17:00:00Z',
    series: SERIES.map((k) => {
      const [metric, action] = k.split('/');
      return { metric, action, values: over[k] ?? new Array<number>(n).fill(0) };
    }),
  };
}

const root = (permissions: Permission[]) =>
  ({ id: 'root', kind: 'folder', name: '/', folder_id: null, permissions, created_at: '', updated_at: '' }) as DirObject;
const below = { id: 'eng', kind: 'folder', name: 'engineering', folder_id: 'staff', permissions: ['read', 'credentials'], created_at: '', updated_at: '' } as DirObject;

async function setup(url: string, roots: DirObject[]) {
  const api = {
    session: signal({ user: { id: 'u', username: 'admin', display_name: '', avatar_url: null }, roots, profile_url: '', version: 'dev' }),
    statistics: vi.fn(async (o: { bucket?: string }) => (o.bucket === 'day' ? stats({}, 30) : stats({ 'password/failure': Object.assign(new Array(25).fill(0), { 3: 2 }) }))),
    search: vi.fn(async () => ({ items: [], next: null, total: 0 })),
    audit: vi.fn(async () => ({ items: [], next: null })),
    applications: vi.fn(async () => []),
    pending: signal(null),
    loadPending: vi.fn(async () => undefined),
  };
  TestBed.configureTestingModule({ providers: [provideRouter(routes, withComponentInputBinding()), { provide: AdminApi, useValue: api }] });
  const harness = await RouterTestingHarness.create(url);
  await settle(harness);
  return { harness, api, el: harness.routeNativeElement!, router: TestBed.inject(Router) };
}

async function settle(harness: RouterTestingHarness) {
  harness.detectChanges();
  await harness.fixture.whenStable();
  await new Promise((r) => setTimeout(r));
  harness.detectChanges();
}

describe('StatsPage', () => {
  it('asks for hourly buckets up to 7 days and UTC days beyond', () => {
    const now = new Date('2026-12-05T16:20:00Z');
    expect(periodQuery('24h', now)).toEqual({ bucket: 'hour', from: '2026-12-04T16:20:00.000Z', to: '2026-12-05T16:20:00.000Z' });
    expect(periodQuery('7d', now).from).toBe('2026-11-28T16:20:00.000Z');
    expect(periodQuery('30d', now)).toEqual({ bucket: 'day', from: '2026-11-06T16:20:00.000Z', to: '2026-12-05T16:20:00.000Z' });
    expect(periodQuery('13m', now).from).toBe('2025-11-05T16:20:00.000Z');
    expect(periodQuery('junk', now).bucket).toBe('hour');
  });

  it('totals every step and outcome, "–" where a step has no such outcome', () => {
    const rows = totals(stats({ 'password/failure': [1, 2], 'password_reset/requested': [0, 3] }, 2));
    expect(rows[0]).toEqual({ step: 'signin', label: 'Sign-in (session)', cells: [0, null, null, null, null] });
    expect(rows.find((r) => r.step === 'password')!.cells).toEqual([0, 3, 0, null, null]);
    expect(rows.find((r) => r.step === 'password_reset')!.cells).toEqual([null, null, 0, 3, null]);
  });

  it('names the resume of a remembered sign-in "Resumed", with its success, failure and mismatch', () => {
    const resumed: Statistics = { ...stats({}, 2), series: [
      { metric: 'resume', action: 'success', values: [4, 1] }, { metric: 'resume', action: 'failure', values: [0, 1] },
      { metric: 'resume', action: 'mismatch', values: [1, 1] }] };
    const row = totals(resumed).find((r) => r.step === 'resume')!;
    expect(row.label).toBe('Resumed');
    expect(row.cells).toEqual([5, 1, null, null, 2]);
  });

  it('shows the chart and totals of the chosen period, daily periods as UTC days', async () => {
    const { harness, api, el, router } = await setup('/statistics', [root(['read', 'write', 'admin'])]);
    expect(api.statistics).toHaveBeenLastCalledWith(expect.objectContaining({ bucket: 'hour' }));
    expect(el.querySelector('h1')!.textContent).toContain('Sign-in statistics');
    expect(el.querySelectorAll('idp-line-chart polyline').length).toBe(4);
    expect(el.querySelector('.totals')!.textContent).toContain('Password');
    expect(el.textContent).not.toContain('UTC days');
    await router.navigateByUrl('/statistics?period=13m');
    await settle(harness);
    expect(api.statistics).toHaveBeenLastCalledWith(expect.objectContaining({ bucket: 'day' }));
    expect(harness.routeNativeElement!.textContent).toContain('Days are UTC days.');
    expect(harness.routeNativeElement!.querySelector('.kit-tabs [aria-current=page]')!.textContent).toBe('13 months');
  });

  it('keeps the chosen period when an earlier answer arrives late', async () => {
    const { harness, api, router } = await setup('/statistics', [root(['read', 'write', 'admin'])]);
    let late!: (s: Statistics) => void;
    api.statistics.mockImplementationOnce(() => new Promise<Statistics>((r) => (late = r)));
    await router.navigateByUrl('/statistics?period=7d');
    await settle(harness);
    await router.navigateByUrl('/statistics?period=13m');
    await settle(harness);
    late(stats());
    await settle(harness);
    const el = harness.routeNativeElement!;
    expect(el.querySelector('.kit-tabs [aria-current=page]')!.textContent).toBe('13 months');
    expect(el.textContent).toContain('Days are UTC days.');
  });

  it('sends a delegate to the Overview', async () => {
    const { router, api } = await setup('/statistics', [below]);
    expect(router.url).toBe('/');
    expect(api.statistics).not.toHaveBeenCalled();
  });
});
