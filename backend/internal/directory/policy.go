package directory

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Policy is the sign-in setting, the second group of columns of the default's settings row
// (one-sign-in-setting design.md Decision 1, sign-in-requirement design.md Decisions 1 and 5). A
// nil field is unset: its built-in value applies. A client's row never carries one.
type Policy struct {
	PasskeyFirstFactor           *bool   `gorm:"column:passkey_first_factor"`
	SecondFactorRequired         *bool   `gorm:"column:second_factor_required"`
	SecondFactorMethods          *string `gorm:"column:second_factor_methods"` // comma-separated; "" for none
	SecondFactorUserVerification *bool   `gorm:"column:second_factor_user_verification"`
	MailFallback                 *bool   `gorm:"column:mail_fallback"`
	AdminSecondFactorMethods     *string `gorm:"column:admin_second_factor_methods"` // "" for the server's
	AdminRequireUserVerification *bool   `gorm:"column:admin_require_user_verification"`
	AdminRefusePasskeyAlone      *bool   `gorm:"column:admin_refuse_passkey_alone"`
	AdminRefuseMailFallback      *bool   `gorm:"column:admin_refuse_mail_fallback"`
	// AdminRequireSecondFactor is set only by configuration (the break-glass field), never stored.
	AdminRequireSecondFactor *bool      `gorm:"-"`
	AllowSignup              *bool      `gorm:"column:allow_signup"`
	RequireApproval          *bool      `gorm:"column:require_approval"`
	SignupFolderID           *uuid.UUID `gorm:"column:signup_folder_id"` // no foreign key: a deleted folder closes sign-up
}

// IsZero reports a policy that stores nothing.
func (p Policy) IsZero() bool {
	for _, name := range policyBools {
		if *p.Field(name) != nil {
			return false
		}
	}
	return p.SecondFactorMethods == nil && p.AdminSecondFactorMethods == nil && p.SignupFolderID == nil
}

// PolicyFields are the stored policy's field names, in canonical order: the API's field names.
var PolicyFields = []string{"passkey_first_factor", "second_factor_required", "second_factor_methods",
	"second_factor_user_verification", "mail_fallback", "admin_second_factor_methods",
	"admin_require_user_verification", "admin_refuse_passkey_alone", "admin_refuse_mail_fallback",
	"allow_signup", "require_approval", "signup_folder_id"}

// policyBools are the stored boolean policy fields, in canonical order.
var policyBools = []string{"passkey_first_factor", "second_factor_required", "second_factor_user_verification",
	"mail_fallback", "admin_require_user_verification", "admin_refuse_passkey_alone", "admin_refuse_mail_fallback",
	"allow_signup", "require_approval"}

// policyLists are the policy fields holding a list of methods, in canonical order.
var policyLists = []string{"second_factor_methods", "admin_second_factor_methods"}

// Field returns the storage of the boolean policy field name, admin_require_second_factor
// included; nil for an unknown name and for the fields that are not booleans.
func (p *Policy) Field(name string) **bool {
	switch name {
	case "passkey_first_factor":
		return &p.PasskeyFirstFactor
	case "second_factor_required":
		return &p.SecondFactorRequired
	case "second_factor_user_verification":
		return &p.SecondFactorUserVerification
	case "mail_fallback":
		return &p.MailFallback
	case "admin_require_user_verification":
		return &p.AdminRequireUserVerification
	case "admin_refuse_passkey_alone":
		return &p.AdminRefusePasskeyAlone
	case "admin_refuse_mail_fallback":
		return &p.AdminRefuseMailFallback
	case "admin_require_second_factor":
		return &p.AdminRequireSecondFactor
	case "allow_signup":
		return &p.AllowSignup
	case "require_approval":
		return &p.RequireApproval
	}
	return nil
}

// List returns the storage of the list field name; nil for another name.
func (p *Policy) List(name string) **string {
	switch name {
	case "second_factor_methods":
		return &p.SecondFactorMethods
	case "admin_second_factor_methods":
		return &p.AdminSecondFactorMethods
	}
	return nil
}

