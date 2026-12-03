import type { Field } from './attr-form';

export const FOLDER_FIELDS: readonly Field[] = [{ key: 'name', label: 'Name', required: true }];

export const GROUP_FIELDS: readonly Field[] = [
  { key: 'name', label: 'Name', required: true },
  { key: 'description', label: 'Description' },
];

export const USER_FIELDS: readonly Field[] = [
  { key: 'username', label: 'Username', required: true },
  { key: 'email', label: 'Email', type: 'email', required: true },
  { key: 'display_name', label: 'Display name' },
  { key: 'given_name', label: 'Given name' },
  { key: 'family_name', label: 'Family name' },
  { key: 'state', label: 'State', readonly: true, viewOnly: true },
  { key: 'second_factor', label: 'Second factor', type: 'checkbox', readonly: true, viewOnly: true },
  { key: 'enabled', label: 'Enabled', type: 'checkbox', editOnly: true },
  { key: 'expires_at', label: 'Expires', type: 'date', hint: 'At the end of that day (UTC). Empty: never expires.', editOnly: true },
];

/** A new user: the attributes without state and expiry (set afterwards if needed). */
export const NEW_USER_FIELDS: readonly Field[] = USER_FIELDS.filter((f) => !f.viewOnly && !f.editOnly);

export const CLIENT_IDENTITY: readonly Field[] = [
  { key: 'client_id', label: 'Client id', readonly: true },
  { key: 'display_name', label: 'Display name' },
  { key: 'confidential', label: 'Confidential', type: 'checkbox', readonly: true },
  { key: 'launch_url', label: 'Launch URL', type: 'url', link: true, hint: 'Where "My apps" opens the application; empty: not listed.' },
];

const GRANTS: Field['options'] = [
  { value: 'authorization_code', label: 'authorization_code' },
  { value: 'refresh_token', label: 'refresh_token' },
  { value: 'client_credentials', label: 'client_credentials', hide: (f) => f['confidential'] === false },
];

export const CLIENT_PROTOCOL: readonly Field[] = [
  { key: 'redirect_uris', label: 'Redirect URIs', type: 'lines', hint: 'One per line.' },
  { key: 'post_logout_redirect_uris', label: 'Post-logout redirect URIs', type: 'lines', hint: 'One per line.' },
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
      { value: 'client', label: 'Only groups listed under Who may sign in' },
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

/** A new client: identity and redirect URIs; the rest is edited afterwards. */
export const NEW_CLIENT_FIELDS: readonly Field[] = [
  { key: 'client_id', label: 'Client id', required: true },
  { key: 'display_name', label: 'Display name' },
  { key: 'confidential', label: 'Confidential (has a secret)', type: 'checkbox' },
  { key: 'redirect_uris', label: 'Redirect URIs', type: 'lines', hint: 'One per line.' },
  { key: 'grant_types', label: 'Grant types', type: 'multi', options: GRANTS },
];

/** A client's one attribute card (design Decision 14): identity and protocol together. */
export const CLIENT_FIELDS: readonly Field[] = [...CLIENT_IDENTITY, ...CLIENT_PROTOCOL];
