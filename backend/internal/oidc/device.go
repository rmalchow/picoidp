package oidc

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"net/http"
	"net/netip"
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

// The device authorization grant (RFC 8628, device-code design.md): a device without a browser
// asks for a device code and a user code, the user enters the user code at /device in a browser,
// signs in there and allows, and the device polls the token endpoint with the device code.

const (
	// DeviceTTL is how long a device authorization waits for its answer and its first tokens.
	DeviceTTL = 10 * time.Minute
	// DeviceInterval is the least time between two polls of one device code.
	DeviceInterval = 5 * time.Second
	// devicePurgeAfter is how long after its expiry a device authorization is kept (Decision 12).
	devicePurgeAfter = time.Hour
)

// UserCodeAlphabet is the user code's letters: the consonants without Y (RFC 8628 section 6.1).
const UserCodeAlphabet = "BCDFGHJKLMNPQRSTVWXZ"

// userCodeLen is the number of letters of a user code.
const userCodeLen = 8

// The states of a device authorization.
const (
	devicePending  = "pending"
	deviceApproved = "approved"
	deviceDenied   = "denied"
)

// deviceAuthorization is one device authorization: its codes and the browser that entered its user
// code only as hashes (device-code design.md Decision 4).
type deviceAuthorization struct {
	ID             uuid.UUID  `gorm:"column:id;primaryKey"`
	ClientID       uuid.UUID  `gorm:"column:client_id"`
	DeviceCodeHash string     `gorm:"column:device_code_hash"`
	UserCodeHash   string     `gorm:"column:user_code_hash"`
	BrowserHash    *string    `gorm:"column:browser_hash"`
	Scope          string     `gorm:"column:scope"`
	Status         string     `gorm:"column:status"`
	PolledAt       *time.Time `gorm:"column:polled_at"`
	CreatedAt      time.Time  `gorm:"column:created_at"`
	ExpiresAt      time.Time  `gorm:"column:expires_at"`
}

func (deviceAuthorization) TableName() string { return "device_authorizations" }

// newUserCode draws a user code, normalised (8 letters, no dash).
func newUserCode() string {
	b := make([]byte, 0, userCodeLen)
	buf := make([]byte, 1)
	for len(b) < userCodeLen {
		_, _ = rand.Read(buf)
		// 240 is the largest multiple of 20 a byte holds: no letter is likelier than another.
		if buf[0] < 240 {
			b = append(b, UserCodeAlphabet[int(buf[0])%len(UserCodeAlphabet)])
		}
	}
	return string(b)
}

// ShowUserCode is a normalised user code as shown: two groups of four joined by a dash.
func ShowUserCode(code string) string { return code[:4] + "-" + code[4:] }

// NormUserCode is an entered user code normalised: upper case, without white space and dashes; ok
// only when that is 8 letters of the alphabet, else the entry is malformed and can be no code.
func NormUserCode(entry string) (string, bool) {
	code := strings.Map(func(r rune) rune {
		if r == '-' || r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			return -1
		}
		return r
	}, strings.ToUpper(entry))
	if len(code) != userCodeLen || strings.Trim(code, UserCodeAlphabet) != "" {
		return "", false
	}
	return code, true
}

// deviceResponse is the device authorization endpoint's answer.
type deviceResponse struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete"`
	ExpiresIn               int    `json:"expires_in"`
	Interval                int    `json:"interval"`
}

// clientAddr is a request's client address as the pages resolve it, the peer without ClientAddr.
func (s *Service) clientAddr(r *http.Request) netip.Addr {
	if s.ClientAddr != nil {
		return s.ClientAddr(r)
	}
	ap, _ := netip.ParseAddrPort(r.RemoteAddr)
	return ap.Addr()
}

