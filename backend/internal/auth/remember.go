package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"math/big"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
	"gitlab.rand0m.me/share/idp/backend/internal/mail"
)

// "Remember me" (remember-me design.md): a sign-in with the box ticked also becomes the browser's
// remembered sign-in, a row of its own holding who signed in and the public half of a browser key
// that never leaves the browser. A resume turns it into a session for one application, once the
// browser has signed a challenge with that key; the remembered cookie only names the row.
//
// known-browser: the row also holds a keyed hash of the browser's device value (a hash of a few
// properties of the machine), and the user has a list of known networks. A resume whose device
// differs, or which comes from no known network, ends the remembered sign-in (a mismatch); a match
// grants nothing by itself.

// Limits of remembered sign-ins and their challenges (design.md Decision 1). Constants, not
// settings.
const (
	// RememberTTL is how long a remembered sign-in lasts after it was made or last resumed
	// (known-browser design.md: 30 days, guarded by the device and network checks).
	RememberTTL = 30 * 24 * time.Hour
	// NetworkTTL is how long a known network stays known after its last use.
	NetworkTTL = 14 * 24 * time.Hour
	// ChallengeTTL is how long a resume's challenge may be signed and posted.
	ChallengeTTL = 2 * time.Minute
	// ResumeRate is how many signature checks (POST /login/resume) a client address may make per
	// minute (design.md Decision 14).
	ResumeRate = 60

	maxOpenChallenges    = 5
	maxRememberedPerUser = 20
	maxNetworksPerUser   = 20
	deviceChars          = 43 // SHA-256, base64url without padding
	maxBrowserKey        = 91 // an uncompressed P-256 SPKI
	signatureBytes       = 64 // r ‖ s, IEEE P1363
)

// Remembered is a browser's remembered sign-in (design.md Decision 1): not a session, a standing
// permission for the one browser holding the private half of PublicKey to get sessions.
type Remembered struct {
	ID         uuid.UUID         `gorm:"column:id;primaryKey"`
	UserID     uuid.UUID         `gorm:"column:user_id"`
	AMR        string            `gorm:"column:amr"`
	Factors    directory.Factors `gorm:"column:factors"`
	AuthTime   time.Time         `gorm:"column:auth_time"`
	ProvedAt   *time.Time        `gorm:"column:proved_at"`
	PublicKey  []byte            `gorm:"column:public_key"` // SPKI, P-256
	CreatedAt  time.Time         `gorm:"column:created_at"`
	LastUsedAt time.Time         `gorm:"column:last_used_at"`
	ExpiresAt  time.Time         `gorm:"column:expires_at"`
	IP         string            `gorm:"column:ip"`
	UserAgent  string            `gorm:"column:user_agent"`
	DeviceHash string            `gorm:"column:device_hash"` // hex HMAC of id ‖ device (known-browser)
}

func (Remembered) TableName() string { return "remembered_sign_ins" }

// knownNetwork is one network a user signed in from: the keyed hash of its prefix, never the
// address or the prefix (known-browser design.md).
type knownNetwork struct {
	UserID      uuid.UUID `gorm:"column:user_id;primaryKey"`
	NetworkHash string    `gorm:"column:network_hash;primaryKey"`
	LastUsedAt  time.Time `gorm:"column:last_used_at"`
}

func (knownNetwork) TableName() string { return "known_networks" }

// rememberChallenge is one open challenge of a resume, stored as hashes only.
type rememberChallenge struct {
	ChallengeHash string    `gorm:"column:challenge_hash;primaryKey"`
	RememberedID  uuid.UUID `gorm:"column:remembered_id"`
	ReturnHash    string    `gorm:"column:return_hash"`
	CreatedAt     time.Time `gorm:"column:created_at"`
	ExpiresAt     time.Time `gorm:"column:expires_at"`
}

func (rememberChallenge) TableName() string { return "remember_challenges" }

// Choice is what a first-factor page posts beside its factor (design.md Decision 4): "Remember me"
// ticked, the browser's public key as posted (base64url SPKI, "" for none), and whether the sign-in
// page was opened with prompt=login, and with another=1 (account-choice design.md Decision 6). The web layer fills it into the Requester of every post; only
// the steps that start or complete a first factor read it.
type Choice struct {
	Remember bool
	Key      string
	Forced   bool
	Another  bool
}

// ParseBrowserKey reads an SPKI encoding of a P-256 public key of at most 91 bytes; anything
// else, a point off the curve included, is an error.
func ParseBrowserKey(spki []byte) (*ecdsa.PublicKey, error) {
	if len(spki) == 0 || len(spki) > maxBrowserKey {
		return nil, errors.New("auth: browser key of the wrong size")
	}
	k, err := x509.ParsePKIXPublicKey(spki)
	if err != nil {
		return nil, err
	}
	pub, ok := k.(*ecdsa.PublicKey)
	if !ok || pub.Curve != elliptic.P256() {
		return nil, errors.New("auth: browser key not on P-256")
	}
	return pub, nil
}

