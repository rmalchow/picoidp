package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"math/big"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gitlab.rand0m.me/share/idp/backend/internal/clientaddr"
	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
	"gitlab.rand0m.me/share/idp/backend/internal/mail"
)

// The mail code (sign-in-by-code design.md Decisions 2–5): eight characters as xxxx-xxxx for one
// flow and one purpose, valid CodeTTL, used once (mail-code-format design.md).

// Purposes of a mail code, never accepted in place of each other.
const (
	// PurposeSignIn: asked by anyone typing the name ("Check your email", Forgot).
	PurposeSignIn = "sign-in"
	// PurposeConfirm: only after the flow's earlier steps passed; to the address as it is.
	PurposeConfirm = "confirm"
	// PurposeSecondFactor: Code by mail as the second factor, after the password, for a user
	// holding no other factor; to the address as it is (sign-in-methods design.md Decision 5).
	PurposeSecondFactor = "second-factor"
)

const (
	// CodeTTL is how long a mail code is valid.
	CodeTTL = 10 * time.Minute
	// codeWrongMax wrong entries end a flow's code.
	codeWrongMax = 5
	day          = 24 * time.Hour
)

// mailCode is the one mail code of a flow (ID is the flow).
type mailCode struct {
	ID        uuid.UUID `gorm:"column:id;primaryKey"`
	UserID    uuid.UUID `gorm:"column:user_id"`
	Purpose   string    `gorm:"column:purpose"`
	Email     string    `gorm:"column:email"`
	CodeHash  string    `gorm:"column:code_hash"`
	Stamp     string    `gorm:"column:stamp"`
	Wrong     int       `gorm:"column:wrong"`
	CreatedAt time.Time `gorm:"column:created_at"`
	ExpiresAt time.Time `gorm:"column:expires_at"`
}

func (mailCode) TableName() string { return "mail_codes" }

// mailCodeHash is the stored form of a mail code: an HMAC under a key derived from the key encryption
// key, over the code, its purpose, user, address and flow.
func (s *Service) mailCodeHash(flow, user uuid.UUID, purpose, email, code string) string {
	b := append(append([]byte{}, flow[:]...), user[:]...)
	b = append(b, purpose...)
	b = append(b, 0)
	b = append(b, email...)
	b = append(b, 0)
	b = append(b, normMailCode(code)...)
	return hex.EncodeToString(s.cfg.Keys.HMAC(kek.MailCode, b))
}

// mailCodeAlphabet is the mail code's alphabet: lower-case letters and digits without the ones
// read as each other (0 o, 1 i l); 31 symbols. The first symbol is always one of its 23 letters,
// so that an authenticator code typed by mistake is told apart (mailCodeLetters); 23·31⁷ codes,
// about 39.2 bits.
const (
	mailCodeAlphabet = "23456789abcdefghjkmnpqrstuvwxyz"
	mailCodeLetters  = "abcdefghjkmnpqrstuvwxyz"
)

// newMailCode is eight random symbols, a letter first, written as two groups of four: abcd-efgh.
func newMailCode() string {
	b := make([]byte, 0, 9)
	for i := 0; i < 8; i++ {
		if i == 4 {
			b = append(b, '-')
		}
		set := mailCodeAlphabet
		if i == 0 {
			set = mailCodeLetters
		}
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(set))))
		if err != nil {
			panic(err) // crypto/rand does not fail
		}
		b = append(b, set[n.Int64()])
	}
	return string(b)
}

