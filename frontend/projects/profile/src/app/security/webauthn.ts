/** The JSON forms of WebAuthn (parse…FromJSON, toJSON), as the sign-in pages' passkey.js uses them. */
interface PkcJson {
  parseRequestOptionsFromJSON(o: unknown): PublicKeyCredentialRequestOptions;
  parseCreationOptionsFromJSON(o: unknown): PublicKeyCredentialCreationOptions;
}

function pkc(): PkcJson | null {
  const p = (globalThis as { PublicKeyCredential?: unknown }).PublicKeyCredential as Partial<PkcJson> | undefined;
  return p && typeof p.parseRequestOptionsFromJSON === 'function' && typeof p.parseCreationOptionsFromJSON === 'function' && navigator.credentials
    ? (p as PkcJson)
    : null;
}

/** Whether this browser can use passkeys here. */
export function passkeysSupported(): boolean {
  return pkc() !== null;
}

function json(c: Credential | null): unknown {
  if (!c) throw new Error('no passkey answer');
  return (c as PublicKeyCredential & { toJSON(): unknown }).toJSON();
}

/** Asks the browser for a passkey answer to request options; the answer as JSON. */
export async function getPasskey(options: unknown, signal?: AbortSignal): Promise<unknown> {
  const p = pkc();
  if (!p) throw new Error('passkeys are not supported in this browser');
  return json(await navigator.credentials.get({ publicKey: p.parseRequestOptionsFromJSON(options), signal }));
}

/** Asks the browser to create a passkey for creation options; the answer as JSON. */
export async function createPasskey(options: unknown, signal?: AbortSignal): Promise<unknown> {
  const p = pkc();
  if (!p) throw new Error('passkeys are not supported in this browser');
  return json(await navigator.credentials.create({ publicKey: p.parseCreationOptionsFromJSON(options), signal }));
}
