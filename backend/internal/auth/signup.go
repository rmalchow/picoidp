package auth

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/mail"
)

// Self sign-up (openspec/specs/signup; self-signup design.md Decisions 5 to 12, the link and its
// pending sign-up: signup-opaque-link design.md).
const (
	// SignupTTL is how long a sign-up link works.
	SignupTTL = 24 * time.Hour
	// signupTokenLen is the length of a sign-up token (newToken: 32 bytes in base64url).
	signupTokenLen = 43
	// signupStoreTimeout bounds the insert of a pending sign-up in the mail job.
	signupStoreTimeout = 10 * time.Second
	// signupMailCap is the most verification mails sent in one minute, instance-wide (Decision 6).
	signupMailCap = 30
	// approvalMailGap is the least time between two approval mails to one approver (Decision 11).
	approvalMailGap = time.Hour
)

// signupState is a pending sign-up as the flow uses it: what the user typed, the password only
// as the hash it will be stored as, and the id the user will get.
type signupState struct {
	ID          uuid.UUID `json:"id"`
	Username    string
	Email       string
	DisplayName string
	Hash        string
	Return      string
}

// SignUpForm is a posted sign-up form. Return is the page's return target as posted.
type SignUpForm struct {
	Username, Email, DisplayName string
	Password, Repeat             string
	Return                       string
}

var (
	// ErrSignupClosed is a sign-up while sign-up is closed for the scope.
	ErrSignupClosed = errors.New("creating an account is not offered here")
	// ErrPasswordMismatch is a sign-up whose two passwords differ.
	ErrPasswordMismatch = errors.New("the two passwords differ")
)

// SignUpStatus is what a sign-up link leads to (Decision 8's table).
type SignUpStatus int

const (
	SignUpInvalid       SignUpStatus = iota // #1: unknown, altered or expired token, unknown pepper
	SignUpExists                            // #2, #4: created already
	SignUpClosed                            // #3: sign-up closed for the scope now
	SignUpTaken                             // #5: username or email of another user (Field)
	SignUpReady                             // #6 on GET: the confirmation
	SignUpWrongPassword                     // #1b: the password does not match the stored hash
	SignUpCreated                           // created and signed in (Cookie)
	SignUpAwaiting                          // created, awaiting approval
)

// SignUpResult is the outcome of opening or confirming a sign-up link. The typed values are
// shown on the confirmation page and kept on the form; Return is the pending sign-up's return
// target, "" when there is none or the link is invalid.
type SignUpResult struct {
	Status                       SignUpStatus
	Username, Email, DisplayName string
	Return                       string
	Field                        string // SignUpTaken: "username" or "email"
	Cookie                       string // SignUpCreated
}

// signupMails is the instance-wide cap of verification mails: a fixed one-minute window, one
// counter, in memory.
type signupMails struct {
	mu     sync.Mutex
	window time.Time
	n      int
	warned bool
}

// take reports whether a verification mail may be sent at now, counting it; the first refusal
// of a window reports warn.
func (c *signupMails) take(now time.Time) (ok, warn bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if now.Sub(c.window) >= time.Minute || now.Before(c.window) {
		c.window, c.n, c.warned = now, 0, false
	}
	if c.n >= signupMailCap {
		warn, c.warned = !c.warned, true
		return false, warn
	}
	c.n++
	return true, false
}

// approvalMails remembers when each approver was last sent an approval mail.
type approvalMails struct {
	mu   sync.Mutex
	last map[uuid.UUID]time.Time
}

// take reports whether approver may be mailed at now, recording it; it forgets entries older
// than the gap.
func (a *approvalMails) take(approver uuid.UUID, now time.Time) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.last == nil {
		a.last = map[uuid.UUID]time.Time{}
	}
	for k, t := range a.last {
		if now.Sub(t) >= approvalMailGap {
			delete(a.last, k)
		}
	}
	if _, ok := a.last[approver]; ok {
		return false
	}
	a.last[approver] = now
	return true
}

// signUpScope is the client_id of ret's sign-up scope ("" for the default).
func (s *Service) signUpScope(ret string) string {
	if s.SignUpScope == nil {
		return ""
	}
	return s.SignUpScope(ret)
}

