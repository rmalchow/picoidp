package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
	"gitlab.rand0m.me/share/idp/backend/internal/mail"
)

// VerifyTTL is how long a pending verification waits for its code or link, and how long a
// code-and-link pair is valid (email-verification design.md Decision 4).
const VerifyTTL = 30 * time.Minute

const verifyPurpose = "email-pending"

// verifyState is the content of the sealed pending verification (email-verification design.md
// Decision 3): the sign-in that passed every gate but the address.
type verifyState struct {
	User uuid.UUID `json:"user"`
	FP   []byte    `json:"fp,omitempty"` // SHA-256 of the verified password hash; empty after a passkey alone
	AMR  string    `json:"amr"`
	// Passkeys are the kinds of the sign-in's passkey answers (passkey-matrix design.md Decision 7).
	Passkeys string    `json:"passkeys,omitempty"`
	At       time.Time `json:"at"` // when the sign-in's last factor was checked
	Return   string    `json:"return"`
}

// PendingVerify is an open pending verification, for the email verification page.
type PendingVerify struct {
	Email  string // masked
	Return string
}

// VerifyLinkResult is a confirmed verification link: the session's cookie and return target
// when it completed the browser's pending verification; otherwise, Return is that of the
// browser's pending verification of the same user ("" if none).
type VerifyLinkResult struct {
	Cookie string
	Return string
}

// MaskEmail shows the first character of the local part and the whole domain:
// bob@example.org → b***@example.org (Decision 13).
func MaskEmail(email string) string {
	at := strings.LastIndex(email, "@")
	if at <= 0 {
		return "***"
	}
	local := []rune(email[:at])
	return string(local[0]) + "***" + email[at:]
}

// finish ends a sign-in that passed every factor: a session for a user whose email is verified;
// otherwise the email verification step, a sealed pending verification and a code-and-link
// mail (Decision 3). The authentication time is now.
func (s *Service) finish(ctx context.Context, u directory.User, fp *[32]byte, m methods, ret string, requester Requester, prevCookie string) (Outcome, error) {
	now := s.ts()
	if u.EmailVerified {
		cookie, err := s.completeLogin(ctx, u, fp, m, now, requester, prevCookie)
		return Outcome{Cookie: cookie}, err
	}
	st := verifyState{User: u.ID, AMR: m.AMR, Passkeys: m.Passkeys, At: now, Return: ret}
	if fp != nil {
		st.FP = fp[:]
	}
	v, err := s.cfg.Keys.Seal(verifyPurpose, st, VerifyTTL)
	if err != nil {
		return Outcome{}, err
	}
	s.issueVerification(u)
	return Outcome{Verify: v}, nil
}

// openVerify opens a pending verification and checks that it is younger than VerifyTTL, that its
// user is still active, and, after a password, that their password is unchanged.
func (s *Service) openVerify(ctx context.Context, token string) (verifyState, directory.User, error) {
	var st verifyState
	if token == "" || s.cfg.Keys.Open(verifyPurpose, token, &st) != nil || (st.FP != nil && len(st.FP) != sha256.Size) {
		return st, directory.User{}, ErrPendingInvalid
	}
	if !s.now().Before(st.At.Add(VerifyTTL)) {
		return st, directory.User{}, ErrPendingInvalid
	}
	u, err := s.dir.User(ctx, st.User)
	if errors.Is(err, directory.ErrNotFound) {
		return st, u, ErrPendingInvalid
	} else if err != nil {
		return st, u, err
	}
	if !u.Active(s.now()) {
		return st, u, ErrPendingInvalid
	}
	if st.FP != nil {
		h, err := storedHash(s.db.WithContext(ctx), u.ID)
		if err != nil {
			return st, u, err
		}
		if fp := sha256.Sum256([]byte(h)); string(fp[:]) != string(st.FP) {
			return st, u, ErrPendingInvalid
		}
	}
	return st, u, nil
}

// completeVerify creates the session of an opened pending verification, with the methods and
// authentication time of the sign-in it holds.
func (s *Service) completeVerify(ctx context.Context, st verifyState, u directory.User, requester Requester, prevCookie string) (string, error) {
	var fp *[32]byte
	if st.FP != nil {
		f := [32]byte(st.FP)
		fp = &f
	}
	cookie, err := s.completeLogin(ctx, u, fp, methods{AMR: st.AMR, Passkeys: st.Passkeys}, st.At, requester, prevCookie)
	// errNoKind: a passkey sign-in sealed before passkey-matrix, without the passkey's kind; it
	// signs in again rather than become a session judged by its methods alone.
	if errors.Is(err, ErrBadCredentials) || errors.Is(err, errNoKind) {
		return "", ErrPendingInvalid
	}
	return cookie, err
}

