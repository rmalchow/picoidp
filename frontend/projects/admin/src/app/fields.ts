import type { ServerRequirement } from './admin-api';
import type { Field } from './attr-form';
import { type Key, t } from './i18n';
import { UNVERIFIED, day, unverified } from './rules';
import { listOf } from '@idp/shared';

// Labels, hints and texts are keys (attr-form.ts translates them where shown); the reasons are computed
// when shown, so in the current language.

export const FOLDER_FIELDS: readonly Field[] = [{ key: 'name', label: 'admin.common.name', required: true }];

export const GROUP_FIELDS: readonly Field[] = [
  { key: 'name', label: 'admin.common.name', required: true },
  { key: 'description', label: 'admin.common.description' },
];

/** Identity, then the account's state; the second factor has its own section (user-attrs.ts). */
export const USER_FIELDS: readonly Field[] = [
  { key: 'username', label: 'admin.field.username', required: true, group: 'admin.field.identity' },
  { key: 'email', label: 'admin.field.email', type: 'email', required: true, mark: (v) => (unverified(v) ? UNVERIFIED : null) },
  { key: 'display_name', label: 'admin.field.display_name', wide: true },
  { key: 'given_name', label: 'admin.field.given_name' },
  { key: 'family_name', label: 'admin.field.family_name' },
  { key: 'enabled', label: 'admin.common.enabled', type: 'toggle', group: 'admin.field.account' },
  {
    key: 'active',
    label: 'admin.field.active',
    type: 'state',
    readonly: true,
    states: {
      on: { text: 'admin.field.active', tone: 'ok' },
      off: { text: 'admin.field.inactive', tone: 'bad' },
      why: (v) => (v['active'] ? null : v['enabled'] === false ? t('admin.field.disabled') : v['approved_at'] === null ? t('admin.field.awaiting_approval') : v['expires_at'] ? t('admin.field.expired', { date: day(v['expires_at'] as string) }) : null),
    },
  },
  { key: 'expires_at', label: 'admin.field.expires', type: 'date', hint: 'admin.field.expires_hint' },
];

export const CLIENT_IDENTITY: readonly Field[] = [
  { key: 'client_id', label: 'admin.field.client_id', readonly: true, group: 'admin.field.identity' },
  { key: 'display_name', label: 'admin.field.display_name' },
  {
    key: 'confidential',
    label: 'admin.field.client_type',
    type: 'state',
    readonly: true,
    wide: true,
    states: { on: { text: 'admin.field.confidential', tone: 'info' }, off: { text: 'admin.field.public', tone: '' } },
  },
  { key: 'launch_url', label: 'admin.field.launch_url', type: 'url', link: true, group: 'admin.field.urls', hint: 'admin.field.launch_hint' },
];

const GRANTS: Field['options'] = [
  { value: 'authorization_code', label: 'admin.field.grant_authorization_code' },
  { value: 'refresh_token', label: 'admin.field.grant_refresh_token' },
  { value: 'client_credentials', label: 'admin.field.grant_client_credentials', off: (f: Record<string, unknown>) => (f['confidential'] === false ? t('admin.field.confidential_only') : null) },
  { value: 'urn:ietf:params:oauth:grant-type:device_code', label: 'admin.field.grant_device' },
];

/** The server's sign-in setting in a client's answer (server_requirement). */
function server(v: Record<string, unknown>): ServerRequirement {
  return v['server_requirement'] as ServerRequirement;
}

const METHODS: Field['options'] = (['totp', 'passkey'] as const).map((m) => ({
  value: m,
  label: (m === 'totp' ? 'admin.field.totp' : 'admin.field.passkey') as Key,
  // Disabled only while off: a stored method the server no longer offers can still be switched off.
  off: (v: Record<string, unknown>) =>
    server(v)?.second_factor_methods.includes(m) === false && !((v['second_factor_methods'] as string[] | undefined) ?? []).includes(m)
      ? t('admin.field.not_offered')
      : null,
}));

/** The key of the client's "Use defaults" toggle: kept in the form only, never sent. */
const REQ_DEFAULTS = 'requirement_defaults';

