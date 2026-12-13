## Decision 1: the same bound as the sign-in flow

The sign-in flow already bounds its return target at `auth.MaxFlowReturn` (1024 bytes of JSON, where `<`
`>` `&` cost 6 bytes each) for the same 4 KB reason. Using that constant gives one rule for both flows;
a return longer than any deep link the admin app makes falls back to `/admin/` rather than failing, as
a foreign return target already does.

## Decision 2: keep the newest earlier flow, ordered by a timestamp inside the seal

At each start the handler opens the request's `__Host-idp_admin_flow_*` cookies and expires all but the
one made last. "Made last" needs an order the browser cannot be trusted to give (cookie order in the
header is not reliable), so the sealed flow gains `m`, its start time in nanoseconds. A cookie that does
not open (another key, garbage, expired) is expired too.

Worked example, one browser:

| Start | Cookies sent | Response sets | Browser holds afterwards |
|---|---|---|---|
| 1 | none | A | A |
| 2 (second tab) | A | B | A, B: both tabs can finish |
| 3 | A, B | C, expires A | B, C |
| 100 (a flooding page) | X, Y | Z, expires X | Y, Z |

So two tabs entering at once both finish, as the "Two tabs" scenario requires; a third tab started
before the first finished would make the first restart once (the callback's existing restart path),
which is acceptable.

## Rejected

- **One flow cookie for all flows (a list inside one cookie).** Bounded by construction, but every start
  rewrites the cookie, so two tabs started at the same moment race and one loses its flow.
- **Keeping two earlier flows (three cookies).** The report's sketch; with 1024-byte returns three
  cookies still fit under 8 KB, but leave little room for the session and Remember me cookies behind a
  strict proxy. Two tabs is what the spec promises.
- **Rate-limiting `/admin/login`.** Adds state and a knob; the cookie bound alone removes the harm.
