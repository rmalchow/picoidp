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
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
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
	// signInMailGap is the least time between two "Send sign-in" mails to one user (finding X-03):
	// a delegate with credentials on users cannot flood a mailbox from the idp's sender.
	signInMailGap = time.Minute
)

// signupState is a pending sign-up as the flow uses it: what the user typed and the id the user
// will get. No password: the user chooses it in the sign-in flow after the link
// (email-only-sign-up design.md).
type signupState struct {
	ID          uuid.UUID `json:"id"`
	Username    string
	Email       string
	DisplayName string
	Return      string
}

// SignUpForm is a posted sign-up form. Return is the page's return target as posted.
type SignUpForm struct {
	Username, Email, DisplayName string
	Return                       string
}

// ErrSignupClosed is a sign-up while sign-up is closed for the scope.
var ErrSignupClosed = errors.New("creating an account is not offered here")

// SignUpStatus is what a sign-up link leads to (Decision 8's table).
type SignUpStatus int

const (
	SignUpInvalid  SignUpStatus = iota // #1: unknown, altered or expired token
	SignUpExists                       // #2, #4: created already
	SignUpClosed                       // #3: sign-up closed for the scope now
	SignUpTaken                        // #5: username or email of another user (Field)
	SignUpReady                        // #6 on GET: the confirmation
	SignUpCreated                      // created; the sign-in flow continues at a new password (Flow)
	SignUpAwaiting                     // created, awaiting approval
)

// SignUpResult is the outcome of opening or confirming a sign-up link. The typed values are
// shown on the confirmation page and kept on the form; Return is the pending sign-up's return
// target, "" when there is none or the link is invalid.
type SignUpResult struct {
	Status                       SignUpStatus
	Username, Email, DisplayName string
	Return                       string
	Field                        string // SignUpTaken: "username" or "email"
	Flow                         string // SignUpCreated: the sign-in flow's cookie, waiting at NextNewPassword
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

// mailGap remembers when each recipient was last sent a mail of one kind, in memory: approval
// mails (an hour apart per approver), "Send sign-in" mails (a minute apart per user).
type mailGap struct {
	mu   sync.Mutex
	last map[uuid.UUID]time.Time
}

// take reports whether id may be mailed at now, gap after its last mail, recording it; it
// forgets entries older than the gap.
func (a *mailGap) take(id uuid.UUID, now time.Time, gap time.Duration) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.last == nil {
		a.last = map[uuid.UUID]time.Time{}
	}
	for k, t := range a.last {
		if now.Sub(t) >= gap {
			delete(a.last, k)
		}
	}
	if _, ok := a.last[id]; ok {
		return false
	}
	a.last[id] = now
	return true
}

