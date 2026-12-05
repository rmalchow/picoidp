package auth

import (
	"context"
	"errors"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/clientaddr"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/mail"
)

const resetValidity = 30 * time.Minute

// MaxLinkToken bounds the token of a reset or verification link, in bytes; a longer one is an
// invalid link without being hashed or looked up. Issued tokens are 43 characters (newToken).
const MaxLinkToken = 100

// RequestReset handles a forgot-password request: after the per-address throttle, the whole
// job (lookup, audit event, token, email) runs in the background, so the answer is the same,
// equally fast, whether or not login names an active user whose email is verified; only such a
// user is sent a link (email-verification design.md Decision 15). The request is counted and
// recorded as user.password.reset.request, targeting the user login names, if any, with the
// request's client address (sign-in-statistics design.md Decisions 1, 2).
func (s *Service) RequestReset(ctx context.Context, login string, requester Requester) error {
	// A refusal targets the user login names (asked only for the first of an episode, one lookup
	// for known and unknown names alike).
	named := func() *directory.User {
		if u, err := s.dir.UserByLogin(ctx, login); err == nil {
			return &u
		}
		return nil
	}
	if err := s.admit(ctx, stepPasswordReset, "", "forgot:"+AddrKey(requester.Addr), named); err != nil {
		return err
	}
	s.count(stepPasswordReset, "requested")
	if utf8.RuneCountInString(login) > directory.MaxLogin {
		login = "" // names no user, and is never looked up
	}
	// The job gets a fresh context; the address is read here, in the request.
	addr := clientaddr.From(ctx)
	s.mailer.Go(func(ctx context.Context) {
		ctx = clientaddr.With(ctx, addr)
		var named *directory.User
		u, err := s.dir.UserByLogin(ctx, login)
		if err == nil {
			named = &u
		} else if !errors.Is(err, directory.ErrNotFound) {
			s.log.Error("password reset request failed", "error", err)
			return
		}
		s.event(ctx, directory.Anonymous, "user.password.reset.request", named, map[string]any{"via": "forgot"})
		if named != nil && u.Active(s.now()) && u.EmailVerified {
			s.send(ctx, u, mail.Reset)
		}
	})
	return nil
}

// SendReset emails the user a reset link on behalf of an administrator (actor), who never sees
// it; a user without a password gets the set-password text. The request is recorded in the audit
// trail before the email is queued, also when the one-email-per-minute rule then swallows it. It
// returns once the job is queued.
func (s *Service) SendReset(ctx context.Context, actor directory.Actor, userID uuid.UUID) error {
	u, err := s.dir.User(ctx, userID)
	if err != nil {
		return err
	}
	template := mail.Reset
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		h, err := storedHash(tx, userID)
		if err != nil {
			return err
		}
		if h == "" {
			template = mail.SetPassword
		}
		return s.dir.Record(tx, actor, "user.password.reset.request", userID, directory.KindUser, nil, map[string]any{"username": u.Username})
	})
	if err != nil {
		return err
	}
	s.mailer.Go(func(ctx context.Context) { s.send(ctx, u, template) })
	return nil
}

// SendSetPassword emails a newly created user (the bootstrap administrator) a link to set
// their first password.
func (s *Service) SendSetPassword(u directory.User) {
	s.mailer.Go(func(ctx context.Context) { s.send(ctx, u, mail.SetPassword) })
}

// send replaces the user's reset token with a new one for u's address and emails it, unless
// the current one is less than a minute old (one email per user per minute, whoever asks).
// Failures are logged without the token or the link.
func (s *Service) send(ctx context.Context, u directory.User, template string) {
	token, th := newToken()
	now := s.ts()
	sent := false
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var cur passwordReset
		err := tx.Where("user_id = ?", u.ID).Take(&cur).Error
		switch {
		case err == nil:
			if now.Sub(cur.CreatedAt) < time.Minute {
				return nil
			}
			if err := tx.Where("id = ?", cur.ID).Delete(&passwordReset{}).Error; err != nil {
				return err
			}
		case !errors.Is(err, gorm.ErrRecordNotFound):
			return err
		}
		sent = true
		return tx.Create(&passwordReset{
			ID: uuid.Must(uuid.NewV7()), UserID: u.ID, Email: u.Email, TokenHash: th, CreatedAt: now, ExpiresAt: now.Add(resetValidity),
		}).Error
	})
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return // a concurrent request for the same user inserted first
	}
	if err != nil {
		s.log.Error("mail not sent", "template", template, "user_id", u.ID, "error", err)
		return
	}
	if !sent {
		return
	}
	err = s.mailer.Send(ctx, mail.Message{To: u.Email, Template: template, Data: map[string]string{
		"Name": u.DisplayName, "Issuer": s.cfg.BaseURL, "Link": s.url("/password/reset?token=" + token),
	}})
	if err != nil {
		s.log.Error("mail not sent", "template", template, "user_id", u.ID, "error", err)
		return
	}
	s.log.Info("mail sent", "template", template, "user_id", u.ID)
}

// validReset finds the pending reset of token whose user is active and still has the address
// it was mailed to (email-verification design.md Decision 16).
func (s *Service) validReset(tx *gorm.DB, token string) (passwordReset, directory.User, error) {
	var r passwordReset
	now := s.ts()
	if token == "" || len(token) > MaxLinkToken {
		return r, directory.User{}, ErrInvalidToken
	}
	err := tx.Where("token_hash = ? AND expires_at > ?", tokenHash(token), now).Take(&r).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return r, directory.User{}, ErrInvalidToken
	} else if err != nil {
		return r, directory.User{}, err
	}
	var u directory.User
	if err := tx.Where("id = ?", r.UserID).Take(&u).Error; err != nil || !u.Active(now) || u.Email != r.Email {
		return r, u, ErrInvalidToken
	}
	return r, u, nil
}

// ValidResetToken reports whether token can still set a password.
func (s *Service) ValidResetToken(ctx context.Context, token string) bool {
	_, _, err := s.validReset(s.db.WithContext(ctx), token)
	return err == nil
}

// ResetPassword sets a new password through a reset token, consuming it, ends every session and
// every offline sign-in to clients of the user and marks their email verified: the link proved receipt at it.
func (s *Service) ResetPassword(ctx context.Context, token, newPassword string) error {
	if err := CheckNew(newPassword); err != nil {
		return err
	}
	if !s.ValidResetToken(ctx, token) {
		return ErrInvalidToken
	}
	h, err := s.hasher.Hash(ctx, newPassword)
	if err != nil {
		return err
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		r, u, err := s.validReset(tx, token)
		if err != nil {
			return err
		}
		res := tx.Where("id = ?", r.ID).Delete(&passwordReset{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return ErrInvalidToken
		}
		if err := tx.Model(&credential{}).Where("id = ?", u.ID).Update("password_hash", h).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", u.ID).Delete(&Session{}).Error; err != nil {
			return err
		}
		if err := s.credentialChanged(tx, u.ID); err != nil {
			return err
		}
		if err := s.dir.Record(tx, actorOf(u), "user.password.set", u.ID, directory.KindUser, nil, map[string]any{"via": "reset"}); err != nil {
			return err
		}
		return s.markVerified(tx, u.ID, r.Email, "reset")
	})
}