// RequestSignUp handles a posted sign-up form (Decision 5): throttle (every admitted request
// counts, none is taken back), open for the scope (ErrSignupClosed), the directory's rules
// (*directory.InvalidError), the password rules (*PasswordError, ErrPasswordMismatch), a taken
// username (*directory.ConflictError on username); then, in the background and only if the
// instance-wide cap allows, the pending sign-up is stored and its link mailed (signup-opaque-link
// design.md Decision 2). The address is never looked up.
func (s *Service) RequestSignUp(ctx context.Context, f SignUpForm, requester Requester) error {
	// An empty or over-long address is counted on the client address only (request-limits
	// design Decision 3): it is never folded into a key; ValidateUserInput refuses it below.
	acct := ""
	if f.Email != "" && utf8.RuneCountInString(f.Email) <= directory.MaxEmail {
		acct = "signup:" + db.Key(f.Email)
	}
	if err := s.admit(ctx, stepSignUp, acct, "signup:"+AddrKey(requester.Addr), nil); err != nil {
		return err
	}
	su, err := s.dir.SignUpFor(ctx, s.signUpScope(f.Return))
	if err != nil {
		return err
	}
	if !su.Open {
		return ErrSignupClosed
	}
	in := directory.UserInput{Username: f.Username, Email: f.Email, DisplayName: f.DisplayName}
	if err := directory.ValidateUserInput(in); err != nil {
		return err
	}
	if err := CheckNew(f.Password); err != nil {
		return err
	}
	if f.Password != f.Repeat {
		return ErrPasswordMismatch
	}
	switch _, err := s.dir.UserByLogin(ctx, f.Username); {
	case err == nil:
		return &directory.ConflictError{Field: "username"}
	case !errors.Is(err, directory.ErrNotFound):
		return err
	}
	hash, err := s.hasher.Hash(ctx, f.Password)
	if err != nil {
		return err
	}
	display := f.DisplayName
	if display == "" {
		display = f.Username
	}
	row := pendingSignup{
		ID: uuid.Must(uuid.NewV7()), Username: f.Username, Email: f.Email, DisplayName: display,
		PasswordHash: hash, ReturnTarget: f.Return,
	}
	to := f.Email
	s.mailer.Go(func(ctx context.Context) {
		ok, warn := s.signupMails.take(s.now())
		if !ok {
			if warn {
				s.log.Warn("signup mail cap reached", "template", mail.SignupVerify, "per_minute", signupMailCap)
			}
			return
		}
		token, th := newToken()
		row.TokenHash, row.CreatedAt = th, s.ts()
		row.ExpiresAt = row.CreatedAt.Add(SignupTTL)
		sctx, cancel := context.WithTimeout(ctx, signupStoreTimeout)
		err := s.db.WithContext(sctx).Create(&row).Error
		cancel()
		if err != nil {
			// A driver's message may quote the values: log none of it.
			s.log.Error("signup not stored")
			return
		}
		err = s.mailer.Send(ctx, mail.Message{To: to, Template: mail.SignupVerify, Data: map[string]string{
			"Issuer": s.cfg.BaseURL, "Link": s.url("/signup/verify?token=" + token),
		}})
		if err != nil {
			// The server's answer may quote the recipient: never log the address.
			s.log.Error("mail not sent", "template", mail.SignupVerify, "error", strings.ReplaceAll(err.Error(), to, "<address>"))
			return
		}
		s.log.Info("mail sent", "template", mail.SignupVerify)
	})
	return nil
}

// openSignUp looks a sign-up token up (signup-opaque-link design.md Decision 3): ok false for an
// unknown, altered or expired token and for a hash under an unknown pepper, which only the
// caller's Verify finds (or Hasher.knows); any other failure is an error.
func (s *Service) openSignUp(ctx context.Context, token string) (signupState, bool, error) {
	if len(token) != signupTokenLen {
		return signupState{}, false, nil
	}
	var row pendingSignup
	err := s.db.WithContext(ctx).Where("token_hash = ? AND expires_at > ?", tokenHash(token), s.ts()).Take(&row).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return signupState{}, false, nil
	case err != nil:
		return signupState{}, false, err
	}
	if !s.hasher.knows(row.PasswordHash) {
		s.log.InfoContext(ctx, "signup link refused", "reason", ErrUnknownPepper.Error())
		return signupState{}, false, nil
	}
	return signupState{ID: row.ID, Username: row.Username, Email: row.Email, DisplayName: row.DisplayName,
		Hash: row.PasswordHash, Return: row.ReturnTarget}, true, nil
}

