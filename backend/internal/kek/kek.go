// Package kek is the key encryption key (IDP_KEY_ENCRYPTION_KEY): one subkey per purpose, derived
// with HKDF-SHA256, for AES-256-GCM encryption of stored secrets, sealed tokens and keyed hashes.
// The configured key itself is never used directly and never logged.
package kek

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Purposes of the subkeys (HKDF info).
const (
	TOTPSeed     = "idp/totp-seed"
	RecoveryCode = "idp/recovery-code"
	MailCode     = "idp/mail-code"
	SigningKey   = "idp/signing-key"
	// The remembered cookie (the remembered sign-in's id, encrypted once) and the card's form
	// tokens on the sign-in page, one per form (remember-me design.md Decision 2).
	RememberCookie   = "idp/remember-cookie"
	RememberContinue = "idp/remember-continue"
	RememberForget   = "idp/remember-forget"
	// The keyed hashes of a remembered sign-in's device value and of a user's known networks
	// (known-browser design.md).
	RememberDevice = "idp/remember-device"
	// The choice mark of an authorization request that asks for the account (account-choice
	// design.md Decision 4).
	AccountChosen = "idp/account-chosen"
	// The consent page's form: the authorization request, its session and the scopes shown, sealed
	// (client-consent design.md Decision 8).
	ConsentForm = "idp/consent-form"
	// The grant reference in a user's access token: a keyed hash of the grant id, never the id
	// (userinfo-hardening design.md Decision 2).
	GrantRef = "idp/grant-ref"
	sealed   = "idp/sealed"
)

// ErrInvalid is a value that does not decrypt or open: altered, for another record or purpose,
// expired, or not in the stored format.
var ErrInvalid = errors.New("invalid or expired encrypted value")

// Keyring derives the subkeys of one key encryption key.
type Keyring struct {
	key []byte
	kid string
	now func() time.Time
}

// New returns the keyring of a 32-byte key.
func New(key []byte) *Keyring {
	m := hmac.New(sha256.New, key)
	m.Write([]byte("kid"))
	return &Keyring{key: key, kid: hex.EncodeToString(m.Sum(nil)[:4]), now: time.Now}
}

func (k *Keyring) subkey(purpose string) []byte {
	b, err := hkdf.Key(sha256.New, k.key, nil, purpose, 32)
	if err != nil {
		panic(err) // only for lengths HKDF cannot produce
	}
	return b
}

func (k *Keyring) aead(purpose string) cipher.AEAD {
	block, err := aes.NewCipher(k.subkey(purpose))
	if err != nil {
		panic(err)
	}
	g, err := cipher.NewGCM(block)
	if err != nil {
		panic(err)
	}
	return g
}

// HMAC is HMAC-SHA256 of data under the purpose's subkey.
func (k *Keyring) HMAC(purpose string, data []byte) []byte {
	m := hmac.New(sha256.New, k.subkey(purpose))
	m.Write(data)
	return m.Sum(nil)
}

// Encrypt encrypts plaintext under the purpose's subkey, bound to aad, as
// <kid>.<base64url(nonce ‖ ciphertext)>.
func (k *Keyring) Encrypt(purpose string, plaintext, aad []byte) string {
	g := k.aead(purpose)
	nonce := make([]byte, g.NonceSize())
	_, _ = rand.Read(nonce)
	return k.kid + "." + base64.RawURLEncoding.EncodeToString(g.Seal(nonce, nonce, plaintext, aad))
}

// Decrypt reverses Encrypt. A value of another key fails naming that key's id.
func (k *Keyring) Decrypt(purpose, value string, aad []byte) ([]byte, error) {
	kid, body, ok := strings.Cut(value, ".")
	if !ok {
		return nil, ErrInvalid
	}
	if kid != k.kid {
		return nil, fmt.Errorf("encrypted under key %s, which is not configured", kid)
	}
	raw, err := base64.RawURLEncoding.DecodeString(body)
	g := k.aead(purpose)
	if err != nil || len(raw) < g.NonceSize() {
		return nil, ErrInvalid
	}
	out, err := g.Open(nil, raw[:g.NonceSize()], raw[g.NonceSize():], aad)
	if err != nil {
		return nil, ErrInvalid
	}
	return out, nil
}

type envelope struct {
	V   json.RawMessage `json:"v"`
	Exp int64           `json:"exp"`
}

// Seal returns v as an encrypted token that Open accepts for the same purpose until ttl has
// passed.
func (k *Keyring) Seal(purpose string, v any, ttl time.Duration) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	env, err := json.Marshal(envelope{V: b, Exp: k.now().Add(ttl).Unix()})
	if err != nil {
		return "", err
	}
	return k.Encrypt(sealed, env, []byte(purpose)), nil
}

// Open reads a token of Seal into v. Every failure, expiry included, is ErrInvalid, but a token
// of another key names that key.
func (k *Keyring) Open(purpose, token string, v any) error {
	b, err := k.Decrypt(sealed, token, []byte(purpose))
	if err != nil {
		return err
	}
	var env envelope
	if err := json.Unmarshal(b, &env); err != nil || k.now().Unix() >= env.Exp {
		return ErrInvalid
	}
	if err := json.Unmarshal(env.V, v); err != nil {
		return ErrInvalid
	}
	return nil
}

// OpenStale is Open without the expiry check: for reading what an expired sealed value said where
// nothing is granted by it (the sign-in flow's flags for its links back to the first page).
func (k *Keyring) OpenStale(purpose, token string, v any) error {
	b, err := k.Decrypt(sealed, token, []byte(purpose))
	if err != nil {
		return err
	}
	var env envelope
	if err := json.Unmarshal(b, &env); err != nil {
		return ErrInvalid
	}
	if err := json.Unmarshal(env.V, v); err != nil {
		return ErrInvalid
	}
	return nil
}

// Token returns 256 random bits in base64url: every bearer token, code, state and secret the idp
// hands out has this form.
func Token() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// Hash is the hex SHA-256 of s: how a token, code or secret is stored and compared, and a
// content digest.
func Hash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}