// postedKey is the browser key of a post, decoded and checked before it may enter a flow cookie;
// nil for none or an invalid one.
func postedKey(v string) []byte {
	if v == "" || len(v) > 2*maxBrowserKey {
		return nil
	}
	b, err := base64.RawURLEncoding.DecodeString(v)
	if err != nil {
		return nil
	}
	if _, err := ParseBrowserKey(b); err != nil {
		return nil
	}
	return b
}

// signedMessage is what the browser signs: the challenge, a colon, the remembered sign-in's id in
// its canonical lowercase text.
func signedMessage(challenge string, id uuid.UUID) []byte {
	return []byte(challenge + ":" + id.String())
}

// verifyBrowserSignature checks a WebCrypto ECDSA signature (64 bytes, r ‖ s) by pub over SHA-256
// of challenge:id. Any other length, DER included, does not verify.
func verifyBrowserSignature(pub *ecdsa.PublicKey, challenge string, id uuid.UUID, sig []byte) bool {
	if pub == nil || pub.Curve != elliptic.P256() || len(sig) != signatureBytes {
		return false
	}
	r := new(big.Int).SetBytes(sig[:32])
	s := new(big.Int).SetBytes(sig[32:])
	sum := sha256.Sum256(signedMessage(challenge, id))
	return ecdsa.Verify(pub, sum[:], r, s)
}

// applyChoice applies a first-factor post's choice and device value to the flow (design.md
// Decision 4): unticked drops the key; ticked keeps a valid posted key with the device value posted
// beside it ("" when not well-formed), else the flow's key and device value. An enrolment link's
// flow never takes one.
func applyChoice(st *flowState, c Choice, device string) {
	if st.E != "" || st.X != uuid.Nil {
		return
	}
	if c.Forced {
		st.O = true
		st.J = st.J || c.Another
	}
	if !c.Remember {
		st.B, st.Q, st.D = false, nil, ""
		return
	}
	st.B = true
	if k := postedKey(c.Key); k != nil {
		st.Q, st.D = k, ""
		if deviceOK(device) {
			st.D = device
		}
	}
}

// deviceOK reports whether a posted device value is well-formed: 43 base64url characters, the
// SHA-256 remember.js posts.
func deviceOK(v string) bool {
	if len(v) != deviceChars {
		return false
	}
	b, err := base64.RawURLEncoding.DecodeString(v)
	return err == nil && len(b) == sha256.Size
}

// deviceHash is what a remembered sign-in stores of its device value: hex HMAC-SHA-256 under the
// key encryption key's idp/remember-device purpose of the row id ‖ the value, so that a dump cannot
// be tried against all property combinations and equal machines of two rows give unequal hashes.
func (s *Service) deviceHash(id uuid.UUID, device string) string {
	return hex.EncodeToString(s.cfg.Keys.HMAC(kek.RememberDevice, append(id[:], device...)))
}

// deviceMatches compares a posted device value with the row's stored hash in constant time; a
// value not well-formed never matches.
func (s *Service) deviceMatches(row Remembered, device string) bool {
	return deviceOK(device) && hmac.Equal([]byte(s.deviceHash(row.ID, device)), []byte(row.DeviceHash))
}

// networkOf is the network of a client address: its IPv4 /24 or IPv6 /48; false for none.
func networkOf(a netip.Addr) (netip.Prefix, bool) {
	if !a.IsValid() {
		return netip.Prefix{}, false
	}
	a = a.Unmap().WithZone("")
	bits := 48
	if a.Is4() {
		bits = 24
	}
	p, err := a.Prefix(bits)
	return p, err == nil
}

// networkHash is what a known network stores: hex HMAC-SHA-256 under idp/remember-device of the
// user id ‖ "net" ‖ the prefix's text, so that equal networks of two users give unequal hashes. No
// device value can give the same input: a row id is never a user id.
func (s *Service) networkHash(userID uuid.UUID, p netip.Prefix) string {
	return hex.EncodeToString(s.cfg.Keys.HMAC(kek.RememberDevice, append(append(userID[:], "net"...), p.String()...)))
}

// learnNetwork makes the network of addr known for the user, or refreshes it, inside tx; beyond 20
// the least recently used are forgotten. An address that is not valid adds nothing.
func (s *Service) learnNetwork(tx *gorm.DB, userID uuid.UUID, addr netip.Addr, now time.Time) error {
	p, ok := networkOf(addr)
	if !ok {
		return nil
	}
	if err := tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}, {Name: "network_hash"}},
		DoUpdates: clause.AssignmentColumns([]string{"last_used_at"}),
	}).Create(&knownNetwork{UserID: userID, NetworkHash: s.networkHash(userID, p), LastUsedAt: now}).Error; err != nil {
		return err
	}
	var hashes []string
	if err := tx.Model(&knownNetwork{}).Where("user_id = ?", userID).Order("last_used_at DESC, network_hash DESC").
		Pluck("network_hash", &hashes).Error; err != nil {
		return err
	}
	if len(hashes) > maxNetworksPerUser {
		return tx.Where("user_id = ? AND network_hash IN ?", userID, hashes[maxNetworksPerUser:]).Delete(&knownNetwork{}).Error
	}
	return nil
}