// Second-factor methods (sign-in-requirement design.md Decision 1), in canonical order. The mail
// code is no method: it is the fallback of mail_fallback.
const (
	MethodTOTP    = "totp"    // an authenticator app; recovery codes count with it
	MethodPasskey = "passkey" // any passkey after the password
)

// Methods are the second-factor methods in canonical order.
var Methods = []string{MethodTOTP, MethodPasskey}

// ParseMethods reads a list of methods into canonical order; false for an unknown method or one
// named twice. An empty list is a value.
func ParseMethods(items []string) ([]string, bool) {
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

// FormatMethods is how a column stores a list of methods: comma-separated, "" for none.
func FormatMethods(ms []string) string { return strings.Join(ms, ",") }

// SplitMethods reads a column's text; false when it is not a stored list.
func SplitMethods(s string) ([]string, bool) {
	if s == "" {
		return []string{}, true
	}
	return ParseMethods(strings.Split(s, ","))
}

// Factor kinds: what a sign-in proved, stored on its session and grants (sign-in-methods
// design.md Decision 2). Every judgement compares them with the switches in force.
const (
	FactorPassword     = "password"
	FactorTOTP         = "totp"
	FactorRecovery     = "recovery"
	FactorPasskey      = "passkey"       // a passkey after the password
	FactorPasskeyUV    = "passkey_uv"    // besides passkey: that answer carried user verification
	FactorPasskeyAlone = "passkey_alone" // a passkey with user verification, alone
	FactorMail         = "mail"          // a mail code of the purpose second-factor
)

var factorOrder = []string{FactorPassword, FactorTOTP, FactorRecovery, FactorPasskey, FactorPasskeyUV, FactorPasskeyAlone, FactorMail}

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
	PasskeyFirstFactor           bool     // a passkey with user verification signs in alone
	SecondFactorRequired         bool     // every sign-in needs a second factor
	SecondFactorMethods          []string // the methods users may enrol and that count, canonical order
	SecondFactorUserVerification bool     // a passkey counts only with user verification
	MailFallback                 bool     // a mail code for users holding no factor that counts
	AdminRequireSecondFactor     bool     // the admin app requires a second factor (configuration only)
	AdminRequirement             ClientRequirement
	AllowSignup, RequireApproval bool
	SignupFolderID               *uuid.UUID // nil: no folder
}

// Allows reports the method m among the server's second-factor methods: users may enrol it.
func (p SignInPolicy) Allows(m string) bool { return slices.Contains(p.SecondFactorMethods, m) }

// ClientRequirement is how an application tightens the server's setting (sign-in-requirement
// design.md Decision 3): a client's columns, or the admin app's fields of the setting.
type ClientRequirement struct {
	RequireSecondFactor bool
	Methods             []string // canonical order; empty: the server's
	RequireUV           bool
	RefusePasskeyAlone  bool
	RefuseMailFallback  bool
}

// Requirement is what a sign-in must hold for one target: the server's setting tightened by the
// application and, for one request, by acr_values=mfa (sign-in-requirement design.md Decision 4).
type Requirement struct {
	SecondFactor bool     // a second factor is required
	Methods      []string // methods whose factors count: the server's, narrowed by the application's
	UV           bool     // a passkey counts only together with passkey_uv
	Disjoint     bool     // the application named methods, none of which the server offers
	PasskeyAlone bool     // passkey_alone counts as both factors
	MailFallback bool     // mail counts
	// Preferred: SecondFactor comes only from acr_values=mfa, a preference (oidc-conformance
	// design.md Decision 4): required of a user who holds a factor of Methods, of nobody else.
	Preferred bool
}

// Floor is the server's setting itself: My profile's requirement and that of every target that
// is not an authorization request.
func (p SignInPolicy) Floor() Requirement {
	return Requirement{
		SecondFactor: p.SecondFactorRequired, Methods: slices.Clone(p.SecondFactorMethods),
		UV: p.SecondFactorUserVerification, PasskeyAlone: p.PasskeyFirstFactor, MailFallback: p.MailFallback,
	}
}

