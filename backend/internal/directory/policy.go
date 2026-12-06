package directory

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Policy is the sign-in setting, the second group of columns of the default's settings row
// (one-sign-in-setting design.md Decision 1). A nil field is unset: its built-in value applies.
// A client's row never carries one.
type Policy struct {
	SecondFactors   *string    `gorm:"column:second_factors"` // methods, comma-separated; "" for none
	PasskeySignIn   *bool      `gorm:"column:passkey_sign_in"`
	AllowSignup     *bool      `gorm:"column:allow_signup"`
	RequireApproval *bool      `gorm:"column:require_approval"`
	SignupFolderID  *uuid.UUID `gorm:"column:signup_folder_id"` // no foreign key: a deleted folder closes sign-up
}

// IsZero reports a policy that sets nothing.
func (p Policy) IsZero() bool {
	return p.SecondFactors == nil && p.PasskeySignIn == nil && p.AllowSignup == nil && p.RequireApproval == nil && p.SignupFolderID == nil
}

// PolicyFields are the policy's field names, in canonical order: the API's field names.
var PolicyFields = []string{"second_factors", "passkey_sign_in", "allow_signup", "require_approval", "signup_folder_id"}

// policyBools are the boolean policy fields, in canonical order.
var policyBools = []string{"passkey_sign_in", "allow_signup", "require_approval"}

// Field returns the storage of the boolean policy field name; nil for an unknown name and for
// the fields that are not booleans.
func (p *Policy) Field(name string) **bool {
	switch name {
	case "passkey_sign_in":
		return &p.PasskeySignIn
	case "allow_signup":
		return &p.AllowSignup
	case "require_approval":
		return &p.RequireApproval
	}
	return nil
}

// Second-factor methods: the switches of the sign-in setting's second_factors (sign-in-methods
// design.md Decision 1), in canonical order.
const (
	MethodTOTP    = "totp"    // an authenticator app; recovery codes count with it
	MethodPasskey = "passkey" // any passkey after the password
	MethodMail    = "mail"    // a mail code after the password, for users holding no other factor
)

// Methods are the second-factor methods in canonical order.
var Methods = []string{MethodTOTP, MethodPasskey, MethodMail}

// BuiltinSecondFactors are the methods of an unset second_factors.
var BuiltinSecondFactors = []string{MethodTOTP, MethodPasskey}

// ParseSecondFactors reads a list of methods into canonical order; false for an unknown method or
// one named twice. An empty list is a value: no second factor.
func ParseSecondFactors(items []string) ([]string, bool) {
	out := []string{}
	for _, m := range Methods {
		n := 0
		for _, it := range items {
			if it == m {
				n++
			}
		}
		if n > 1 {
			return nil, false
		}
		if n == 1 {
			out = append(out, m)
		}
	}
	return out, len(out) == len(items)
}

// FormatSecondFactors is how the column stores a list of methods: comma-separated, "" for none.
func FormatSecondFactors(ms []string) string { return strings.Join(ms, ",") }

// splitSecondFactors reads the column's text; false when it is not a stored list.
func splitSecondFactors(s string) ([]string, bool) {
	if s == "" {
		return []string{}, true
	}
	return ParseSecondFactors(strings.Split(s, ","))
}

// Factor kinds: what a sign-in proved, stored on its session and grants (sign-in-methods
// design.md Decision 2). Every judgement compares them with the switches in force.
const (
	FactorPassword     = "password"
	FactorTOTP         = "totp"
	FactorRecovery     = "recovery"
	FactorPasskey      = "passkey"       // a passkey after the password
	FactorPasskeyAlone = "passkey_alone" // a passkey with user verification, alone
	FactorMail         = "mail"          // a mail code of the purpose second-factor
)

var factorOrder = []string{FactorPassword, FactorTOTP, FactorRecovery, FactorPasskey, FactorPasskeyAlone, FactorMail}

// Factors is a sign-in's factor kinds, space-separated in canonical order (password first).
type Factors string

// Has reports the kind k.
func (f Factors) Has(k string) bool { return strings.Contains(" "+string(f)+" ", " "+k+" ") }

// With is f and the kinds more, each once, in canonical order.
func (f Factors) With(more ...string) Factors {
	all := Factors(string(f) + " " + strings.Join(more, " "))
	var out []string
	for _, k := range factorOrder {
		if all.Has(k) {
			out = append(out, k)
		}
	}
	return Factors(strings.Join(out, " "))
}

