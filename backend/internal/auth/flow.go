package auth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// The pending sign-in flow (sign-in-by-code design.md Decision 1): one sealed cookie from the
// first page to the session, of one size for every name on the password page, valid FlowTTL from
// its last step. Once a step proved the user, it carries the user's credential stamp; every later
// step, and every write, first checks that the stamp still matches and the user is active.

// FlowTTL is how long a pending sign-in flow waits for its next step.
const FlowTTL = 15 * time.Minute

const flowPurpose = "signin-flow"

// Steps of a flow: what it waits for.
const (
	flowName        = 0 // the password page (or Forgot) for the name
	flowCode        = 1 // a mail code of the flow's purpose
	flowHeld        = 2 // a factor the user holds (/login/mfa)
	flowNewPassword = 3 // a new password (/login/password-new)
	flowEnrol       = 4 // a factor to enrol (/login/enrol)
)

// How the flow's first factor passed.
const (
	viaPassword = 0
	viaCode     = 1 // a sign-in code: the password comes from the flow
	viaPasskey  = 2 // a passkey alone
	viaSignup   = 3 // a sign-up link just created the user: the password comes from the flow
)

// Next pages of a flow, the web layer's redirects.
const (
	NextPassword    = "/login/password"
	NextCode        = "/login/code"
	NextHeld        = "/login/mfa"
	NextNewPassword = "/login/password-new"
	NextEnrol       = "/login/enrol"
	NextUnavailable = "/login/unavailable" // the account cannot sign in to the return target; the flow ends
)

// What an enrolment link (/login?enrol=…) asks to add after every held factor.
const (
	EnrolPassword     = "password"
	EnrolTOTP         = "totp"
	EnrolPasskey      = "passkey"
	EnrolSecondFactor = "second-factor" // a second factor of an enabled method, the user's choice
	EnrolProof        = "proof"         // nothing: "Confirm it's you", a held factor proved again for My profile
)

// EnrolWish reports whether v names an enrolment a link may ask for.
func EnrolWish(v string) bool {
	switch v {
	case EnrolPassword, EnrolTOTP, EnrolPasskey, EnrolSecondFactor, EnrolProof:
		return true
	}
	return false
}

// flowState is the content of the flow cookie. Every field of the name step has one length for
// every name: N is padded, the rest constant.
type flowState struct {
	F uuid.UUID `json:"f"` // the flow: binds its mail code
	N []byte    `json:"n"` // nameBytes long: a big-endian length, the name, zero padding
	U uuid.UUID `json:"u"` // the user, once a step proved it
	S string    `json:"s"` // the user's credential stamp then, hex; "" before
	K int       `json:"k"` // the step it waits for
	P string    `json:"p"` // flowCode: the code's purpose
	G bool      `json:"g"` // flowCode: the code was asked by Forgot (verified addresses only)
	V int       `json:"v"` // how the first factor passed
	A string    `json:"a"` // the methods checked so far (amr)
	W string    `json:"w"` // the kind of the flow's passkey answer, for the sign-in event
	L string    `json:"l"` // the factor kinds checked so far (directory.Factors)
	T int64     `json:"t"` // when the last factor was checked, Unix microseconds
	R string    `json:"r"` // the return target, once past the name step
	E string    `json:"e"` // an enrolment link's wish (Enrol*), "" for none
	X uuid.UUID `json:"x"` // an enrolment link's signed-in user: the only one the flow may prove
	C bool      `json:"c"` // the flow used a mail code (sign-in or confirm)
	Y bool      `json:"y"` // the held-factor step passed with a recovery code
	H int64     `json:"h"` // when a held factor was last proved or enrolled, Unix microseconds; 0 for never
	M int64     `json:"m"` // when a sign-in or confirm code was accepted in this flow, Unix microseconds; 0 for none
	B bool      `json:"b"` // "Remember me" ticked (remember-me design.md Decision 4)
	Q []byte    `json:"q"` // the browser key (SPKI, P-256) the choice will remember, checked when posted
	D string    `json:"d"` // the device value posted with Q, "" when not well-formed (known-browser design.md)
	O bool      `json:"o"` // the first page was opened with prompt=login: its links back keep it
	J bool      `json:"j"` // ... and with another=1, from the account choice: its links back keep that too
}

func padName(login string) []byte {
	buf := make([]byte, nameBytes)
	binary.BigEndian.PutUint16(buf, uint16(len(login)))
	copy(buf[2:], login)
	return buf
}

// name is the flow's name as entered; "" when malformed.
func (st flowState) name() string {
	if len(st.N) != nameBytes {
		return ""
	}
	n := int(binary.BigEndian.Uint16(st.N))
	if n > nameBytes-2 {
		return ""
	}
	return string(st.N[2 : 2+n])
}

// shown is the name a page of the flow shows on its chip: the name as entered, whatever account it
// names or none, so that it tells nothing the first page did not; the user's username when the flow
// has none (a passkey alone), "" when neither.
func (st flowState) shown(u directory.User) string {
	if n := st.name(); n != "" {
		return n
	}
	if st.U != uuid.Nil {
		return u.Username
	}
	return ""
}

func (st flowState) methods() methods {
	m := methods{AMR: st.A, Passkeys: st.W, Factors: directory.Factors(st.L)}
	if st.H != 0 {
		m.ProvedAt = time.UnixMicro(st.H)
	}
	return m
}