// handleDeviceAuthorization is POST /oauth2/device_authorization (device-code design.md Decision 5).
func (s *Service) handleDeviceAuthorization(w http.ResponseWriter, r *http.Request) {
	const what = "device authorization refused"
	if wait, first := s.auth.DeviceAuthorizationAdmitted(s.clientAddr(r)); wait > 0 {
		err := &protoError{status: http.StatusTooManyRequests, code: "slow_down", desc: "too many device authorizations from this address"}
		if first {
			s.refused(r.Context(), what, directory.Client{}, nil, err)
		}
		w.Header().Set("Retry-After", strconv.Itoa(int((wait+time.Second-1)/time.Second)))
		s.answer(w, r, err)
		return
	}
	var c directory.Client
	f, err := form(w, r)
	if err == nil {
		c, err = s.authenticate(r.Context(), r, f)
	}
	var resp deviceResponse
	if err == nil {
		resp, err = s.deviceAuthorize(r.Context(), c, f)
	}
	if err != nil {
		s.refused(r.Context(), what, c, f, err)
		s.answer(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// deviceAuthorize starts a device authorization for the authenticated client c.
func (s *Service) deviceAuthorize(ctx context.Context, c directory.Client, f url.Values) (deviceResponse, error) {
	// The built-in admin client by its id, whatever its grant types: its sessions need a proof the
	// device flow has no place for.
	if c.ID == directory.AdminClientID || !c.Allows(directory.GrantDeviceCode) {
		return deviceResponse{}, badRequest("unauthorized_client", "the client may not use the device grant")
	}
	scopes := filterScopes(c, f.Get("scope"))
	if !slices.Contains(scopes, "openid") {
		return deviceResponse{}, badRequest("invalid_scope", "scope must include openid")
	}
	deviceCode := kek.Token()
	now := s.ts()
	row := deviceAuthorization{ClientID: c.ID, DeviceCodeHash: kek.Hash(deviceCode), Scope: strings.Join(scopes, " "),
		Status: devicePending, CreatedAt: now, ExpiresAt: now.Add(DeviceTTL)}
	// A user code already held by a row (expired rows keep theirs until the purge) is drawn again.
	var userCode string
	for try := 0; ; try++ {
		userCode = newUserCode()
		row.ID, row.UserCodeHash = uuid.Must(uuid.NewV7()), kek.Hash(userCode)
		err := s.db.WithContext(ctx).Create(&row).Error
		if err == nil {
			break
		}
		if !errors.Is(err, gorm.ErrDuplicatedKey) || try == 2 {
			return deviceResponse{}, err
		}
	}
	shown := ShowUserCode(userCode)
	return deviceResponse{
		DeviceCode: deviceCode, UserCode: shown,
		VerificationURI:         s.issuer + "/device",
		VerificationURIComplete: s.issuer + "/device?" + url.Values{"user_code": {shown}}.Encode(),
		ExpiresIn:               int(DeviceTTL / time.Second), Interval: int(DeviceInterval / time.Second),
	}, nil
}

// deviceToken answers a poll with a device code (device-code design.md Decision 7).
func (s *Service) deviceToken(ctx context.Context, c directory.Client, f url.Values) (tokenResponse, error) {
	gdb := s.db.WithContext(ctx)
	dc := f.Get("device_code")
	var rows []deviceAuthorization
	if err := gdb.Where("device_code_hash = ?", kek.Hash(dc)).Limit(1).Find(&rows).Error; err != nil {
		return tokenResponse{}, err
	}
	if dc == "" || len(rows) == 0 || rows[0].ClientID != c.ID {
		return tokenResponse{}, invalidGrant("unknown device code")
	}
	row := rows[0]
	now := s.ts()
	if !now.Before(row.ExpiresAt) {
		return tokenResponse{}, badRequest("expired_token", "the device code has expired")
	}
	// One statement: within any interval one poll passes, across replicas and pollers.
	res := gdb.Model(&deviceAuthorization{}).Where("id = ? AND (polled_at IS NULL OR polled_at <= ?)", row.ID, now.Add(-DeviceInterval)).
		Update("polled_at", now)
	if res.Error != nil {
		return tokenResponse{}, res.Error
	}
	if res.RowsAffected != 1 {
		return tokenResponse{}, badRequest("slow_down", "polled too often")
	}
	switch row.Status {
	case devicePending:
		return tokenResponse{}, badRequest("authorization_pending", "the user has not answered yet")
	case deviceDenied:
		return tokenResponse{}, badRequest("access_denied", "the user denied the sign-in")
	}
	var gs []grant
	if err := gdb.Where("code_hash = ?", row.DeviceCodeHash).Limit(1).Find(&gs).Error; err != nil {
		return tokenResponse{}, err
	}
	if len(gs) == 0 {
		return tokenResponse{}, invalidGrant("the sign-in has ended")
	}
	g := gs[0]
	if g.CodeUsedAt != nil || g.ClientID != c.ID || !now.Before(g.ExpiresAt) {
		// Tokens are issued once: a second poll may be a copied device code.
		return tokenResponse{}, s.revoke(ctx, c, g, invalidGrant("the device code was already used"))
	}
	return s.redeem(ctx, c, g, now)
}

// DeviceByUserCode finds the pending, unexpired device authorization of the normalised user code
// code and binds it to the browser whose device cookie hashes to browserHash; ok is false for none.
func (s *Service) DeviceByUserCode(ctx context.Context, code, browserHash string) (id uuid.UUID, ok bool, err error) {
	gdb := s.db.WithContext(ctx)
	now := s.ts()
	var rows []deviceAuthorization
	if err := gdb.Where("user_code_hash = ? AND status = ? AND expires_at > ?", kek.Hash(code), devicePending, now).Limit(1).Find(&rows).Error; err != nil || len(rows) == 0 {
		return uuid.Nil, false, err
	}
	done, err := consume(gdb.Model(&deviceAuthorization{}).Where("id = ? AND status = ?", rows[0].ID, devicePending).
		Update("browser_hash", browserHash))
	if err != nil || !done {
		return uuid.Nil, false, err
	}
	return rows[0].ID, true, nil
}

// DeviceClient is the client of the device authorization id while it exists and has not expired:
// the application a return target /device/confirm?id=… continues.
func (s *Service) DeviceClient(ctx context.Context, id uuid.UUID) (directory.Client, bool, error) {
	var rows []deviceAuthorization
	if err := s.db.WithContext(ctx).Where("id = ? AND expires_at > ?", id, s.ts()).Limit(1).Find(&rows).Error; err != nil || len(rows) == 0 {
		return directory.Client{}, false, err
	}
	c, err := s.dir.Client(ctx, rows[0].ClientID)
	if errors.Is(err, directory.ErrNotFound) || (err == nil && c.ID == directory.AdminClientID) {
		return directory.Client{}, false, nil
	}
	return c, err == nil, err
}

// DeviceTarget is the return target of the confirmation of device authorization id.
func DeviceTarget(id uuid.UUID) string { return "/device/confirm?id=" + id.String() }

// DeviceOutcome is what the confirmation page does.
type DeviceOutcome int

const (
	// DeviceElsewhere: the browser is not the one that entered the code; 303 to /device.
	DeviceElsewhere DeviceOutcome = iota
	// DeviceGone: unknown, expired, already answered, or the client no longer allows the grant.
	DeviceGone
	// DeviceUnmeetable: the client's requirement can be met by nothing; DeviceResult.ClientName.
	DeviceUnmeetable
	// DeviceJudged: the sign-in, step-up, enrolment or gate answer in DeviceResult.Result, as for an
	// authorization request.
	DeviceJudged
	// DeviceConfirm: the confirmation page, for DeviceResult's client, scopes and session.
	DeviceConfirm
	// DeviceRetry: a stale form token of the session the page was shown to; 303 back to the page.
	DeviceRetry
	// DeviceDone: allowed; the device's next poll gets its tokens.
	DeviceDone
	// DeviceCancelled: denied.
	DeviceCancelled
)

// DeviceResult is the decision about a device confirmation.
type DeviceResult struct {
	Outcome    DeviceOutcome
	Result     Result // DeviceJudged
	ClientName string
	Scopes     []string // DeviceConfirm: the effective scopes the page shows
	Session    uuid.UUID
	user       directory.User
	client     directory.Client
	row        deviceAuthorization
	sess       *auth.Session
}

// deviceBound reads device authorization id when the browser whose device cookie hashes to
// browserHash is the one bound to it.
func (s *Service) deviceBound(ctx context.Context, id uuid.UUID, browserHash string) (deviceAuthorization, bool, error) {
	var rows []deviceAuthorization
	if err := s.db.WithContext(ctx).Where("id = ?", id).Limit(1).Find(&rows).Error; err != nil || len(rows) == 0 {
		return deviceAuthorization{}, false, err
	}
	row := rows[0]
	if browserHash == "" || row.BrowserHash == nil || subtle.ConstantTimeCompare([]byte(*row.BrowserHash), []byte(browserHash)) != 1 {
		return deviceAuthorization{}, false, nil
	}
	return row, true, nil
}

// Device decides GET /device/confirm?id=… (device-code design.md Decision 6): the browser binding,
// the row, the client's requirement, then the browser's session for the client as an authorization
// request judges it, else the confirmation page. sessionFor is as for Authorize.
func (s *Service) Device(ctx context.Context, id uuid.UUID, browserHash string, sessionFor func(app string) (*auth.Session, error)) (DeviceResult, error) {
	row, ok, err := s.deviceBound(ctx, id, browserHash)
	if err != nil || !ok {
		return DeviceResult{Outcome: DeviceElsewhere}, err
	}
	return s.judgeDevice(ctx, row, sessionFor)
}

// judgeDevice is Device after the binding.
func (s *Service) judgeDevice(ctx context.Context, row deviceAuthorization, sessionFor func(app string) (*auth.Session, error)) (DeviceResult, error) {
	now := s.now()
	if row.Status != devicePending || !s.ts().Before(row.ExpiresAt) {
		return DeviceResult{Outcome: DeviceGone}, nil
	}
	c, err := s.dir.Client(ctx, row.ClientID)
	if errors.Is(err, directory.ErrNotFound) {
		return DeviceResult{Outcome: DeviceGone}, nil
	} else if err != nil {
		return DeviceResult{}, err
	}
	if c.ID == directory.AdminClientID || !c.Allows(directory.GrantDeviceCode) {
		return DeviceResult{Outcome: DeviceGone}, nil
	}
	pol, err := s.dir.Policy(ctx)
	if err != nil {
		return DeviceResult{}, err
	}
	req := requirementFor(pol, c)
	if req.Unmeetable() {
		return DeviceResult{Outcome: DeviceUnmeetable, ClientName: c.Name}, nil
	}
	sess, err := sessionFor(c.ID.String())
	if err != nil {
		return DeviceResult{}, err
	}
	// A session made with a passkey alone that the requirement does not accept signs in again.
	forced := sess != nil && sess.Factors.Has(directory.FactorPasskeyAlone) && !req.PasskeyAlone
	target := DeviceTarget(row.ID)
	stop, u, err := s.signInStep(ctx, c, sess, req, forced, target, target, now)
	if err != nil {
		return DeviceResult{}, err
	}
	if stop != nil {
		return DeviceResult{Outcome: DeviceJudged, Result: *stop, ClientName: c.Name}, nil
	}
	// The scope as the client stands now (Decision 9): offline_access goes with refresh_token.
	row.Scope = strings.Join(filterScopes(c, row.Scope), " ")
	return DeviceResult{Outcome: DeviceConfirm, ClientName: c.Name, Scopes: EffectiveScopes(c, row.Scope), Session: sess.ID,
		user: u, client: c, row: row, sess: sess}, nil
}

// errDeviceGone rolls back an approval whose row is no longer pending.
var errDeviceGone = errors.New("oidc: device authorization no longer pending")

// DeviceAnswer judges a post of the confirmation page (device-code design.md Decisions 6, 9): the
// binding as for Device; a session for the client other than shown → ErrConsentForm; a form token
// that does not match (csrfOK false) → DeviceRetry while the session is still shown, else
// ErrConsentForm. Deny ends a pending row (DeviceCancelled; DeviceGone when it no longer was);
// Allow judges again as Device, then approves in one transaction, storing the consent of the
// scopes the page showed (shownScopes) for a client that asks.
func (s *Service) DeviceAnswer(ctx context.Context, id uuid.UUID, browserHash string, csrfOK bool, sessionFor func(app string) (*auth.Session, error),
	shown uuid.UUID, shownScopes []string, allow bool) (DeviceResult, error) {
	row, ok, err := s.deviceBound(ctx, id, browserHash)
	if err != nil || !ok {
		return DeviceResult{Outcome: DeviceElsewhere}, err
	}
	sess, err := sessionFor(row.ClientID.String())
	if err != nil {
		return DeviceResult{}, err
	}
	if sess != nil && sess.ID != shown {
		return DeviceResult{}, ErrConsentForm
	}
	if !csrfOK {
		if sess == nil {
			return DeviceResult{}, ErrConsentForm
		}
		return DeviceResult{Outcome: DeviceRetry}, nil
	}
	now := s.ts()
	gdb := s.db.WithContext(ctx)
	if !allow {
		done, err := consume(gdb.Model(&deviceAuthorization{}).Where("id = ? AND status = ? AND expires_at > ?", row.ID, devicePending, now).
			Update("status", deviceDenied))
		if err != nil {
			return DeviceResult{}, err
		}
		if !done {
			return DeviceResult{Outcome: DeviceGone}, nil
		}
		return DeviceResult{Outcome: DeviceCancelled}, nil
	}
	res, err := s.judgeDevice(ctx, row, sessionFor)
	if err != nil || res.Outcome != DeviceConfirm {
		return res, err
	}
	err = s.approveDevice(ctx, res, shownScopes, now)
	switch {
	case errors.Is(err, errDeviceGone):
		return DeviceResult{Outcome: DeviceGone}, nil
	case errors.Is(err, errNotCovered):
		return res, nil // a scope was added while the page was open: the page again
	case err != nil:
		return DeviceResult{}, err
	}
	return DeviceResult{Outcome: DeviceDone, ClientName: res.ClientName}, nil
}

// approveDevice is the approval transaction (device-code design.md Decision 9): the row approved
// while pending and unexpired, the consent stored for a client that asks, the grant of the
// browser's session holding the device code's hash as its code, and device.approve recorded.
func (s *Service) approveDevice(ctx context.Context, res DeviceResult, shownScopes []string, now time.Time) error {
	c, row, sess, u := res.client, res.row, res.sess, res.user
	actor := directory.Actor{ID: u.ID, Name: u.Username}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// The person's row lock first: a bulk end of their device sign-ins waits for this approval, and
		// either counts it or leaves it (device-sign-ins design.md, "A sign-in approved at the same moment").
		if err := auth.LockUser(tx, u.ID); err != nil {
			return err
		}
		done, err := consume(tx.Model(&deviceAuthorization{}).Where("id = ? AND status = ? AND expires_at > ?", row.ID, devicePending, now).
			Update("status", deviceApproved))
		if err != nil {
			return err
		}
		if !done {
			return errDeviceGone
		}
		if asksConsent(c) {
			// Only what the page could have shown: the effective scopes.
			var store []string
			for _, sc := range shownScopes {
				if slices.Contains(res.Scopes, sc) {
					store = append(store, sc)
				}
			}
			union, _, err := s.dir.StoreConsent(tx, actor, u.ID, c.ID, store)
			if err != nil {
				return err
			}
			if !covers(union, res.Scopes) {
				return errNotCovered
			}
		}
		g := grant{
			ID: uuid.Must(uuid.NewV7()), ClientID: c.ID, UserID: sess.UserID, SessionID: sess.ID, Scope: row.Scope,
			CodeHash: row.DeviceCodeHash, AuthTime: db.UTC(sess.AuthTime), AMR: sess.AMR, Factors: sess.Factors,
			ExpiresAt: row.ExpiresAt, MaxExpiresAt: row.ExpiresAt, CreatedAt: now, UpdatedAt: now, Device: true,
		}
		if err := tx.Create(&g).Error; err != nil {
			return err
		}
		related := c.ID
		return s.dir.Record(tx, actor, "device.approve", u.ID, directory.KindUser, &related, map[string]any{"scope": row.Scope})
	})
}

// purgeDevices deletes the device authorizations expired more than an hour ago.
func (s *Service) purgeDevices(gdb *gorm.DB, now time.Time) error {
	return gdb.Where("expires_at <= ?", db.UTC(now.Add(-devicePurgeAfter))).Delete(&deviceAuthorization{}).Error
}

// deviceWaiting reports a refusal that is the normal state of a waiting device, logged at Debug.
func deviceWaiting(f url.Values, pe *protoError) bool {
	return f.Get("grant_type") == directory.GrantDeviceCode && (pe.code == "authorization_pending" || pe.code == "slow_down")
}
