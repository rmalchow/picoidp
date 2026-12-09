import type { ServerRequirement } from './admin-api';
import type { Field } from './attr-form';
import { UNVERIFIED, day, unverified } from './rules';

export const FOLDER_FIELDS: readonly Field[] = [{ key: 'name', label: 'Name', required: true }];

export const GROUP_FIELDS: readonly Field[] = [
  { key: 'name', label: 'Name', required: true },
  { key: 'description', label: 'Description' },
];

/** Identity, then the account's state; the second factor has its own section (user-attrs.ts). */
export const USER_FIELDS: readonly Field[] = [
  { key: 'username', label: 'Username', required: true, group: 'Identity' },
  { key: 'email', label: 'Email', type: 'email', required: true, mark: (v) => (unverified(v) ? UNVERIFIED : null) },
  { key: 'display_name', label: 'Display name', wide: true },
  { key: 'given_name', label: 'Given name' },
  { key: 'family_name', label: 'Family name' },
  { key: 'enabled', label: 'Enabled', type: 'toggle', group: 'Account' },
  {
    key: 'active',
    label: 'Active',
    type: 'state',
    readonly: true,
    states: {
      on: { text: 'Active', tone: 'ok' },
      off: { text: 'Inactive', tone: 'bad' },
      why: (v) => (v['active'] ? null : v['enabled'] === false ? 'Disabled' : v['approved_at'] === null ? 'Awaiting approval' : v['expires_at'] ? `Expired ${day(v['expires_at'] as string)}` : null),
    },
  },
  { key: 'expires_at', label: 'Expires', type: 'date', hint: "At the end of that day, in this browser's time zone. Empty: never expires." },
];

export const CLIENT_IDENTITY: readonly Field[] = [
  { key: 'client_id', label: 'Client id', readonly: true, group: 'Identity' },
  { key: 'display_name', label: 'Display name' },
  {
    key: 'confidential',
    label: 'Client type',
    type: 'state',
    readonly: true,
    wide: true,
    states: { on: { text: 'Confidential', tone: 'info' }, off: { text: 'Public', tone: '' } },
  },
  { key: 'launch_url', label: 'Launch URL', type: 'url', link: true, group: 'URLs', hint: 'Where "My apps" opens the application; empty: not listed.' },
];

const GRANTS: Field['options'] = [
  { value: 'authorization_code', label: 'authorization_code' },
  { value: 'refresh_token', label: 'refresh_token' },
  { value: 'client_credentials', label: 'client_credentials', off: (f: Record<string, unknown>) => (f['confidential'] === false ? 'Confidential clients only' : null) },
  // The device authorization grant (RFC 8628) is not supported: shown, never choosable.
  { value: 'urn:ietf:params:oauth:grant-type:device_code', label: 'Device flow', off: () => 'Not supported by this idp' },
];

/** The server's sign-in setting in a client's answer (server_requirement). */
function server(v: Record<string, unknown>): ServerRequirement {
  return v['server_requirement'] as ServerRequirement;
}

const METHODS: Field['options'] = (['totp', 'passkey'] as const).map((m) => ({
  value: m,
  label: m === 'totp' ? 'Authenticator app' : 'Passkey',
  // Disabled only while off: a stored method the server no longer offers can still be switched off.
  off: (v: Record<string, unknown>) =>
    server(v)?.second_factor_methods.includes(m) === false && !((v['second_factor_methods'] as string[] | undefined) ?? []).includes(m)
      ? 'Not offered by the server'
      : null,
}));

/** A client's sign-in requirement: what it adds to the server's setting (sign-in-requirement Decision 4). */
const CLIENT_REQUIREMENT: readonly Field[] = [
  {
    key: 'require_second_factor', label: 'Second factor', type: 'toggle', toggleText: 'Require', toggleLabel: 'Require a second factor',
    group: 'Sign-in requirement', forced: (v) => (server(v)?.second_factor_required ? { on: true, why: 'Required by the server' } : null),
  },
  {
    key: 'second_factor_methods', label: 'Methods', type: 'multi', options: METHODS, hint: 'None on: the server\'s.',
    mark: (v) => {
      const srv = server(v);
      if (!srv) return null;
      const gone = ((v['second_factor_methods'] as string[] | undefined) ?? []).filter((m) => !srv.second_factor_methods.includes(m as never));
      return gone.length ? { text: 'No longer counts', tone: 'warn', why: `The server no longer offers ${gone.join(', ')}` } : null;
    },
  },
  {
    key: 'require_user_verification', label: 'Passkeys', type: 'toggle', toggleText: 'Only with PIN or biometric', toggleLabel: 'Passkeys only with PIN or biometric',
    forced: (v) => (server(v)?.second_factor_user_verification ? { on: true, why: 'Required by the server' } : null),
  },
  {
    key: 'refuse_passkey_alone', label: 'Passkey alone', type: 'toggle', toggleText: 'Refuse', toggleLabel: 'Refuse a passkey alone',
    forced: (v) => (server(v)?.passkey_first_factor === false ? { on: false, why: 'Passkeys do not sign in alone on this server' } : null),
  },
  {
    key: 'refuse_mail_fallback', label: 'Code by mail', type: 'toggle', toggleText: 'Refuse', toggleLabel: 'Refuse the code by mail',
    forced: (v) => (server(v)?.mail_fallback === false ? { on: false, why: 'Not offered by the server' } : null),
  },
];

export const CLIENT_PROTOCOL: readonly Field[] = [
  { key: 'redirect_uris', label: 'Redirect URIs', type: 'lines' },
  { key: 'post_logout_redirect_uris', label: 'Post-logout redirect URIs', type: 'lines' },
  { key: 'grant_types', label: 'Grant types', type: 'multi', options: GRANTS, group: 'Protocol' },
  {
    key: 'send_groups',
    label: 'Groups claim',
    type: 'toggle',
    toggleText: 'Send',
    toggleLabel: 'Send groups claim',
    pair: 'groups_format',
    hint: 'With the groups scope: the groups listed under Who may sign in.',
  },
  {
    key: 'groups_format',
    label: 'Groups format',
    type: 'select',
    paired: true,
    disabled: (form) => !form['send_groups'],
    options: [
      { value: 'name', label: 'Name' },
      { value: 'path', label: 'Path' },
    ],
  },
  { key: 'ask_every_time', label: 'Account choice', type: 'toggle', toggleText: 'Ask every time', toggleLabel: 'Ask every time', beside: true },
  { key: 'implicit_consent', label: 'Consent', type: 'toggle', toggleText: 'Implicit consent', toggleLabel: 'Implicit consent', beside: true },
  ...CLIENT_REQUIREMENT,
  { key: 'access_token_ttl', label: 'Access token (s)', type: 'seconds', placeholder: 'default', group: 'Lifetimes' },
  { key: 'online_ttl', label: 'Online session (s)', type: 'seconds', placeholder: 'default' },
  { key: 'offline_idle_ttl', label: 'Offline idle (s)', type: 'seconds', placeholder: 'default' },
  { key: 'offline_max_ttl', label: 'Offline maximum (s)', type: 'seconds', placeholder: 'default' },
];

/** A client's one attribute card (design Decision 14): identity and protocol together. */
export const CLIENT_FIELDS: readonly Field[] = [...CLIENT_IDENTITY, ...CLIENT_PROTOCOL];
