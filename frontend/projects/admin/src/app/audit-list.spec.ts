import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import type { AuditEvent } from './admin-api';
import { AuditList, actionLabel, detailLines, range, subject } from './audit-list';

function ev(id: string): AuditEvent {
  return { id, occurred_at: '2026-12-01T10:00:00Z', actor: { id: null, name: 'system' }, action: 'user.update', target: { id: 'alice', kind: 'user', name: 'alice' }, related_id: null, detail: { name: id } };
}

describe('AuditList', () => {
  it('shows the next page in place of the current one, with the pager on top', async () => {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    const http = TestBed.inject(HttpTestingController);
    const fixture = TestBed.createComponent(AuditList);
    fixture.componentRef.setInput('object', 'alice');
    fixture.detectChanges();
    http.expectOne('/api/audit?object=alice&limit=25').flush({ items: [ev('e2')], next: 'e2' });
    await fixture.whenStable();
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const next = el.querySelector<HTMLButtonElement>('idp-pager button[aria-label="Next page"]')!;
    expect(next.disabled).toBe(false);
    expect(el.textContent).not.toContain('Target'); // an object's own log hides the column
    next.click();
    http.expectOne('/api/audit?object=alice&before=e2&limit=25').flush({ items: [ev('e1')], next: null });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(el.querySelectorAll('[role=listitem]').length).toBe(1);
    expect(next.disabled).toBe(true);
    http.verify();
  });

  it('opens the detail by a chevron at the start of the row, turned, not swapped', async () => {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    const http = TestBed.inject(HttpTestingController);
    const fixture = TestBed.createComponent(AuditList);
    fixture.detectChanges();
    http.expectOne('/api/audit?limit=25').flush({ items: [ev('e1')], next: null });
    await fixture.whenStable();
    fixture.detectChanges();
    const row = (fixture.nativeElement as HTMLElement).querySelector('[role=listitem]')!;
    expect(row.firstElementChild!.classList).toContain('tog');
    const btn = row.querySelector<HTMLButtonElement>('.tog button')!;
    const icon = btn.querySelector('kit-icon');
    btn.click();
    fixture.detectChanges();
    expect(btn.getAttribute('aria-expanded')).toBe('true');
    expect(btn.querySelector('kit-icon')).toBe(icon);
    expect(row.querySelector('.detail')).not.toBeNull();
  });

  it('shows a failed sign-in for an unknown name: anonymous, no target, the client address in the detail', async () => {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    const http = TestBed.inject(HttpTestingController);
    const fixture = TestBed.createComponent(AuditList);
    fixture.detectChanges();
    const failed: AuditEvent = {
      ...ev('e1'), actor: { id: null, name: 'anonymous' }, action: 'signin.failure', target: null,
      detail: { reason: 'unknown', step: 'password' }, client_addr: '203.0.113.7',
    };
    http.expectOne('/api/audit?limit=25').flush({ items: [failed], next: null });
    await fixture.whenStable();
    fixture.detectChanges();
    const row = (fixture.nativeElement as HTMLElement).querySelector('[role=listitem]')!;
    expect(row.querySelector('.actor')!.textContent!.trim()).toBe('anonymous');
    expect(row.querySelector('.actor idp-chip, .actor .kit-chip')).toBeNull();
    expect(row.querySelector('.action')!.textContent).toContain('Sign-in failed');
    expect(row.querySelector('.target')!.textContent).toContain('—');
    expect(row.querySelector('.target idp-chip')).toBeNull();
    row.querySelector<HTMLButtonElement>('.tog button')!.click();
    fixture.detectChanges();
    const detail = row.querySelector('.detail')!.textContent!;
    expect(detail).toContain('Unknown name');
    expect(detail).toContain('Password');
    expect(detail).toContain('Client address');
    expect(detail).toContain('203.0.113.7');
  });

  it('marks a deleted target, not as a link', async () => {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    const http = TestBed.inject(HttpTestingController);
    const fixture = TestBed.createComponent(AuditList);
    fixture.detectChanges();
    const gone = { ...ev('e1'), action: 'user.delete', target: { id: 'dave', kind: 'user' as const, name: 'dave', deleted: true, permissions: [] } };
    http.expectOne('/api/audit?limit=25').flush({ items: [gone], next: null });
    await fixture.whenStable();
    fixture.detectChanges();
    const target = (fixture.nativeElement as HTMLElement).querySelector('.target')!;
    expect(target.textContent).toContain('dave');
    expect(target.textContent).toContain('Deleted');
    expect(target.querySelector('a')).toBeNull();
  });
});