// For is the requirement of an application tightening the floor by c: never looser.
func (p SignInPolicy) For(c ClientRequirement) Requirement {
	r := p.Floor()
	r.SecondFactor = r.SecondFactor || c.RequireSecondFactor
	if len(c.Methods) > 0 {
		var ms []string
		for _, m := range r.Methods {
			if slices.Contains(c.Methods, m) {
				ms = append(ms, m)
			}
		}
		r.Methods, r.Disjoint = ms, len(ms) == 0
	}
	r.UV = r.UV || c.RequireUV
	r.PasskeyAlone = r.PasskeyAlone && !c.RefusePasskeyAlone
	r.MailFallback = r.MailFallback && !c.RefuseMailFallback
	return r
}

// Admin is the requirement of the built-in admin client, and with it the admin app: the admin
// fields of the setting tightening the floor, and a second factor unless configuration set
// admin_require_second_factor false.
func (p SignInPolicy) Admin() Requirement {
	r := p.For(p.AdminRequirement)
	r.SecondFactor = r.SecondFactor || p.AdminRequireSecondFactor
	return r
}

// WithMFA is r for a request with mfa in acr_values: a second factor required.
func (r Requirement) WithMFA() Requirement {
	r.SecondFactor = true
	return r
}

// PreferMFA is r for an authorization request with mfa in acr_values (oidc-conformance design.md
// Decision 4): a second factor preferred, unless r already requires one or requiring one would
// make r unmeetable, when r is returned as it is.
func (r Requirement) PreferMFA() Requirement {
	if r.SecondFactor || r.WithMFA().Unmeetable() {
		return r
	}
	r.SecondFactor, r.Preferred = true, true
	return r
}

// WithoutPreference is r without a preferred second factor: what a user who holds no factor of
// its methods must meet.
func (r Requirement) WithoutPreference() Requirement {
	if r.Preferred {
		r.SecondFactor, r.Preferred = false, false
	}
	return r
}

// Has reports the method m among r's methods.
func (r Requirement) Has(m string) bool { return slices.Contains(r.Methods, m) }

// Counts reports a kind in f that counts as a second factor for r: a TOTP or recovery code while
// totp is among its methods, a passkey while passkey is (with passkey_uv where r asks user
// verification), a mail code while r accepts the mail fallback.
func (r Requirement) Counts(f Factors) bool {
	return (r.Has(MethodTOTP) && (f.Has(FactorTOTP) || f.Has(FactorRecovery))) ||
		(r.Has(MethodPasskey) && f.Has(FactorPasskey) && (!r.UV || f.Has(FactorPasskeyUV))) ||
		(r.MailFallback && f.Has(FactorMail))
}

// Meets reports whether a sign-in with the factors f meets r: a passkey alone exactly when r
// accepts one; otherwise the password, with a kind that counts or while r requires no second
// factor. Nothing meets an unmeetable requirement.
func (r Requirement) Meets(f Factors) bool {
	switch {
	case r.Disjoint:
		return false
	case f.Has(FactorPasskeyAlone):
		return r.PasskeyAlone
	case !f.Has(FactorPassword):
		return false
	}
	return !r.SecondFactor || r.Counts(f)
}

// Unmeetable reports a requirement no sign-in can meet: the application's own methods share none
// with the server's, or a second factor is required while there is no method, no passkey alone and
// no mail fallback.
func (r Requirement) Unmeetable() bool {
	return r.Disjoint || (r.SecondFactor && len(r.Methods) == 0 && !r.PasskeyAlone && !r.MailFallback)
}

// ACR is the acr claim of a sign-in with the factors f under r: "mfa" exactly when a kind that
// counts or a passkey alone r accepts was used, else "pwd".
func (r Requirement) ACR(f Factors) string {
	if (r.PasskeyAlone && f.Has(FactorPasskeyAlone)) || (f.Has(FactorPassword) && r.Counts(f)) {
		return "mfa"
	}
	return "pwd"
}

// boolOr is *b, or def when b is nil.
func boolOr(b *bool, def bool) bool {
	if b == nil {
		return def
	}
	return *b
}

