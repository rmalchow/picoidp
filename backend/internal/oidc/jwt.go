package oidc

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// errToken is every token that does not verify; the reason is never told to the caller.
var errToken = errors.New("invalid token")

const (
	typID     = "JWT"
	typAccess = "at+jwt"
)

type jwtHeader struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
	Typ string `json:"typ"`
}

// claims are the registered and protocol claims the idp puts into its tokens and reads back.
// Scope claims (profile, email, groups) are added to ID tokens as extra.
type claims struct {
	Iss      string   `json:"iss"`
	Sub      string   `json:"sub"`
	Aud      string   `json:"aud"`
	Iat      int64    `json:"iat"`
	Exp      int64    `json:"exp"`
	AuthTime int64    `json:"auth_time,omitempty"`
	AMR      []string `json:"amr,omitempty"`
	ACR      string   `json:"acr,omitempty"`
	SID      string   `json:"sid,omitempty"`
	Nonce    string   `json:"nonce,omitempty"`
	ClientID string   `json:"client_id,omitempty"`
	Scope    *string  `json:"scope,omitempty"`
	JTI      string   `json:"jti,omitempty"`
	GrantRef string   `json:"grant_ref,omitempty"` // a user's access token only (grantRef)
}

var b64 = base64.RawURLEncoding

// sign returns the RS256 JWT of c plus extra (merged at top level) under key kid.
func sign(key *rsa.PrivateKey, kid, typ string, c claims, extra map[string]any) (string, error) {
	h, err := json.Marshal(jwtHeader{Alg: "RS256", Kid: kid, Typ: typ})
	if err != nil {
		return "", err
	}
	body, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	if len(extra) > 0 {
		m := map[string]any{}
		if err := json.Unmarshal(body, &m); err != nil {
			return "", err
		}
		for k, v := range extra {
			m[k] = v
		}
		if body, err = json.Marshal(m); err != nil {
			return "", err
		}
	}
	input := b64.EncodeToString(h) + "." + b64.EncodeToString(body)
	digest := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	return input + "." + b64.EncodeToString(sig), nil
}

// verify checks a token of the idp's own: RS256, header type typ, a kid among keys, the
// signature, the issuer and, unless acceptExpired, the expiry (no leeway).
func verify(token, typ string, keys map[string]*rsa.PublicKey, issuer string, now time.Time, acceptExpired bool) (claims, error) {
	var c claims
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return c, errToken
	}
	hb, err := b64.DecodeString(parts[0])
	if err != nil {
		return c, errToken
	}
	var h jwtHeader
	dec := json.NewDecoder(strings.NewReader(string(hb)))
	dec.DisallowUnknownFields()
	if dec.Decode(&h) != nil || h.Alg != "RS256" || h.Typ != typ {
		return c, errToken
	}
	key := keys[h.Kid]
	if key == nil {
		return c, errToken
	}
	sig, err := b64.DecodeString(parts[2])
	if err != nil {
		return c, errToken
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], sig) != nil {
		return c, errToken
	}
	body, err := b64.DecodeString(parts[1])
	if err != nil || json.Unmarshal(body, &c) != nil {
		return claims{}, errToken
	}
	if c.Iss != issuer || (!acceptExpired && now.Unix() >= c.Exp) {
		return claims{}, errToken
	}
	return c, nil
}