// FirstFactor reports a sign-in: a password, or a passkey alone.
func (f Factors) FirstFactor() bool { return f.Has(FactorPassword) || f.Has(FactorPasskeyAlone) }

// Need is what a return target asks of a sign-in (sign-in-methods design.md Decision 3).
type Need int

const (
	NeedNone    Need = iota // not governed: any session
	NeedSetting             // the sign-in setting
	NeedMFA                 // the setting, and a second factor (mfa in acr_values)
)

// PasskeyKind is a kind of passkey answer: a security key (backup-eligible flag off) or a synced
// passkey (on), with or without user verification. It is recorded in the sign-in event's detail
// only; no judgement reads it.
type PasskeyKind int

const (
	KindKeyUV PasskeyKind = iota
	KindKey
	KindSyncedUV
	KindSynced
)

var kindNames = [4]string{"key-uv", "key", "synced-uv", "synced"}

// String is the kind's token: key-uv, key, synced-uv, synced.
func (k PasskeyKind) String() string { return kindNames[k] }

// KindOf is the kind of an answer of a passkey with the backup-eligible flag synced, with user
// verification when uv.
func KindOf(synced, uv bool) PasskeyKind {
	k := KindKeyUV
	if synced {
		k = KindSyncedUV
	}
	if !uv {
		k++
	}
	return k
}

// SignInPolicy is the sign-in setting that applies: nothing unset left.
type SignInPolicy struct {
	SecondFactors                []string // the methods switched on, canonical order
	PasskeySignIn                bool
	AllowSignup, RequireApproval bool
	SignupFolderID               *uuid.UUID // nil: no folder
}

// On reports the second-factor method m switched on.
func (p SignInPolicy) On(m string) bool { return slices.Contains(p.SecondFactors, m) }

// Required reports that every sign-in needs a second factor: any method is on.
func (p SignInPolicy) Required() bool { return len(p.SecondFactors) > 0 }

// Counts reports a factor in f that counts as a second factor now: a TOTP or recovery code while
// the authenticator app is on, a passkey while Passkey is, a mail code while Code by mail is.
func (p SignInPolicy) Counts(f Factors) bool {
	return (p.On(MethodTOTP) && (f.Has(FactorTOTP) || f.Has(FactorRecovery))) ||
		(p.On(MethodPasskey) && f.Has(FactorPasskey)) || (p.On(MethodMail) && f.Has(FactorMail))
}

// alone reports a passkey alone that counts: while passkeys may sign in alone.
func (p SignInPolicy) alone(f Factors) bool { return p.PasskeySignIn && f.Has(FactorPasskeyAlone) }

// Meets reports whether a sign-in with the factors f meets need: anything for NeedNone; else a
// passkey alone while that is on, or the password with a counting second factor, or, while no
// second factor is on and mfa is not demanded, the password alone.
func (p SignInPolicy) Meets(f Factors, need Need) bool {
	switch {
	case need == NeedNone:
		return true
	case p.alone(f):
		return true
	case !f.Has(FactorPassword):
		return false
	case p.Counts(f):
		return true
	}
	return need == NeedSetting && !p.Required()
}

// Unmeetable reports a need no sign-in can meet: mfa while every second factor and passkey
// sign-in are off.
func (p SignInPolicy) Unmeetable(need Need) bool {
	return need == NeedMFA && !p.Required() && !p.PasskeySignIn
}

// ACR is the acr claim of a sign-in with the factors f: "mfa" exactly when a counting second
// factor or a passkey alone was used, else "pwd".
func (p SignInPolicy) ACR(f Factors) string {
	if p.alone(f) || (f.Has(FactorPassword) && p.Counts(f)) {
		return "mfa"
	}
	return "pwd"
}

// EffectivePolicy is def's policy with the built-in values where it sets none: the authenticator
// app and passkeys as second factors, passkey sign-in off, sign-up closed, no folder. A stored
// list that is not one counts as the built-in one (the writes refuse it).
func EffectivePolicy(def Settings) SignInPolicy {
	p := def.Policy
	out := SignInPolicy{SecondFactors: slices.Clone(BuiltinSecondFactors), SignupFolderID: p.SignupFolderID}
	if p.SecondFactors != nil {
		if ms, ok := splitSecondFactors(*p.SecondFactors); ok {
			out.SecondFactors = ms
		}
	}
	out.PasskeySignIn = p.PasskeySignIn != nil && *p.PasskeySignIn
	out.AllowSignup = p.AllowSignup != nil && *p.AllowSignup
	out.RequireApproval = p.RequireApproval != nil && *p.RequireApproval
	return out
}