// methodsOr is the stored list v, or def when v is unset or not a stored list (the writes refuse
// such a list).
// UnreadableMethod stands for a stored list of methods that could not be read: no method is named
// so, so the list shares none with the server's and the requirement it tightens is unmeetable.
const UnreadableMethod = "unreadable"

// Unreadable is the list of methods a stored text that cannot be read gives.
func Unreadable() []string { return []string{UnreadableMethod} }

// unreadableLog is where an unreadable stored list is reported (the directory's logger once New
// ran).
var unreadableLog atomic.Pointer[slog.Logger]

// unreadable logs a stored list of methods that could not be read: where, never its text.
func unreadable(column string, args ...any) {
	l := unreadableLog.Load()
	if l == nil {
		l = slog.Default()
	}
	l.Warn("stored second-factor methods unreadable; they count nothing", append([]any{"column", column}, args...)...)
}

// strictMethods reads a stored list of methods that tightens another (the admin app's): nil while
// unset or empty (the server's), Unreadable for a text it cannot read.
func strictMethods(v *string, column string) []string {
	if v == nil {
		return nil
	}
	ms, ok := SplitMethods(*v)
	if !ok {
		unreadable(column)
		return Unreadable()
	}
	if len(ms) == 0 {
		return nil
	}
	return ms
}

func methodsOr(v *string, def []string) []string {
	if v != nil {
		if ms, ok := SplitMethods(*v); ok {
			return ms
		}
	}
	return slices.Clone(def)
}

// EffectivePolicy is def's policy with the built-in values where it sets none: a second factor
// required, the authenticator app and passkeys as methods with or without user verification, no
// mail fallback, passkey sign-in off; the admin app requiring a second factor and adding nothing
// else; sign-up closed, no folder.
func EffectivePolicy(def Settings) SignInPolicy {
	p := def.Policy
	return SignInPolicy{
		PasskeyFirstFactor:           boolOr(p.PasskeyFirstFactor, false),
		SecondFactorRequired:         boolOr(p.SecondFactorRequired, true),
		SecondFactorMethods:          methodsOr(p.SecondFactorMethods, Methods),
		SecondFactorUserVerification: boolOr(p.SecondFactorUserVerification, false),
		MailFallback:                 boolOr(p.MailFallback, false),
		AdminRequireSecondFactor:     boolOr(p.AdminRequireSecondFactor, true),
		AdminRequirement: ClientRequirement{
			Methods:            strictMethods(p.AdminSecondFactorMethods, "settings.admin_second_factor_methods"),
			RequireUV:          boolOr(p.AdminRequireUserVerification, false),
			RefusePasskeyAlone: boolOr(p.AdminRefusePasskeyAlone, false),
			RefuseMailFallback: boolOr(p.AdminRefuseMailFallback, false),
		},
		AllowSignup:     boolOr(p.AllowSignup, false),
		RequireApproval: boolOr(p.RequireApproval, false),
		SignupFolderID:  p.SignupFolderID,
	}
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

// policyIn is Policy inside the transaction tx, configured values laid over: what a write
// checks against.
func (s *Service) policyIn(tx *gorm.DB) (SignInPolicy, error) {
	def := Settings{ID: DefaultSettingsID}
	err := tx.Select(settingsCols).Where("id = ?", DefaultSettingsID).Take(&def).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return SignInPolicy{}, err
	}
	if conf, ok := s.configuredScope(DefaultSettingsID); ok {
		conf.apply(&def)
	}
	return EffectivePolicy(def), nil
}

// PolicyPatch changes the fields set: set to null, a field is unset. admin_require_second_factor
// is no field of it: configuration alone sets it.
type PolicyPatch struct {
	SecondFactorMethods, AdminSecondFactorMethods Change[[]string]
	PasskeyFirstFactor, SecondFactorRequired, SecondFactorUserVerification, MailFallback,
	AdminRequireUserVerification, AdminRefusePasskeyAlone, AdminRefuseMailFallback,
	AllowSignup, RequireApproval Change[bool]
	SignupFolderID Change[uuid.UUID]
}