describe('range', () => {
  it('reaches back from now for a preset, and is open for any time', () => {
    const now = new Date('2026-12-04T12:00:00Z');
    expect(range('24h', now)).toEqual({ since: '2026-12-03T12:00:00.000Z' });
    expect(range('7d', now)).toEqual({ since: '2026-11-27T12:00:00.000Z' });
    expect(range('30d', now)).toEqual({ since: '2026-11-04T12:00:00.000Z' });
    expect(range('any', now)).toEqual({});
  });
});

describe('AuditList filters (in place)', () => {
  function mount() {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    const http = TestBed.inject(HttpTestingController);
    const fixture = TestBed.createComponent(AuditList);
    fixture.detectChanges();
    const list = fixture.componentInstance as unknown as { setParams(p: Record<string, string | null>): void };
    return { http, fixture, el: fixture.nativeElement as HTMLElement, list };
  }

  it('the period select offers presets only, and Any time is the default', () => {
    const { el } = mount();
    const select = el.querySelector<HTMLSelectElement>('.range select')!;
    expect([...select.options].map((o) => o.textContent!.trim())).toEqual(['Any time', 'Last 24h', 'Last week', 'Last month']);
    expect(select.value).toBe('any');
  });

  it('a period request reaches back from now without a URL, and no day inputs are shown', () => {
    const { http, fixture, el, list } = mount();
    http.expectOne('/api/audit?limit=25').flush({ items: [], next: null });
    expect(el.querySelectorAll('input[type=date]').length).toBe(0);
    list.setParams({ period: '7d' });
    fixture.detectChanges();
    const req = http.expectOne((r) => r.url === '/api/audit' && r.params.has('since'));
    const since = req.request.params.get('since')!;
    req.flush({ items: [], next: null });
    expect(Math.abs(Date.parse(since) - (Date.now() - 7 * 24 * 3600_000))).toBeLessThan(60_000); // exact, not a day
    expect(el.querySelectorAll('input[type=date]').length).toBe(0);
    http.verify();
  });

  it('actor and action reach the request at once; the clear slot shows only while a filter is set and clears all', async () => {
    const { http, fixture, el, list } = mount();
    http.expectOne('/api/audit?limit=25').flush({ items: [], next: null });
    await fixture.whenStable();
    expect(el.querySelector('.kit-filters > button.clear')).toBeNull();
    list.setParams({ actor: 'a1', action: 'theme.update' });
    fixture.detectChanges();
    http.expectOne('/api/audit?actor=a1&action=theme.update&limit=25').flush({ items: [], next: null });
    http.expectOne((r) => r.url === '/api/search').flush({ items: [], next: null });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(el.querySelector('.kit-filters > button.clear')).not.toBeNull();
    (el.querySelector('.kit-filters > button.clear') as HTMLButtonElement).click();
    fixture.detectChanges();
    http.expectOne('/api/audit?limit=25').flush({ items: [], next: null });
    http.verify();
  });

  it('the action field lists the actions the API knows, by their words', async () => {
    const { http, fixture, el } = mount();
    http.expectOne('/api/audit?limit=25').flush({ items: [], next: null });
    const field = el.querySelector<HTMLInputElement>('.kit-search.action input')!;
    field.click();
    fixture.detectChanges();
    http.expectOne('/api/audit/actions').flush({ actions: ['signin.success', 'theme.update'] });
    await new Promise((r) => setTimeout(r));
    fixture.detectChanges();
    expect([...el.querySelectorAll('.kit-listbox [role=option]')].map((o) => o.textContent!.trim())).toEqual(['Sign-in succeeded', 'Theme changed']);
  });
});

