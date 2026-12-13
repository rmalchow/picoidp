package auth

import (
	"context"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/i18n"
	"gitlab.rand0m.me/share/idp/backend/internal/mail"
)

// Mails about membership requests (membership-requests design.md Decision 7).

// mailDeciders sends template to each of ids, in the calling job, each approver at most once an
// hour across every approval mail (sign-ups and membership requests share approvalMails). data
// gives a message's data for its recipient. Logged by template and user id, never by address.
func (s *Service) mailDeciders(ctx context.Context, ids []uuid.UUID, template string, data func(a directory.User) map[string]any) {
	for _, id := range ids {
		if !s.approvalMails.take(id, s.now(), approvalMailGap) {
			continue
		}
		a, err := s.dir.User(ctx, id)
		if err != nil {
			s.log.Error("mail not sent", "template", template, "user_id", id, "error", err)
			continue
		}
		if err := s.mailer.Send(ctx, mail.Message{To: a.Email, Template: template, Lang: s.mailLang(a, ""), Data: data(a)}); err != nil {
			s.log.Error("mail not sent", "template", template, "user_id", id, "error", err)
			continue
		}
		s.log.Info("mail sent", "template", template, "user_id", id)
	}
}

// MailRequestDeciders mails, in the background, every active user who may decide r about g
// except its requester u (RequestDeciders); nobody to mail is a warning. The reason is never sent.
// expires is the membership's current expiry, for an extend.
func (s *Service) MailRequestDeciders(r directory.MembershipRequest, g directory.Group, u directory.User, expires *time.Time) {
	s.mailer.Go(func(ctx context.Context) {
		var ids []uuid.UUID
		if s.RequestDeciders != nil {
			all, err := s.RequestDeciders(ctx, g.ID, u.ID)
			if err != nil {
				s.log.Error("deciders not mailed", "group_id", g.ID, "user_id", u.ID, "error", err)
				return
			}
			for _, id := range all {
				if id != u.ID {
					ids = append(ids, id)
				}
			}
		}
		if len(ids) == 0 {
			s.log.Warn("membership request awaits a decision, no approver", "group_id", g.ID, "user_id", u.ID)
			return
		}
		s.mailDeciders(ctx, ids, mail.MembershipRequest, func(a directory.User) map[string]any {
			return map[string]any{
				"Name": a.DisplayName, "Requester": u.DisplayName, "Username": u.Username, "Group": g.Name,
				"Kind": r.Kind, "Expires": expires, "Issuer": s.cfg.BaseURL, "Link": s.adminURL("/approvals"),
			}
		})
	})
}

// SendRequestDecided mails u, in the background and only when active, that its request about g
// was approved (expires: the new expiry, nil for none) or declined.
func (s *Service) SendRequestDecided(u directory.User, g directory.Group, approved bool, expires *time.Time) {
	if !u.Active(s.now()) {
		return
	}
	outcome := "declined"
	if approved {
		outcome = "approved"
	}
	s.mailer.Go(func(ctx context.Context) {
		err := s.mailer.Send(ctx, mail.Message{To: u.Email, Template: mail.MembershipDecided, Lang: s.mailLang(u, ""), Data: map[string]any{
			"Name": u.DisplayName, "Group": g.Name, "Outcome": outcome, "Expires": expires,
			"Issuer": s.cfg.BaseURL, "Link": s.url("/profile/groups"),
		}})
		if err != nil {
			s.log.Error("mail not sent", "template", mail.MembershipDecided, "user_id", u.ID, "error", err)
			return
		}
		s.log.Info("mail sent", "template", mail.MembershipDecided, "user_id", u.ID)
	})
}

// mailLang is the language of a mail to u (i18n-sign-in design.md Decision 7): u's own; else
// page, the language of the page of u's own request that caused it ("" for none); else the
// default language.
func (s *Service) mailLang(u directory.User, page string) string {
	switch {
	case i18n.IsOffered(u.Locale):
		return u.Locale
	case i18n.IsOffered(page):
		return page
	case i18n.IsOffered(s.cfg.DefaultLanguage):
		return s.cfg.DefaultLanguage
	}
	return "en"
}
