import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { App } from './app';
import { routes } from './app.routes';

describe('profile shell', () => {
  it('shows the four sections as tabs, and no side navigation', () => {
    TestBed.configureTestingModule({
      imports: [App],
      providers: [provideRouter(routes), provideHttpClient(), provideHttpClientTesting()],
    });
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();
    const el: HTMLElement = fixture.nativeElement;
    const tabs = [...el.querySelectorAll('.kit-tabs a')].map((a) => a.textContent?.trim());
    expect(tabs).toEqual(['My apps', 'Groups', 'Profile', 'Security']);
    expect(el.querySelector('.kit-sidenav')).toBeNull();
  });
});
