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
      .flush({ id: '1', username: 'carol', email: '', display_name: 'Carol', given_name: '', family_name: '', avatar_url: null, editable: [], admin_url: adminUrl });
    await fixture.whenStable();
    fixture.detectChanges();
    return fixture.nativeElement as HTMLElement;
  }

  it('links to the admin app when the profile carries admin_url', async () => {
    const el = await render('https://admin.idp.acmealias.org/admin/');
    expect(el.querySelector('a.admin')?.getAttribute('href')).toBe('https://admin.idp.acmealias.org/admin/');
  });

  it('shows no administration link without admin_url', async () => {
    const el = await render();
    expect(el.querySelector('a.admin')).toBeNull();
  });
});
