import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { AdminApi, type SearchQuery } from './admin-api';
import { ObjectList } from './object-list';

const NINA = { id: 'n', kind: 'user', name: 'nina', email: 'nina@example.org', enabled: true, active: false, approved_at: null, permissions: ['read', 'write'] };
const WALTER = { id: 'w', kind: 'user', name: 'walter', email: 'walter@example.org', enabled: true, active: true, approved_at: '2026-12-01T00:00:00Z', permissions: ['read'], factors: { totp: true, passkeys: 2 }, email_verified: true };

async function setup(url: string, items: object[] = [NINA, WALTER]) {
  const api = {
    session: signal(null),
    search: vi.fn(async (_q: string, _o: SearchQuery) => ({ items, next: null, total: items.length })),
    createsAnywhere: vi.fn(async () => false),
  };
  TestBed.configureTestingModule({
    providers: [provideRouter([{ path: 'users', component: ObjectList, data: { kind: 'user' } }], withComponentInputBinding()), { provide: AdminApi, useValue: api }],
  });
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

const chip = (el: HTMLElement, text: string) => [...el.querySelectorAll<HTMLButtonElement>('button.idp-toggle-chip')].find((b) => b.textContent!.trim() === text);

describe('ObjectList', () => {
  it('filters users awaiting approval by the URL, hiding Include inactive meanwhile', async () => {
    const { harness, api, el, router } = await setup('/users');
    expect(api.search).toHaveBeenLastCalledWith('', expect.objectContaining({ kinds: ['user'], awaiting: false }));
    expect(chip(el, 'Include inactive')).toBeTruthy();
    chip(el, 'Awaiting approval')!.click();
    await settle(harness);
    expect(router.url).toBe('/users?awaiting=1');
    expect(api.search).toHaveBeenLastCalledWith('', expect.objectContaining({ kinds: ['user'], awaiting: true }));
    expect(chip(el, 'Awaiting approval')!.getAttribute('aria-pressed')).toBe('true');
    expect(chip(el, 'Include inactive')).toBeUndefined();
    expect(el.textContent).toContain('Awaiting approval');
    chip(el, 'Awaiting approval')!.click();
    await settle(harness);
    expect(router.url).toBe('/users');
    expect(chip(el, 'Include inactive')).toBeTruthy();
  });

  it("shows a user's factor kinds in the Status column", async () => {
    const { el } = await setup('/users');
    const [nina, walter] = [...el.querySelectorAll('.idp-lrow .idp-c-state')].map((s) => [...s.querySelectorAll('.kit-pill')].map((p) => p.textContent!.trim()));
    expect(nina).toEqual(['Awaiting approval']);
    expect(walter).toEqual(['TOTP', 'Passkey ×2']);
  });

  it("shows a user's last sign-in day, or never", async () => {
    const { el } = await setup('/users', [{ ...WALTER, last_sign_in_at: '2026-12-11T12:00:00Z' }, { ...WALTER, id: 'x', name: 'xena', last_sign_in_at: null }]);
    expect([...el.querySelectorAll('.idp-list-head span')].map((s) => s.textContent!.trim())).toContain('Last sign-in');
    const seen = [...el.querySelectorAll('.idp-lrow .idp-c-seen')].map((s) => s.textContent!.replace('Last sign-in', '').trim());
    expect(seen).toEqual(['2026-12-11', 'never']);
  });

  it('marks a user whose email is not verified after the factor kinds', async () => {
    const { el } = await setup('/users', [{ ...WALTER, email_verified: false }, { ...WALTER, id: 'x', name: 'xena', factors: { totp: true, passkeys: 0 } }]);
    const [walter, xena] = [...el.querySelectorAll('.idp-lrow .idp-c-state')].map((s) => [...s.querySelectorAll('.kit-pill')].map((p) => p.textContent!.trim()));
    expect(walter).toEqual(['TOTP', 'Passkey ×2', 'Unverified']);
    expect(xena).toEqual(['TOTP']);
  });

  it('keeps both filters when the search is cleared', async () => {
    const { harness, api, router } = await setup('/users?q=nina&inactive=1&awaiting=1');
    expect(api.search).toHaveBeenLastCalledWith('nina', expect.objectContaining({ inactive: true, awaiting: true }));
    (harness.routeDebugElement!.componentInstance as { clear(): void }).clear();
    await settle(harness);
    expect(router.url).toBe('/users?inactive=1&awaiting=1');
  });
});
