import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { AdminApi } from './admin-api';
import { UserAttrs } from './user-attrs';

const bob = {
  id: 'bob', kind: 'user', name: 'bob', username: 'bob', email: 'bob@x', email_verified: true, enabled: true, active: true,
  second_factor: false, factors: { totp: false, passkeys: 0 }, expires_at: null, approved_at: '2026-01-01T00:00:00Z',
};

function emailInputs(permissions: string[], me = 'alice') {
  TestBed.configureTestingModule({
    providers: [provideRouter([]), { provide: AdminApi, useValue: { session: signal({ user: { id: me } }), memberships: () => Promise.resolve({ items: [], next: null }), members: () => Promise.resolve({ items: [], next: null }), search: () => Promise.resolve({ items: [], next: null, total: 0 }) } }],
  });
  const fixture = TestBed.createComponent(UserAttrs);
  fixture.componentRef.setInput('obj', { ...bob, permissions });
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  [...el.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent!.includes('Edit'))!.click();
  fixture.detectChanges();
  const cell = [...el.querySelectorAll('.adm-fields > div')].find((d) => d.querySelector('.adm-label')!.textContent!.startsWith('Email'))!;
  return { inputs: cell.querySelectorAll('input').length, text: cell.textContent ?? '' };
}

describe('UserAttrs', () => {
  it("edits another user's email only with credentials", () => {
    const writeOnly = emailInputs(['read', 'write']);
    expect(writeOnly.inputs).toBe(0);
    expect(writeOnly.text).toContain('Changing the email needs credentials on the user.');
    TestBed.resetTestingModule();
    expect(emailInputs(['read', 'write', 'credentials']).inputs).toBe(1);
  });

  it('edits the own email with write alone', () => {
    expect(emailInputs(['read', 'write'], 'bob').inputs).toBe(1);
  });

  it('offers Delete password with credentials, never on oneself', () => {
    const offered = (permissions: string[], me: string) => {
      TestBed.resetTestingModule();
      TestBed.configureTestingModule({
        providers: [provideRouter([]), { provide: AdminApi, useValue: { session: signal({ user: { id: me } }), memberships: () => Promise.resolve({ items: [], next: null }), members: () => Promise.resolve({ items: [], next: null }), search: () => Promise.resolve({ items: [], next: null, total: 0 }) } }],
      });
      const fixture = TestBed.createComponent(UserAttrs);
      fixture.componentRef.setInput('obj', { ...bob, permissions, has_password: true, code_window_until: null });
      fixture.detectChanges();
      return [...(fixture.nativeElement as HTMLElement).querySelectorAll('button')].some((b) => b.textContent!.includes('Delete password'));
    };
    expect(offered(['read', 'write', 'credentials'], 'alice')).toBe(true);
    expect(offered(['read', 'write'], 'alice')).toBe(false);
    expect(offered(['read', 'write', 'credentials'], 'bob')).toBe(false);
  });

  it('offers Send sign-in only for a user without a password, and marks an unverified email', () => {
    const shown = (o: object) => {
      TestBed.resetTestingModule();
      TestBed.configureTestingModule({
        providers: [provideRouter([]), { provide: AdminApi, useValue: { session: signal({ user: { id: 'alice' } }), memberships: () => Promise.resolve({ items: [], next: null }), members: () => Promise.resolve({ items: [], next: null }), search: () => Promise.resolve({ items: [], next: null, total: 0 }) } }],
      });
      const fixture = TestBed.createComponent(UserAttrs);
      fixture.componentRef.setInput('obj', { ...bob, permissions: ['read', 'write', 'credentials'], code_window_until: null, ...o });
      fixture.detectChanges();
      return (fixture.nativeElement as HTMLElement).querySelector('.signin')!.textContent ?? '';
    };
    expect(shown({ has_password: false })).toContain('Send sign-in');
    expect(shown({ has_password: true })).not.toContain('Send sign-in');
    expect(shown({ has_password: false, email_verified: false })).toContain('Unverified');
  });
});

describe('UserAttrs last uses', () => {
  const signin = (o: object) => {
    TestBed.configureTestingModule({
      providers: [provideRouter([]), { provide: AdminApi, useValue: { session: signal({ user: { id: 'alice' } }), memberships: () => Promise.resolve({ items: [], next: null }), members: () => Promise.resolve({ items: [], next: null }), search: () => Promise.resolve({ items: [], next: null, total: 0 }) } }],
    });
    const fixture = TestBed.createComponent(UserAttrs);
    fixture.componentRef.setInput('obj', { ...bob, permissions: ['read'], ...o });
    fixture.detectChanges();
    return [...(fixture.nativeElement as HTMLElement).querySelectorAll('.signin li')].map((li) =>
      [li.querySelector('.what'), li.querySelector('.state')].map((e) => e!.textContent!.replace(/\s+/g, ' ').trim()).join(' '));
  };

  it('shows the last sign-in first, never without one', () => {
    expect(signin({ last_sign_in_at: null })[0]).toBe('Last sign-in never');
    TestBed.resetTestingModule();
    expect(signin({ last_sign_in_at: '2026-12-11T12:00:00Z' })[0]).toMatch(/^Last sign-in 2026-12-11 \d\d:\d\d:\d\d$/);
  });

  it('shows when the second factors were last used', () => {
    const rows = signin({ second_factor: true, factors: { totp: true, passkeys: 2, totp_used_at: '2026-12-10T12:00:00Z', passkeys_used_at: null } });
    expect(rows.find((r) => r.startsWith('Second factors'))).toContain('Authenticator app (TOTP), used 2026-12-10, and 2 passkeys.');
  });
});
