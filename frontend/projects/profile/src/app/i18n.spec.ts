import { HttpErrorResponse, provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { apiError, formatDate, language, useLanguage } from '@idp/shared';
import { MeApi } from './me-api';
import { App } from './app';
import { t } from './i18n';

describe('My profile in German', () => {
  afterEach(() => useLanguage('en'));

  it('says a key in the current language, with placeholders and plural forms', () => {
    expect(t('profile.nav.security')).toBe('Security');
    useLanguage('de');
    expect(t('profile.nav.security')).toBe('Sicherheit');
    expect(t('profile.security.revoke_q', { name: 'Wiki' })).toBe('Wiki widerrufen?');
    expect(t('profile.list.range', { from: 1, to: 10, total: 1234 })).toBe('1–10 von 1.234');
    expect(t('profile.mfa.codes_left', { n: 1 })).toBe('1 übrig');
    expect(document.documentElement.lang).toBe('de');
  });

  it('picks each language’s plural form and keeps Western digits', () => {
    useLanguage('fr');
    expect(t('profile.mfa.codes_left', { n: 0 })).toBe('0 restant');
    expect(t('profile.list.range', { from: 1, to: 10, total: 1234 })).toBe('1–10 sur 1\u202f234');
    useLanguage('es');
    expect(t('profile.mfa.codes_left', { n: 0 })).toBe('Quedan 0');
    useLanguage('ja');
    expect(t('profile.mfa.codes_left', { n: 1 })).toBe('残り 1 個');
    expect(t('profile.list.range', { from: 1, to: 10, total: 1234 })).toBe('1,234 件中 1–10 件');
    expect(document.documentElement.lang).toBe('ja');
    expect(document.documentElement.dir).toBe('ltr');
  });

  it('writes dates the language’s way', () => {
    useLanguage('de');
    expect(formatDate('2026-12-01T10:00:00Z')).toBe('01.12.2026');
  });

  it('translates an API error by its code and reason, never by English text', () => {
    useLanguage('de');
    const err = (error: string, reason?: string) => new HttpErrorResponse({ status: 409, error: { error, reason } });
    expect(apiError(err('requested')).message).toBe('Für diese Gruppe ist bereits eine Anfrage offen.');
    expect(apiError(err('conflict', 'username_taken')).message).toBe('Dieser Benutzername ist vergeben.');
    expect(apiError(err('invalid')).message).toBe('Etwas ist schiefgelaufen. Bitte versuchen Sie es erneut.');
    expect(apiError(err('conflict', 'username_taken')).reason).toBe('username_taken');
  });

  it('switches with the language menu and stores the choice through PATCH /api/me', async () => {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    const fixture = TestBed.createComponent(App);
    const http = TestBed.inject(HttpTestingController);
    http.expectOne('/api/me').flush({ id: '1', username: 'carol', email: '', display_name: 'Carol', given_name: '', family_name: '', avatar_url: null, editable: [], version: 'v1' });
    await fixture.whenStable();
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const menu = el.querySelector<HTMLButtonElement>('idp-lang-menu button')!;
    expect(menu.getAttribute('aria-label')).toBe('Language: English');
    menu.click();
    fixture.detectChanges();
    const items = [...el.querySelectorAll<HTMLButtonElement>('[role=menuitemradio]')];
    expect(items.map((b) => [b.textContent?.trim(), b.lang, b.getAttribute('aria-checked')])).toEqual([
      ['English', 'en', 'true'],
      ['Deutsch', 'de', 'false'],
      ['Español', 'es', 'false'],
      ['Français', 'fr', 'false'],
      ['日本語', 'ja', 'false'],
      ['한국어', 'ko', 'false'],
      ['简体中文', 'zh-Hans', 'false'],
    ]);
    items[1].click();
    const req = http.expectOne({ method: 'PATCH', url: '/api/me' });
    expect(req.request.body).toEqual({ language: 'de' });
    req.flush({});
    fixture.detectChanges();
    expect(language()).toBe('de');
    expect(el.querySelector('nav.kit-tabs')!.textContent).toContain('Sicherheit');
    expect(el.querySelector('idp-lang-menu button')!.getAttribute('aria-label')).toBe('Sprache: Deutsch');
  });

  it('starts in the language GET /api/me gives when the entry page said another, and keeps a later choice', async () => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    const api = TestBed.inject(MeApi);
    const http = TestBed.inject(HttpTestingController);
    const me = { id: '1', username: 'carol', email: '', display_name: 'Carol', given_name: '', family_name: '', avatar_url: null, editable: [], version: 'v1' };
    expect(language()).toBe('en'); // the root element said English (ng serve)
    let load = api.load();
    http.expectOne('/api/me').flush({ ...me, language: 'de' });
    await load;
    expect(language()).toBe('de');
    expect(document.documentElement.lang).toBe('de');
    useLanguage('en'); // chosen in the menu
    load = api.load();
    http.expectOne('/api/me').flush({ ...me, language: 'de' });
    await load;
    expect(language()).toBe('en');
  });
});
