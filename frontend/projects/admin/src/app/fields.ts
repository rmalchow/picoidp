import type { Field } from './attr-form';

export const FOLDER_FIELDS: readonly Field[] = [{ key: 'name', label: 'Name' }];

export const GROUP_FIELDS: readonly Field[] = [
  { key: 'name', label: 'Name' },
  { key: 'description', label: 'Description' },
];

export const USER_FIELDS: readonly Field[] = [
  { key: 'username', label: 'Username' },
  { key: 'email', label: 'Email', type: 'email' },
  { key: 'display_name', label: 'Display name' },
  { key: 'given_name', label: 'Given name' },
  { key: 'family_name', label: 'Family name' },
  { key: 'enabled', label: 'Enabled', type: 'checkbox' },
  { key: 'expires_at', label: 'Expires', type: 'datetime', hint: 'Empty: never expires.' },
];

/** A new user: the attributes without expiry (set afterwards if needed). */
export const NEW_USER_FIELDS: readonly Field[] = USER_FIELDS.filter((f) => f.key !== 'enabled' && f.key !== 'expires_at');

export const CLIENT_IDENTITY: readonly Field[] = [
  { key: 'client_id', label: 'Client id', readonly: true },
  { key: 'display_name', label: 'Display name' },
  { key: 'confidential', label: 'Confidential', type: 'checkbox', readonly: true },
  { key: 'launch_url', label: 'Launch URL', type: 'url', hint: 'Where "My apps" opens the application; empty: not listed.' },
];

const GRANTS: Field['options'] = [
  { value: 'authorization_code', label: 'authorization_code' },
  { value: 'refresh_token', label: 'refresh_token' },
  { value: 'client_credentials', label: 'client_credentials', hide: (f) => f['confidential'] === false },
];

export const CLIENT_PROTOCOL: readonly Field[] = [
  { key: 'redirect_uris', label: 'Redirect URIs (one per line)', type: 'lines' },
  { key: 'post_logout_redirect_uris', label: 'Post-logout redirect URIs (one per line)', type: 'lines' },
  { key: 'grant_types', label: 'Grant types', type: 'multi', options: GRANTS },
  { key: 'access_token_ttl', label: 'Access token lifetime (s)', type: 'seconds', placeholder: 'default' },
  { key: 'online_ttl', label: 'Online session lifetime (s)', type: 'seconds', placeholder: 'default' },
  { key: 'offline_idle_ttl', label: 'Offline idle lifetime (s)', type: 'seconds', placeholder: 'default' },
  { key: 'offline_max_ttl', label: 'Offline maximum lifetime (s)', type: 'seconds', placeholder: 'default' },
  {
    key: 'groups_claim',
    label: 'Groups claim',
    type: 'select',
    options: [
      { value: 'client', label: "Only the client's admitted groups" },
      { value: 'all', label: 'All groups of the user' },
    ],
  },
  {
    key: 'groups_format',
    label: 'Groups format',
    type: 'select',
    options: [
      { value: 'name', label: 'Name' },
      { value: 'path', label: 'Path' },
    ],
  },
];

export const CLIENT_ACCESS: readonly Field[] = [
  { key: 'restricted', label: 'Only members of the admitted groups may sign in', type: 'checkbox' },
];

/** A new client: identity and redirect URIs; the rest is edited afterwards. */
export const NEW_CLIENT_FIELDS: readonly Field[] = [
  { key: 'client_id', label: 'Client id' },
  { key: 'display_name', label: 'Display name' },
  { key: 'confidential', label: 'Confidential (has a secret)', type: 'checkbox' },
  { key: 'redirect_uris', label: 'Redirect URIs (one per line)', type: 'lines' },
  { key: 'grant_types', label: 'Grant types', type: 'multi', options: GRANTS },
];
