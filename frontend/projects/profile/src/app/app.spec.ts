import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { App } from './app';

describe('App', () => {
  async function render(adminUrl?: string): Promise<HTMLElement> {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    const fixture = TestBed.createComponent(App);
    TestBed.inject(HttpTestingController)
      .expectOne('/api/me')
      .flush({ id: '1', username: 'carol', email: '', display_name: 'Carol', given_name: '', family_name: '', avatar_url: null, editable: [], admin_url: adminUrl, version: 'v0.2.1' });
    await fixture.whenStable();
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    el.querySelector<HTMLButtonElement>('.who')!.click(); // open the user menu
    fixture.detectChanges();
    return el;
  }

  const adminItem = (el: HTMLElement) =>
    [...el.querySelectorAll<HTMLAnchorElement>('a[role=menuitem]')].find((a) => a.textContent?.includes('Administration'));

  async function failWith(status: number): Promise<HTMLElement> {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    const fixture = TestBed.createComponent(App);
    TestBed.inject(HttpTestingController).expectOne('/api/me').flush({ error: 'x', message: 'x' }, { status, statusText: 'x' });
    await fixture.whenStable();
    fixture.detectChanges();
    return fixture.nativeElement as HTMLElement;
  }

  it('shows no shell while signed out: a 401 leaves the page empty for the trip to /login', async () => {
    const el = await failWith(401);
    expect(el.querySelector('idp-top-bar')).toBeNull();
    expect(el.querySelector('main')).toBeNull();
  });

  it('shows the shell when loading the profile fails otherwise', async () => {
    const el = await failWith(500);
    expect(el.querySelector('idp-top-bar')).not.toBeNull();
  });

  it('offers the admin app in the user menu when the profile carries admin_url', async () => {
    const el = await render('https://admin.idp.acmealias.org/admin/');
    expect(adminItem(el)?.getAttribute('href')).toBe('https://admin.idp.acmealias.org/admin/');
  });

  it('offers no administration item without admin_url', async () => {
    const el = await render();
    expect(el.querySelector('[role=menu]')).not.toBeNull();
    expect(adminItem(el)).toBeUndefined();
  });

  it('ends the section with PicoIDP and the version, Documentation, GitHub and Attributions', async () => {
    const el = await render();
    expect(el.querySelector('main')!.lastElementChild!.tagName).toBe('IDP-FOOTER');
    expect(el.querySelector('idp-footer')!.firstElementChild!.textContent!.trim()).toBe('PicoIDP v0.2.1');
    const links = [...el.querySelectorAll<HTMLAnchorElement>('idp-footer a')].map((a) => [a.textContent!.trim(), a.getAttribute('href')]);
    expect(links).toEqual([
      ['Documentation', '/docs/'],
      ['GitHub', 'https://github.com/rmalchow/picoidp'],
      ['Attributions', '/attributions'],
    ]);
    const github = el.querySelector<HTMLAnchorElement>('idp-footer a[target=_blank]')!;
    expect(github.textContent!.trim()).toBe('GitHub');
    expect(github.rel).toBe('noopener noreferrer');
  });
});