// signUpCheck runs checks #2 to #5 of Decision 8 on the current state and returns the result
// with SignUpReady when nothing stands in the way, together with the scope's sign-up.
func (s *Service) signUpCheck(ctx context.Context, st signupState) (SignUpResult, directory.SignUp, error) {
	res := SignUpResult{Username: st.Username, Email: st.Email, DisplayName: st.DisplayName, Return: st.Return}
	if used, err := s.dir.UserCreated(ctx, st.ID); err != nil {
		return res, directory.SignUp{}, err
	} else if used {
		res.Status = SignUpExists
		return res, directory.SignUp{}, nil
	}
	su, err := s.dir.SignUpFor(ctx, s.signUpScope(st.Return))
	if err != nil {
		return res, su, err
	}
	if !su.Open {
		res.Status = SignUpClosed
		return res, su, nil
	}
	byName, err := s.dir.UserByLogin(ctx, st.Username)
	if err != nil && !errors.Is(err, directory.ErrNotFound) {
		return res, su, err
	}
	nameTaken := err == nil
	byMail, err := s.dir.UserByLogin(ctx, st.Email)
	if err != nil && !errors.Is(err, directory.ErrNotFound) {
		return res, su, err
	}
	mailTaken := err == nil
	switch {
	case nameTaken && mailTaken && byName.ID == byMail.ID:
		res.Status = SignUpExists
	case nameTaken:
		res.Status, res.Field = SignUpTaken, "username"
	case mailTaken:
		res.Status, res.Field = SignUpTaken, "email"
	default:
		res.Status = SignUpReady
	}
	return res, su, nil
}

// OpenSignUp is GET /signup/verify: what the link would lead to now, creating nothing.
func (s *Service) OpenSignUp(ctx context.Context, token string) (SignUpResult, error) {
	st, ok, err := s.openSignUp(ctx, token)
	if err != nil || !ok {
		return SignUpResult{Status: SignUpInvalid}, err
	}
	res, _, err := s.signUpCheck(ctx, st)
	return res, err
}

// CompleteSignUp is POST /signup/verify (Decisions 8, 9): the token, then the password against
// the stored hash (throttled per token id and address), then the checks on the current state,
// then the user created in one transaction with the password hash. Without approval the user is
// signed in (amr pwd, prevCookie's session ended); with approval the approvers are mailed in the
// background. A throttled attempt is a *ThrottledError.
func (s *Service) CompleteSignUp(ctx context.Context, token, password string, requester Requester, prevCookie string) (SignUpResult, error) {
	st, ok, err := s.openSignUp(ctx, token)
	if err != nil || !ok {
		return SignUpResult{Status: SignUpInvalid}, err
	}
	acct, addr := "signup-verify:"+st.ID.String(), "signup:"+AddrKey(requester.Addr)
	if err := s.admit(ctx, stepSignUpConfirm, acct, addr, nil); err != nil {
		return SignUpResult{}, err
	}
	match, err := false, error(nil)
	if utf8.RuneCountInString(password) <= MaxPasswordLen { // a longer one cannot match: not hashed
		match, _, err = s.hasher.Verify(ctx, password, st.Hash)
	}
	switch {
	case errors.Is(err, ErrUnknownPepper):
		s.log.InfoContext(ctx, "signup link refused", "reason", err.Error())
		return SignUpResult{Status: SignUpInvalid}, nil
	case err != nil:
		return SignUpResult{}, err
	case !match:
		return SignUpResult{Status: SignUpWrongPassword, Username: st.Username, Email: st.Email,
			DisplayName: st.DisplayName, Return: st.Return}, nil
	}
	s.throttle.Succeeded(acct, addr)
	for attempt := 0; ; attempt++ {
		res, su, err := s.signUpCheck(ctx, st)
		if err != nil || res.Status != SignUpReady {
			return res, err
		}
		u, err := s.dir.SignUpUser(ctx, st.ID, su.Folder.ID, directory.UserInput{
			Username: st.Username, Email: st.Email, DisplayName: st.DisplayName,
		}, su.Approval, su.ClientID, func(tx *gorm.DB, u directory.User) error {
			if err := tx.Model(&credential{}).Where("id = ?", u.ID).Update("password_hash", st.Hash).Error; err != nil {
				return err
			}
			return s.dir.Record(tx, actorOf(u), "user.password.set", u.ID, directory.KindUser, nil, map[string]any{"via": "signup"})
		})
		if errors.Is(err, directory.ErrConflict) || errors.Is(err, directory.ErrNotFound) {
			// A double submit, a name taken or the folder deleted since the checks: the
			// checks again say which (Decision 8); a second race is an error.
			if attempt == 0 {
				continue
			}
			if errors.Is(err, directory.ErrNotFound) {
				res.Status = SignUpClosed
				return res, nil
			}
		}
		if err != nil {
			return res, err
		}
		if u.Awaiting() {
			s.mailApprovers(u, su.Folder)
			res.Status = SignUpAwaiting
			return res, nil
		}
		res.Cookie, err = s.completeLogin(ctx, u, nil, methods{AMR: "pwd"}, s.ts(), requester, prevCookie)
		if err != nil {
			return res, err
		}
		res.Status = SignUpCreated
		return res, nil
	}
}