// PendingVerification describes a pending verification for its page.
func (s *Service) PendingVerification(ctx context.Context, pending string) (PendingVerify, error) {
	st, u, err := s.openVerify(ctx, pending)
	if err != nil {
		return PendingVerify{}, err
	}
	return PendingVerify{Email: MaskEmail(u.Email), Return: st.Return}, nil
}

// ResendVerification sends a new code-and-link mail for a pending verification, under the
// one-mail-per-minute rule. A user verified meanwhile is sent nothing.
func (s *Service) ResendVerification(ctx context.Context, pending string) error {
	_, u, err := s.openVerify(ctx, pending)
	if err != nil {
		return err
	}
	if !u.EmailVerified {
		s.issueVerification(u)
	}
	return nil
}

// VerifyCode completes a pending verification with the emailed code (Decisions 3, 4): a user
// verified meanwhile completes without one; an empty code is ErrWrongCode before the throttle;
// a wrong one is ErrWrongCode, counted on the user's email-code count and the client address.
// It returns the new session's cookie and the return target.
func (s *Service) VerifyCode(ctx context.Context, pending, code string, requester Requester, prevCookie string) (cookie, ret string, err error) {
	st, u, err := s.openVerify(ctx, pending)
	if err != nil {
		return "", "", err
	}
	if !u.EmailVerified {
		code = strings.TrimSpace(code)
		if code == "" {
			return "", "", ErrWrongCode
		}
		acct, addr := "mfa:email:"+u.ID.String(), AddrKey(requester.Addr)
		if err := s.admit(ctx, stepEmailCode, acct, addr, userOf(u)); err != nil {
			return "", "", err
		}
		if utf8.RuneCountInString(code) > maxCode {
			s.failed(ctx, stepEmailCode, &u, nil)
			return "", "", ErrWrongCode // counted; no HMAC, no query
		}
		ok := false
		err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var rows []emailVerification
			if err := tx.Where("user_id = ? AND expires_at > ?", u.ID, s.ts()).Limit(1).Find(&rows).Error; err != nil {
				return err
			}
			if len(rows) == 0 || rows[0].Email != u.Email ||
				subtle.ConstantTimeCompare([]byte(rows[0].CodeHash), []byte(s.emailCodeHash(u.ID, code))) != 1 {
				return nil
			}
			res := tx.Where("id = ?", rows[0].ID).Delete(&emailVerification{})
			if res.Error != nil || res.RowsAffected != 1 {
				return res.Error
			}
			ok = true
			return s.markVerified(tx, u.ID, rows[0].Email, "code")
		})
		if err != nil {
			return "", "", err
		}
		if !ok {
			s.failed(ctx, stepEmailCode, &u, nil)
			return "", "", ErrWrongCode
		}
		s.throttle.Succeeded(acct, addr)
		s.count(stepEmailCode, "success")
	}
	cookie, err = s.completeVerify(ctx, st, u, requester, prevCookie)
	return cookie, st.Return, err
}

// validVerification finds the pending verification of token whose user is active and still has
// the address it was mailed to.
func (s *Service) validVerification(tx *gorm.DB, token string) (emailVerification, directory.User, error) {
	var v emailVerification
	now := s.ts()
	if token == "" || len(token) > MaxLinkToken {
		return v, directory.User{}, ErrInvalidToken
	}
	err := tx.Where("token_hash = ? AND expires_at > ?", tokenHash(token), now).Take(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return v, directory.User{}, ErrInvalidToken
	} else if err != nil {
		return v, directory.User{}, err
	}
	var u directory.User
	if err := tx.Where("id = ?", v.UserID).Take(&u).Error; err != nil || !u.Active(now) || u.Email != v.Email {
		return v, u, ErrInvalidToken
	}
	return v, u, nil
}

// ValidVerifyToken reports whether a verification link can still be confirmed.
func (s *Service) ValidVerifyToken(ctx context.Context, token string) bool {
	_, _, err := s.validVerification(s.db.WithContext(ctx), token)
	return err == nil
}

