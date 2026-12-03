/** The WebAuthn JSON helpers (PublicKeyCredential.parseCreationOptionsFromJSON, toJSON), typed loosely. */
interface JsonPublicKeyCredential {
  parseCreationOptionsFromJSON(options: unknown): PublicKeyCredentialCreationOptions;
}

/** Whether this browser can create passkeys through the JSON helpers. */
export function passkeysSupported(w: { PublicKeyCredential?: unknown; navigator?: { credentials?: unknown } } = globalThis): boolean {
  const pkc = w.PublicKeyCredential as Partial<JsonPublicKeyCredential> | undefined;
  return !!pkc && typeof pkc.parseCreationOptionsFromJSON === 'function' && !!w.navigator?.credentials;
}

/** Runs the registration ceremony for the server's options and returns the answer as JSON. */
export async function createPasskey(options: { publicKey: unknown }): Promise<unknown> {
  const pkc = PublicKeyCredential as unknown as JsonPublicKeyCredential;
  const publicKey = pkc.parseCreationOptionsFromJSON(options.publicKey);
  const credential = (await navigator.credentials.create({ publicKey })) as (Credential & { toJSON(): unknown }) | null;
  if (!credential) {
    throw new Error('no passkey was created');
  }
  return credential.toJSON();
}
