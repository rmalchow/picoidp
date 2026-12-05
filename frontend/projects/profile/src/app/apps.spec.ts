import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Apps } from './apps';

describe('Apps', () => {
  it('shows the empty state when no application is available', async () => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    const fixture = TestBed.createComponent(Apps);
    TestBed.inject(HttpTestingController).expectOne('/api/me/applications').flush([]);
    await fixture.whenStable();
    fixture.detectChanges();
    expect((fixture.nativeElement as HTMLElement).textContent).toContain('No applications available.');
  });
});

describe('Apps filter', () => {
  const apps = Array.from({ length: 8 }, (_, i) => ({
    client_id: `c${i}`,
    name: `app ${i}`,
    launch_url: `https://app${i}.example.org/`,
    ...(i % 2 ? { logo_url: `/static/app-logos/a${i}.svg` } : {}),
  }));

  it('styles only its no-match line, never a logo-less application logo', async () => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    const fixture = TestBed.createComponent(Apps);
    TestBed.inject(HttpTestingController).expectOne('/api/me/applications').flush(apps);
    await fixture.whenStable();
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    expect(el.querySelectorAll('idp-app-logo').length).toBe(8);
    expect(el.querySelectorAll('.apps > li.no-match').length).toBe(0);
    expect(el.querySelectorAll('.apps idp-app-logo.no-match').length).toBe(0);

    const field = el.querySelector('idp-app-filter input') as HTMLInputElement;
    field.value = 'zzz';
    field.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    expect(el.querySelectorAll('idp-app-logo').length).toBe(0);
    expect(el.querySelector('.apps > li.no-match')?.textContent).toContain('No applications match');
  });
});
