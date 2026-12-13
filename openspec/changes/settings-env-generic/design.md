## Decision 1: a variable's value is a YAML value, read by the file's code

Before, `readVars` re-implemented each kind of field for the environment: a boolean compared to the
strings `true` / `false`, a methods list split on commas with `none` for empty, the overridable list
split on commas refusing an empty item. The file's walk (`scope`) did the same work on YAML nodes, with
different messages. Now both go through one function, `value(field, node, prefix, path)`, split out of
`scope`. For a variable the node comes from `yaml.Unmarshal` of the variable's value:

| Variable | YAML node | Result |
|---|---|---|
| `IDP_SETTING_SECOND_FACTOR_REQUIRED=true` | bool scalar `true` | on |
| `IDP_SETTING_SECOND_FACTOR_METHODS=[totp, passkey]` | sequence | `totp,passkey` |
| `IDP_SETTING_SECOND_FACTOR_METHODS=[]` | empty sequence | no method |
| `IDP_SETTING_SECOND_FACTOR_METHODS=totp,passkey` | string scalar | refused: `must be a list of methods, like [totp, passkey]; [] for none` |
| `IDP_SETTING_ACCENT=#0b5cad` | nothing (a comment) | refused: `no value; quote a value starting with "#", like '"#0b5cad"'` |
| `IDP_SETTING_ACCENT='"#0b5cad"'` (shell) | string `#0b5cad` | the accent |
| `IDP_SETTING_WORDMARK=[ACME` | parse error | refused: `not valid YAML` (the parser's text is not quoted, it may echo the value) |

The messages carry the variable's name as their prefix and no line number. The name is matched by
lower-casing the suffix, so `IDP_SETTING_Wordmark` works too; the exact-case rule went with the rest of the
variables' own syntax.

Rejected: **accepting a bare scalar as a one-element list** (`IDP_SETTING_SECOND_FACTOR_METHODS=passkey`).
It would keep the most common old spelling working, but it is a rule the file does not have, the
very kind of special case this change removes.

Rejected: **dropping the variables** (the file as the only channel). The variables are the lock-out
recipe in `deployment/README.md` and the compliance stack's way to switch the second factor off; mounting
a file for one switch is worse for both.

## Decision 2: the admin app shows one lock text

The admin API keeps returning each configured field's source (`IDP_SETTINGS_FILE` or the variable's
name); the start's "unmeetable" message keeps naming them too, because an operator fixing a lock-out
needs to know which one to change. The admin app's reader, an administrator, does not: the field is
fixed by the deployment and that is all the app can say. So `settings.by_file` ("Set by the settings
file") and `settings.by_config` ("Set by configuration ({src})") become one text, `settings.configured`,
"Set by configuration".