// Policy returns the sign-in setting in force: the default's, configured values laid over. One
// query, through readSettings.
func (s *Service) Policy(ctx context.Context) (SignInPolicy, error) {
	def, _, _, err := s.readSettings(ctx, DefaultSettingsID, "")
	if err != nil {
		return SignInPolicy{}, err
	}
	return EffectivePolicy(def), nil
}

// PolicyPatch changes the fields set: set to null, a field is unset.
type PolicyPatch struct {
	SecondFactors                               Change[[]string]
	PasskeySignIn, AllowSignup, RequireApproval Change[bool]
	SignupFolderID                              Change[uuid.UUID]
}

// field is Policy.Field for a patch: the change of the boolean field name; nil for an unknown
// name and for the fields that are not booleans.
func (p *PolicyPatch) field(name string) *Change[bool] {
	switch name {
	case "passkey_sign_in":
		return &p.PasskeySignIn
	case "allow_signup":
		return &p.AllowSignup
	case "require_approval":
		return &p.RequireApproval
	}
	return nil
}

// boolVal is how the audit trail shows a nullable boolean: null, true or false.
func boolVal(b *bool) any {
	if b == nil {
		return nil
	}
	return *b
}

// storedFactors is a list of methods as the column stores it; nil for null.
func storedFactors(ms *[]string) *string {
	if ms == nil {
		return nil
	}
	v := FormatSecondFactors(*ms)
	return &v
}

// factorsVal is how the audit trail shows a stored list of methods: null or the list.
func factorsVal(v *string) any {
	if v == nil {
		return nil
	}
	ms, _ := splitSecondFactors(*v)
	return ms
}

// uuidVal is how the audit trail shows a nullable id: null or the id.
func uuidVal(id *uuid.UUID) any {
	if id == nil {
		return nil
	}
	return *id
}

// UpdatePolicy applies p to the sign-in setting and returns the default's settings as stored.
// allow (may be nil) sees the sign-in setting that would apply after the change, configured values
// laid over, inside the transaction, and refuses it by returning an error, which UpdatePolicy
// returns with nothing changed. Switching the effective passkey sign-in off ends every session
// and grant made without a password (PasswordlessOff) in the same transaction. The event
// policy.update lists each changed field with its old and new value; a patch that changes nothing
// writes nothing. A sign-up
// folder set must name a folder (else an *InvalidError on signup_folder_id); whether the caller
// may name it is the caller's check. A list of second factors must name methods, each once (else
// an *InvalidError on second_factors); it is stored in canonical order.
func (s *Service) UpdatePolicy(ctx context.Context, actor Actor, p PolicyPatch, allow func(after SignInPolicy) error) (Settings, error) {
	if v := p.SecondFactors; v.Set && v.Value != nil {
		ms, ok := ParseSecondFactors(*v.Value)
		if !ok {
			return Settings{}, invalid("second_factors", "must name totp, passkey or mail, each once")
		}
		p.SecondFactors.Value = &ms
	}
	conf, configured := s.configuredScope(DefaultSettingsID)
	if configured {
		if err := conf.policyConfigured(&p); err != nil {
			return Settings{}, err
		}
	}
	// effective is what applies with own stored: the configured values laid over.
	effective := func(own Settings) SignInPolicy {
		if configured {
			conf.apply(&own)
		}
		return EffectivePolicy(own)
	}
	var own Settings
	err := s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		sc, err := lockScope(tx, DefaultSettingsID, "policy")
		if err != nil {
			return err
		}
		var found bool
		if own, found, err = takeSettings(tx, DefaultSettingsID); err != nil {
			return err
		}
		before := effective(own)
		changes, cols := map[string]any{}, map[string]any{}
		if v := p.SecondFactors; v.Set && !eqStr(storedFactors(v.Value), own.Policy.SecondFactors) {
			val := storedFactors(v.Value)
			changes["second_factors"] = [2]any{factorsVal(own.Policy.SecondFactors), factorsVal(val)}
			cols["second_factors"] = val
			own.Policy.SecondFactors = val
		}
		for _, name := range policyBools {
			v, dst := p.field(name), own.Policy.Field(name)
			if !v.Set || eqBool(v.Value, *dst) {
				continue
			}
			changes[name] = [2]any{boolVal(*dst), boolVal(v.Value)}
			cols[name] = v.Value
			*dst = v.Value
		}
		if f := p.SignupFolderID; f.Set && !eqUUID(f.Value, own.Policy.SignupFolderID) {
			if f.Value != nil {
				if found, err := exists(tx, &objectRow{}, "id = ? AND kind = ?", *f.Value, KindFolderN); err != nil {
					return err
				} else if !found {
					return invalid("signup_folder_id", "not a folder")
				}
			}
			changes["signup_folder_id"] = [2]any{uuidVal(own.Policy.SignupFolderID), uuidVal(f.Value)}
			cols["signup_folder_id"] = f.Value
			own.Policy.SignupFolderID = f.Value
		}
		if len(changes) == 0 {
			return nil
		}
		after := effective(own)
		if allow != nil {
			if err := allow(after); err != nil {
				return err
			}
		}
		if err := s.saveSettings(tx, &own, found, cols); err != nil {
			return err
		}
		if before.PasskeySignIn && !after.PasskeySignIn {
			if err := s.endPasswordless(tx); err != nil {
				return err
			}
		}
		sc.detail["changes"] = changes
		return s.record(tx, actor, "policy.update", sc.target, sc.kind, nil, sc.detail)
	})
	if err != nil {
		return Settings{}, err
	}
	return own, nil
}

