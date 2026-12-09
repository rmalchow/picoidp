import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { GO_TO } from '@idp/kit';
import type { ConsentInfo, MfaOverview, RememberedInfo, SessionInfo } from './me-api';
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
    http.expectOne('/api/me/consents').flush([]);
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

describe('Security allowed apps', () => {
  const notes: ConsentInfo = {
    id: 'n1', client_id: 'notes', name: 'Notes', logo_url: '/client-logos/notes.png',
    scopes: ['email', 'offline_access', 'openid', 'profile'], granted_at: '2026-12-09T09:14:00Z',
  };
  const wiki: ConsentInfo = { id: 'w1', client_id: 'wiki', name: 'Team wiki', scopes: ['groups', 'openid'], granted_at: '2026-12-02T23:30:00Z' };

  async function shown(consents: ConsentInfo[]) {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting(), { provide: GO_TO, useValue: vi.fn() }] });
    const fixture = TestBed.createComponent(Security);
    const http = TestBed.inject(HttpTestingController);
    http.expectOne('/api/me/remembered').flush([]);
    http.expectOne('/api/me/sessions').flush([]);
    http.expectOne('/api/me/consents').flush(consents);
    http.expectOne('/api/me/mfa').flush(mfa);
    await fixture.whenStable();
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const section = () => [...el.querySelectorAll('section')].find((s) => s.querySelector('h2')?.textContent === 'Allowed apps')!;
    const items = () => [...section().querySelectorAll('li')];
    const button = (li: Element, text: string) => [...li.querySelectorAll('button')].find((b) => b.textContent!.trim() === text)!;
    return { fixture, http, el, section, items, button };
  }

  it('follows Sign-ins and shows each app with its logo, one named icon per scope but openid, the date and Revoke (Listed)', async () => {
    const { el, items, button } = await shown([notes, wiki]);
    const headings = [...el.querySelectorAll('h2')].map((h) => h.textContent);
    expect(headings.indexOf('Allowed apps')).toBe(headings.indexOf('Sign-ins') + 1);
    const [n, w] = items();
    expect(n.querySelector('strong')!.textContent).toBe('Notes');
    expect(n.querySelector('idp-app-logo img')!.getAttribute('src')).toBe('/client-logos/notes.png');
    expect(w.querySelector('idp-app-logo img')).toBeNull(); // the generic application icon
    expect(w.querySelector('idp-app-logo idp-icon')).not.toBeNull();
    const named = (li: Element) => [...li.querySelectorAll('.scopes idp-icon[role=img]')].map((i) => i.getAttribute('aria-label'));
    expect(named(n)).toEqual(['Name, username and picture', 'Email', 'Stay signed in while you are away']);
    expect(named(w)).toEqual(['Groups']);
    const day = (iso: string) => new Date(iso).toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' });
    expect(n.textContent).toContain('since ' + day(notes.granted_at)); // the browser's time zone
    expect(w.textContent).toContain('since ' + day(wiki.granted_at));
    expect(button(n, 'Revoke')).toBeTruthy();
  });

  it('says there is none (None)', async () => {
    const { section } = await shown([]);
    expect(section().querySelector('li')).toBeNull();
    expect(section().querySelector('p')!.textContent).toBe('None');
  });

  it('asks before revoking, and Cancel changes nothing', async () => {
    const { fixture, http, items, button } = await shown([notes, wiki]);
    button(items()[0], 'Revoke').click();
    fixture.detectChanges();
    const confirm = items()[0].querySelector('[role=group]')!;
    expect(confirm.getAttribute('aria-label')).toBe('Revoke Notes?');
    expect(confirm.textContent).toContain('Revoke Notes?');
    expect(items()[1].querySelector('[role=group]')).toBeNull();
    button(items()[0], 'Cancel').click();
    fixture.detectChanges();
    expect(items()[0].querySelector('[role=group]')).toBeNull();
    expect(items().length).toBe(2);
    http.verify(); // no DELETE
  });

  it('revokes on confirmation and reloads the list without the app (Revoked)', async () => {
    const { fixture, http, items, button } = await shown([notes, wiki]);
    button(items()[0], 'Revoke').click();
    fixture.detectChanges();
    button(items()[0].querySelector('[role=group]')!, 'Revoke').click();
    http.expectOne({ method: 'DELETE', url: '/api/me/consents/n1' }).flush(null, { status: 204, statusText: 'No Content' });
    await fixture.whenStable();
    http.expectOne('/api/me/consents').flush([wiki]);
    await fixture.whenStable();
    fixture.detectChanges();
    expect(items().map((li) => li.querySelector('strong')!.textContent)).toEqual(['Team wiki']);
    http.verify();
  });
});
