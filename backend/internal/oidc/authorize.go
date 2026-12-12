package oidc

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
)

// maxCanonical bounds the request carried through /login, which accepts return targets of at
// most 2048 bytes.
const maxCanonical = 2048

// MaxState bounds the state of an authorization request, and of RP-initiated logout, in bytes.
const MaxState = 512

// Outcome is what the browser endpoint does with an authorization request.
type Outcome int

const (
	// Invalid: an unknown client or redirect URI; show an error page, never redirect.
	Invalid Outcome = iota
	// SignIn: send the browser to /login with Result.URL (the canonical request) as return target.
	SignIn
	// StepUp: send the browser to the step-up, /login/mfa, with Result.URL (the canonical request
	// and its max_age) as return target: the session falls short and the user has a factor that
	// would raise it (passkey-matrix design.md Decision 8).
	StepUp
	// SecondFactorNeeded: the request demands a second factor (a passkey, when Result.Passkey)
	// the user does not have; the way on is an enrolment link back to Result.URL, the canonical
	// request (enrolment-in-sign-in design.md).
	SecondFactorNeeded
	// Denied: the gate refuses the user; a 403 page offering to sign out of the client, with
	// Result.URL (the canonical request) as the sign-out's return target.
	Denied
	// Proof: the built-in admin client's request from a session without a held-factor proof
	// within auth.ProofWindow; the way on is the "Confirm it's you" link back to Result.URL
	// (admin-session design.md Decision 2).
	Proof
	// Redirect: to Result.URL, the client's redirect URI with a code or an error.
	Redirect
	// Consent: the consent page for the client and the session's user, showing Result.Scopes, its
	// form carrying Result.Form, the request sealed (client-consent design.md Decisions 7, 8).
	Consent
	// Retry: a stale consent form whose seal still authenticates; 303 to Result.URL, the sealed
	// request without its choice mark, which asks again (client-consent design.md Decision 8).
	Retry
)

// Result is the decision about an authorization request.
type Result struct {
	Outcome    Outcome
	URL        string
	ClientName string
	Passkey    bool // SecondFactorNeeded: the factor missing is a passkey
	// Forced, for SignIn: the sign-in is forced (prompt=login, max_age exceeded, a passkey alone
	// the requirement refuses), so the sign-in page neither offers nor resumes the remembered
	// sign-in (remember-me design.md Decision 12); URL then carries neither prompt=login nor max_age.
	Forced bool
	// Scopes and Form, for Consent: the effective scopes the page shows and its sealed form value.
	Scopes []string
	Form   string
	// Request, for an answer to the consent form: the request it carries, with its choice mark,
	// whose client the page answering it belongs to; "" when the seal did not authenticate.
	Request string
}

// authRequest is a validated authorization request.
type authRequest struct {
	client        directory.Client
	redirectURI   string
	state         string
	nonce         string
	scope         string
	challenge     string
	promptNone    bool
	promptLogin   bool
	promptConsent bool
	maxAge        int // -1: none
	mfa           bool
	asks          bool // asks for the account (account-choice design.md Decision 1)
	canonical     string
}

// withParams appends the query parameters kv (pairs) to u, which may already have a query.
func withParams(u string, kv ...string) string {
	v := url.Values{}
	for i := 0; i+1 < len(kv); i += 2 {
		v.Set(kv[i], kv[i+1])
	}
	sep := "?"
	if strings.Contains(u, "?") {
		sep = "&"
	}
	return u + sep + v.Encode()
}

func (r *authRequest) fail(issuer, code, desc string) Result {
	kv := []string{"error", code, "iss", issuer}
	if desc != "" {
		kv = append(kv, "error_description", desc)
	}
	if r.state != "" {
		kv = append(kv, "state", r.state)
	}
	return Result{Outcome: Redirect, URL: withParams(r.redirectURI, kv...), ClientName: r.client.Name}
}

func validChallenge(v string) bool {
	if len(v) != 43 {
		return false
	}
	_, err := b64.DecodeString(v)
	return err == nil
}

