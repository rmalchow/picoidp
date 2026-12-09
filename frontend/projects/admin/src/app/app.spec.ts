import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { App } from './app';

describe('App', () => {
  /** The shell with the session answered: profile_url on another origin is the separate admin host. */
  async function render(profileUrl: string): Promise<HTMLElement> {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    const fixture = TestBed.createComponent(App);
    TestBed.inject(HttpTestingController)
      .expectOne('/api/session')
      .flush({ user: { id: '1', username: 'erika', display_name: 'Erika Admin', avatar_url: null }, roots: [], profile_url: profileUrl, version: 'v0.2.1' });
    await fixture.whenStable();
    fixture.detectChanges();
    return fixture.nativeElement as HTMLElement;
  }

  const footerLinks = (el: HTMLElement) =>
    [...el.querySelectorAll<HTMLAnchorElement>('main > idp-footer a')].map((a) => [a.textContent!.trim(), a.getAttribute('href')]);

  it('ends the view with PicoIDP and the version, Documentation on the base host, GitHub and Attributions on the admin host', async () => {
    const el = await render('https://www.idp.acmealias.org/profile/');
    expect(el.querySelector('main')!.lastElementChild!.tagName).toBe('IDP-FOOTER');
    expect(el.querySelector('main > idp-footer')!.firstElementChild!.textContent!.trim()).toBe('PicoIDP v0.2.1');
    expect(footerLinks(el)).toEqual([
      ['Documentation', 'https://www.idp.acmealias.org/docs/'],
      ['GitHub', 'https://github.com/rmalchow/picoidp'],
      ['Attributions', '/attributions'],
    ]);
    const github = el.querySelector<HTMLAnchorElement>('idp-footer a[href^="https://github.com"]')!;
    expect(github.target).toBe('_blank');
    expect(github.rel).toBe('noopener noreferrer');
    expect(github.querySelector('svg')).toBeTruthy();
  });

  async function failWith(status: number): Promise<HTMLElement> {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    const fixture = TestBed.createComponent(App);
    TestBed.inject(HttpTestingController).expectOne('/api/session').flush({ error: 'x', message: 'x' }, { status, statusText: 'x' });
    await fixture.whenStable();
    fixture.detectChanges();
    return fixture.nativeElement as HTMLElement;
  }

  it('shows no shell while signed out: a 401 leaves the page empty for the trip to the entry', async () => {
    const el = await failWith(401);
    expect(el.querySelector('idp-top-bar')).toBeNull();
    expect(el.querySelector('idp-sidebar')).toBeNull();
  });

  it('shows the shell when loading the session fails otherwise', async () => {
    const el = await failWith(500);
    expect(el.querySelector('idp-top-bar')).not.toBeNull();
  });

  it('links the documentation on its own host when the admin app shares it', async () => {
    const el = await render('/profile/');
    expect(footerLinks(el)[0]).toEqual(['Documentation', '/docs/']);
  });
});
