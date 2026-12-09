import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { GO_TO } from '@idp/kit';
import type { MfaOverview, RememberedInfo, SessionInfo } from './me-api';
import { Security } from './security';

const firefox = 'Mozilla/5.0 (X11; Linux x86_64; rv:161.0) Gecko/20100101 Firefox/161.0';

function entry(over: Partial<SessionInfo>): SessionInfo {
  return {
    id: 's', app: 'profile', app_name: 'My profile', auth_time: '2026-12-09T10:00:00Z', last_seen_at: '2026-12-09T11:00:00Z',
    ip: '192.0.2.1', user_agent: firefox, current: false, this_browser: true, ...over,
  };
}

const mfa: MfaOverview = {
  password: true, totp: null, passkeys: [], recovery_codes: 0, second_factor_required: false, second_factor_methods: ['totp', 'passkey'],
  mail_fallback: false, passkey_first_factor: false,
};

const remembered: RememberedInfo[] = [
  { id: 'here', created_at: '2026-12-01T10:00:00Z', last_used_at: '2026-12-09T10:00:00Z', expires_at: '2026-12-16T10:00:00Z',
    ip: '192.0.2.1', user_agent: firefox, this_browser: true },
  { id: 'other', created_at: '2026-12-02T10:00:00Z', last_used_at: '2026-12-08T10:00:00Z', expires_at: '2026-12-15T10:00:00Z',
    ip: '198.51.100.9', user_agent: firefox, this_browser: false },
];

describe('Security sign-ins', () => {
  const sessions = [
    entry({ id: 'p', current: true }),
    entry({ id: 'a', app: 'admin', app_name: 'Administration' }),
    entry({ id: 'w', app: 'wiki', app_name: 'Team wiki' }),
    entry({ id: 'o', app: 'wiki', app_name: 'Team wiki', this_browser: false, ip: '198.51.100.9' }),
  ];

  async function shown(go = vi.fn()) {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting(), { provide: GO_TO, useValue: go }] });
    const fixture = TestBed.createComponent(Security);
    const http = TestBed.inject(HttpTestingController);
    http.expectOne('/api/me/remembered').flush(remembered);
    http.expectOne('/api/me/sessions').flush(sessions);
    http.expectOne('/api/me/mfa').flush(mfa);
    await fixture.whenStable();
    fixture.detectChanges();
    return { fixture, http, go, el: fixture.nativeElement as HTMLElement };
  }

  it('names each entry by its application and marks those of this browser', async () => {
    const { el } = await shown();
    expect(Array.from(el.querySelectorAll('h2')).map((h) => h.textContent)).toContain('Sign-ins');
    const items = Array.from(el.querySelectorAll('.sessions li:not(.remembered)'));
    expect(items.map((li) => li.querySelector('strong')?.textContent)).toEqual(['My profile', 'Administration', 'Team wiki', 'Team wiki']);
    expect(items.map((li) => li.querySelector('.tag')?.textContent ?? '')).toEqual(['This browser', 'This browser', 'This browser', '']);
    expect(items[0].textContent).toContain('Firefox 161 on Linux');
    expect(items[0].textContent).not.toContain(firefox);
    expect(el.textContent).not.toContain('This session');
  });

  it('reloads after ending another entry, and goes to sign in after ending the current one', async () => {
    const { fixture, http, go, el } = await shown();
    const end = (i: number) => (el.querySelectorAll('.sessions li:not(.remembered) button')[i] as HTMLButtonElement).click();
    end(2);
    http.expectOne({ method: 'DELETE', url: '/api/me/sessions/w' }).flush(null);
    await fixture.whenStable();
    http.expectOne('/api/me/remembered').flush(remembered);
    http.expectOne('/api/me/sessions').flush(sessions.filter((s) => s.id !== 'w'));
    await fixture.whenStable();
    expect(go).not.toHaveBeenCalled();
    await new Promise((r) => setTimeout(r)); // the End buttons come back once the list is loaded
    fixture.detectChanges();
    expect(el.querySelectorAll('.sessions li:not(.remembered)').length).toBe(3);
    end(0);
    http.expectOne({ method: 'DELETE', url: '/api/me/sessions/p' }).flush(null);
    await fixture.whenStable();
    expect(go).toHaveBeenCalledWith('/login?noresume=1');
    http.verify();
  });

  it('lists the remembering browsers first, with their end date and this browser marked', async () => {
    const { el } = await shown();
    const items = Array.from(el.querySelectorAll('.sessions li.remembered'));
    expect(items.map((li) => li.querySelector('strong')?.textContent)).toEqual(['Remembered', 'Remembered']);
    expect(el.querySelector('.sessions li')!.classList).toContain('remembered');
    expect(items.map((li) => li.querySelector('.tag')?.textContent ?? '')).toEqual(['This browser', '']);
    expect(items.map((li) => li.querySelector('button')!.textContent!.trim())).toEqual(['Forget this browser', 'Forget']);
    expect(items[0].textContent).toContain('Firefox 161 on Linux');
    expect(items[0].textContent).toContain('until');
  });

  it('forgets another browser and reloads; forgetting this one goes to sign in', async () => {
    const { fixture, http, go, el } = await shown();
    const forget = (i: number) => (el.querySelectorAll('.sessions li.remembered button')[i] as HTMLButtonElement).click();
    forget(1);
    http.expectOne({ method: 'DELETE', url: '/api/me/remembered/other' }).flush(null);
    await fixture.whenStable();
    http.expectOne('/api/me/remembered').flush(remembered.slice(0, 1));
    http.expectOne('/api/me/sessions').flush(sessions);
    await fixture.whenStable();
    expect(go).not.toHaveBeenCalled();
    await new Promise((r) => setTimeout(r));
    fixture.detectChanges();
    expect(el.querySelectorAll('.sessions li.remembered').length).toBe(1);
    forget(0);
    http.expectOne({ method: 'DELETE', url: '/api/me/remembered/here' }).flush(null);
    await fixture.whenStable();
    expect(go).toHaveBeenCalledWith('/login?noresume=1');
    http.verify();
  });
});
