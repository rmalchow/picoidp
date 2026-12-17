import { TestBed } from '@angular/core/testing';
import { IDP_BUILTIN_BRAND, type ThemeBrand, TopBar } from '@idp/shared';

// The admin app provides picoidp's own logo (app.config.ts); the tests set up the same.
beforeEach(() => TestBed.configureTestingModule({ providers: [IDP_BUILTIN_BRAND] }));

function bar(brand: ThemeBrand | null) {
  const fixture = TestBed.createComponent(TopBar);
  fixture.componentRef.setInput('href', '/profile/');
  // The app passes its product name (kit PRODUCT); shared-ui names no product itself.
  fixture.componentRef.setInput('name', 'PicoIDP');
  fixture.componentRef.setInput('brand', brand);
  fixture.detectChanges();
  return fixture.nativeElement.querySelector('a.brand') as HTMLElement;
}

describe('TopBar brand (the default theme)', () => {
  it("shows the theme's logo and the wordmark beside it", () => {
    const a = bar({ wordmark: 'ACME', logo_url: '/theme/default/logo?v=0123456789abcdef', topbar: 'follow' });
    expect(a.querySelector('img')!.getAttribute('src')).toBe('/theme/default/logo?v=0123456789abcdef');
    expect(a.querySelector('img')!.alt).toBe('ACME');
    expect(a.querySelector('.wordmark')!.textContent).toBe('ACME');
    expect(a.getAttribute('aria-label')).toBe('ACME');
    expect(a.querySelector('idp-brand-mark')).toBeNull();
  });

  it('shows the built-in mark and the wordmark without a logo', () => {
    const a = bar({ wordmark: 'ACME', logo_url: null, topbar: 'follow' });
    expect(a.querySelector('idp-brand-mark')).not.toBeNull();
    expect(a.querySelector('.wordmark')!.textContent).toBe('ACME');
    expect(a.querySelector('img')).toBeNull();
  });

  it('shows the uploaded logo, then the product name as text when the theme sets no wordmark', () => {
    const a = bar({ wordmark: '', logo_url: '/theme/default/logo?v=0123456789abcdef', topbar: 'follow' });
    expect(a.querySelector('img')!.alt).toBe('PicoIDP');
    expect(a.querySelector('.wordmark')!.textContent).toBe('PicoIDP');
    expect(a.querySelector('idp-brand-mark')).toBeNull();
    expect(a.getAttribute('aria-label')).toBe('PicoIDP');
  });

  it('shows the built-in mark and the product name as text when the theme sets neither', () => {
    for (const brand of [{ wordmark: '', logo_url: null, topbar: 'follow' as const }, null]) {
      const a = bar(brand);
      expect(a.querySelector('idp-brand-mark')).not.toBeNull();
      expect(a.querySelector('.wordmark')!.textContent).toBe('PicoIDP');
      expect(a.querySelector('img')).toBeNull();
      expect(a.getAttribute('aria-label')).toBe('PicoIDP');
    }
  });
});
