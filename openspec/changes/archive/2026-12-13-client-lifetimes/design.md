## Decision 1: fixed lifetimes, the former defaults

The provider's constants were the defaults applied where a client's column was NULL. They become the only
values, as `time.Duration` constants in `backend/internal/oidc/oidc.go`:

| Constant | Value | Was the default of |
|---|---|---|
| `accessTTL` | 5 min | `access_token_ttl` (bounds 60–3600 s) |
| `onlineTTL` | 8 h | `online_ttl` (300–86400 s) |
| `offlineIdleTTL` | 30 days | `offline_idle_ttl` (3600–7776000 s) |
| `offlineMaxTTL` | 90 days | `offline_max_ttl` (offline idle – 31536000 s) |

Because no deployed client set a value, dropping the columns changes no token anyone holds. A client that
had one would silently get the default; that is why the owner checked the deployed databases first.

Rejected: **keep the one lifetime someone might want** (a longer access token for a client that never
refreshes) — "might be useful" is not a reason here; it comes back as its own change when a client
needs it.

`directory.Change[T]` stays: the user and policy patches still use it.
