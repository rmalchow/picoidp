import { passkeysSupported } from './webauthn';

describe('passkeysSupported', () => {
  it('is false without PublicKeyCredential', () => {
    expect(passkeysSupported({ navigator: { credentials: {} } })).toBe(false);
  });

  it('is false without the JSON helpers', () => {
    expect(passkeysSupported({ PublicKeyCredential: {}, navigator: { credentials: {} } })).toBe(false);
  });

  it('is true with them', () => {
    expect(passkeysSupported({ PublicKeyCredential: { parseCreationOptionsFromJSON: () => ({}) }, navigator: { credentials: {} } })).toBe(true);
  });
});