// pkceOK reports whether the request's PKCE parameters are acceptable for client c: a valid S256
// challenge, or none at all from a client that does not require PKCE (oidc-conformance design.md
// Decision 1). A challenge or a method given is always held to S256, so switching PKCE off never
// lets a client weaken the PKCE it does send.
func pkceOK(c directory.Client, q url.Values) bool {
	if !q.Has("code_challenge") && !q.Has("code_challenge_method") {
		return !c.RequirePKCE
	}
	return validChallenge(q.Get("code_challenge")) && q.Get("code_challenge_method") == "S256"
}

// repeated reports a parameter given more than once (RFC 6749 section 3.1).
func repeated(q url.Values) bool {
	for _, v := range q {
		if len(v) > 1 {
			return true
		}
	}
	return false
}

// Identify finds the client and redirect URI of an authorization request: ok when client_id names a
// client (the built-in admin client included) and redirect_uri is one of its registered redirect URIs,
// compared exactly, neither given twice. Nothing else of the request is checked. It is step 1 of Authorize, and what the
// sign-in pages' client band shows (signin-client-chip design.md Decision 2).
func (s *Service) Identify(ctx context.Context, q url.Values) (directory.Client, bool, error) {
	if len(q["client_id"]) > 1 || len(q["redirect_uri"]) > 1 {
		return directory.Client{}, false, nil
	}
	c, err := s.Client(ctx, q.Get("client_id"))
	if errors.Is(err, directory.ErrNotFound) {
		return directory.Client{}, false, nil
	} else if err != nil {
		return directory.Client{}, false, err
	}
	if ru := q.Get("redirect_uri"); ru == "" || !slices.Contains(c.RedirectURIs, ru) {
		return directory.Client{}, false, nil
	}
	return c, true, nil
}

// Authorize decides an authorization request (design.md Decision 6), issuing a code when
// everything holds. sessionFor returns the browser's valid session for an application (nil for
// none); the request judges only the one for its client, asked once the client is known
// (per-app-sign-ins design.md Decision 5).
func (s *Service) Authorize(ctx context.Context, q url.Values, sessionFor func(app string) (*auth.Session, error)) (Result, error) {
	return s.authorize(ctx, q, sessionFor, nil)
}

