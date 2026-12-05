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
  { value: 'client_credentials', label: 'client_credentials', off: (f) => (f['confidential'] === false ? 'Confidential clients only' : null) },
  // The device authorization grant (RFC 8628) is not supported: shown, never choosable.
  { value: 'urn:ietf:params:oauth:grant-type:device_code', label: 'Device flow', off: () => 'Not supported by this idp' },
];

export const CLIENT_PROTOCOL: readonly Field[] = [
  { key: 'redirect_uris', label: 'Redirect URIs', type: 'lines' },
  { key: 'post_logout_redirect_uris', label: 'Post-logout redirect URIs', type: 'lines' },
  { key: 'grant_types', label: 'Grant types', type: 'multi', options: GRANTS, group: 'Grant types', wide: true, headed: true },
  {
    key: 'send_groups',
    label: 'Groups claim',
    group: 'Protocol',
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
  { key: 'access_token_ttl', label: 'Access token (s)', type: 'seconds', placeholder: 'default', group: 'Lifetimes' },
  { key: 'online_ttl', label: 'Online session (s)', type: 'seconds', placeholder: 'default' },
  { key: 'offline_idle_ttl', label: 'Offline idle (s)', type: 'seconds', placeholder: 'default' },
  { key: 'offline_max_ttl', label: 'Offline maximum (s)', type: 'seconds', placeholder: 'default' },
];

/** A client's one attribute card (design Decision 14): identity and protocol together. */
export const CLIENT_FIELDS: readonly Field[] = [...CLIENT_IDENTITY, ...CLIENT_PROTOCOL];
