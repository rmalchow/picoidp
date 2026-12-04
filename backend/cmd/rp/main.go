// Command rp is the development relying party (development/dev rp): a tiny OIDC client that
// registers itself as a client (RP_CLIENT_ID, default dev-rp) and walks through sign-in, refresh, userinfo, revocation
// and RP-initiated logout, showing what it received. Not part of the release image.
//
// It verifies ID tokens with its own few lines, independent of internal/oidc, so a bug in one
// is caught by the other. Browser URLs use the issuer; server-to-server calls go to
// RP_BACKCHANNEL_URL, because inside a container the public host resolves to the container.
package main

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// clientID is the client the RP registers as and signs in with: dev-rp, or RP_CLIENT_ID (the dev
// stack runs a second instance as the seed's wiki, so its sign-up can be tried end to end).
var clientID = env("RP_CLIENT_ID", "dev-rp")

var b64 = base64.RawURLEncoding

type rp struct {
	issuer, self, back, secret string
	log                        *slog.Logger
	mu                         sync.Mutex
	sessions                   map[string]*signin
}

// signin is what the RP holds for one browser.
type signin struct {
	IDToken, AccessToken, RefreshToken string
	IDClaims, AccessClaims, UserInfo   string
	Error                              string
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(log); err != nil {
		log.Error("rp stopped", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	r := &rp{
		issuer: os.Getenv("RP_ISSUER"), self: os.Getenv("RP_URL"), back: env("RP_BACKCHANNEL_URL", os.Getenv("RP_ISSUER")),
		log: log, sessions: map[string]*signin{},
	}
	if r.issuer == "" || r.self == "" {
		return errors.New("RP_ISSUER and RP_URL are required")
	}
	target, err := db.Parse(os.Getenv("IDP_DATABASE_URL"))
	if err != nil {
		return err
	}
	gdb, err := db.Open(target, log)
	if err != nil {
		return err
	}
	if r.secret, err = register(context.Background(), directory.New(gdb, log), r.self); err != nil {
		return fmt.Errorf("registering %s: %w", clientID, err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", r.home)
	mux.HandleFunc("GET /login", r.login)
	mux.HandleFunc("GET /callback", r.callback)
	mux.HandleFunc("POST /refresh", r.refresh)
	mux.HandleFunc("POST /revoke", r.revoke)
	mux.HandleFunc("GET /logout", r.logout)
	addr := env("RP_LISTEN_ADDR", ":8080")
	log.Info("rp listening", "addr", addr, "url", r.self, "issuer", r.issuer)
	return http.ListenAndServe(addr, mux)
}

// register ensures the client clientID, points its URIs at self and rotates its secret, which stays in memory only.
func register(ctx context.Context, dir *directory.Service, self string) (string, error) {
	redirects, after := []string{self + "/callback"}, []string{self + "/"}
	gts := []string{"authorization_code", "refresh_token", "client_credentials"}
	launch := self + "/"
	c, err := dir.ClientBySlug(ctx, clientID)
	switch {
	case errors.Is(err, directory.ErrNotFound):
		c, _, err = dir.CreateClient(ctx, directory.System, directory.RootID, directory.ClientInput{
			Slug: clientID, Name: "Dev relying party", Confidential: true, RedirectURIs: redirects,
			PostLogoutURIs: after, GrantTypes: gts, LaunchURL: launch,
		})
		if err == nil {
			// A new client admits nobody; the RP's admits everyone under the root folder. An existing
			// one keeps its list (migration 00009 gave dev-rp the root folder; the seed's wiki keeps its own).
			err = dir.AddClientPrincipal(ctx, directory.System, c.ID, directory.RootID)
		}
	case err == nil:
		_, err = dir.UpdateClient(ctx, directory.System, c.ID, directory.ClientPatch{
			RedirectURIs: &redirects, PostLogoutURIs: &after, GrantTypes: &gts, LaunchURL: &launch,
		})
	}
	if err != nil {
		return "", err
	}
	return dir.RotateClientSecret(ctx, directory.System, c.ID)
}

func random() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return b64.EncodeToString(b)
}

func setCookie(w http.ResponseWriter, name, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: maxAge, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

func (r *rp) current(req *http.Request) (string, *signin) {
	c, err := req.Cookie("rp_session")
	if err != nil {
		return "", nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return c.Value, r.sessions[c.Value]
}

var page = template.Must(template.New("page").Funcs(template.FuncMap{"client": func() string { return clientID }}).Parse(`<!doctype html>
<html><head><meta charset="utf-8"><title>{{client}}</title>
<style>body{font:14px/1.4 sans-serif;max-width:60rem;margin:2rem auto}pre{background:#f4f4f4;padding:.5rem;overflow:auto;white-space:pre-wrap;word-break:break-all}form{display:inline}</style></head>
<body><h1>{{client}}</h1>
<p>
<a href="/login">Sign in</a> · <a href="/login?prompt=login">Sign in (prompt=login)</a> ·
<a href="/login?acr=mfa">Sign in (acr_values=mfa)</a> · <a href="/login?offline=1">Sign in (offline_access)</a>
</p>
{{with .}}
{{if .Error}}<p style="color:#b00"><strong>Error:</strong> {{.Error}}</p>{{end}}
<p><form method="post" action="/refresh"><button>Refresh</button></form>
<form method="post" action="/revoke"><button>Revoke</button></form>
<a href="/logout">Sign out (RP-initiated)</a></p>
<h2>ID token claims</h2><pre>{{.IDClaims}}</pre>
<h2>Access token claims</h2><pre>{{.AccessClaims}}</pre>
<h2>UserInfo</h2><pre>{{.UserInfo}}</pre>
<h2>Refresh token</h2><pre>{{if .RefreshToken}}present{{else}}none{{end}}</pre>
{{else}}<p>Not signed in.</p>{{end}}
</body></html>`))

func (r *rp) home(w http.ResponseWriter, req *http.Request) {
	_, s := r.current(req)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = page.Execute(w, s)
}

// login starts an authorization: PKCE verifier, state and nonce go into a cookie.
func (r *rp) login(w http.ResponseWriter, req *http.Request) {
	state, nonce, verifier := random(), random(), random()
	setCookie(w, "rp_auth", state+"."+nonce+"."+verifier, 600)
	sum := sha256.Sum256([]byte(verifier))
	scope := "openid profile email groups"
	q := url.Values{
		"client_id": {clientID}, "redirect_uri": {r.self + "/callback"}, "response_type": {"code"},
		"state": {state}, "nonce": {nonce}, "code_challenge": {b64.EncodeToString(sum[:])}, "code_challenge_method": {"S256"},
	}
	if req.URL.Query().Get("offline") != "" {
		scope += " offline_access"
	}
	if req.URL.Query().Get("prompt") == "login" {
		q.Set("prompt", "login")
	}
	if req.URL.Query().Get("acr") == "mfa" {
		q.Set("acr_values", "mfa")
	}
	q.Set("scope", scope)
	http.Redirect(w, req, r.issuer+"/oauth2/authorize?"+q.Encode(), http.StatusSeeOther)
}

func (r *rp) callback(w http.ResponseWriter, req *http.Request) {
	s := &signin{}
	defer func() {
		id := random()
		r.mu.Lock()
		r.sessions[id] = s
		r.mu.Unlock()
		setCookie(w, "rp_session", id, 0)
		setCookie(w, "rp_auth", "", -1)
		http.Redirect(w, req, "/", http.StatusSeeOther)
	}()
	c, err := req.Cookie("rp_auth")
	parts := strings.Split(func() string {
		if err != nil {
			return ""
		}
		return c.Value
	}(), ".")
	q := req.URL.Query()
	switch {
	case len(parts) != 3 || q.Get("state") != parts[0]:
		s.Error = "state mismatch"
		return
	case q.Get("error") != "":
		s.Error = q.Get("error") + ": " + q.Get("error_description")
		return
	case q.Get("iss") != r.issuer:
		s.Error = "iss mismatch: " + q.Get("iss")
		return
	}
	tr, err := r.post("/oauth2/token", url.Values{"grant_type": {"authorization_code"}, "code": {q.Get("code")},
		"redirect_uri": {r.self + "/callback"}, "code_verifier": {parts[2]}})
	if err != nil {
		s.Error = err.Error()
		return
	}
	r.take(s, tr, parts[1])
}

// take records a token response, verifying the ID token (nonce: the expected one, "" to skip).
func (r *rp) take(s *signin, tr map[string]any, nonce string) {
	s.Error = ""
	s.IDToken, _ = tr["id_token"].(string)
	s.AccessToken, _ = tr["access_token"].(string)
	if rt, _ := tr["refresh_token"].(string); rt != "" {
		s.RefreshToken = rt
	}
	claims, err := r.verifyIDToken(s.IDToken, nonce)
	if err != nil {
		s.Error = "ID token: " + err.Error()
		return
	}
	s.IDClaims = pretty(claims)
	if parts := strings.Split(s.AccessToken, "."); len(parts) == 3 {
		b, _ := b64.DecodeString(parts[1])
		s.AccessClaims = prettyRaw(b)
	}
	req, _ := http.NewRequest("GET", r.back+"/oauth2/userinfo", nil)
	req.Header.Set("Authorization", "Bearer "+s.AccessToken)
	if resp, err := http.DefaultClient.Do(req); err != nil {
		s.UserInfo = err.Error()
	} else {
		var b json.RawMessage
		_ = json.NewDecoder(resp.Body).Decode(&b)
		resp.Body.Close()
		s.UserInfo = resp.Status + "\n" + prettyRaw(b)
	}
}

func (r *rp) refresh(w http.ResponseWriter, req *http.Request) {
	if _, s := r.current(req); s != nil {
		tr, err := r.post("/oauth2/token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {s.RefreshToken}})
		if err != nil {
			s.Error = err.Error()
		} else {
			r.take(s, tr, "")
		}
	}
	http.Redirect(w, req, "/", http.StatusSeeOther)
}

func (r *rp) revoke(w http.ResponseWriter, req *http.Request) {
	if _, s := r.current(req); s != nil {
		if _, err := r.post("/oauth2/revoke", url.Values{"token": {s.RefreshToken}}); err != nil {
			s.Error = err.Error()
		} else {
			s.Error = "refresh token revoked; Refresh should now fail"
		}
	}
	http.Redirect(w, req, "/", http.StatusSeeOther)
}

func (r *rp) logout(w http.ResponseWriter, req *http.Request) {
	id, s := r.current(req)
	q := url.Values{"client_id": {clientID}, "post_logout_redirect_uri": {r.self + "/"}, "state": {random()}}
	if s != nil && s.IDToken != "" {
		q.Set("id_token_hint", s.IDToken)
	}
	r.mu.Lock()
	delete(r.sessions, id)
	r.mu.Unlock()
	setCookie(w, "rp_session", "", -1)
	http.Redirect(w, req, r.issuer+"/oauth2/logout?"+q.Encode(), http.StatusSeeOther)
}

// post calls a back-channel endpoint with the client's Basic credentials.
func (r *rp) post(path string, form url.Values) (map[string]any, error) {
	req, _ := http.NewRequest("POST", r.back+path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(url.QueryEscape(clientID), url.QueryEscape(r.secret))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	m := map[string]any{}
	_ = json.NewDecoder(resp.Body).Decode(&m)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s %v %v", path, resp.Status, m["error"], m["error_description"])
	}
	return m, nil
}

// verifyIDToken checks an ID token against the JWKS: RS256, signature, iss, aud, exp, nonce.
func (r *rp) verifyIDToken(t, nonce string) (map[string]any, error) {
	parts := strings.Split(t, ".")
	if len(parts) != 3 {
		return nil, errors.New("not a JWT")
	}
	var h struct{ Alg, Kid, Typ string }
	hb, _ := b64.DecodeString(parts[0])
	if json.Unmarshal(hb, &h) != nil || h.Alg != "RS256" {
		return nil, errors.New("bad header")
	}
	key, err := r.key(h.Kid)
	if err != nil {
		return nil, err
	}
	sig, _ := b64.DecodeString(parts[2])
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], sig); err != nil {
		return nil, errors.New("bad signature")
	}
	body, _ := b64.DecodeString(parts[1])
	c := map[string]any{}
	if err := json.Unmarshal(body, &c); err != nil {
		return nil, err
	}
	exp, _ := c["exp"].(float64)
	switch {
	case c["iss"] != r.issuer:
		return nil, errors.New("wrong iss")
	case c["aud"] != clientID:
		return nil, errors.New("wrong aud")
	case time.Now().Unix() >= int64(exp):
		return nil, errors.New("expired")
	case nonce != "" && c["nonce"] != nonce:
		return nil, errors.New("wrong nonce")
	}
	return c, nil
}

func (r *rp) key(kid string) (*rsa.PublicKey, error) {
	resp, err := http.Get(r.back + "/oauth2/jwks")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var set struct {
		Keys []struct{ Kid, N, E string }
	}
	if err := json.NewDecoder(resp.Body).Decode(&set); err != nil {
		return nil, err
	}
	for _, k := range set.Keys {
		if k.Kid == kid {
			n, _ := b64.DecodeString(k.N)
			e, _ := b64.DecodeString(k.E)
			return &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}, nil
		}
	}
	return nil, errors.New("unknown kid " + kid)
}

func pretty(v any) string {
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b)
}

func prettyRaw(b []byte) string {
	var v any
	if json.Unmarshal(b, &v) != nil {
		return string(b)
	}
	return pretty(v)
}
