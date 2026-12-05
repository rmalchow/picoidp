import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Mfa, groupSecret, recoveryCodesText } from './mfa';

describe('recoveryCodesText', () => {
  it('lists every code on its own line', () => {
    const codes = ['k3m7p-x2r6q', 'abcde-fghij', '23456-7abcd'];
    expect(recoveryCodesText(codes).split('\n').filter(Boolean)).toEqual(codes);
  });
});

describe('groupSecret', () => {
  it('groups a secret in fours', () => {
    expect(groupSecret('JBSWY3DPEHPK3PXPJB')).toBe('JBSW Y3DP EHPK 3PXP JB');
  });
});

describe('Mfa', () => {
  it('says passkeys are turned off, offers no Add, and keeps the passkeys listed and removable', async () => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    const fixture = TestBed.createComponent(Mfa);
    const http = TestBed.inject(HttpTestingController);
    const overview = { totp: null, passkeys: [{ id: 'p1', name: 'YubiKey', created_at: '2026-12-01T00:00:00Z', last_used_at: null }], recovery_codes: 10 };
    http.expectOne('/api/me/mfa').flush(overview);
    await fixture.whenStable();
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const c = fixture.componentInstance as unknown as { openAdd(): void; addPasskey(e: Event): Promise<void> };
    c.openAdd();
    const done = c.addPasskey(new Event('submit'));
    http.expectOne('/api/me/mfa/passkeys/options').flush({ error: 'passkeys_off', message: 'passkeys are turned off' }, { status: 409, statusText: 'Conflict' });
    await new Promise((r) => setTimeout(r));
    http.expectOne('/api/me/mfa').flush(overview);
    await done;
    fixture.detectChanges();
    expect(el.textContent).toContain('Passkeys are turned off on this server.');
    expect([...el.querySelectorAll('button')].some((b) => b.textContent!.includes('Add a passkey'))).toBe(false);
    expect(el.textContent).toContain('YubiKey');
    expect([...el.querySelectorAll('button')].some((b) => b.textContent!.includes('Remove'))).toBe(true);
  });
});