/** A client's sign-in requirement: what it adds to the server's setting (sign-in-requirement Decision 4). */
const CLIENT_REQUIREMENT: readonly Field[] = [
  {
    // On while the client stores none of the five: they show the server's setting, faded.
    key: REQ_DEFAULTS, label: 'admin.field.defaults', type: 'toggle', toggleText: 'admin.field.use_server', toggleLabel: 'admin.field.use_server_label', beside: true,
    group: 'admin.field.signin_requirement',
    local: (v) =>
      !v['require_second_factor'] && !((v['second_factor_methods'] as string[] | undefined) ?? []).length &&
      !v['require_user_verification'] && !v['refuse_passkey_alone'] && !v['refuse_mail_fallback'],
  },
  {
    key: 'require_second_factor', label: 'admin.field.second_factor', type: 'toggle', toggleText: 'admin.field.require', toggleLabel: 'admin.field.require_second_factor', beside: true,
    follows: REQ_DEFAULTS, inherited: (v) => !!server(v)?.second_factor_required,
    forced: (v) => (server(v)?.second_factor_required ? { on: true, why: t('admin.field.required_by_server') } : null),
  },
  {
    key: 'second_factor_methods', label: 'admin.field.methods', type: 'multi', options: METHODS,
    follows: REQ_DEFAULTS, inherited: (v) => [...(server(v)?.second_factor_methods ?? [])],
    mark: (v) => {
      const srv = server(v);
      if (!srv) return null;
      const gone = ((v['second_factor_methods'] as string[] | undefined) ?? []).filter((m) => !srv.second_factor_methods.includes(m as never));
      return gone.length ? { text: t('admin.field.no_longer_counts'), tone: 'warn', why: t('admin.field.no_longer_offered', { methods: listOf(gone) }) } : null;
    },
  },
  {
    key: 'require_user_verification', label: 'admin.field.passkeys', type: 'toggle', toggleText: 'admin.field.uv_only', toggleLabel: 'admin.field.uv_label', beside: true,
    follows: REQ_DEFAULTS, inherited: (v) => !!server(v)?.second_factor_user_verification,
    forced: (v) => (server(v)?.second_factor_user_verification ? { on: true, why: t('admin.field.required_by_server') } : null),
  },
  {
    key: 'refuse_passkey_alone', label: 'admin.field.passkey_alone', type: 'toggle', toggleText: 'admin.field.refuse', toggleLabel: 'admin.field.refuse_passkey_alone', beside: true,
    follows: REQ_DEFAULTS, inherited: (v) => server(v)?.passkey_first_factor === false,
    forced: (v) => (server(v)?.passkey_first_factor === false ? { on: false, why: t('admin.field.passkey_not_alone') } : null),
  },
  {
    key: 'refuse_mail_fallback', label: 'admin.field.code_by_mail', type: 'toggle', toggleText: 'admin.field.refuse', toggleLabel: 'admin.field.refuse_mail', beside: true,
    follows: REQ_DEFAULTS, inherited: (v) => server(v)?.mail_fallback === false,
    forced: (v) => (server(v)?.mail_fallback === false ? { on: false, why: t('admin.field.not_offered') } : null),
  },
];

export const CLIENT_PROTOCOL: readonly Field[] = [
  { key: 'redirect_uris', label: 'admin.field.redirect_uris', type: 'lines' },
  { key: 'post_logout_redirect_uris', label: 'admin.field.post_logout_uris', type: 'lines' },
  { key: 'grant_types', label: 'admin.field.grant_types', type: 'multi', options: GRANTS, group: 'admin.field.protocol' },
  {
    key: 'send_groups',
    label: 'admin.field.groups_claim',
    type: 'toggle',
    toggleText: 'admin.field.send',
    toggleLabel: 'admin.field.send_groups',
    pair: 'groups_format',
  },
  {
    key: 'groups_format',
    label: 'admin.field.groups_format',
    type: 'select',
    paired: true,
    disabled: (form) => !form['send_groups'],
    options: [
      { value: 'name', label: 'admin.common.name' },
      { value: 'path', label: 'admin.field.path' },
    ],
  },
  { key: 'ask_every_time', label: 'admin.field.account_choice', type: 'toggle', toggleText: 'admin.field.ask_every_time', toggleLabel: 'admin.field.ask_every_time', beside: true },
  { key: 'implicit_consent', label: 'admin.field.consent', type: 'toggle', toggleText: 'admin.field.implicit_consent', toggleLabel: 'admin.field.implicit_consent', beside: true },
  {
    key: 'require_pkce', label: 'admin.field.pkce', type: 'toggle', toggleText: 'admin.field.require', toggleLabel: 'admin.field.require_pkce', hint: 'admin.field.pkce_hint', beside: true,
    // Only a confidential client may go without (oidc-conformance design.md Decision 1).
    forced: (v) => (v['confidential'] === false ? { on: true, why: t('admin.field.pkce_public') } : null),
  },
  ...CLIENT_REQUIREMENT,
];

/** A client's one attribute card (design Decision 14): identity and protocol together. */
export const CLIENT_FIELDS: readonly Field[] = [...CLIENT_IDENTITY, ...CLIENT_PROTOCOL];
