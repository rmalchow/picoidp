import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import type { MfaOverview } from './me-api';
import { Mfa, defaultProof, passwordLink, provedAt, recoveryCodesText, requiredBySetting } from './mfa';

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

describe('passwordLink', () => {
  it('links into the sign-in flow and back to Security', () => {
    expect(passwordLink()).toBe('/login?enrol=password&return=%2Fprofile%2Fsecurity');
  });
});

describe('defaultProof', () => {
  const totp = { created_at: '2026-12-01T10:00:00Z', last_used_at: null };

  it('confirms with the other factor when both kinds are held', () => {
    const m = overview({ totp, passkeys: [key('a')] });
    expect(defaultProof(m, { kind: 'remove', what: 'totp' }, true)).toBe('passkey');
    expect(defaultProof(m, { kind: 'remove', what: 'a' }, true)).toBe('totp');
    expect(defaultProof(m, { kind: 'add', what: 'passkey' }, true)).toBe('totp');
    expect(defaultProof(m, { kind: 'remove', what: 'totp' }, false)).toBe('totp'); // no passkeys in this browser
  });

  it('confirms with the factor held, or a mailed code without one', () => {
    expect(defaultProof(overview({ totp }), { kind: 'remove', what: 'totp' }, true)).toBe('totp');
    expect(defaultProof(overview({ passkeys: [key('a')] }), { kind: 'add', what: 'totp' }, true)).toBe('passkey');
    expect(defaultProof(overview(), { kind: 'add', what: 'totp' }, true)).toBe('mail');
  });
});

