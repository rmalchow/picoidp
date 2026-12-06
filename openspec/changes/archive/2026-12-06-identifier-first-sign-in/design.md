## Context

Carries §2 pages 1–2 and requirements 1–3 of the sign-in rework proposal. The exception of
requirement 2, "Check your email" for an account without a first factor, comes with sign-in-by-code;
until then page 2 is always the password page.

## Decisions

### 1. Page 1 looks nothing up

The proposal's page 1 does "one query: user, has password, has passkey, code window", the same for
every name, because sign-in-by-code needs those answers to choose between the password page and "Check
your email". This change needs none of them, so it does no query at all: the same work for every name
trivially. sign-in-by-code adds the one query when it adds the choice.

### 2. The name travels in a sealed cookie, padded

The name must reach page 2 (to show it and to check the password against it). Rejected:

- **In the URL** (`/login/password?login=alice`): lands in the browser history, the access log and any
  `Referer`; the idp keeps names out of logs.
- **In a hidden field only**: page 2 is a `GET` after a redirect; the name would have to be in the URL.
- **Rendering page 2 directly as the answer to `POST /login`**: a reload re-posts the form, and the
  back button shows "Confirm form resubmission".

So `POST /login` seals `{n: <1018 bytes>}` with the key-encryption key (purpose `signin-name`, the same
`kek.Seal` the pending second factor uses) into `__Host-idp_signin`, 15 minutes, `SameSite=Lax`. A name
over 254 characters is sealed as the empty name: page 2 then shows no name and every password fails,
as a name over its maximum already does on `/login`. 15 minutes is the pending flow's lifetime in the
proposal (§2), which this cookie becomes in sign-in-by-code.

### 3. A fixed window, not the back-off counter

The throttle's counters are back-off counters: five free failures, then a doubling delay, and a success
takes the attempt back. Page 1 has no failure and no success, and the proposal asks for a rate ("30 a
minute"). A small fixed-window counter (`Throttle.Rate`) beside the others does exactly that and never
touches the password keys, so a visitor typing names cannot delay anyone's password check. A refusal is
counted as `password`/`throttled` in the statistics and recorded once per window as
`signin.throttled` with step `password`, by `address`, without target: there is no new statistics
metric for a page that only prepares the password step.

### 4. The one-step post stays

`POST /login` with a `password` field checks it at once, as before. It keeps password managers that
submit one form working, keeps the API of `/login` for anything scripted against it, and is the place
where requirement 3 is decided ("a name posted together with a password to an account without a
password answers as a wrong password and sends nothing"). Whether the post is the one-step kind is
decided by the presence of the field, not its value: an empty password is still a wrong password.

A post without a readable form (over the 64 KiB cap, multipart) has no `password` field and gets page
1's answer, a redirect to page 2 with the empty name. The form-limit tests were changed accordingly:
the "same answer as an unknown name" now means page 1's answer.

### 5. "Forgot your password?" moves to page 2

The sketch puts it on page 2; page 1 has "Create one" when sign-up is open. Someone who forgot the
password types the name first, as everyone does.

### 6. One passkey form for both pages

The passkey form moved from `login.html` into `passkey-signin.html` (`{{define "passkey"}}`), parsed
with both sign-in pages. The second-factor page keeps its own.
