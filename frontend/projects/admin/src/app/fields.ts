import type { ServerRequirement } from './admin-api';
import type { Field } from './attr-form';
import { type Key, t } from './i18n';
import { UNVERIFIED, day, unverified } from './rules';

// Labels, hints and texts are keys (attr-form.ts translates them where shown); the reasons are computed
// when shown, so in the current language.

export const FOLDER_FIELDS: readonly Field[] = [{ key: 'name', label: 'common.name', required: true }];

export const GROUP_FIELDS: readonly Field[] = [
  { key: 'name', label: 'common.name', required: true },
  { key: 'description', label: 'common.description' },
];

/** Identity, then the account's state; the second factor has its own section (user-attrs.ts). */
export const USER_FIELDS: readonly Field[] = [
  { key: 'username', label: 'field.username', required: true, group: 'field.identity' },
  { key: 'email', label: 'field.email', type: 'email', required: true, mark: (v) => (unverified(v) ? UNVERIFIED : null) },
  { key: 'display_name', label: 'field.display_name', wide: true },
  { key: 'given_name', label: 'field.given_name' },
  { key: 'family_name', label: 'field.family_name' },
  { key: 'enabled', label: 'common.enabled', type: 'toggle', group: 'field.account' },
  {
    key: 'active',
    label: 'field.active',
    type: 'state',
    readonly: true,
    states: {
      on: { text: 'field.active', tone: 'ok' },
      off: { text: 'field.inactive', tone: 'bad' },
      why: (v) => (v['active'] ? null : v['enabled'] === false ? t('field.disabled') : v['approved_at'] === null ? t('field.awaiting_approval') : v['expires_at'] ? t('field.expired', { date: day(v['expires_at'] as string) }) : null),
    },
  },
  { key: 'expires_at', label: 'field.expires', type: 'date', hint: 'field.expires_hint' },
];

export const CLIENT_IDENTITY: readonly Field[] = [
  { key: 'client_id', label: 'field.client_id', readonly: true, group: 'field.identity' },
  { key: 'display_name', label: 'field.display_name' },
  {
    key: 'confidential',
    label: 'field.client_type',
    type: 'state',
    readonly: true,
    wide: true,
    states: { on: { text: 'field.confidential', tone: 'info' }, off: { text: 'field.public', tone: '' } },
  },
  { key: 'launch_url', label: 'field.launch_url', type: 'url', link: true, group: 'field.urls', hint: 'field.launch_hint' },
];

const GRANTS: Field['options'] = [
  { value: 'authorization_code', label: 'field.grant_authorization_code' },
  { value: 'refresh_token', label: 'field.grant_refresh_token' },
  { value: 'client_credentials', label: 'field.grant_client_credentials', off: (f: Record<string, unknown>) => (f['confidential'] === false ? t('field.confidential_only') : null) },
  { value: 'urn:ietf:params:oauth:grant-type:device_code', label: 'field.grant_device' },
];

/** The server's sign-in setting in a client's answer (server_requirement). */
function server(v: Record<string, unknown>): ServerRequirement {
  return v['server_requirement'] as ServerRequirement;
}

const METHODS: Field['options'] = (['totp', 'passkey'] as const).map((m) => ({
  value: m,
  label: (m === 'totp' ? 'field.totp' : 'field.passkey') as Key,
  // Disabled only while off: a stored method the server no longer offers can still be switched off.
  off: (v: Record<string, unknown>) =>
    server(v)?.second_factor_methods.includes(m) === false && !((v['second_factor_methods'] as string[] | undefined) ?? []).includes(m)
      ? t('field.not_offered')
      : null,
}));

