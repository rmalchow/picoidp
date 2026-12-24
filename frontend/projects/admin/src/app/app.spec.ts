import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { App } from './app';
import { routes } from './app.routes';

describe('admin shell', () => {
  it('shows the overview in the side navigation and the directory search in the top bar before the session is known', () => {
    TestBed.configureTestingModule({
      imports: [App],
      providers: [provideRouter(routes), provideHttpClient(), provideHttpClientTesting()],
    });
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();
    const el: HTMLElement = fixture.nativeElement;
    const links = [...el.querySelectorAll('.kit-sidenav a')].map((a) => a.textContent?.trim());
    expect(links).toContain('Overview');
    expect(links).not.toContain('Search');
    expect(el.querySelector('kit-global-search')).not.toBeNull();
    expect(links).not.toContain('Audit log');
  });
});
