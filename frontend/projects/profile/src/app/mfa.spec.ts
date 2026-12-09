import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import type { MfaOverview } from './me-api';
import { Mfa, enrolLink, provedAt, recoveryCodesText, requiredBySetting } from './mfa';

function overview(over: Partial<MfaOverview> = {}): MfaOverview {
  return { password: true, totp: null, passkeys: [], recovery_codes: 0, second_factor_required: true, second_factor_methods: ['totp', 'passkey'], mail_fallback: false, passkey_first_factor: false, ...over };
}

const key = (id: string) => ({ id, name: id, created_at: '2026-12-01T10:00:00Z', last_used_at: null, two_factors: false });

describe('recoveryCodesText', () => {
  it('lists every code on its own line', () => {
    const codes = ['k3m7p-x2r6q', 'abcde-fghij', '23456-7abcd'];
    expect(recoveryCodesText(codes).split('\n').filter(Boolean)).toEqual(codes);
  });
});

describe('enrolLink', () => {
  it('links into the sign-in flow and back to Security', () => {
    expect(enrolLink('password')).toBe('/login?enrol=password&return=%2Fprofile%2Fsecurity');
    expect(enrolLink('proof')).toBe('/login?enrol=proof&return=%2Fprofile%2Fsecurity');
  });
});

describe('requiredBySetting', () => {
  const totp = { created_at: '2026-12-01T10:00:00Z' };

  it('warns when the last factor of an enabled method goes', () => {
    expect(requiredBySetting(overview({ totp }), 'totp')).toBe(true);
    expect(requiredBySetting(overview({ passkeys: [key('a')] }), 'a')).toBe(true);
    expect(requiredBySetting(overview({ totp, passkeys: [key('a')] }), 'totp')).toBe(false);
    expect(requiredBySetting(overview({ passkeys: [key('a'), key('b')] }), 'a')).toBe(false);
  });

  it('counts only factors of enabled methods', () => {
    const m = overview({ second_factor_methods: ['passkey'], totp, passkeys: [key('a')] });
    expect(requiredBySetting(m, 'a')).toBe(true); // the authenticator app left does not count
    expect(requiredBySetting(m, 'totp')).toBe(false); // its method is off: removing it changes nothing
    expect(requiredBySetting(overview({ second_factor_methods: ['totp'], mail_fallback: true, totp, passkeys: [key('a')] }), 'totp')).toBe(true);
  });

  it('never warns while no second factor is required', () => {
    expect(requiredBySetting(overview({ second_factor_required: false, totp, passkeys: [key('a')] }), 'a')).toBe(false);
    expect(requiredBySetting(overview({ second_factor_required: false, totp }), 'totp')).toBe(false);
  });
});

describe('provedAt', () => {
  it('is true only before proved_until', () => {
    const now = Date.parse('2026-12-06T12:00:00Z');
    expect(provedAt(overview(), now)).toBe(false);
    expect(provedAt(overview({ proved_until: '2026-12-06T12:03:00Z' }), now)).toBe(true);
    expect(provedAt(overview({ proved_until: '2026-12-06T11:59:00Z' }), now)).toBe(false);
  });
});

describe('Mfa', () => {
  async function shown(m: MfaOverview) {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    const fixture = TestBed.createComponent(Mfa);
    const http = TestBed.inject(HttpTestingController);
    http.expectOne('/api/me/mfa').flush(m);
    await fixture.whenStable();
    fixture.detectChanges();
    return { fixture, http, el: fixture.nativeElement as HTMLElement };
  }

  it('offers no second factor to add or replace: the sign-in adds them', async () => {
    for (const m of [overview(), overview({ totp: { created_at: '2026-12-01T10:00:00Z' }, passkeys: [key('a')] })]) {
      TestBed.resetTestingModule();
      const { el } = await shown(m);
      const text = el.textContent ?? '';
      expect(text).not.toContain('Add an authenticator app');
      expect(text).not.toContain('Add a passkey');
      expect(text).not.toContain('Replace');
      const links = Array.from(el.querySelectorAll('a')).map((a) => a.getAttribute('href'));
      expect(links).toEqual([enrolLink('password')]);
    }
  });

  it('closes a new set of recovery codes only once they are stored', async () => {
    const { fixture, http, el } = await shown(overview({ totp: { created_at: '2026-12-01T10:00:00Z' }, recovery_codes: 7 }));
    (Array.from(el.querySelectorAll('button')).find((b) => b.textContent?.includes('New set')) as HTMLButtonElement).click();
    http.expectOne('/api/me/mfa/recovery-codes').flush({ recovery_codes: ['k3m7p-x2r6q', 'abcde-fghij'] });
    await fixture.whenStable();
    http.expectOne('/api/me/mfa').flush(overview({ totp: { created_at: '2026-12-01T10:00:00Z' }, recovery_codes: 2 }));
    await fixture.whenStable();
    fixture.detectChanges();
    const close = () => Array.from(el.querySelectorAll('button')).find((b) => b.textContent?.includes('I have saved them')) as HTMLButtonElement;
    expect(el.textContent).toContain('Yes, I stored these safely');
    expect(close().disabled).toBe(true);
    const box = el.querySelector('.stored input') as HTMLInputElement;
    box.checked = true;
    box.dispatchEvent(new Event('change'));
    fixture.detectChanges();
    expect(close().disabled).toBe(false);
    close().click();
    fixture.detectChanges();
    expect(el.textContent).not.toContain('Yes, I stored these safely');
  });
});