/** A client's sign-in requirement: what it adds to the server's setting (sign-in-requirement Decision 4). */
const CLIENT_REQUIREMENT: readonly Field[] = [
  {
    key: 'require_second_factor', label: 'field.second_factor', type: 'toggle', toggleText: 'field.require', toggleLabel: 'field.require_second_factor',
    group: 'field.signin_requirement', forced: (v) => (server(v)?.second_factor_required ? { on: true, why: t('field.required_by_server') } : null),
  },
  {
    key: 'second_factor_methods', label: 'field.methods', type: 'multi', options: METHODS, hint: 'field.methods_hint',
    mark: (v) => {
      const srv = server(v);
      if (!srv) return null;
      const gone = ((v['second_factor_methods'] as string[] | undefined) ?? []).filter((m) => !srv.second_factor_methods.includes(m as never));
      return gone.length ? { text: t('field.no_longer_counts'), tone: 'warn', why: t('field.no_longer_offered', { methods: gone.join(', ') }) } : null;
    },
  },
  {
    key: 'require_user_verification', label: 'field.passkeys', type: 'toggle', toggleText: 'field.uv_only', toggleLabel: 'field.uv_label',
    forced: (v) => (server(v)?.second_factor_user_verification ? { on: true, why: t('field.required_by_server') } : null),
  },
  {
    key: 'refuse_passkey_alone', label: 'field.passkey_alone', type: 'toggle', toggleText: 'field.refuse', toggleLabel: 'field.refuse_passkey_alone',
    forced: (v) => (server(v)?.passkey_first_factor === false ? { on: false, why: t('field.passkey_not_alone') } : null),
  },
  {
    key: 'refuse_mail_fallback', label: 'field.code_by_mail', type: 'toggle', toggleText: 'field.refuse', toggleLabel: 'field.refuse_mail',
    forced: (v) => (server(v)?.mail_fallback === false ? { on: false, why: t('field.not_offered') } : null),
  },
];

export const CLIENT_PROTOCOL: readonly Field[] = [
  { key: 'redirect_uris', label: 'field.redirect_uris', type: 'lines' },
  { key: 'post_logout_redirect_uris', label: 'field.post_logout_uris', type: 'lines' },
  { key: 'grant_types', label: 'field.grant_types', type: 'multi', options: GRANTS, group: 'field.protocol' },
  {
    key: 'send_groups',
    label: 'field.groups_claim',
    type: 'toggle',
    toggleText: 'field.send',
    toggleLabel: 'field.send_groups',
    pair: 'groups_format',
    hint: 'field.groups_hint',
  },
  {
    key: 'groups_format',
    label: 'field.groups_format',
    type: 'select',
    paired: true,
    disabled: (form) => !form['send_groups'],
    options: [
      { value: 'name', label: 'common.name' },
      { value: 'path', label: 'field.path' },
    ],
  },
  { key: 'ask_every_time', label: 'field.account_choice', type: 'toggle', toggleText: 'field.ask_every_time', toggleLabel: 'field.ask_every_time', beside: true },
  { key: 'implicit_consent', label: 'field.consent', type: 'toggle', toggleText: 'field.implicit_consent', toggleLabel: 'field.implicit_consent', beside: true },
  {
    key: 'require_pkce', label: 'field.pkce', type: 'toggle', toggleText: 'field.require', toggleLabel: 'field.require_pkce', hint: 'field.pkce_hint', beside: true,
    // Only a confidential client may go without (oidc-conformance design.md Decision 1).
    forced: (v) => (v['confidential'] === false ? { on: true, why: t('field.pkce_public') } : null),
  },
  ...CLIENT_REQUIREMENT,
  { key: 'access_token_ttl', label: 'field.access_token_ttl', type: 'seconds', placeholder: 'field.default', group: 'field.lifetimes' },
  { key: 'online_ttl', label: 'field.online_ttl', type: 'seconds', placeholder: 'field.default' },
  { key: 'offline_idle_ttl', label: 'field.offline_idle_ttl', type: 'seconds', placeholder: 'field.default' },
  { key: 'offline_max_ttl', label: 'field.offline_max_ttl', type: 'seconds', placeholder: 'field.default' },
];

/** A client's one attribute card (design Decision 14): identity and protocol together. */
export const CLIENT_FIELDS: readonly Field[] = [...CLIENT_IDENTITY, ...CLIENT_PROTOCOL];