// VerifyLink confirms a verification link (Decision 7): the address is verified and the pair used
// up. When pending is a valid pending verification of the same user, it is completed; when it
// opens for the same user but cannot be completed, its return target is returned. A pending
// verification of another user is ignored. An unusable link is ErrInvalidToken.
func (s *Service) VerifyLink(ctx context.Context, token, pending string, requester Requester, prevCookie string) (VerifyLinkResult, error) {
	var userID uuid.UUID
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		v, _, err := s.validVerification(tx, token)
		if err != nil {
			return err
		}
		res := tx.Where("id = ?", v.ID).Delete(&emailVerification{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return ErrInvalidToken
		}
		userID = v.UserID
		return s.markVerified(tx, v.UserID, v.Email, "link")
	})
	if err != nil {
		return VerifyLinkResult{}, err
	}
	var raw verifyState
	if pending == "" || s.cfg.Keys.Open(verifyPurpose, pending, &raw) != nil || raw.User != userID {
		return VerifyLinkResult{}, nil
	}
	st, u, err := s.openVerify(ctx, pending)
	if errors.Is(err, ErrPendingInvalid) {
		return VerifyLinkResult{Return: raw.Return}, nil
	} else if err != nil {
		return VerifyLinkResult{}, err
	}
	cookie, err := s.completeVerify(ctx, st, u, requester, prevCookie)
	if errors.Is(err, ErrPendingInvalid) {
		return VerifyLinkResult{Return: raw.Return}, nil
	}
	if err == nil {
		s.count(stepEmailCode, "success") // the link completed the email step of a sign-in
	}
	return VerifyLinkResult{Cookie: cookie, Return: st.Return}, err
}

// markVerified marks the user's email verified, provided it is still email (Decision 16), as one
// compare-and-set, deletes the user's pending verification and records user.email.verified
// when the flag changed.
func (s *Service) markVerified(tx *gorm.DB, userID uuid.UUID, email, via string) error {
	res := tx.Model(&directory.User{}).Where("id = ? AND email = ? AND email_verified = ?", userID, email, false).
		Update("email_verified", true)
	if res.Error != nil {
		return res.Error
	}
	if err := tx.Where("user_id = ?", userID).Delete(&emailVerification{}).Error; err != nil {
		return err
	}
	if res.RowsAffected != 1 {
		return nil
	}
	var u directory.User
	if err := tx.Where("id = ?", userID).Take(&u).Error; err != nil {
		return err
	}
	return s.dir.Record(tx, actorOf(u), "user.email.verified", u.ID, directory.KindUser, nil,
		map[string]any{"username": u.Username, "via": via})
}

// emailCodeHash is the stored form of a verification code: an HMAC under the key encryption
// key, bound to the user (Decision 5).
func (s *Service) emailCodeHash(userID uuid.UUID, code string) string {
	return hex.EncodeToString(s.cfg.Keys.HMAC(kek.EmailCode, append(userID[:], code...)))
}

// newEmailCode is six random decimal digits.
func newEmailCode() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		panic(err) // crypto/rand does not fail
	}
	return fmt.Sprintf("%06d", n.Int64())
}

// issueVerification, in the background, replaces the user's code-and-link pair with a new one
// for u's address and mails it, unless the current one is less than a minute old (one mail per
// user per minute, whoever causes it). Failures are logged without the code, token or link.
func (s *Service) issueVerification(u directory.User) {
	s.mailer.Go(func(ctx context.Context) {
		code := newEmailCode()
		token, th := newToken()
		now := s.ts()
		sent := false
		err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var cur []emailVerification
			if err := tx.Where("user_id = ?", u.ID).Limit(1).Find(&cur).Error; err != nil {
				return err
			}
			if len(cur) == 1 {
				if now.Sub(cur[0].CreatedAt) < time.Minute {
					return nil
				}
				if err := tx.Where("id = ?", cur[0].ID).Delete(&emailVerification{}).Error; err != nil {
					return err
				}
			}
			sent = true
			return tx.Create(&emailVerification{
				ID: uuid.Must(uuid.NewV7()), UserID: u.ID, Email: u.Email, CodeHash: s.emailCodeHash(u.ID, code),
				TokenHash: th, CreatedAt: now, ExpiresAt: now.Add(VerifyTTL),
			}).Error
		})
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return // a concurrent sign-in of the same user inserted first
		}
		if err != nil {
			s.log.Error("mail not sent", "template", mail.VerifyEmail, "user_id", u.ID, "error", err)
			return
		}
		if !sent {
			return
		}
		err = s.mailer.Send(ctx, mail.Message{To: u.Email, Template: mail.VerifyEmail, Data: map[string]string{
			"Name": u.DisplayName, "Issuer": s.cfg.BaseURL, "Code": code, "Link": s.url("/login/email/verify?token=" + token),
		}})
		if err != nil {
			s.log.Error("mail not sent", "template", mail.VerifyEmail, "user_id", u.ID, "error", err)
			return
		}
		s.log.Info("mail sent", "template", mail.VerifyEmail, "user_id", u.ID)
	})
}