describe('requiredBySetting', () => {
  const totp = { created_at: '2026-12-01T10:00:00Z', last_used_at: null };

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

  it('offers adding what is not set up and removing what is', async () => {
    const { el } = await shown(overview({ totp: { created_at: '2026-12-01T10:00:00Z', last_used_at: null } }));
    const labels = Array.from(el.querySelectorAll('button')).map((b) => b.getAttribute('aria-label'));
    expect(labels).toContain('Remove the authenticator app');
    expect(labels).toContain('Add a passkey');
    const links = Array.from(el.querySelectorAll('a')).map((a) => a.getAttribute('href'));
    expect(links).toEqual([passwordLink()]);
  });

  it("says when the authenticator app was last used, else when it was added", async () => {
    const line = async (last_used_at: string | null) => {
      TestBed.resetTestingModule();
      const { el } = await shown(overview({ totp: { created_at: '2026-12-01T10:00:00Z', last_used_at } }));
      const text = (d: Element) => d.textContent!.replace(/\s+/g, ' ').trim();
      return text([...el.querySelectorAll('div')].find((d) => text(d).startsWith('Authenticator ·'))!);
    };
    expect(await line(null)).toContain('added Dec 1, 2026');
    const used = await line('2026-12-10T12:00:00Z');
    expect(used).toContain('used Dec 10, 2026');
    expect(used).not.toContain('added');
  });

  it('confirms inline, with the other factor, before removing', async () => {
    const totp = { created_at: '2026-12-01T10:00:00Z', last_used_at: null };
    const { fixture, http, el } = await shown(overview({ totp, passkeys: [key('a')] }));
    const button = (label: string) => Array.from(el.querySelectorAll('button')).filter((b) => b.textContent?.includes(label));
    (el.querySelector('button[aria-label="Remove a"]') as HTMLButtonElement).click(); // the passkey's
    fixture.detectChanges();
    expect(el.textContent).toContain("Confirm it's you");
    expect(el.querySelector('#proof-code')).not.toBeNull(); // the authenticator app, not the passkey
    // The proof's mark beside the title (confirm-icons): a phone for the app's code.
    expect(el.querySelector('.form-head .mark svg')!.innerHTML).toContain('width="14"');
    // (jsdom has no WebAuthn, so "Use a passkey instead" is not offered here.)
    // Six boxes of one digit (totp-boxes): typed one by one, each moves on; the placeholder shows 123456.
    const boxes = Array.from(el.querySelectorAll('idp-digits input')) as HTMLInputElement[];
    expect(boxes.length).toBe(6);
    expect(boxes.map((b) => b.placeholder).join('')).toBe('123456');
    expect(boxes[0].id).toBe('proof-code');
    for (const [i, d] of ['6', '5', '4'].entries()) {
      boxes[i].value = d;
      boxes[i].dispatchEvent(new Event('input'));
      expect(document.activeElement).toBe(boxes[i + 1]);
    }
    // A whole code autofilled into the first box is spread over all six.
    boxes[0].value = '12a3456';
    boxes[0].dispatchEvent(new Event('input'));
    expect(boxes.map((b) => b.value).join('')).toBe('123456');
    (el.querySelector('form.inline') as HTMLFormElement).dispatchEvent(new Event('submit'));
    const req = http.expectOne('/api/me/proof');
    expect(req.request.body).toEqual({ method: 'totp', code: '123456' });
    req.flush({ proved_until: '2999-01-01T00:00:00Z' });
    await fixture.whenStable();
    http.expectOne('/api/me/mfa').flush(overview({ totp, passkeys: [key('a')], proved_until: '2999-01-01T00:00:00Z' }));
    await fixture.whenStable();
    await new Promise((r) => setTimeout(r));
    fixture.detectChanges();
    expect(el.textContent).toContain('Remove this passkey?');
    expect(button('Delete').length).toBe(1);
    expect(Array.from(el.querySelectorAll('form.inline button')).map((b) => b.textContent?.trim())).toEqual(['Cancel', 'Delete']);
  });

  it('takes a mailed code in two boxes of four, a letter first', async () => {
    const { fixture, http, el } = await shown(overview());
    (el.querySelector('button[aria-label="Add an authenticator app"]') as HTMLButtonElement).click();
    fixture.detectChanges();
    const [a, b] = Array.from(el.querySelectorAll('.code-pair input.code')) as HTMLInputElement[];
    expect(b).toBeDefined();
    expect(el.querySelector('.form-head .mark svg')!.innerHTML).toContain('m22 7'); // an envelope for a mailed code
    a.value = '7';
    a.dispatchEvent(new Event('input'));
    expect(a.value).toBe(''); // an authenticator code typed by mistake
    a.value = 'ABCD-EF0GH';
    a.dispatchEvent(new Event('input')); // autofilled whole
    expect([a.value, b.value]).toEqual(['abcd', 'efgh']);
    (el.querySelector('form.inline') as HTMLFormElement).dispatchEvent(new Event('submit'));
    expect(http.expectOne('/api/me/proof').request.body).toEqual({ method: 'mail', code: 'abcd-efgh' });
  });

  it('asks a mailed code for the first factor even right after a sign-in, and sets up with its proof', async () => {
    const { fixture, http, el } = await shown(overview({ proved_until: '2999-01-01T00:00:00Z' }));
    (el.querySelector('button[aria-label="Add an authenticator app"]') as HTMLButtonElement).click();
    fixture.detectChanges();
    http.expectOne('/api/me/proof/mail').flush(null, { status: 202, statusText: 'Accepted' });
    expect(el.textContent).toContain('The first second factor is confirmed with a code sent to your email');
    http.expectNone('/api/me/mfa/totp/setup');
    const [a] = Array.from(el.querySelectorAll('.code-pair input.code')) as HTMLInputElement[];
    a.value = 'abcd-efgh';
    a.dispatchEvent(new Event('input'));
    (el.querySelector('form.inline') as HTMLFormElement).dispatchEvent(new Event('submit'));
    http.expectOne('/api/me/proof').flush({ proved_until: '2999-01-01T00:00:00Z', mail_proof: 'sealed' });
    await new Promise((r) => setTimeout(r));
    http.expectOne('/api/me/mfa').flush(overview({ proved_until: '2999-01-01T00:00:00Z' }));
    await new Promise((r) => setTimeout(r));
    expect(http.expectOne('/api/me/mfa/totp/setup').request.body).toEqual({ mail_proof: 'sealed' });
  });

  it('says so when the only proof is a passkey this browser cannot use', async () => {
    const { fixture, el } = await shown(overview({ passkeys: [key('a')] }));
    (el.querySelector('button[aria-label="Remove a"]') as HTMLButtonElement).click();
    fixture.detectChanges();
    expect(el.textContent).toContain('This browser cannot use your passkeys');
    const confirm = Array.from(el.querySelectorAll('form.inline button')).find((b) => b.textContent?.includes('Confirm')) as HTMLButtonElement;
    expect(confirm.disabled).toBe(true);
  });

  it('fetches a new QR code when the set-up expired', async () => {
    const { fixture, http, el } = await shown(overview({ passkeys: [key('a')], proved_until: '2999-01-01T00:00:00Z' }));
    (el.querySelector('button[aria-label="Add an authenticator app"]') as HTMLButtonElement).click();
    const setup = (state: string) => ({ secret: 'JBSWY3DPEHPK3PXP', uri: 'otpauth://x', qr: 'data:image/png;base64,AA', state });
    http.expectOne('/api/me/mfa/totp/setup').flush(setup('s1'));
    await fixture.whenStable();
    fixture.detectChanges();
    const input = el.querySelector('#enrol-code') as HTMLInputElement;
    input.value = '123456';
    input.dispatchEvent(new Event('input'));
    (el.querySelector('form.inline') as HTMLFormElement).dispatchEvent(new Event('submit'));
    http.expectOne('/api/me/mfa/totp').flush({ error: 'expired', message: 'expired' }, { status: 409, statusText: 'Conflict' });
    await new Promise((r) => setTimeout(r));
    http.expectOne('/api/me/mfa/totp/setup').flush(setup('s2'));
    await new Promise((r) => setTimeout(r));
    fixture.detectChanges();
    expect(el.textContent).toContain('That QR code expired');
  });

  it('closes a new set of recovery codes only once they are stored', async () => {
    const { fixture, http, el } = await shown(overview({ totp: { created_at: '2026-12-01T10:00:00Z', last_used_at: null }, recovery_codes: 7, proved_until: '2999-01-01T00:00:00Z' }));
    (el.querySelector('button[aria-label="New set of recovery codes"]') as HTMLButtonElement).click();
    fixture.detectChanges();
    (el.querySelector('form.inline') as HTMLFormElement).dispatchEvent(new Event('submit'));
    http.expectOne('/api/me/mfa/recovery-codes').flush({ recovery_codes: ['k3m7p-x2r6q', 'abcde-fghij'] });
    await fixture.whenStable();
    http.expectOne('/api/me/mfa').flush(overview({ totp: { created_at: '2026-12-01T10:00:00Z', last_used_at: null }, recovery_codes: 2 }));
    await fixture.whenStable();
    fixture.detectChanges();
    const close = () => Array.from(el.querySelectorAll('button')).find((b) => b.textContent?.trim() === 'Done') as HTMLButtonElement;
    expect(el.textContent).toContain('I have saved the codes');
    expect(close().disabled).toBe(true);
    const box = el.querySelector('.stored input') as HTMLInputElement;
    box.checked = true;
    box.dispatchEvent(new Event('change'));
    fixture.detectChanges();
    expect(close().disabled).toBe(false);
    close().click();
    fixture.detectChanges();
    expect(el.textContent).not.toContain('I have saved the codes');
  });
});