describe('detailLines', () => {
  it('names sign-in methods and factor kinds in words', () => {
    expect(detailLines({ amr: 'pwd otp mfa', factors: 'password totp' })).toEqual([
      { key: 'amr', text: 'Password + Authenticator code' },
      { key: 'factors', text: 'Password + Authenticator code' },
    ]);
    expect(detailLines({ factors: 'password mail' })).toEqual([{ key: 'factors', text: 'Password + Code by mail' }]);
    expect(detailLines({ factors: 'passkey_alone' })).toEqual([{ key: 'factors', text: 'Passkey with PIN' }]);
    expect(detailLines({ factors: 'password recovery' })).toEqual([{ key: 'factors', text: 'Password + Recovery code' }]);
    expect(detailLines({ factors: 'password passkey', passkeys: 'key' })).toEqual([
      { key: 'factors', text: 'Password + Passkey' },
      { key: 'passkeys', text: 'Passkey, touch only' },
    ]);
  });

  it('names older events\' methods in words by their passkey kind', () => {
    expect(detailLines({ amr: 'pwd' })).toEqual([{ key: 'amr', text: 'Password' }]);
    expect(detailLines({ amr: 'pwd hwk mfa', passkeys: 'synced' })).toEqual([
      { key: 'amr', text: 'Password + Passkey' },
      { key: 'passkeys', text: 'Passkey, touch only' },
    ]);
    expect(detailLines({ amr: 'hwk mfa', passkeys: 'key-uv' })).toEqual([
      { key: 'amr', text: 'Passkey with PIN' },
      { key: 'passkeys', text: 'Passkey with PIN' },
    ]);
    expect(detailLines({ amr: 'hwk', passkeys: 'key' })).toEqual([
      { key: 'amr', text: 'Passkey, touch only' },
      { key: 'passkeys', text: 'Passkey, touch only' },
    ]);
  });

  it('names the sign-in events and their coded values in words, the address last', () => {
    expect(actionLabel('signin.success')).toEqual({ text: 'Sign-in succeeded', tone: '' });
    expect(actionLabel('signin.failure')).toEqual({ text: 'Sign-in failed', tone: '' });
    expect(actionLabel('signin.throttled')).toEqual({ text: 'Sign-in refused (too many attempts)', tone: '' });
    expect(actionLabel('user.password.reset.request').text).toBe('Password reset requested');
    expect(actionLabel('signin.code.send').text).toBe('Sign-in code sent');
    expect(actionLabel('user.signin.mail').text).toBe('Sign-in mail sent');
    expect(detailLines({ step: 'second_factor', factor: 'totp' }, '2001:db8:1::/48')).toEqual([
      { key: 'step', text: 'Second factor' },
      { key: 'factor', text: 'Authenticator code' },
      { key: 'Client address', text: '2001:db8:1::/48' },
    ]);
    expect(detailLines({ step: 'password', by: 'address', retry_after: 8 })).toEqual([
      { key: 'step', text: 'Password' },
      { key: 'by', text: 'Client address' },
      { key: 'retry_after', text: '8' },
    ]);
    expect(detailLines({ step: 'later_step' })).toEqual([{ key: 'step', text: 'later_step' }]);
  });

  it('shows changes as transitions, drops empty values, shortens ids, names references', () => {
    const lines = detailLines({
      changes: { enabled: [true, false], display_name: ['Alice', 'Alice Smith'] },
      note: '',
      expires_at: null,
      removed: [],
      entry: '0193b2aa-1111-7222-8333-444455556666',
      principal: { id: 'g', kind: 'group', name: 'eng-admins' },
      group: { id: 'h', name: 'oncall' },
      inherit: [false, true],
    });
    expect(lines.map((l) => l.key)).toEqual(['enabled', 'display_name', 'entry', 'principal', 'group', 'inherit']);
    expect(lines[0]).toEqual({ key: 'enabled', from: 'true', to: 'false' });
    expect(lines[2]).toEqual({ key: 'entry', text: '0193b2aa…', title: '0193b2aa-1111-7222-8333-444455556666' });
    expect(lines[3].refs?.[0]).toMatchObject({ name: 'eng-admins', hint: 'group' });
    expect(lines[4].refs?.[0]).toMatchObject({ name: 'oncall', hint: 'group' });
    expect(lines[5]).toEqual({ key: 'inherit', from: 'false', to: 'true' });
  });

  it('names actions in words with a tone, and sums up the subject', () => {
    expect(actionLabel('membership.add')).toEqual({ text: 'Membership added', tone: '+' });
    expect(actionLabel('acl.revoke')).toEqual({ text: 'Access revoked', tone: '-' });
    expect(actionLabel('consent.grant')).toEqual({ text: 'Consent granted', tone: '+' });
    expect(actionLabel('consent.revoke')).toEqual({ text: 'Consent revoked', tone: '-' });
    expect(actionLabel('user.password.reset.request').text).toBe('Password reset requested');
    // An address proven, not a person vetted.
    expect(actionLabel('user.email.verified')).toEqual({ text: 'Email verified', tone: '+' });
    expect(actionLabel('client.principals').text).toBe('Who may sign in changed');
    expect(actionLabel('membership.request')).toEqual({ text: 'Membership requested', tone: '' });
    expect(actionLabel('membership.request.withdraw')).toEqual({ text: 'Membership request withdrawn', tone: '-' });
    expect(actionLabel('membership.request.decline')).toEqual({ text: 'Membership request declined', tone: '-' });
    expect(actionLabel('membership.request.approve')).toEqual({ text: 'Membership request approved', tone: '+' });
    expect(subject({ action: 'membership.add', detail: { member: { id: 'n', kind: 'user', name: 'nina' } } })).toBe('+ nina');
    expect(subject({ action: 'acl.grant', detail: { permission: 'create', principal: { id: 'h', kind: 'group', name: 'hr' } } })).toBe('+ create for hr');
    expect(subject({ action: 'client.principals', detail: { added: [{ id: 'f', kind: 'group', name: 'finance' }], removed: [] } })).toBe('+ finance');
  });

  it('shows a sign-in setting change: nulls as a dash, the second factors as a list', () => {
    expect(detailLines({ changes: { second_factor_methods: [null, ['totp', 'passkey']], passkey_first_factor: [true, null], allow_signup: [false, true] } })).toEqual([
      { key: 'second_factor_methods', from: '—', to: 'totp, passkey' },
      { key: 'passkey_first_factor', from: 'true', to: '—' },
      { key: 'allow_signup', from: 'false', to: 'true' },
    ]);
    expect(actionLabel('policy.update').text).toBe('Sign-in policy changed');
  });

  it('shows a theme change: lists of names, an empty list as none', () => {
    expect(detailLines({ changes: { overridable: [[], ['wordmark', 'accent']] } })).toEqual([
      { key: 'overridable', from: 'none', to: 'wordmark, accent' },
    ]);
    expect(actionLabel('theme.update').text).toBe('Theme changed');
  });

  it('shows a time as local date and time (tests run in Europe/Berlin)', () => {
    expect(detailLines({ changes: { expires_at: [null, '2027-01-31T23:30:00Z'] }, until: '2027-06-30T21:59:59.5+00:00' })).toEqual([
      { key: 'expires_at', from: '—', to: '2027-02-01 00:30:00' },
      { key: 'until', text: '2027-06-30 23:59:59', title: '2027-06-30T21:59:59.5+00:00' },
    ]);
  });

  it('names an approval, and a sign-up as a created user', () => {
    expect(actionLabel('user.approve')).toEqual({ text: 'User approved', tone: '+' });
    expect(actionLabel('device.approve')).toEqual({ text: 'Device sign-in approved', tone: '+' });
    expect(actionLabel('user.create').text).toBe('User created');
  });
});