// endPasswordless calls PasswordlessOff's subscribers: every session and grant made without a
// password ends.
func (s *Service) endPasswordless(tx *gorm.DB) error {
	for _, end := range s.PasswordlessOff {
		if err := end(tx); err != nil {
			return err
		}
	}
	return nil
}

// EndPasswordlessIfOff ends every session and grant made without a password while passkeys may
// not sign in on their own; run at start, after Configure, since a configured value changes
// without a write.
func (s *Service) EndPasswordlessIfOff(ctx context.Context) error {
	p, err := s.Policy(ctx)
	if err != nil || p.PasskeySignIn {
		return err
	}
	return s.db.WithContext(ctx).Transaction(s.endPasswordless)
}

func eqBool(a, b *bool) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }

func eqStr(a, b *string) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }

func eqUUID(a, b *uuid.UUID) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

// SignUp is the server-wide sign-up (self-signup design.md Decision 3): open, into Folder,
// needing approval.
type SignUp struct {
	Open     bool
	Folder   Folder // when Open
	Approval bool
}

// SignUpSettings returns the sign-up. Open only when the effective allow_signup is on and the
// effective folder exists. Settings through readSettings; one more query for the folder.
func (s *Service) SignUpSettings(ctx context.Context) (SignUp, error) {
	p, err := s.Policy(ctx)
	if err != nil {
		return SignUp{}, err
	}
	out := SignUp{Approval: p.RequireApproval}
	if !p.AllowSignup || p.SignupFolderID == nil {
		return out, nil
	}
	f, err := loadFolder(s.db.WithContext(ctx), *p.SignupFolderID)
	switch {
	case errors.Is(err, ErrNotFound):
		return out, nil
	case err != nil:
		return SignUp{}, err
	}
	out.Open, out.Folder = true, f
	return out, nil
}

// SignupClients returns the directory clients (never the admin client) whose principals list
// folderID or a folder above it: those admitting users of that folder (Decision 20). Empty for a
// folder that does not exist.
func (s *Service) SignupClients(ctx context.Context, folderID uuid.UUID) ([]uuid.UUID, error) {
	tx := s.db.WithContext(ctx)
	f, err := loadFolder(tx, folderID)
	if errors.Is(err, ErrNotFound) {
		return []uuid.UUID{}, nil
	} else if err != nil {
		return nil, err
	}
	line, err := PathIDs(f.Path) // the folders from the root down to folderID
	if err != nil {
		return nil, err
	}
	out := []uuid.UUID{}
	err = tx.Model(&ClientPrincipal{}).Distinct("client_id").
		Where("principal_id IN ? AND client_id <> ?", line, AdminClientID).Pluck("client_id", &out).Error
	return out, err
}
