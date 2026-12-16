import { TestBed } from '@angular/core/testing';
import { BUILT_IN, applied } from './login-theme';
import type { LoginTheme } from './admin-api';
import { type PreviewBand, ThemePreview } from './theme-preview';

const empty: LoginTheme = { wordmark: '', heading: '', message: '', accent: '', font: '', corners: '', shadow: '', topbar: '', logo_plate: '', background_preset: '', logo: null, background: null, updated_at: null, configured: {} };
const crmLogo = { url: '/theme/crm-id/logo?v=2', content_type: 'image/png' };

function render(theme: ReturnType<typeof applied>, band: PreviewBand | null = null): HTMLElement {
  const fixture = TestBed.createComponent(ThemePreview);
  fixture.componentRef.setInput('theme', theme);
  fixture.componentRef.setInput('band', band);
  fixture.detectChanges();
  return fixture.nativeElement as HTMLElement;
}

describe('ThemePreview', () => {
  it('draws the merged worked example', () => {
    const def = { ...empty, wordmark: 'ACME', message: 'Use your company account.', logo: { url: '/theme/def/logo?v=1', content_type: 'image/png' } };
    const el = render(applied(def, { ...empty, heading: 'Sign in to Sales CRM', accent: '#c2410c', logo: crmLogo }));
    const img = el.querySelector<HTMLImageElement>('img.logo')!;
    expect(img.getAttribute('src')).toBe(crmLogo.url);
    expect(img.alt).toBe('ACME');
    expect(el.querySelector('idp-brand-mark.builtin')).toBeNull();
    expect(el.querySelector('.top .wordmark')!.textContent).toBe('ACME');
    expect(el.querySelector('.heading')!.textContent).toBe('Sign in to Sales CRM');
    expect(el.querySelector('.message')!.textContent).toBe('Use your company account.');
    expect(el.querySelector('.title')!.textContent).toBe('Sign in · ACME');
    expect(el.querySelector<HTMLElement>('.frame')!.style.getPropertyValue('--accent')).toBe('#c2410c');
  });

  it('shows the built-in look when nothing is stored', () => {
    const el = render(applied(empty));
    const top = el.querySelector('.top')!;
    // The built-in lockup, card and name in one (builtin-lockup); no wordmark, no card alone.
    expect(top.querySelector('idp-brand-lockup.builtin')).not.toBeNull();
    expect(top.querySelector('idp-brand-mark')).toBeNull();
    expect(top.querySelector('.wordmark')).toBeNull();
    expect(el.querySelector('.title')!.textContent).toBe('Sign in · PicoIDP');
    expect(el.querySelector('.heading')!.textContent).toBe('Sign in');
    expect(el.querySelector('.message')).toBeNull();
    expect(el.querySelector<HTMLElement>('.frame')!.style.getPropertyValue('--accent')).toBe(BUILT_IN.accent);
  });

  it('shows the built-in mark and the wordmark when a theme sets only the wordmark', () => {
    const top = render(applied({ ...empty, wordmark: 'ACME' })).querySelector('.top')!;
    expect(top.querySelector('idp-brand-mark.builtin')).not.toBeNull();
    expect(top.querySelector('.wordmark')!.textContent).toBe('ACME');
  });

  it('keeps line breaks of the message and shows the background', () => {
    const el = render(applied({ ...empty, message: 'One\nTwo', background: { url: '/theme/x/background?v=3', content_type: 'image/jpeg' } }));
    expect(el.querySelector('.message')!.textContent).toBe('One\nTwo');
    expect(el.querySelector<HTMLElement>('.page')!.style.backgroundImage).toContain('/theme/x/background?v=3');
  });

  it('embeds no page, and the picture offers nothing to focus', () => {
    const el = render(applied(empty));
    expect(el.querySelector('.frame')!.querySelector('iframe, a, button, input, [tabindex]')).toBeNull();
    expect(el.querySelector('[role=img]')!.getAttribute('aria-label')).toBe('Preview of the sign-in page');
  });

  it("begins a client's card with the band: its logo, or the generic disc, and its name", () => {
    const el = render(applied(empty), { name: 'Sales CRM', logo: '/logos/odoo.svg' });
    const band = el.querySelector('.kit-card > .band')!;
    expect(el.querySelector('.kit-card')!.firstElementChild).toBe(band);
    expect(band.querySelector('idp-app-logo img')!.getAttribute('src')).toBe('/logos/odoo.svg');
    expect(band.querySelector('.name')!.textContent).toBe('Sales CRM');
    const plain = render(applied(empty), { name: 'Wiki', logo: null }).querySelector('.band')!;
    expect(plain.querySelector('idp-app-logo')!.classList).toContain('none');
    expect(plain.querySelector('img')).toBeNull();
  });

  it('draws no band without one (the default theme)', () => {
    expect(render(applied(empty)).querySelector('.band')).toBeNull();
  });
  it('switches between the light and the dark scheme', () => {
    const fixture = TestBed.createComponent(ThemePreview);
    fixture.componentRef.setInput('theme', applied({ ...empty, accent: '#0b5cad' }));
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const [light, dark] = Array.from(el.querySelectorAll<HTMLButtonElement>('figcaption button'));
    dark.click();
    fixture.detectChanges();
    expect(el.querySelector('.frame')!.classList).toContain('dark');
    expect(dark.getAttribute('aria-pressed')).toBe('true');
    light.click();
    fixture.detectChanges();
    expect(el.querySelector('.frame')!.classList).not.toContain('dark');
    expect(light.getAttribute('aria-pressed')).toBe('true');
  });
});