// networkKnown reports whether the network of addr is one of the user's known networks, used
// within NetworkTTL.
func (s *Service) networkKnown(gdb *gorm.DB, userID uuid.UUID, addr netip.Addr) (bool, error) {
	p, ok := networkOf(addr)
	if !ok {
		return false, nil
	}
	var n int64
	err := gdb.Model(&knownNetwork{}).Where("user_id = ? AND network_hash = ? AND last_used_at > ?",
		userID, s.networkHash(userID, p), s.ts().Add(-NetworkTTL)).Count(&n).Error
	return n > 0, err
}

// forgetNetworks forgets the user's known networks but that of addr, the network a credential
// change made in a browser comes from (an administrator's change passes none), inside tx.
func (s *Service) forgetNetworks(tx *gorm.DB, userID uuid.UUID, addr netip.Addr) error {
	q := tx.Where("user_id = ?", userID)
	if p, ok := networkOf(addr); ok {
		q = q.Where("network_hash <> ?", s.networkHash(userID, p))
	}
	return q.Delete(&knownNetwork{}).Error
}

// FlowFlags is what the pages of a flow show of it besides its step: the "Remember me" choice it
// holds, whether an enrolment link started it (no box), and whether its first page was opened with
// prompt=login (its links back keep it), and with another=1 (they keep that too).
type FlowFlags struct {
	Remember bool
	Link     bool
	Forced   bool
	Another  bool
}

// Flags reads the flags of a flow, also an expired one (they grant nothing; they keep the way
// back to the first page forced); zero for none.
func (s *Service) Flags(token string) FlowFlags {
	var st flowState
	if token == "" || s.cfg.Keys.OpenStale(flowPurpose, token, &st) != nil {
		return FlowFlags{}
	}
	return FlowFlags{Remember: st.B, Link: st.E != "" || st.X != uuid.Nil, Forced: st.O, Another: st.O && st.J}
}

// The remembered cookie (design.md Decision 2): the id, encrypted once when the row is made; every
// resume sends the same value again.

func (s *Service) rememberCookie(id uuid.UUID) string {
	return s.cfg.Keys.Encrypt(kek.RememberCookie, id[:], nil)
}

// OpenRemembered is the remembered sign-in a remembered cookie names, nil for a value the idp did
// not seal. Whether that row is valid is Remembered's to say.
func (s *Service) OpenRemembered(cookie string) *uuid.UUID {
	if cookie == "" || len(cookie) > 200 {
		return nil
	}
	b, err := s.cfg.Keys.Decrypt(kek.RememberCookie, cookie, nil)
	if err != nil || len(b) != 16 {
		return nil
	}
	id, err := uuid.FromBytes(b)
	if err != nil {
		return nil
	}
	return &id
}

// Card forms of the sign-in page (design.md Decision 2).
const (
	CardContinue = "continue"
	CardForget   = "forget"
)

// CardToken is the form token of the card's form (CardContinue or CardForget) for the remembered
// sign-in id: bound to the id, so it stays valid while the row does, renewals included.
func (s *Service) CardToken(id uuid.UUID, form string) string {
	purpose := kek.RememberContinue
	if form == CardForget {
		purpose = kek.RememberForget
	}
	return base64.RawURLEncoding.EncodeToString(s.cfg.Keys.HMAC(purpose, id[:]))
}

// CardTokenOK reports whether token is the card form's token for id.
func (s *Service) CardTokenOK(id uuid.UUID, form, token string) bool {
	return token != "" && hmac.Equal([]byte(token), []byte(s.CardToken(id, form)))
}

// RememberedView is a valid remembered sign-in with what the card shows of its user.
type RememberedView struct {
	Row       Remembered
	User      directory.User
	Resumable bool // its user's email is verified
}

// Remembered returns the remembered sign-in id when it is valid (design.md Decision 11): not
// expired, its user active and not expired, and not a passkey alone while passkeys may not sign in
// on their own. nil otherwise.
func (s *Service) Remembered(ctx context.Context, id *uuid.UUID) (*RememberedView, error) {
	if id == nil {
		return nil, nil
	}
	gdb := s.db.WithContext(ctx)
	var rows []Remembered
	if err := gdb.Where("id = ?", *id).Limit(1).Find(&rows).Error; err != nil || len(rows) == 0 {
		return nil, err
	}
	row := rows[0]
	now := s.ts()
	if !now.Before(row.ExpiresAt) {
		return nil, nil
	}
	u, err := s.dir.User(ctx, row.UserID)
	if errors.Is(err, directory.ErrNotFound) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	if !u.Active(now) {
		return nil, nil
	}
	if !row.Factors.Has(directory.FactorPassword) {
		pol, err := s.dir.Policy(ctx)
		if err != nil {
			return nil, err
		}
		if !pol.PasskeyFirstFactor {
			return nil, nil
		}
	}
	return &RememberedView{Row: row, User: u, Resumable: u.EmailVerified}, nil
}

