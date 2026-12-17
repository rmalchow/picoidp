import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { LangMenu, language, useLanguage } from '@idp/shared';
import { AdminApi, type DirObject } from './admin-api';
import { t } from './i18n';
import { PERMISSIONS, STEPS, TITLE, factorWords, scopeSentence } from './rules';

describe('The admin app in German', () => {
  afterEach(() => useLanguage('en'));

  const folder = (permissions: string[], folder_id: string | null = 'root') =>
    ({ kind: 'folder', permissions, folder_id }) as unknown as DirObject;

  it('reads its tables in the current language', () => {
    expect(STEPS['password']).toBe('Password');
    useLanguage('de');
    expect(STEPS['password']).toBe('Passwort');
    expect(TITLE.group).toBe('Gruppen');
    expect(PERMISSIONS.find((p) => p.p === 'delete')!.includes).toBe('umfasst write und read');
    expect(t('admin.common.range', { from: 1, to: 50, total: 1200 })).toBe('1–50 von 1.200');
  });

  it('composes the scope sentence in German word order', () => {
    useLanguage('de');
    expect(scopeSentence(folder(['read', 'write']))).toBe(
      'Sie können alles in diesem Ordner sehen und ändern. Sie können keine Objekte erstellen, löschen oder verschieben, keine Gruppenmitglieder verwalten, keine Anmeldedaten zurücksetzen oder keinen Zugriff gewähren.',
    );
    expect(scopeSentence(folder(['admin'], null))).toBe('Sie können im ganzen Verzeichnis alles tun.');
  });

  it('counts passkeys with the plural form', () => {
    useLanguage('de');
    expect(factorWords({ factors: { totp: false, passkeys: 2 } })).toBe('2 Passkeys.');
  });

  it('stores a choice through PATCH /api/session', () => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    // The language menu is the app's own top-bar element (app.ts: <idp-lang-menu end save="/api/session" />).
    const fixture = TestBed.createComponent(LangMenu);
    fixture.componentRef.setInput('save', '/api/session');
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    el.querySelector<HTMLButtonElement>('button')!.click();
    fixture.detectChanges();
    el.querySelector<HTMLButtonElement>('[role=menuitemradio][lang=de]')!.click();
    const req = TestBed.inject(HttpTestingController).expectOne({ method: 'PATCH', url: '/api/session' });
    expect(req.request.body).toEqual({ language: 'de' });
    expect(document.documentElement.lang).toBe('de');
  });

  it('starts in the language GET /api/session gives when the entry page said another', async () => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    const api = TestBed.inject(AdminApi);
    const session = api.loadSession();
    TestBed.inject(HttpTestingController).expectOne('/api/session').flush({ user: { id: 'b' }, roots: [], profile_url: '', version: 'dev', language: 'de' });
    await session;
    expect(language()).toBe('de');
    expect(document.documentElement.lang).toBe('de');
  });
});