// adminURL is an absolute URL of the admin app: on the admin host when there is one.
func (s *Service) adminURL(pathAndQuery string) string {
	if s.cfg.AdminURL != "" {
		return s.cfg.AdminURL + "/admin" + pathAndQuery
	}
	return s.url("/admin" + pathAndQuery)
}

// mailApprovers mails every active holder of write on the new user u, in the background, at
// most once an hour each (Decision 11); nobody to mail is a warning (Decision 10).
func (s *Service) mailApprovers(u directory.User, folder directory.Folder) {
	s.mailer.Go(func(ctx context.Context) {
		if s.Approvers == nil {
			s.log.Warn("signup awaits approval, no approver", "user_id", u.ID)
			return
		}
		ids, err := s.Approvers(ctx, u.ID)
		if err != nil {
			s.log.Error("approvers not mailed", "user_id", u.ID, "error", err)
			return
		}
		if len(ids) == 0 {
			s.log.Warn("signup awaits approval, no approver", "user_id", u.ID)
			return
		}
		path, err := s.folderPath(ctx, folder)
		if err != nil {
			s.log.Error("approvers not mailed", "user_id", u.ID, "error", err)
			return
		}
		for _, id := range ids {
			if !s.approvalMails.take(id, s.now()) {
				continue
			}
			a, err := s.dir.User(ctx, id)
			if err != nil {
				s.log.Error("mail not sent", "template", mail.SignupApproval, "user_id", id, "error", err)
				continue
			}
			err = s.mailer.Send(ctx, mail.Message{To: a.Email, Template: mail.SignupApproval, Data: map[string]string{
				"Name": a.DisplayName, "NewName": u.DisplayName, "Username": u.Username, "Email": u.Email,
				"Folder": path, "Issuer": s.cfg.BaseURL,
				"Link":     s.adminURL("/objects/" + u.ID.String() + "/attributes"),
				"ListLink": s.adminURL("/users?awaiting=1"),
			}})
			if err != nil {
				s.log.Error("mail not sent", "template", mail.SignupApproval, "user_id", id, "error", err)
				continue
			}
			s.log.Info("mail sent", "template", mail.SignupApproval, "user_id", id)
		}
	})
}

// folderPath names a folder by its path from the root ("/signups", "/" for the root).
func (s *Service) folderPath(ctx context.Context, f directory.Folder) (string, error) {
	ids, err := directory.PathIDs(f.Path)
	if err != nil {
		return "", err
	}
	names, err := s.dir.FolderNames(ctx, ids)
	if err != nil {
		return "", err
	}
	parts := make([]string, 0, len(ids))
	for _, id := range ids[1:] {
		parts = append(parts, names[id])
	}
	return "/" + strings.Join(parts, "/"), nil
}

// SendApproved mails u that they may sign in, in the background, when u is active (Decision 11):
// a user disabled before being approved is told nothing.
func (s *Service) SendApproved(u directory.User) {
	if !u.Active(s.now()) {
		return
	}
	s.mailer.Go(func(ctx context.Context) {
		err := s.mailer.Send(ctx, mail.Message{To: u.Email, Template: mail.SignupApproved, Data: map[string]string{
			"Name": u.DisplayName, "Username": u.Username, "Issuer": s.cfg.BaseURL, "Link": s.url("/login"),
		}})
		if err != nil {
			s.log.Error("mail not sent", "template", mail.SignupApproved, "user_id", u.ID, "error", err)
			return
		}
		s.log.Info("mail sent", "template", mail.SignupApproved, "user_id", u.ID)
	})
}