// RememberedList lists the user's remembered sign-ins, most recently used first.
func (s *Service) RememberedList(ctx context.Context, userID uuid.UUID) ([]Remembered, error) {
	var out []Remembered
	err := s.db.WithContext(ctx).Where("user_id = ? AND expires_at > ?", userID, s.ts()).
		Order("last_used_at DESC").Find(&out).Error
	return out, err
}

// withoutMail is a remembered sign-in's factor kinds and methods: a mail-fallback pass, or a recent
// mail code counted as one, lets one application in, once (design.md Decision 4).
func withoutMail(amr string, f directory.Factors) (string, directory.Factors) {
	var kinds []string
	for k := range strings.FieldsSeq(string(f)) {
		if k != directory.FactorMail {
			kinds = append(kinds, k)
		}
	}
	// "mfa" stays only while a kind besides the password does: a mail fallback's "mfa" was the
	// mail's.
	second := false
	for _, k := range kinds {
		if k != directory.FactorPassword {
			second = true
		}
	}
	var ms []string
	for m := range strings.FieldsSeq(amr) {
		if m != "mail" && (m != "mfa" || second) {
			ms = append(ms, m)
		}
	}
	return unionMethods(strings.Join(ms, " ")), directory.Factors("").With(kinds...)
}

// rememberOpts is what a completed sign-in does besides its session (design.md Decisions 4, 10):
// make the browser's remembered sign-in with key, or write the factor kinds gained into the
// browser's remembered sign-in of the same user, or, for a resume, slide it.
type rememberOpts struct {
	key     []byte      // a sign-in with "Remember me": the browser key; nil for none
	device  string      // ... and the device value posted with it
	upgrade *methods    // a step-up, an added factor, an enrolment link: what the session gained
	resume  *Remembered // a resume of this remembered sign-in
}

// errResumeStepUp: a resume found a valid session of the remembered user for the application, which
// it leaves as it is (design.md Decision 5).
var errResumeStepUp = errors.New("auth: a session of the remembered user exists")

// errResumeGone: the remembered sign-in ended while the resume was under way.
var errResumeGone = errors.New("auth: the remembered sign-in ended")

// makeRemembered, in the transaction of the session sess, ends the browser's remembered sign-in
// (whoever's), makes the new one from sess holding key and the hash of device, ends the user's least
// recently used beyond the cap and records remember.create. It returns the new cookie value. Without
// a well-formed device value nothing is remembered (known-browser design.md).
func (s *Service) makeRemembered(tx *gorm.DB, u directory.User, sess Session, key []byte, device string, requester Requester, label string) (string, error) {
	if _, err := ParseBrowserKey(key); err != nil || !deviceOK(device) {
		return "", nil // checked when posted; never stored otherwise
	}
	replaced := false
	if requester.Remembered != nil {
		res := tx.Where("id = ?", *requester.Remembered).Delete(&Remembered{})
		if res.Error != nil {
			return "", res.Error
		}
		replaced = res.RowsAffected > 0
	}
	amr, factors := withoutMail(sess.AMR, sess.Factors)
	if !factors.FirstFactor() {
		return "", nil
	}
	now := s.ts()
	row := Remembered{
		ID: uuid.Must(uuid.NewV7()), UserID: u.ID, AMR: amr, Factors: factors, AuthTime: sess.AuthTime, ProvedAt: sess.ProvedAt,
		PublicKey: key, CreatedAt: now, LastUsedAt: now, ExpiresAt: now.Add(RememberTTL), IP: sess.IP, UserAgent: sess.UserAgent,
	}
	row.DeviceHash = s.deviceHash(row.ID, device)
	if err := tx.Create(&row).Error; err != nil {
		return "", err
	}
	var ids []uuid.UUID
	if err := tx.Model(&Remembered{}).Where("user_id = ?", u.ID).Order("last_used_at DESC, id DESC").Pluck("id", &ids).Error; err != nil {
		return "", err
	}
	if len(ids) > maxRememberedPerUser {
		if err := tx.Where("id IN ?", ids[maxRememberedPerUser:]).Delete(&Remembered{}).Error; err != nil {
			return "", err
		}
	}
	detail := map[string]any{"app": label}
	if replaced {
		detail["replaced"] = true
	}
	if err := s.dir.Record(tx, actorOf(u), "remember.create", u.ID, directory.KindUser, nil, detail); err != nil {
		return "", err
	}
	return s.rememberCookie(row.ID), nil
}

// upgradeRemembered writes the factor kinds and methods of gained, but mail, into the browser's
// valid remembered sign-in of u, leaving its proof time, authentication time and end as they are
// (design.md Decision 10). Another user's remembered sign-in is left alone.
func (s *Service) upgradeRemembered(tx *gorm.DB, u directory.User, requester Requester, gained methods) error {
	if requester.Remembered == nil {
		return nil
	}
	var rows []Remembered
	if err := tx.Where("id = ? AND user_id = ? AND expires_at > ?", *requester.Remembered, u.ID, s.ts()).Limit(1).Find(&rows).Error; err != nil || len(rows) == 0 {
		return err
	}
	row := rows[0]
	gAMR, gFactors := withoutMail(gained.AMR, gained.Factors)
	factors := row.Factors.With(strings.Fields(string(gFactors))...)
	amr := unionMethods(row.AMR, strings.Fields(gAMR)...)
	if factors == row.Factors && amr == row.AMR {
		return nil
	}
	return tx.Model(&Remembered{}).Where("id = ?", row.ID).Updates(map[string]any{"factors": factors, "amr": amr}).Error
}