// authorize is Authorize, with the consent question taken as answered with Allow when ans is not
// nil: the consent form's post judges the sealed request through it, every check run again
// (client-consent design.md Decision 8).
func (s *Service) authorize(ctx context.Context, q url.Values, sessionFor func(app string) (*auth.Session, error), ans *answered) (Result, error) {
	// 1. Client and redirect URI: until both are known good, never redirect.
	c, known, err := s.Identify(ctx, q)
	if err != nil {
		return Result{}, err
	} else if !known {
		return Result{Outcome: Invalid}, nil
	}
	sess, err := sessionFor(c.ID.String())
	if err != nil {
		return Result{}, err
	}
	// An answer counts only for the session and user its page was sealed for; without a session the
	// request goes on to the sign-in as any other.
	if ans != nil && sess != nil && (sess.ID != ans.session || sess.UserID != ans.user) {
		return Result{}, ErrConsentForm
	}
	r := &authRequest{client: c, redirectURI: q.Get("redirect_uri"), state: q.Get("state"), nonce: q.Get("nonce"), maxAge: -1}

	// 2. Everything else, answered on the redirect URI.
	scopes := filterScopes(c, q.Get("scope"))
	r.scope = strings.Join(scopes, " ")
	prompts := strings.Fields(q.Get("prompt"))
	r.promptNone, r.promptLogin = slices.Contains(prompts, "none"), slices.Contains(prompts, "login")
	r.promptConsent = slices.Contains(prompts, "consent")
	r.mfa = slices.Contains(strings.Fields(q.Get("acr_values")), "mfa")
	switch {
	case repeated(q):
		return r.fail(s.issuer, "invalid_request", "parameters must not repeat"), nil
	case q.Has("response_mode") && q.Get("response_mode") != "query":
		return r.fail(s.issuer, "invalid_request", "response_mode must be query"), nil
	case q.Get("response_type") != "code":
		return r.fail(s.issuer, "unsupported_response_type", ""), nil
	case !c.Allows(directory.GrantAuthorizationCode):
		return r.fail(s.issuer, "unauthorized_client", ""), nil
	case !slices.Contains(scopes, "openid"):
		return r.fail(s.issuer, "invalid_scope", "scope must include openid"), nil
	case !pkceOK(c, q):
		return r.fail(s.issuer, "invalid_request", "code_challenge required (PKCE, S256)"), nil
	case q.Has("request"):
		return r.fail(s.issuer, "request_not_supported", ""), nil
	case q.Has("request_uri"):
		return r.fail(s.issuer, "request_uri_not_supported", ""), nil
	case r.promptNone && len(prompts) > 1:
		return r.fail(s.issuer, "invalid_request", "prompt=none cannot be combined"), nil
	case len(r.state) > MaxState || len(r.nonce) > 255:
		return r.fail(s.issuer, "invalid_request", "state or nonce too long"), nil
	}
	if q.Has("max_age") {
		n, err := strconv.Atoi(q.Get("max_age"))
		if err != nil || n < 0 {
			return r.fail(s.issuer, "invalid_request", "max_age must be a non-negative integer"), nil
		}
		r.maxAge = n
	}
	// The client's effective requirement, with the second factor mfa in acr_values prefers
	// (oidc-conformance design.md Decision 4); one that nothing could meet is refused without asking
	// the user (sign-in-requirement design.md Decision 4), before any other check, the lengths below
	// included.
	pol, err := s.dir.Policy(ctx)
	if err != nil {
		return Result{}, err
	}
	req := requirementFor(pol, c)
	if r.mfa {
		req = req.PreferMFA()
	}
	if req.Unmeetable() {
		return r.fail(s.issuer, "access_denied", "no second factor is enabled for this application"), nil
	}

	r.challenge = q.Get("code_challenge")
	r.asks = asks(c, prompts)
	var canon url.Values
	r.canonical, canon = canonicalOf(q)
	if len(r.canonical) > maxCanonical {
		return r.fail(s.issuer, "invalid_request", "request too long"), nil
	}
	// The step-up keeps the session's authentication time, so its target keeps max_age, which
	// Authorize checks again after it (passkey-matrix design.md Decision 8).
	stepUpURL := r.canonical
	if r.maxAge >= 0 {
		canon.Set("max_age", strconv.Itoa(r.maxAge))
		stepUpURL = "/oauth2/authorize?" + canon.Encode()
	}
	// A request that asks comes back with a mark: its longest return target, with max_age and
	// the mark, must fit the return target's bound, or the request would be lost after the
	// answer (account-choice design.md, Risks).
	if r.asks && (len(stepUpURL)+markRoom > maxCanonical || !fitsFlow(stepUpURL)) {
		return r.fail(s.issuer, "invalid_request", "request too long"), nil
	}

	// 3. Sign-in needed? Forced, the sign-in page shows no remembered account; without a session,
	// it decides whether the browser's remembered sign-in is resumed (remember-me design.md
	// Decision 12), judging it against the request's max_age, which its return target keeps.
	now := s.now()
	forced := r.promptLogin || r.maxAge == 0 // max_age=0 always forces, with or without a session
	if sess != nil && r.maxAge > 0 {
		forced = forced || int64(now.Sub(sess.AuthTime)/time.Second) > int64(r.maxAge)
	}
	// A session made with a passkey alone that the requirement does not accept signs in again,
	// with the password (sign-in-requirement design.md Decision 11).
	if sess != nil && sess.Factors.Has(directory.FactorPasskeyAlone) && !req.PasskeyAlone {
		forced = true
	}
	// The account choice comes before the session is used (account-choice design.md Decision 2):
	// a request that asks is answered from the session only with a mark made for its user.
	mark := ""
	if r.asks {
		if v := q.Get(ChoiceParam); sess != nil && v != "" && s.validMark(v, sess.UserID, r.canonical) {
			mark = v
		} else {
			switch {
			case r.promptNone && (sess == nil || forced):
				return r.fail(s.issuer, "login_required", ""), nil
			case r.promptNone:
				return r.fail(s.issuer, "account_selection_required", ""), nil
			case forced:
				return Result{Outcome: SignIn, URL: r.canonical, ClientName: c.Name, Forced: true}, nil
			}
			return Result{Outcome: SignIn, URL: stepUpURL, ClientName: c.Name}, nil
		}
	}
	// A request answered on a mark keeps it in every return target it leads to, never in the
	// client's redirect.
	keep := func(u string) string {
		if mark == "" {
			return u
		}
		return withParams(u, ChoiceParam, mark)
	}
	// 3 and 4: sign-in, step-up, enrolment and the gate, judged as for a device (signInStep).
	stop, u, err := s.signInStep(ctx, c, sess, req, forced, keep(r.canonical), keep(stepUpURL), now)
	if err != nil {
		return Result{}, err
	}
	if stop != nil {
		switch {
		case r.promptNone && stop.Outcome == Denied:
			return r.fail(s.issuer, "access_denied", ""), nil
		case r.promptNone:
			return r.fail(s.issuer, "login_required", ""), nil
		}
		return *stop, nil
	}

	// 5. The admin session needs a fresh proof, whatever the request says.
	if c.ID == directory.AdminClientID {
		proved, err := s.auth.SessionProved(ctx, sess.ID)
		if err != nil {
			return Result{}, err
		}
		if !proved {
			if r.promptNone {
				return r.fail(s.issuer, "login_required", ""), nil
			}
			return Result{Outcome: Proof, URL: keep(r.canonical), ClientName: c.Name}, nil
		}
	}

	// 6. Consent, for a client that asks (client-consent design.md Decisions 3, 6): the page unless
	// the stored consent covers the effective scopes and prompt has no consent; answered with Allow,
	// the union of stored and shown is stored with the code when it covers them, else the page again.
	var store, eff []string
	if asksConsent(c) {
		eff = EffectiveScopes(c, r.scope)
		stored, err := directory.ConsentOf(s.db.WithContext(ctx), sess.UserID, c.ID)
		if err != nil {
			return Result{}, err
		}
		var have []string
		if stored != nil {
			have = stored.Scope
		}
		switch {
		case ans != nil && covers(append(slices.Clone(have), ans.shown...), eff):
			store = ans.shown
		case ans == nil && covers(have, eff) && !r.promptConsent:
		case r.promptNone:
			return r.fail(s.issuer, "consent_required", ""), nil
		default:
			form, err := s.sealConsent(keep(stepUpURL), sess, eff)
			if err != nil {
				return Result{}, err
			}
			return Result{Outcome: Consent, ClientName: c.Name, Scopes: eff, Form: form}, nil
		}
	}

	// 7. The code, with the consent it was allowed under in the same transaction. A consent revoked
	// between the read above and the store leaves a union that may no longer cover: then nothing is
	// kept and the page asks again.
	code, covered, err := s.codeWithConsent(ctx, r, sess, directory.Actor{ID: u.ID, Name: u.Username}, store, eff)
	if err != nil {
		return Result{}, err
	}
	if !covered {
		form, err := s.sealConsent(keep(stepUpURL), sess, eff)
		if err != nil {
			return Result{}, err
		}
		return Result{Outcome: Consent, ClientName: c.Name, Scopes: eff, Form: form}, nil
	}
	kv := []string{"code", code, "iss", s.issuer}
	if r.state != "" {
		kv = append(kv, "state", r.state)
	}
	return Result{Outcome: Redirect, URL: withParams(r.redirectURI, kv...), ClientName: c.Name}, nil
}

