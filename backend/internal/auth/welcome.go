package auth

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/mail"
)

// Mails without a secret (sign-in-by-code design.md Decision 9): the welcome of a new account,
// the administrator's "Send sign-in", and the notice that the sign-in settings changed.

// SendSignIn is an administrator's (actor) "Send sign-in": the user's address may receive sign-in
// codes for directory.CodeWindow from now, the request is recorded (user.signin.mail) and the user
// is mailed the sign-in page's address, no code and no link carrying a secret.
func (s *Service) SendSignIn(ctx context.Context, actor directory.Actor, userID uuid.UUID) error {
	u, err := s.dir.User(ctx, userID)
	if err != nil {
		return err
	}
	if !s.signInMails.take(userID, s.now(), signInMailGap) {
		return ErrSignInMailTooSoon
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		window := s.ts().Add(directory.CodeWindow)
		if err := directory.SetCodeWindow(tx, userID, &window); err != nil {
			return err
		}
		return s.dir.Record(tx, actor, "user.signin.mail", userID, directory.KindUser, nil, map[string]any{"username": u.Username})
	})
	if err != nil {
		return err
	}
	s.SendWelcome(u)
	return nil
}

// SendWelcome mails u that the account is ready and where to sign in (the bootstrap
// administrator, a user an administrator created, "Send sign-in").
func (s *Service) SendWelcome(u directory.User) {
	s.mailUser(u, mail.Welcome, map[string]any{"Link": s.url("/login")}, "")
}

// SettingsChanged mails u that their sign-in settings changed (a password set or deleted, a
// factor added, replaced or removed); page is the language of the sign-in page that changed them,
// "" for none.
func (s *Service) SettingsChanged(u directory.User, page string) {
	s.mailUser(u, mail.SignInChanged, nil, page)
}

// mailUser sends template to u in the background with Name, Username, Issuer and extra.
func (s *Service) mailUser(u directory.User, template string, extra map[string]any, page string) {
	data := map[string]any{"Name": u.DisplayName, "Username": u.Username, "Issuer": s.cfg.BaseURL}
	if u.DisplayName == "" {
		data["Name"] = u.Username
	}
	for k, v := range extra {
		data[k] = v
	}
	s.mailer.Go(func(ctx context.Context) {
		if err := s.mailer.Send(ctx, mail.Message{To: u.Email, Template: template, Lang: s.mailLang(u, page), Data: data}); err != nil {
			s.log.Error("mail not sent", "template", template, "user_id", u.ID, "error", err)
			return
		}
		s.log.Info("mail sent", "template", template, "user_id", u.ID)
	})
}