// slideRemembered moves the remembered sign-in's end to RememberTTL from now and records this use,
// inside the resume's transaction; errResumeGone when it ended meanwhile.
func (s *Service) slideRemembered(tx *gorm.DB, row Remembered, sess Session) error {
	now := s.ts()
	res := tx.Model(&Remembered{}).Where("id = ? AND expires_at > ?", row.ID, now).
		Updates(map[string]any{"expires_at": now.Add(RememberTTL), "last_used_at": now, "ip": sess.IP, "user_agent": sess.UserAgent})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 1 {
		return nil
	}
	// MySQL counts changed rows: a row already holding every value is still there.
	var n int64
	if err := tx.Model(&Remembered{}).Where("id = ? AND expires_at = ?", row.ID, now.Add(RememberTTL)).Count(&n).Error; err != nil {
		return err
	}
	if n == 1 {
		return nil
	}
	return errResumeGone
}

// The resume (design.md Decisions 5, 7).

// Where a resume goes instead of, or after, its challenge.
const (
	ResumeChallenge = iota // a challenge was issued: the resume page
	ResumeStepUp           // a valid session of the remembered user for the target: /login/mfa
	ResumePassword         // a pending sign-in flow for the remembered user: its next page
	ResumeForced           // the target would force a sign-in: /login?prompt=login
	ResumeLogin            // a condition fails: the sign-in page, with noresume=1
	ResumeStale            // POST: the challenge is unknown, expired, used or another's: a fresh one, waiting for a press
	ResumeDone             // POST: the session is made: the target
)

// ResumeStart is the decision about a resume and, for ResumeChallenge, its challenge.
type ResumeStart struct {
	Next      int
	Challenge string
	View      *RememberedView
	Flow      Outcome // ResumePassword: the flow started for the remembered user
}

// ResumeExhausted reports whether the client address has used up its signature checks for this
// minute, without counting anything: /login and GET /login/resume then show the card.
func (s *Service) ResumeExhausted(requester Requester) bool {
	return s.throttle.Exhausted("resume:"+AddrKey(requester.Addr), ResumeRate, s.now())
}

// BrowserUsers lists the distinct users of the browser's valid sessions, for any application.
func (s *Service) BrowserUsers(ctx context.Context, cookie string) ([]uuid.UUID, error) {
	th := cookieHash(cookie)
	if th == "" {
		return nil, nil
	}
	var rows []Session
	if err := s.db.WithContext(ctx).Select("id", "user_id").Where("token_hash = ?", th).Find(&rows).Error; err != nil {
		return nil, err
	}
	var out []uuid.UUID
	for _, r := range rows {
		if containsID(out, r.UserID) {
			continue
		}
		ok, err := s.SessionValid(ctx, r.ID)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, r.UserID)
		}
	}
	return out, nil
}

func containsID(ids []uuid.UUID, id uuid.UUID) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}

// wouldForce reports whether a session made from the remembered sign-in would force a sign-in at
// the target ret: a max_age its authentication time exceeds, or a passkey alone its requirement
// refuses (design.md Decision 12).
func (s *Service) wouldForce(ctx context.Context, row Remembered, ret string) (bool, error) {
	if u, err := url.Parse(ret); err == nil && u.Path == "/oauth2/authorize" {
		if v := u.Query().Get("max_age"); v != "" {
			n, err := strconv.Atoi(v)
			if err == nil && n >= 0 && (n == 0 || int64(s.now().Sub(row.AuthTime)/time.Second) > int64(n)) {
				return true, nil
			}
		}
	}
	if row.Factors.Has(directory.FactorPasskeyAlone) {
		req, _, err := s.requirement(ctx, ret)
		if err != nil {
			return false, err
		}
		if !req.PasskeyAlone {
			return true, nil
		}
	}
	return false, nil
}