// signInStep judges the session sess (nil: none) for client c under its effective requirement req
// (device-code design.md Decision 6, shared by the authorization endpoint and the device
// confirmation): a sign-in when there is no session or forced is set (Forced, to target); a session
// that falls short of req steps up when its user holds a factor of req's methods (StepUp, to
// stepUpTarget), else needs one (SecondFactorNeeded, to target); a user the client's gate refuses is
// Denied (to target). A sign-in without a forced one goes to stepUpTarget. stop is nil when the
// session goes on, with its user as admitted.
func (s *Service) signInStep(ctx context.Context, c directory.Client, sess *auth.Session, req directory.Requirement,
	forced bool, target, stepUpTarget string, now time.Time) (stop *Result, u directory.User, err error) {
	signIn := sess == nil || forced
	// The session's stored factor kinds are judged against the requirement (sign-in-methods
	// design.md Decision 3). A session that falls short steps up when its user holds a factor of
	// the requirement's methods.
	stepUp, needFactor := false, false
	wantPasskey := slices.Equal(req.Methods, []string{directory.MethodPasskey})
	if !signIn && !req.Meets(sess.Factors) {
		ok, err := s.auth.HasFactor(ctx, sess.UserID, req)
		if err != nil {
			return nil, u, err
		}
		// A second factor only preferred (acr_values=mfa) is not asked of a user who holds none:
		// the session goes on as it is (oidc-conformance design.md Decision 4).
		stepUp, needFactor = ok, !ok && !(req.Preferred && req.WithoutPreference().Meets(sess.Factors))
	}
	switch {
	case forced:
		return &Result{Outcome: SignIn, URL: target, ClientName: c.Name, Forced: true}, u, nil
	case signIn:
		return &Result{Outcome: SignIn, URL: stepUpTarget, ClientName: c.Name}, u, nil
	case stepUp:
		return &Result{Outcome: StepUp, URL: stepUpTarget, ClientName: c.Name}, u, nil
	case needFactor:
		return &Result{Outcome: SecondFactorNeeded, URL: target, ClientName: c.Name, Passkey: wantPasskey}, u, nil
	}
	ok, u, _, err := Admitted(s.db.WithContext(ctx), c, sess.UserID, now)
	if err != nil {
		return nil, u, err
	}
	if !ok {
		return &Result{Outcome: Denied, URL: target, ClientName: c.Name}, u, nil
	}
	return nil, u, nil
}