// RequestSignUp handles a posted sign-up form (Decision 5): throttle (every admitted request
// counts, none is taken back), open (ErrSignupClosed), the directory's rules
// (*directory.InvalidError), a taken username (*directory.ConflictError on username); then, in the background and only if the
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
	su, err := s.dir.SignUpSettings(ctx)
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
	switch _, err := s.dir.UserByLogin(ctx, f.Username); {
	case err == nil:
		return &directory.ConflictError{Field: "username"}
	case !errors.Is(err, directory.ErrNotFound):
		return err
	}
	display := f.DisplayName
	if display == "" {
		display = f.Username
	}
	row := pendingSignup{
		ID: uuid.Must(uuid.NewV7()), Username: f.Username, Email: f.Email, DisplayName: display,
		ReturnTarget: f.Return,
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
		err = s.mailer.Send(ctx, mail.Message{To: to, Template: mail.SignupVerify, Lang: s.mailLang(directory.User{}, requester.Lang), Data: map[string]any{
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
// unknown, altered or expired token; any other failure is an error.
func (s *Service) openSignUp(ctx context.Context, token string) (signupState, bool, error) {
	if len(token) != signupTokenLen {
		return signupState{}, false, nil
	}
	var row pendingSignup
	err := s.db.WithContext(ctx).Where("token_hash = ? AND expires_at > ?", kek.Hash(token), s.ts()).Take(&row).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return signupState{}, false, nil
	case err != nil:
		return signupState{}, false, err
	}
	return signupState{ID: row.ID, Username: row.Username, Email: row.Email, DisplayName: row.DisplayName,
		Return: row.ReturnTarget}, true, nil
}

// signUpCheck runs checks #2 to #5 of Decision 8 on the current state and returns the result
// with SignUpReady when nothing stands in the way, together with the sign-up.
func (s *Service) signUpCheck(ctx context.Context, st signupState) (SignUpResult, directory.SignUp, error) {
	res := SignUpResult{Username: st.Username, Email: st.Email, DisplayName: st.DisplayName, Return: st.Return}
	if used, err := s.dir.UserCreated(ctx, st.ID); err != nil {
		return res, directory.SignUp{}, err
	} else if used {
		res.Status = SignUpExists
		return res, directory.SignUp{}, nil
	}
	su, err := s.dir.SignUpSettings(ctx)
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

// CompleteSignUp is POST /signup/verify (Decision 8; email-only-sign-up design.md): the token,
// then the checks on the current state, then the user created in one transaction, without a
// password and with the address verified. With approval the approvers are mailed in the
// background and the user signs in once approved (a sign-in code, then a password). Without, the
// link having proved the mailbox as a sign-in code would, the sign-in flow starts for the new
// user at the new password, then continues as any sign-in: what the sign-in setting requires, then the session.
func (s *Service) CompleteSignUp(ctx context.Context, token, lang string) (SignUpResult, error) {
	st, ok, err := s.openSignUp(ctx, token)
	if err != nil || !ok {
		return SignUpResult{Status: SignUpInvalid}, err
	}
	for attempt := 0; ; attempt++ {
		res, su, err := s.signUpCheck(ctx, st)
		if err != nil || res.Status != SignUpReady {
			return res, err
		}
		u, err := s.dir.SignUpUser(ctx, st.ID, su.Folder.ID, directory.UserInput{
			Username: st.Username, Email: st.Email, DisplayName: st.DisplayName, Locale: lang,
		}, su.Approval, nil)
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
		stamp, err := stampOf(s.db.WithContext(ctx), u.ID)
		if err != nil {
			return res, err
		}
		fs := flowState{
			F: uuid.Must(uuid.NewV7()), N: padName(u.Username), U: u.ID, S: stamp, K: flowNewPassword,
			V: viaSignup, C: true, R: st.Return, T: s.ts().UnixMicro(),
		}
		if res.Flow, err = s.sealFlow(fs); err != nil {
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
		s.mailDeciders(ctx, ids, mail.SignupApproval, func(a directory.User) map[string]any {
			return map[string]any{
				"Name": a.DisplayName, "NewName": u.DisplayName, "Username": u.Username, "Email": u.Email,
				"Folder": path, "Issuer": s.cfg.BaseURL,
				"Link":     s.adminURL("/objects/" + u.ID.String() + "/attributes"),
				"ListLink": s.adminURL("/approvals"),
			}
		})
	})
}

// folderPath names a folder by its path from the root ("/signups", "/" for the root).
func (s *Service) folderPath(ctx context.Context, f directory.Folder) (string, error) {
	if f.ID == directory.RootID {
		return "/", nil
	}
	names, err := s.dir.PathNames(ctx, []string{f.Path})
	if err != nil {
		return "", err
	}
	p, err := directory.NamedPath(names, f.Path)
	return p + "/" + f.Name, err
}

// SendApproved mails u that they may sign in, in the background, when u is active (Decision 11):
// a user disabled before being approved is told nothing.
func (s *Service) SendApproved(u directory.User) {
	if !u.Active(s.now()) {
		return
	}
	s.mailer.Go(func(ctx context.Context) {
		err := s.mailer.Send(ctx, mail.Message{To: u.Email, Template: mail.SignupApproved, Lang: s.mailLang(u, ""), Data: map[string]any{
			"Name": u.DisplayName, "Username": u.Username, "Issuer": s.cfg.BaseURL, "Link": s.url("/login"),
		}})
		if err != nil {
			s.log.Error("mail not sent", "template", mail.SignupApproved, "user_id", u.ID, "error", err)
			return
		}
		s.log.Info("mail sent", "template", mail.SignupApproved, "user_id", u.ID)
	})
}

// SendEmailChanged tells the old address of u (the user as it was before the change) that the
// account's email was changed; the new address is not named.
func (s *Service) SendEmailChanged(u directory.User) {
	if u.Email == "" {
		return
	}
	name := u.DisplayName
	if name == "" {
		name = u.Username
	}
	s.mailer.Go(func(ctx context.Context) {
		err := s.mailer.Send(ctx, mail.Message{To: u.Email, Template: mail.EmailChanged, Lang: s.mailLang(u, ""), Data: map[string]any{
			"Name": name, "Username": u.Username, "Issuer": s.cfg.BaseURL,
		}})
		if err != nil {
			s.log.Error("mail not sent", "template", mail.EmailChanged, "user_id", u.ID, "error", err)
			return
		}
		s.log.Info("mail sent", "template", mail.EmailChanged, "user_id", u.ID)
	})
}