// DecideResume decides a resume of the browser's remembered sign-in for the target ret, without a
// challenge (design.md Decision 7). An automatic one (explicit false: /login, GET /login/resume)
// needs every condition; the card's Continue (explicit) skips those on another user's session, the
// admin app, the account choice and the resume count. cookie is the browser token, "" for none.
func (s *Service) DecideResume(ctx context.Context, requester Requester, cookie, ret string, explicit bool) (ResumeStart, error) {
	v, err := s.Remembered(ctx, requester.Remembered)
	if err != nil || v == nil {
		return ResumeStart{Next: ResumeLogin}, err
	}
	out := ResumeStart{View: v}
	login := func() (ResumeStart, error) { out.Next = ResumeLogin; return out, nil }
	app, err := s.appOf(ctx, ret)
	if err != nil {
		return out, err
	}
	if !explicit {
		if app == directory.AdminClientID.String() || s.ResumeExhausted(requester) {
			return login()
		}
		// A target that asks for the account gets the account choice, also before the browser's
		// own session for it would lead to the step-up (account-choice design.md Decision 8).
		if s.Asks != nil {
			asks, err := s.Asks(ctx, ret)
			if err != nil {
				return out, err
			} else if asks && !(requester.Retry && s.Chosen != nil && s.Chosen(ret, v.User.ID)) {
				// After a stale challenge on the target Continue marked, the answer stands: the
				// resume page waits for Continue again rather than asking once more.
				return login()
			}
		}
		users, err := s.BrowserUsers(ctx, cookie)
		if err != nil {
			return out, err
		}
		for _, id := range users {
			if id != v.User.ID {
				return login()
			}
		}
	}
	cur, err := s.Session(ctx, cookie, app)
	if err != nil {
		return out, err
	}
	if cur != nil && cur.User.ID == v.User.ID {
		out.Next = ResumeStepUp
		return out, nil
	}
	short, err := s.shortOfProfileFloor(ctx, v, ret)
	if err != nil {
		return out, err
	}
	if !v.Resumable || short {
		if !explicit {
			return login()
		}
		out.Next = ResumePassword
		out.Flow, err = s.startFlow(ctx, v.User.Username, ret, requester, "", uuid.Nil)
		return out, err
	}
	forced, err := s.wouldForce(ctx, v.Row, ret)
	if err != nil {
		return out, err
	}
	if forced {
		if !explicit {
			return login()
		}
		out.Next = ResumeForced
		return out, nil
	}
	out.Next = ResumeChallenge
	return out, nil
}

// shortOfProfileFloor reports whether ret is My profile's and the remembered sign-in's factor kinds
// do not meet the server's sign-in setting.
func (s *Service) shortOfProfileFloor(ctx context.Context, v *RememberedView, ret string) (bool, error) {
	app, err := s.appOf(ctx, ret)
	if err != nil || app != AppProfile {
		return false, err
	}
	pol, err := s.dir.Policy(ctx)
	if err != nil {
		return false, err
	}
	return !pol.Floor().Meets(v.Row.Factors), nil
}

// StartResume is DecideResume with the challenge issued where it decides one: 256 random bits,
// stored as its hash with the accepted return target's, valid ChallengeTTL; beyond five open for one
// remembered sign-in the oldest goes.
func (s *Service) StartResume(ctx context.Context, requester Requester, cookie, ret string, explicit bool) (ResumeStart, error) {
	out, err := s.DecideResume(ctx, requester, cookie, ret, explicit)
	if err != nil || out.Next != ResumeChallenge {
		return out, err
	}
	challenge := kek.Token()
	now := s.ts()
	id := out.View.Row.ID
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&rememberChallenge{ChallengeHash: tokenHash(challenge), RememberedID: id, ReturnHash: tokenHash(ret),
			CreatedAt: now, ExpiresAt: now.Add(ChallengeTTL)}).Error; err != nil {
			return err
		}
		var open []string
		if err := tx.Model(&rememberChallenge{}).Where("remembered_id = ?", id).Order("created_at DESC, challenge_hash DESC").
			Pluck("challenge_hash", &open).Error; err != nil {
			return err
		}
		if len(open) > maxOpenChallenges {
			return tx.Where("challenge_hash IN ?", open[maxOpenChallenges:]).Delete(&rememberChallenge{}).Error
		}
		return nil
	})
	out.Challenge = challenge
	return out, err
}

// Resumed is the answer to a posted resume: Next (ResumeDone with the session's Cookie,
// ResumeStepUp, ResumePassword with Flow, ResumeStale, ResumeLogin), and whether the remembered
// cookie is to be cleared (Clear) or renewed (on ResumeDone).
type Resumed struct {
	Next   int
	Cookie string
	Flow   Outcome
	Clear  bool
}

// SignatureNone is what the resume page's script posts when the browser holds no key.
const SignatureNone = "nokey"