// filterScopes is the scope of a request as granted to client c: the known scopes asked for, each
// once, in the order asked, offline_access only for a client allowed refresh_token.
func filterScopes(c directory.Client, scope string) []string {
	var scopes []string
	for sc := range strings.FieldsSeq(scope) {
		if slices.Contains(knownScopes, sc) && !slices.Contains(scopes, sc) &&
			(sc != "offline_access" || c.Allows(directory.GrantRefreshToken)) {
			scopes = append(scopes, sc)
		}
	}
	return scopes
}

// errNotCovered rolls back a code whose stored consent no longer covers its effective scopes.
var errNotCovered = errors.New("oidc: consent does not cover the request")

// codeWithConsent issues the code in one transaction with storing the scopes store (none: nothing
// stored) for the session's user and the request's client. The union stored is judged against eff
// inside the transaction, under the user's row lock: when it does not cover it, the transaction rolls
// back and covered is false.
func (s *Service) codeWithConsent(ctx context.Context, r *authRequest, sess *auth.Session, actor directory.Actor, store, eff []string) (code string, covered bool, err error) {
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if store != nil {
			union, _, err := s.dir.StoreConsent(tx, actor, sess.UserID, r.client.ID, store)
			if err != nil {
				return err
			}
			if !covers(union, eff) {
				return errNotCovered
			}
		}
		var err error
		code, err = s.issueCode(tx, r, sess)
		return err
	})
	if errors.Is(err, errNotCovered) {
		return "", false, nil
	}
	return code, err == nil, err
}

// issueCode stores a new grant holding the code, valid for 60 seconds.
func (s *Service) issueCode(tx *gorm.DB, r *authRequest, sess *auth.Session) (string, error) {
	code := kek.Token()
	now := s.ts()
	g := grant{
		ID: uuid.Must(uuid.NewV7()), ClientID: r.client.ID, UserID: sess.UserID, SessionID: sess.ID,
		Scope: r.scope, Nonce: r.nonce, RedirectURI: r.redirectURI, CodeChallenge: r.challenge,
		CodeHash: kek.Hash(code), AuthTime: db.UTC(sess.AuthTime), AMR: sess.AMR, Factors: sess.Factors,
		ExpiresAt: now.Add(codeTTL), MaxExpiresAt: now.Add(codeTTL), CreatedAt: now, UpdatedAt: now,
	}
	return code, tx.Create(&g).Error
}

// fitsFlow reports whether the return target ret, with a mark added, fits a sign-in flow's bound
// on its return target as the flow's JSON holds it (auth.MaxFlowReturn): the sign-in after the
// account choice ("Another account") carries the marked target in its flow.
func fitsFlow(ret string) bool {
	param := "&" + ChoiceParam + "="
	j, err := json.Marshal(ret + param + strings.Repeat("0", markRoom-len(param)))
	return err == nil && len(j) <= auth.MaxFlowReturn
}