// MaxFlowReturn bounds a flow's return target as the flow's JSON holds it (& < > take 6 bytes
// each there), so that the sealed cookie, base64 twice over and beside the padded name, stays
// under the 4 KB a browser keeps (review L9).
const MaxFlowReturn = 1024

func (s *Service) sealFlow(st flowState) (string, error) {
	if r, err := json.Marshal(st.R); err != nil || len(r) > MaxFlowReturn {
		return "", ErrReturnTooLong
	}
	return s.cfg.Keys.Seal(flowPurpose, st, FlowTTL)
}

// openFlow opens a flow waiting for one of the steps want. Once the flow names a user, the user
// must be active and their credential stamp unchanged. Every failure is ErrPendingInvalid.
func (s *Service) openFlow(ctx context.Context, token string, want ...int) (flowState, directory.User, error) {
	var st flowState
	if token == "" || s.cfg.Keys.Open(flowPurpose, token, &st) != nil || len(st.N) != nameBytes {
		return st, directory.User{}, ErrPendingInvalid
	}
	ok := false
	for _, k := range want {
		ok = ok || st.K == k
	}
	if !ok {
		return st, directory.User{}, ErrPendingInvalid
	}
	if st.U == uuid.Nil {
		return st, directory.User{}, nil
	}
	u, err := s.dir.User(ctx, st.U)
	if errors.Is(err, directory.ErrNotFound) {
		return st, u, ErrPendingInvalid
	} else if err != nil {
		return st, u, err
	}
	if !u.Active(s.now()) || (st.X != uuid.Nil && st.X != u.ID) {
		return st, u, ErrPendingInvalid
	}
	if err := s.stampMatches(s.db.WithContext(ctx), u.ID, st.S); err != nil {
		return st, u, err
	}
	return st, u, nil
}

// carried is what a flow passes on to the flow a first factor starts: an enrolment link's wish
// and signed-in user, the "Remember me" choice with its key and device value and the forced sign-in (with another=1). A missing or
// invalid token carries nothing.
func (s *Service) carried(token string) flowState {
	var st flowState
	if token == "" || s.cfg.Keys.Open(flowPurpose, token, &st) != nil {
		return flowState{}
	}
	return flowState{E: st.E, X: st.X, B: st.B, Q: st.Q, D: st.D, O: st.O, J: st.J}
}

// stampOf is the user's credential stamp: SHA-256 over the password hash, the email, the TOTP
// secret's creation and the passkeys' ids. Recovery codes are not part of it: using one is a step
// of the flow.
func stampOf(tx *gorm.DB, userID uuid.UUID) (string, error) {
	st, _, err := stampAndHash(tx, userID)
	return st, err
}

// stampAndHash is stampOf with the password hash it was computed from ("" for none).
func stampAndHash(tx *gorm.DB, userID uuid.UUID) (string, string, error) {
	var row struct {
		PasswordHash *string `gorm:"column:password_hash"`
		Email        string  `gorm:"column:email"`
	}
	if err := tx.Table("users k").Joins("JOIN directory_objects o ON o.id = k.id").
		Select("k.password_hash, o.address AS email").Where("k.id = ?", userID).Take(&row).Error; err != nil {
		return "", "", err
	}
	var totp []time.Time
	if err := tx.Model(&totpSecret{}).Where("user_id = ?", userID).Pluck("created_at", &totp).Error; err != nil {
		return "", "", err
	}
	var keys []string
	if err := tx.Model(&Passkey{}).Where("user_id = ?", userID).Pluck("credential_key", &keys).Error; err != nil {
		return "", "", err
	}
	sort.Strings(keys)
	h := sha256.New()
	field := func(v string) {
		var n [4]byte
		binary.BigEndian.PutUint32(n[:], uint32(len(v)))
		h.Write(n[:])
		h.Write([]byte(v))
	}
	hash := ""
	if row.PasswordHash != nil {
		hash = *row.PasswordHash
		field("p" + hash)
	} else {
		field("")
	}
	field(row.Email)
	for _, t := range totp {
		field("t" + db.UTC(t).Format(time.RFC3339Nano))
	}
	for _, k := range keys {
		field("k" + k)
	}
	return hex.EncodeToString(h.Sum(nil)), hash, nil
}

// stampMatches reports ErrPendingInvalid unless the user's credential stamp is want.
func (s *Service) stampMatches(tx *gorm.DB, userID uuid.UUID, want string) error {
	got, err := stampOf(tx, userID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrPendingInvalid
	} else if err != nil {
		return err
	}
	if want == "" || subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		return ErrPendingInvalid
	}
	return nil
}

// FlowPage is what a page of the flow shows: its return target, on the code page the code's
// purpose and whether "Forgot your password?" asked for it (Reset), on the new-password page the
// username (for password managers), and whether an enrolment link started it for the signed-in
// user ("Cancel" rather than "Not you?").
type FlowPage struct {
	Return  string
	Forced  bool // the first page was opened with prompt=login: the links back keep it
	Another bool // ... with another=1 (the account choice's "Another account"): the links back keep it
	Purpose string
	Reset   bool
	Name    string
	Locked  bool
}
