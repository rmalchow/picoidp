// Package authtest holds test helpers shared by the packages that test sign-in: a software
// WebAuthn authenticator. Imported by tests only.
package authtest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"testing"

	"github.com/go-webauthn/webauthn/protocol"
)

// SoftKey is a software WebAuthn authenticator for tests (passkey-levels design.md Decision 8),
// standard library only: a P-256 key, a none attestation and hand-encoded CBOR. uv says whether
// its answers carry the user-verified flag; BackupEligible whether they carry the
// backup-eligible flag, a synced passkey's (passkey-matrix design.md Decision 3).
type SoftKey struct {
	BackupEligible bool

	t       *testing.T
	key     *ecdsa.PrivateKey
	id      []byte
	user    []byte // the user handle, set at registration
	counter uint32
	rpID    string
	origin  string
}

const (
	flagUP = 0x01
	flagUV = 0x04
	flagBE = 0x08
	flagAT = 0x40
)

// NewSoftKey returns a new key for the idp at www.idp.acmealias.org, with a 16-byte credential id.
func NewSoftKey(t *testing.T) *SoftKey {
	t.Helper()
	return NewSoftKeyID(t, 16)
}

// NewSoftKeyID is NewSoftKey with a credential id of n bytes (WebAuthn allows up to 1023), for
// the worst-case sizes of request-limits design Decision 1.
func NewSoftKeyID(t *testing.T, n int) *SoftKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	id := make([]byte, n)
	_, _ = rand.Read(id)
	return &SoftKey{t: t, key: k, id: id, rpID: "www.idp.acmealias.org", origin: "https://www.idp.acmealias.org"}
}

var b64 = base64.RawURLEncoding

// cborBytes is a CBOR byte string header and its content (major type 2).
func cborBytes(b []byte) []byte {
	var h []byte
	switch n := len(b); {
	case n < 24:
		h = []byte{0x40 | byte(n)}
	case n < 256:
		h = []byte{0x58, byte(n)}
	default:
		h = []byte{0x59, byte(n >> 8), byte(n)}
	}
	return append(h, b...)
}

// coseKey is the COSE_Key of the public key: {1: 2 (EC2), 3: -7 (ES256), -1: 1 (P-256), -2: x, -3: y}.
func (k *SoftKey) coseKey() []byte {
	pub, err := k.key.PublicKey.Bytes() // 0x04 || x || y
	if err != nil {
		k.t.Fatal(err)
	}
	out := []byte{0xa5, 0x01, 0x02, 0x03, 0x26, 0x20, 0x01, 0x21}
	out = append(out, cborBytes(pub[1:33])...)
	out = append(out, 0x22)
	return append(out, cborBytes(pub[33:65])...)
}

func (k *SoftKey) authData(flags byte, attested bool) []byte {
	rp := sha256.Sum256([]byte(k.rpID))
	k.counter++
	out := append(rp[:], flags)
	out = binary.BigEndian.AppendUint32(out, k.counter)
	if attested {
		out = append(out, make([]byte, 16)...) // AAGUID
		out = binary.BigEndian.AppendUint16(out, uint16(len(k.id)))
		out = append(out, k.id...)
		out = append(out, k.coseKey()...)
	}
	return out
}

func (k *SoftKey) clientData(typ, challenge string) []byte {
	b, err := json.Marshal(map[string]any{"type": typ, "challenge": challenge, "origin": k.origin, "crossOrigin": false})
	if err != nil {
		k.t.Fatal(err)
	}
	return b
}

func (k *SoftKey) flagsFor(uv bool) byte {
	f := byte(flagUP)
	if uv {
		f |= flagUV
	}
	if k.BackupEligible {
		f |= flagBE
	}
	return f
}

// Register answers registration options as navigator.credentials.create would.
func (k *SoftKey) Register(opts *protocol.CredentialCreation, uv bool) []byte {
	k.t.Helper()
	id, ok := opts.Response.User.ID.(protocol.URLEncodedBase64)
	if !ok {
		k.t.Fatalf("user id %T", opts.Response.User.ID)
	}
	k.user = id
	cd := k.clientData("webauthn.create", b64.EncodeToString(opts.Response.Challenge))
	ad := k.authData(k.flagsFor(uv)|flagAT, true)
	// {"fmt": "none", "attStmt": {}, "authData": ad}, keys in canonical order.
	att := []byte{0xa3, 0x63, 'f', 'm', 't', 0x64, 'n', 'o', 'n', 'e', 0x67, 'a', 't', 't', 'S', 't', 'm', 't', 0xa0,
		0x68, 'a', 'u', 't', 'h', 'D', 'a', 't', 'a'}
	att = append(att, cborBytes(ad)...)
	return k.marshal(map[string]any{
		"clientDataJSON": b64.EncodeToString(cd), "attestationObject": b64.EncodeToString(att), "transports": []string{"usb"},
	})
}

// Assert answers request options (PasskeyOptions.JSON) as navigator.credentials.get would.
func (k *SoftKey) Assert(optionsJSON string, uv bool) []byte {
	k.t.Helper()
	var o struct {
		Challenge string `json:"challenge"`
	}
	if err := json.Unmarshal([]byte(optionsJSON), &o); err != nil {
		k.t.Fatal(err)
	}
	cd := k.clientData("webauthn.get", o.Challenge)
	ad := k.authData(k.flagsFor(uv), false)
	h := sha256.Sum256(cd)
	digest := sha256.Sum256(append(append([]byte{}, ad...), h[:]...))
	sig, err := ecdsa.SignASN1(rand.Reader, k.key, digest[:])
	if err != nil {
		k.t.Fatal(err)
	}
	return k.marshal(map[string]any{
		"clientDataJSON": b64.EncodeToString(cd), "authenticatorData": b64.EncodeToString(ad),
		"signature": b64.EncodeToString(sig), "userHandle": b64.EncodeToString(k.user),
	})
}

func (k *SoftKey) marshal(response map[string]any) []byte {
	b, err := json.Marshal(map[string]any{
		"id": b64.EncodeToString(k.id), "rawId": b64.EncodeToString(k.id), "type": "public-key",
		"response": response, "clientExtensionResults": map[string]any{},
	})
	if err != nil {
		k.t.Fatal(err)
	}
	return b
}