// Resume takes a posted resume of the browser's remembered sign-in for the accepted return target
// ret (design.md Decision 5): the challenge is used up before the signature is looked at. No
// signature leads to the password page and keeps the remembered sign-in; nokey or one that does not
// verify ends it, and leads there too. After a verifying one, the posted device value
// (requester.Device) must match the row and the client address's network must be known; otherwise
// (a mismatch, known-browser design.md) the remembered sign-in ends, remember.mismatch is recorded,
// the user is mailed, and the password page follows. Then the session for ret's application is made
// (Decision 9), unless the browser holds a valid one of the remembered user for it. A refusal by the
// count is a *ThrottledError.
func (s *Service) Resume(ctx context.Context, requester Requester, cookie, challenge, signature, ret string) (Resumed, error) {
	if wait, _ := s.throttle.Rate("resume:"+AddrKey(requester.Addr), ResumeRate, time.Minute, s.now()); wait > 0 {
		s.count(stepResume, "throttled")
		return Resumed{}, &ThrottledError{wait}
	}
	if requester.Remembered == nil {
		return Resumed{Next: ResumeLogin, Clear: true}, nil
	}
	id := *requester.Remembered
	if challenge == "" || len(challenge) > 64 {
		return Resumed{Next: ResumeStale}, nil
	}
	gdb := s.db.WithContext(ctx)
	res := gdb.Where("challenge_hash = ? AND remembered_id = ? AND return_hash = ? AND expires_at > ?",
		tokenHash(challenge), id, tokenHash(ret), s.ts()).Delete(&rememberChallenge{})
	if res.Error != nil {
		return Resumed{}, res.Error
	}
	if res.RowsAffected != 1 {
		return Resumed{Next: ResumeStale}, nil
	}
	v, err := s.Remembered(ctx, &id)
	if err != nil {
		return Resumed{}, err
	}
	if v == nil {
		return Resumed{Next: ResumeLogin, Clear: true}, nil
	}
	toPassword := func(clear bool) (Resumed, error) {
		flow, err := s.startFlow(ctx, v.User.Username, ret, requester, "", uuid.Nil)
		var th *ThrottledError
		if errors.As(err, &th) {
			err = nil // the page asks again; nothing else ends
		}
		return Resumed{Next: ResumePassword, Flow: flow, Clear: clear}, err
	}
	// What the page decided may have changed since: an email no longer verified, My profile's
	// floor raised. Then the password page, the row kept (design.md Decision 7).
	if !v.Resumable {
		return toPassword(false)
	}
	if short, err := s.shortOfProfileFloor(ctx, v, ret); err != nil {
		return Resumed{}, err
	} else if short {
		return toPassword(false)
	}
	if signature == "" {
		return toPassword(false)
	}
	var sig []byte
	if signature != SignatureNone && len(signature) <= 2*signatureBytes {
		sig, _ = base64.RawURLEncoding.DecodeString(signature)
	}
	pub, err := ParseBrowserKey(v.Row.PublicKey)
	if err != nil || !verifyBrowserSignature(pub, challenge, id, sig) {
		err := gdb.Transaction(func(tx *gorm.DB) error {
			if err := tx.Where("id = ?", id).Delete(&Remembered{}).Error; err != nil {
				return err
			}
			return s.dir.Record(tx, directory.Anonymous, "remember.forget", v.User.ID, directory.KindUser, nil, map[string]any{"via": "signature"})
		})
		if err != nil {
			return Resumed{}, err
		}
		s.count(stepResume, "failure")
		return toPassword(true)
	}
	// Only a holder of the browser key gets here, so a stolen cookie alone cannot make the mail fire
	// (known-browser design.md).
	if check, err := s.mismatch(gdb, v.Row, requester); err != nil {
		return Resumed{}, err
	} else if check != "" {
		ended := false
		err := gdb.Transaction(func(tx *gorm.DB) error {
			res := tx.Where("id = ?", id).Delete(&Remembered{})
			if res.Error != nil || res.RowsAffected == 0 {
				return res.Error
			}
			ended = true
			return s.dir.Record(tx, directory.Anonymous, "remember.mismatch", v.User.ID, directory.KindUser, nil, map[string]any{"check": check})
		})
		if err != nil {
			return Resumed{}, err
		}
		if ended {
			s.count(stepResume, "mismatch")
			s.mailUser(v.User, mail.RememberEnded, map[string]string{
				"Browser": describeUserAgent(v.Row.UserAgent), "Made": mailTime(v.Row.CreatedAt), "At": mailTime(s.now()),
			})
		}
		return toPassword(true)
	}
	// No proof time: a recent proof stays with the application it was given for (design.md
	// Decision 10); after a resume "Confirm it's you" asks.
	m := methods{AMR: v.Row.AMR, Factors: v.Row.Factors}
	row := v.Row
	in, err := s.completeLogin(ctx, v.User, "", m, v.Row.AuthTime, ret, requester, cookie, nil, rememberOpts{resume: &row})
	switch {
	case errors.Is(err, errResumeStepUp):
		return Resumed{Next: ResumeStepUp}, nil
	case errors.Is(err, errResumeGone):
		return Resumed{Next: ResumeLogin, Clear: true}, nil
	case err != nil:
		return Resumed{}, err
	}
	return Resumed{Next: ResumeDone, Cookie: in.Cookie}, nil
}

// Forgotten is what forgetting the browser's remembered sign-in ended: its user's sessions in this
// browser, which the caller ends with their grants (oidc.Service.EndSession).
type Forgotten struct {
	UserID   uuid.UUID
	Sessions []uuid.UUID
}

// Forget ends the browser's remembered sign-in (requester.Remembered), recorded as remember.forget
// with via (page or profile), and returns its user's sessions that the browser of cookie holds, for
// the caller to end (design.md Decision 8). Without a remembered sign-in it ends nothing.
func (s *Service) Forget(ctx context.Context, requester Requester, cookie, via string) (Forgotten, error) {
	if requester.Remembered == nil {
		return Forgotten{}, nil
	}
	var out Forgotten
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []Remembered
		if err := tx.Where("id = ?", *requester.Remembered).Limit(1).Find(&rows).Error; err != nil || len(rows) == 0 {
			return err
		}
		out.UserID = rows[0].UserID
		if err := tx.Where("id = ?", rows[0].ID).Delete(&Remembered{}).Error; err != nil {
			return err
		}
		if th := cookieHash(cookie); th != "" {
			if err := tx.Model(&Session{}).Where("token_hash = ? AND user_id = ?", th, out.UserID).Pluck("id", &out.Sessions).Error; err != nil {
				return err
			}
		}
		// The user, read in this transaction: one deleted meanwhile took the row with it, and
		// there is nobody to record it for.
		u, err := directory.LoadUser(tx, out.UserID)
		if errors.Is(err, directory.ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		return s.dir.Record(tx, actorOf(u), "remember.forget", u.ID, directory.KindUser, nil, map[string]any{"via": via})
	})
	return out, err
}