// field is Policy.Field for a patch: the change of the boolean field name; nil for an unknown
// name and for the fields that are not booleans.
func (p *PolicyPatch) field(name string) *Change[bool] {
	switch name {
	case "passkey_first_factor":
		return &p.PasskeyFirstFactor
	case "second_factor_required":
		return &p.SecondFactorRequired
	case "second_factor_user_verification":
		return &p.SecondFactorUserVerification
	case "mail_fallback":
		return &p.MailFallback
	case "admin_require_user_verification":
		return &p.AdminRequireUserVerification
	case "admin_refuse_passkey_alone":
		return &p.AdminRefusePasskeyAlone
	case "admin_refuse_mail_fallback":
		return &p.AdminRefuseMailFallback
	case "allow_signup":
		return &p.AllowSignup
	case "require_approval":
		return &p.RequireApproval
	}
	return nil
}

// list is Policy.List for a patch.
func (p *PolicyPatch) list(name string) *Change[[]string] {
	switch name {
	case "second_factor_methods":
		return &p.SecondFactorMethods
	case "admin_second_factor_methods":
		return &p.AdminSecondFactorMethods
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

// storedMethods is a list of methods as the column stores it; nil for null.
func storedMethods(ms *[]string) *string {
	if ms == nil {
		return nil
	}
	v := FormatMethods(*ms)
	return &v
}

// methodsVal is how the audit trail shows a stored list of methods: null or the list.
func methodsVal(v *string) any {
	if v == nil {
		return nil
	}
	ms, _ := SplitMethods(*v)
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
// may name it is the caller's check. A list of methods must name methods, each once (else an
// *InvalidError on its field); it is stored in canonical order.
func (s *Service) UpdatePolicy(ctx context.Context, actor Actor, p PolicyPatch, allow func(after SignInPolicy) error) (Settings, error) {
	for _, name := range policyLists {
		if v := p.list(name); v.Set && v.Value != nil {
			ms, ok := ParseMethods(*v.Value)
			if !ok {
				return Settings{}, invalid(name, "second_factor_methods", "must name totp or passkey, each once")
			}
			v.Value = &ms
		}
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
		for _, name := range policyLists {
			v, dst := p.list(name), own.Policy.List(name)
			if !v.Set || eqStr(storedMethods(v.Value), *dst) {
				continue
			}
			val := storedMethods(v.Value)
			changes[name] = [2]any{methodsVal(*dst), methodsVal(val)}
			cols[name] = val
			*dst = val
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
					return invalid("signup_folder_id", "not_folder", "not a folder")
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
		if before.PasskeyFirstFactor && !after.PasskeyFirstFactor {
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
	if err != nil || p.PasskeyFirstFactor {
		return err
	}
	return s.db.WithContext(ctx).Transaction(s.endPasswordless)
}

// CheckMeetable refuses a sign-in setting that leaves the server's or the admin app's requirement
// unmeetable, naming the configured sign-in fields: run at start, after Configure, since only
// configuration can reach that state (sign-in-requirement design.md Decision 1).
func (s *Service) CheckMeetable(ctx context.Context) error {
	p, err := s.Policy(ctx)
	if err != nil {
		return err
	}
	var which []string
	if p.Floor().Unmeetable() {
		which = append(which, "the server's")
	}
	if p.Admin().Unmeetable() {
		which = append(which, "the admin app's")
	}
	if which == nil {
		return nil
	}
	var named []string
	if sc, ok := s.configuredScope(DefaultSettingsID); ok {
		for _, f := range ConfiguredFields {
			src := sc.Source[f]
			if src == "" || !(slices.Contains(PolicyFields, f) || f == "admin_require_second_factor") ||
				f == "allow_signup" || f == "require_approval" || f == "signup_folder_id" {
				continue
			}
			if src == "IDP_SETTINGS_FILE" {
				src += " default." + f
			}
			named = append(named, src)
		}
	}
	msg := "the sign-in setting leaves " + strings.Join(which, " and ") + " requirement unmeetable " +
		"(a second factor required, but no method, no passkey alone and no mail fallback, the admin app's methods none of the server's, or a stored list of methods that cannot be read)"
	if len(named) > 0 {
		msg += "; configured: " + strings.Join(named, ", ")
	}
	return errors.New(msg)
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
