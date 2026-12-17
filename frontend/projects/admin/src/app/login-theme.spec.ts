import type { LoginTheme } from './admin-api';
import { BUILT_IN, applied, isHex, normalAccent } from './login-theme';

const empty: LoginTheme = { wordmark: '', accent: '', topbar: '', background_preset: '', logo: null, background: null, updated_at: null, configured: {} };
const acmeLogo = { url: '/theme/00000000-0000-0000-0000-000000000000/logo?v=1', content_type: 'image/png' };
const crmLogo = { url: '/theme/crm-id/logo?v=2', content_type: 'image/png' };
const def: LoginTheme = { ...empty, wordmark: 'ACME', accent: '#0b5cad', logo: acmeLogo };
const crm: LoginTheme = { ...empty, accent: '#c2410c', logo: crmLogo };

describe('login theme', () => {
  it('pins the built-in look of the sign-in pages', () => {
    expect(BUILT_IN).toEqual({ wordmark: 'PicoIDP', accent: '#0b5cad', topbar: 'follow', background_preset: 'aurora' });
  });

  it('merges a client over the default over the built-in look, field by field', () => {
    expect(applied(def, crm)).toEqual({
      wordmark: 'ACME',
      wordmarkText: 'ACME',
      accent: '#c2410c',
      topbar: 'follow',
      background_preset: 'aurora',
      logo: crmLogo,
      background: null,
    });
    expect(applied(empty)).toEqual({ ...BUILT_IN, wordmarkText: '', logo: null, background: null });
    expect(applied(empty, { ...empty, background: acmeLogo }).background).toBe(acmeLogo);
  });

  it("takes the default's value for a locked field, even where the client sets one", () => {
    expect(applied(def, crm, ['logo', 'accent'])).toEqual({
      wordmark: 'ACME',
      wordmarkText: 'ACME',
      accent: '#0b5cad',
      topbar: 'follow',
      background_preset: 'aurora',
      logo: acmeLogo,
      background: null,
    });
    // Locked where the default sets nothing either: the built-in look, not the client's value.
    expect(applied(empty, crm, ['wordmark', 'logo'])).toEqual({ ...BUILT_IN, wordmarkText: '', accent: '#c2410c', logo: null, background: null });
  });

  it('merges the background as one unit, image or preset', () => {
    const img = { url: '/theme/default/background?v=1', content_type: 'image/jpeg' };
    // The client's preset beats the default's image; the client's image beats the default's preset.
    expect(applied({ ...def, background: img }, { ...crm, background_preset: 'dots' })).toEqual(expect.objectContaining({ background: null, background_preset: 'dots' }));
    expect(applied({ ...def, background_preset: 'grid' }, { ...crm, background: img })).toEqual(expect.objectContaining({ background: img, background_preset: '' }));
    // Nothing of the client's: the default's image, else its preset, else Aurora.
    expect(applied({ ...def, background: img }, crm)).toEqual(expect.objectContaining({ background: img, background_preset: '' }));
    expect(applied({ ...def, background_preset: 'grid' }, crm).background_preset).toBe('grid');
    expect(applied(def, crm).background_preset).toBe('aurora');
    // The background's lock covers the preset.
    expect(applied({ ...def, background_preset: 'grid' }, { ...crm, background_preset: 'dots' }, ['background']).background_preset).toBe('grid');
  });

  it('tells a usable hex colour, and normalises what is sent', () => {
    expect(isHex('#C2410C')).toBe(true);
    expect(isHex('#c40')).toBe(false);
    expect(isHex('orange')).toBe(false);
    expect(isHex('')).toBe(false);
    expect(normalAccent(' #C2410C ')).toBe('#c2410c');
  });
});