// ForgetByID ends the user's remembered sign-in id from My profile (another browser's); another
// user's id ends nothing. It reports whether one ended.
func (s *Service) ForgetByID(ctx context.Context, u directory.User, id uuid.UUID) (bool, error) {
	ended := false
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Where("id = ? AND user_id = ?", id, u.ID).Delete(&Remembered{})
		if res.Error != nil || res.RowsAffected == 0 {
			return res.Error
		}
		ended = true
		return s.dir.Record(tx, actorOf(u), "remember.forget", u.ID, directory.KindUser, nil, map[string]any{"via": "profile"})
	})
	return ended, err
}

// mismatch is which check a resume of row fails after its signature verified: "device" (the posted
// device value is missing, malformed or another), "network" (the client address's network is not
// one of the user's known networks), "both", or "" for none.
func (s *Service) mismatch(gdb *gorm.DB, row Remembered, requester Requester) (string, error) {
	device := !s.deviceMatches(row, requester.Device)
	known, err := s.networkKnown(gdb, row.UserID, requester.Addr)
	if err != nil {
		return "", err
	}
	switch {
	case device && !known:
		return "both", nil
	case device:
		return "device", nil
	case !known:
		return "network", nil
	}
	return "", nil
}

// endRemembered deletes the user's remembered sign-ins but keep (nil: all), inside tx.
func endRemembered(tx *gorm.DB, userID uuid.UUID, keep *uuid.UUID) error {
	q := tx.Where("user_id = ?", userID)
	if keep != nil {
		q = q.Where("id <> ?", *keep)
	}
	return q.Delete(&Remembered{}).Error
}

// purgeRemembered deletes remembered sign-ins past their end or of inactive or expired users,
// expired challenges, and known networks unused for NetworkTTL.
func (s *Service) purgeRemembered(gdb *gorm.DB, now time.Time) (int64, error) {
	now = db.UTC(now)
	var n int64
	res := gdb.Where("expires_at < ?", now).Delete(&rememberChallenge{})
	if res.Error != nil {
		return n, res.Error
	}
	n += res.RowsAffected
	res = gdb.Where("last_used_at <= ?", now.Add(-NetworkTTL)).Delete(&knownNetwork{})
	if res.Error != nil {
		return n, res.Error
	}
	n += res.RowsAffected
	res = gdb.Where("expires_at <= ?", now).Delete(&Remembered{})
	if res.Error != nil {
		return n, res.Error
	}
	n += res.RowsAffected
	active, args := directory.ActiveUser("o", now)
	res = gdb.Where("user_id IN (SELECT o.id FROM directory_objects o WHERE o.kind = ? AND NOT "+active+")",
		append([]any{directory.KindUserN}, args...)...).Delete(&Remembered{})
	if res.Error != nil {
		return n, res.Error
	}
	return n + res.RowsAffected, nil
}

// Browsers and systems of a user agent, as My profile names them (user-agent.ts), in the order they
// are tried: Edge's string also says Chrome, Chrome's also says Safari; Android's also says Linux,
// iOS's also says Mac OS X.
var (
	uaBrowsers = []struct{ re, name string }{
		{"Edg/", "Edge"}, {"EdgA/", "Edge"}, {"EdgiOS/", "Edge"}, {"OPR/", "Opera"}, {"Firefox/", "Firefox"},
		{"Chrome/", "Chrome"}, {"Safari/", "Safari"},
	}
	uaSystems = []struct{ re, name string }{
		{"Windows", "Windows"}, {"Android", "Android"}, {"iPhone", "iPhone"}, {"iPad", "iPad"},
		{"Mac OS X", "macOS"}, {"CrOS", "ChromeOS"}, {"Linux", "Linux"},
	}
)

// describeUserAgent is the browser and system of a user agent in words, without versions: "Firefox
// on Linux"; "a browser" for one not recognised.
func describeUserAgent(ua string) string {
	browser, system := "a browser", ""
	for _, b := range uaBrowsers {
		if strings.Contains(ua, b.re) {
			browser = b.name
			break
		}
	}
	for _, o := range uaSystems {
		if strings.Contains(ua, o.re) {
			system = o.name
			break
		}
	}
	if system == "" {
		return browser
	}
	return browser + " on " + system
}

// mailTime is a time as a mail states it: "12 December 2026, 08:30 UTC".
func mailTime(t time.Time) string { return t.UTC().Format("2 January 2006, 15:04 UTC") }
