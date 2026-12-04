import { TestBed } from '@angular/core/testing';
import { BUILT_IN, applied } from './login-theme';
import type { LoginTheme } from './admin-api';
import { ThemePreview } from './theme-preview';

const empty: LoginTheme = { wordmark: '', heading: '', message: '', accent: '', logo: null, background: null, updated_at: null, configured: {} };
const crmLogo = { url: '/theme/crm-id/logo?v=2', content_type: 'image/png' };

function render(theme: ReturnType<typeof applied>): HTMLElement {
  const fixture = TestBed.createComponent(ThemePreview);
  fixture.componentRef.setInput('theme', theme);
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
    expect(el.querySelector('svg.builtin')).toBeNull();
    expect(el.querySelector('.heading')!.textContent).toBe('Sign in to Sales CRM');
    expect(el.querySelector('.message')!.textContent).toBe('Use your company account.');
    expect(el.querySelector('.title')!.textContent).toBe('Sign in · ACME');
    expect(el.querySelector<HTMLElement>('.frame')!.style.getPropertyValue('--accent')).toBe('#c2410c');
  });

  it('shows the built-in look when nothing is stored', () => {
    const el = render(applied(empty));
    const top = el.querySelector('.top')!;
    expect(top.querySelector('svg.builtin')).not.toBeNull();
    expect(top.textContent).not.toContain('PicoIDP');
    expect(el.querySelector('.title')!.textContent).toBe('Sign in · PicoIDP');
    expect(el.querySelector('.heading')!.textContent).toBe('Sign in');
    expect(el.querySelector('.message')).toBeNull();
    expect(el.querySelector<HTMLElement>('.frame')!.style.getPropertyValue('--accent')).toBe(BUILT_IN.accent);
  });

  it('keeps line breaks of the message and shows the background', () => {
    const el = render(applied({ ...empty, message: 'One\nTwo', background: { url: '/theme/x/background?v=3', content_type: 'image/jpeg' } }));
    expect(el.querySelector('.message')!.textContent).toBe('One\nTwo');
    expect(el.querySelector<HTMLElement>('.page')!.style.backgroundImage).toContain('/theme/x/background?v=3');
  });

  it('embeds no page and offers nothing to focus', () => {
    const el = render(applied(empty));
    expect(el.querySelector('iframe, a, button, input, [tabindex]')).toBeNull();
    expect(el.querySelector('[role=img]')!.getAttribute('aria-label')).toBe('Preview of the sign-in page');
  });
});
