import type { LoginTheme } from './admin-api';
import { BUILT_IN, applied, isHex, normalAccent, sourceOf } from './login-theme';

const empty: LoginTheme = { wordmark: '', heading: '', message: '', accent: '', logo: null, background: null, updated_at: null, configured: {} };
const acmeLogo = { url: '/theme/00000000-0000-0000-0000-000000000000/logo?v=1', content_type: 'image/png' };
const crmLogo = { url: '/theme/crm-id/logo?v=2', content_type: 'image/png' };
const def: LoginTheme = { ...empty, wordmark: 'ACME', heading: 'Sign in to ACME', message: 'Use your company account.', accent: '#0b5cad', logo: acmeLogo };
const crm: LoginTheme = { ...empty, heading: 'Sign in to Sales CRM', accent: '#c2410c', logo: crmLogo };

describe('login theme', () => {
  it('pins the built-in look of the sign-in pages', () => {
    expect(BUILT_IN).toEqual({ wordmark: 'PicoIDP', heading: 'Sign in', message: '', accent: '#0b5cad' });
  });

  it('merges a client over the default over the built-in look, field by field', () => {
    expect(applied(def, crm)).toEqual({
      wordmark: 'ACME',
      heading: 'Sign in to Sales CRM',
      message: 'Use your company account.',
      accent: '#c2410c',
      logo: crmLogo,
      background: null,
    });
    expect(applied(empty)).toEqual({ ...BUILT_IN, logo: null, background: null });
    expect(applied(empty, { ...empty, background: acmeLogo }).background).toBe(acmeLogo);
  });

  it('names where a value comes from', () => {
    expect(sourceOf('heading', def, crm)).toBe('own');
    expect(sourceOf('wordmark', def, crm)).toBe('default');
    expect(sourceOf('background', def, crm)).toBe('built-in');
    expect(sourceOf('wordmark', def, null)).toBe('own'); // the default's own value
    expect(sourceOf('heading', empty, null)).toBe('built-in');
    expect(sourceOf('heading', null, crm)).toBe('own');
  });

  it('tells a usable hex colour, and normalises what is sent', () => {
    expect(isHex('#C2410C')).toBe(true);
    expect(isHex('#c40')).toBe(false);
    expect(isHex('orange')).toBe(false);
    expect(isHex('')).toBe(false);
    expect(normalAccent(' #C2410C ')).toBe('#c2410c');
  });
});