// normMailCode is the compared form of an entered mail code: lower case, without white space and
// dashes, so that "ABCD EFGH", "abcd-efgh" and "abcdefgh" are one code.
func normMailCode(code string) string {
	return strings.Map(func(r rune) rune {
		if r == '-' || unicode.IsSpace(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, code)
}

// sendCaps are the send limits of a purpose (Decision 4): sign-in 1 a minute and 5 a day per user
// and client address, 20 a day per user, 10 an hour per client address; confirm and second-factor
// each 1 per 30 seconds and 30 a day per user. No two purposes share a key.
func sendCaps(purpose string, userID uuid.UUID, addr string) []RateKey {
	u := userID.String()
	if purpose == PurposeConfirm || purpose == PurposeSecondFactor {
		return []RateKey{
			{"send:" + purpose + ":min:" + u, 1, 30 * time.Second},
			{"send:" + purpose + ":day:" + u, 30, day},
		}
	}
	return []RateKey{
		{"send:sign-in:min:" + u + ":" + addr, 1, time.Minute},
		{"send:sign-in:day:" + u + ":" + addr, 5, day},
		{"send:sign-in:user:" + u, 20, day},
		{"send:sign-in:addr:" + addr, 10, time.Hour},
	}
}

// goSendCode sends u a new code for the flow in the background, so that the answer is the same,
// equally fast, whether or not a mail goes out.
func (s *Service) goSendCode(ctx context.Context, u directory.User, flow uuid.UUID, purpose string, requester Requester) {
	addr, ca := AddrKey(requester.Addr), clientaddr.From(ctx)
	s.mailer.Go(func(ctx context.Context) {
		s.sendCode(clientaddr.With(ctx, ca), u, flow, purpose, addr, requester.Lang)
	})
}

// sendCode replaces the flow's code with a new one for u's address and mails it, within the send
// caps; over a cap, nothing is sent. The send is audited as signin.code.send with its purpose.
// Neither the code nor the mail is logged.
func (s *Service) sendCode(ctx context.Context, u directory.User, flow uuid.UUID, purpose, addr, page string) {
	if !s.throttle.RateAll(sendCaps(purpose, u.ID, addr), s.now()) {
		s.log.InfoContext(ctx, "mail code not sent: send limit", "purpose", purpose, "user_id", u.ID)
		return
	}
	code := newMailCode()
	now := s.ts()
	actor := directory.Anonymous
	if purpose != PurposeSignIn {
		actor = actorOf(u)
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		stamp, err := stampOf(tx, u.ID)
		if err != nil {
			return err
		}
		if err := tx.Where("id = ?", flow).Delete(&mailCode{}).Error; err != nil {
			return err
		}
		if err := tx.Create(&mailCode{
			ID: flow, UserID: u.ID, Purpose: purpose, Email: u.Email, CodeHash: s.mailCodeHash(flow, u.ID, purpose, u.Email, code),
			Stamp: stamp, CreatedAt: now, ExpiresAt: now.Add(CodeTTL),
		}).Error; err != nil {
			return err
		}
		return s.dir.Record(tx, actor, "signin.code.send", u.ID, directory.KindUser, nil, map[string]any{"purpose": purpose})
	})
	if err != nil {
		s.log.ErrorContext(ctx, "mail not sent", "template", mail.Code, "user_id", u.ID, "error", err)
		return
	}
	err = s.mailer.Send(ctx, mail.Message{To: u.Email, Template: mail.Code, Lang: s.mailLang(u, page), Data: map[string]any{
		"Name": u.DisplayName, "Issuer": s.cfg.BaseURL, "Code": code,
	}})
	if err != nil {
		s.log.ErrorContext(ctx, "mail not sent", "template", mail.Code, "user_id", u.ID, "error", err)
		return
	}
	s.log.InfoContext(ctx, "mail sent", "template", mail.Code, "purpose", purpose, "user_id", u.ID)
}

// checkCode checks code for the flow st and purpose (Decision 5). An empty code, and one starting
// with a digit (no mail code does: an authenticator code typed by mistake), is ErrWrongCode before
// the throttle, never counted or compared. Wrong entries count on the key of the flow's name and the client address,
// never on a user's second-factor count; codeWrongMax wrong entries end the flow's code. The code
// is valid only for the flow, the purpose, an active user still at the address it was sent to and
// with the credential stamp it was sent with; it is used up by a conditional delete. A correct code
// verifies the address. It returns the user.
func (s *Service) checkCode(ctx context.Context, st flowState, purpose, code string, requester Requester) (directory.User, error) {
	code = strings.TrimSpace(code)
	if n := normMailCode(code); n == "" || unicode.IsDigit([]rune(n)[0]) {
		return directory.User{}, ErrWrongCode
	}
	addr := AddrKey(requester.Addr)
	acct := "code:" + db.Key(st.name()) + ":" + addr
	var row []mailCode
	gdb := s.db.WithContext(ctx)
	subject := func() *directory.User {
		if len(row) == 0 {
			_ = gdb.Where("id = ?", st.F).Limit(1).Find(&row).Error
		}
		if len(row) == 1 {
			if u, err := s.dir.User(ctx, row[0].UserID); err == nil {
				return &u
			}
		}
		return nil
	}
	if err := s.admit(ctx, stepCode, acct, addr, subject); err != nil {
		return directory.User{}, err
	}
	if utf8.RuneCountInString(code) > maxCode {
		s.failed(ctx, stepCode, nil, nil)
		return directory.User{}, ErrWrongCode // counted; no HMAC, no query
	}
	var u directory.User
	ok, ended := false, false
	err := gdb.Transaction(func(tx *gorm.DB) error {
		// The row lock orders parallel entries (MariaDB would otherwise refuse an update of a row
		// read from an older snapshot); SQLite drops FOR UPDATE, its transactions are serial.
		var rows []mailCode
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND purpose = ? AND expires_at > ?", st.F, purpose, s.ts()).Limit(1).Find(&rows).Error; err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		c := rows[0]
		var err error
		if u, err = directory.LoadUser(tx, c.UserID); err != nil {
			return err
		}
		stamp, err := stampOf(tx, c.UserID)
		if err != nil {
			return err
		}
		if !u.Active(s.now()) || u.Email != c.Email || stamp != c.Stamp || (st.U != uuid.Nil && st.U != c.UserID) {
			ended = true
			return tx.Where("id = ?", c.ID).Delete(&mailCode{}).Error
		}
		// Count the entry before comparing it, conditionally, so that parallel entries compare
		// at most codeWrongMax times in all (the row lock orders them).
		res := tx.Model(&mailCode{}).Where("id = ? AND purpose = ? AND wrong < ?", c.ID, purpose, codeWrongMax).
			Update("wrong", gorm.Expr("wrong + 1"))
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return tx.Where("id = ?", c.ID).Delete(&mailCode{}).Error // used up by others' entries
		}
		if subtle.ConstantTimeCompare([]byte(c.CodeHash), []byte(s.mailCodeHash(st.F, c.UserID, purpose, c.Email, code))) != 1 {
			return tx.Where("id = ? AND wrong >= ?", c.ID, codeWrongMax).Delete(&mailCode{}).Error
		}
		res = tx.Where("id = ? AND code_hash = ?", c.ID, c.CodeHash).Delete(&mailCode{})
		if res.Error != nil || res.RowsAffected != 1 {
			return res.Error
		}
		ok = true
		if err := s.markVerified(tx, u.ID, c.Email, "code"); err != nil {
			return err
		}
		u.EmailVerified = true
		return nil
	})
	switch {
	case err != nil:
		return directory.User{}, err
	case ended:
		return directory.User{}, ErrPendingInvalid
	case !ok:
		var target *directory.User
		if u.ID != uuid.Nil {
			target = &u
		}
		s.failed(ctx, stepCode, target, nil)
		return directory.User{}, ErrWrongCode
	}
	s.throttle.Succeeded(acct, addr)
	s.count(stepCode, "success")
	return u, nil
}

// endCodes deletes the user's mail codes: a password write or removal, a factor change, an email
// change and the user going inactive end them.
func endCodes(tx *gorm.DB, userID uuid.UUID) error {
	return tx.Where("user_id = ?", userID).Delete(&mailCode{}).Error
}

// markVerified marks the user's email verified, provided it is still email, as one
// compare-and-set, and records user.email.verified when the flag changed.
func (s *Service) markVerified(tx *gorm.DB, userID uuid.UUID, email, via string) error {
	changed, err := directory.MarkEmailVerified(tx, userID, email)
	if err != nil || !changed {
		return err
	}
	u, err := directory.LoadUser(tx, userID)
	if err != nil {
		return err
	}
	return s.dir.Record(tx, actorOf(u), "user.email.verified", u.ID, directory.KindUser, nil,
		map[string]any{"username": u.Username, "via": via})
}
