package directory

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Policy is the sign-in policy, the second group of columns of a Settings row (sign-in-policy
// design.md Decisions 1, 2). A nil field inherits: on a client, the default's value; on the
// default, the built-in value (false; for the passkey uses, those of passkey-matrix design.md
// Decision 2).
type Policy struct {
	RequireMFA     *bool `gorm:"column:require_mfa"`
	RequirePasskey *bool `gorm:"column:require_passkey"`
	// The passkey uses (passkey-matrix design.md Decision 1): "sign-in", "second-factor" or
	// "none", by kind of passkey answer.
	PasskeyKeyUV    *string    `gorm:"column:passkey_key_uv"`
	PasskeyKey      *string    `gorm:"column:passkey_key"`
	PasskeySyncedUV *string    `gorm:"column:passkey_synced_uv"`
	PasskeySynced   *string    `gorm:"column:passkey_synced"`
	AllowSignup     *bool      `gorm:"column:allow_signup"`
	RequireApproval *bool      `gorm:"column:require_approval"`
	SignupFolderID  *uuid.UUID `gorm:"column:signup_folder_id"` // no foreign key: a deleted folder closes sign-up
	Overridable     string     `gorm:"column:overridable"`      // the default's only; space-separated, canonical order
}

// IsZero reports a policy that sets nothing.
func (p Policy) IsZero() bool {
	return p.RequireMFA == nil && p.RequirePasskey == nil && p.AllowSignup == nil &&
		p.RequireApproval == nil && p.SignupFolderID == nil && p.Overridable == "" &&
		p.PasskeyKeyUV == nil && p.PasskeyKey == nil && p.PasskeySyncedUV == nil && p.PasskeySynced == nil
}

// PolicyFields are the policy's field names, in canonical order: the API's field names and the
// names in the default's overridable list.
var PolicyFields = []string{"require_mfa", "require_passkey", "passkey_key_uv", "passkey_key", "passkey_synced_uv",
	"passkey_synced", "allow_signup", "require_approval", "signup_folder_id"}

// PasskeyFields are the passkey uses' field names, indexed by PasskeyKind.
var PasskeyFields = [4]string{"passkey_key_uv", "passkey_key", "passkey_synced_uv", "passkey_synced"}

// policyBools are the boolean policy fields, in canonical order.
var policyBools = []string{"require_mfa", "require_passkey", "allow_signup", "require_approval"}

// Field returns the storage of the boolean policy field name; nil for an unknown name and for
// the fields that are not booleans.
func (p *Policy) Field(name string) **bool {
	switch name {
	case "require_mfa":
		return &p.RequireMFA
	case "require_passkey":
		return &p.RequirePasskey
	case "allow_signup":
		return &p.AllowSignup
	case "require_approval":
		return &p.RequireApproval
	}
	return nil
}

// passkey returns the storage of the passkey use of kind k.
func (p *Policy) passkey(k PasskeyKind) **string {
	switch k {
	case KindKeyUV:
		return &p.PasskeyKeyUV
	case KindKey:
		return &p.PasskeyKey
	case KindSyncedUV:
		return &p.PasskeySyncedUV
	}
	return &p.PasskeySynced
}

// Passkey is the stored passkey use of kind k, nil when unset.
func (p Policy) Passkey(k PasskeyKind) *string { return *p.passkey(k) }

// PasskeyKind is a kind of passkey answer (passkey-matrix design.md Decision 1): a security key
// (backup-eligible flag off) or a synced passkey (on), with or without user verification. The
// order is the order of the session's list of kinds.
type PasskeyKind int

const (
	KindKeyUV PasskeyKind = iota
	KindKey
	KindSyncedUV
	KindSynced
)

var kindNames = [4]string{"key-uv", "key", "synced-uv", "synced"}

// String is the kind's token in a session's list: key-uv, key, synced-uv, synced.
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

// UV reports a kind of answer with user verification.
func (k PasskeyKind) UV() bool { return k == KindKeyUV || k == KindSyncedUV }

// WithUV is the kind of an answer of the same passkey with user verification.
func (k PasskeyKind) WithUV() PasskeyKind { return KindOf(k == KindSyncedUV || k == KindSynced, true) }

// ParseKinds reads a session's list of kinds; unknown tokens are skipped.
func ParseKinds(s string) []PasskeyKind {
	var out []PasskeyKind
	for t := range strings.FieldsSeq(s) {
		if i := slices.Index(kindNames[:], t); i >= 0 {
			out = append(out, PasskeyKind(i))
		}
	}
	return out
}

// FormatKinds is the list of kinds as a session stores it: each once, in the order of PasskeyKind.
func FormatKinds(kinds ...PasskeyKind) string {
	var out []string
	for k := KindKeyUV; k <= KindSynced; k++ {
		if slices.Contains(kinds, k) {
			out = append(out, k.String())
		}
	}
	return strings.Join(out, " ")
}

// PasskeyUse is what an answer of a kind may do, ordered: UseNone < UseSecondFactor < UseSignIn.
type PasskeyUse int

const (
	UseNone         PasskeyUse = iota // not accepted
	UseSecondFactor                   // only after the password
	UseSignIn                         // alone, and as second factor
)

var useNames = [3]string{"none", "second-factor", "sign-in"}

func (u PasskeyUse) String() string { return useNames[u] }

// ParsePasskeyUse reads a use by its name; false for any other text.
func ParsePasskeyUse(s string) (PasskeyUse, bool) {
	i := slices.Index(useNames[:], s)
	return PasskeyUse(max(i, 0)), i >= 0
}

// builtinPasskeys are the uses of an unset default (passkey-matrix design.md Decision 2): what
// IDP_PASSKEY_LEVEL=second-factor did.
var builtinPasskeys = [4]PasskeyUse{UseSignIn, UseSecondFactor, UseSignIn, UseSecondFactor}

// OverridableList is the default's overridable fields as a list (empty, never nil).
func (p Policy) OverridableList() []string {
	f := strings.Fields(p.Overridable)
	if f == nil {
		return []string{}
	}
	return f
}

// SignInPolicy is what applies to one scope: nothing unset left.
type SignInPolicy struct {
	RequireMFA, RequirePasskey, AllowSignup, RequireApproval bool
	SignupFolderID                                           *uuid.UUID // nil: no folder
	// Passkeys are the uses by kind of answer, as entered; Use applies the rule that an answer
	// with user verification never counts less.
	Passkeys [4]PasskeyUse
}

// MFA reports whether a second factor is demanded: a passkey requirement implies one.
func (p SignInPolicy) MFA() bool { return p.RequireMFA || p.RequirePasskey }

// Use is what an answer of kind k may do (passkey-matrix design.md Decision 4): an answer with
// user verification counts the higher of its own cell and that of the same passkey without.
func (p SignInPolicy) Use(k PasskeyKind) PasskeyUse {
	if k.UV() {
		return max(p.Passkeys[k], p.Passkeys[k+1])
	}
	return p.Passkeys[k]
}

// EffectivePolicy lays own (a client's row, or empty settings) over def: per field, the default's
// value when the default does not let clients override it, else own's when set, else the default's;
// an unset default counts as false, an unset default folder as none, an unset default passkey use
// as its built-in. A stored use that is not a use counts as none (the writes refuse it).
func EffectivePolicy(def, own Settings) SignInPolicy {
	ovr := def.Policy.OverridableList()
	value := func(name string) bool {
		v := *def.Policy.Field(name)
		if o := *own.Policy.Field(name); o != nil && slices.Contains(ovr, name) {
			v = o
		}
		return v != nil && *v
	}
	folder := def.Policy.SignupFolderID
	if o := own.Policy.SignupFolderID; o != nil && slices.Contains(ovr, "signup_folder_id") {
		folder = o
	}
	out := SignInPolicy{
		RequireMFA: value("require_mfa"), RequirePasskey: value("require_passkey"),
		AllowSignup: value("allow_signup"), RequireApproval: value("require_approval"),
		SignupFolderID: folder,
	}
	for k := KindKeyUV; k <= KindSynced; k++ {
		use := builtinPasskeys[k]
		if v := def.Policy.Passkey(k); v != nil {
			use, _ = ParsePasskeyUse(*v)
		}
		if o := own.Policy.Passkey(k); o != nil && slices.Contains(ovr, PasskeyFields[k]) {
			use, _ = ParsePasskeyUse(*o)
		}
		out.Passkeys[k] = use
	}
	return out
}

// Locked lists the fields a client may not set: every policy field not in def's overridable list.
func Locked(def Settings) []string {
	ovr := def.Policy.OverridableList()
	out := []string{}
	for _, f := range PolicyFields {
		if !slices.Contains(ovr, f) {
			out = append(out, f)
		}
	}
	return out
}

// PolicyFor returns the effective policy of the client with object id id; AdminClientID and
// DefaultSettingsID give the default's. One query, through readSettings.
func (s *Service) PolicyFor(ctx context.Context, id uuid.UUID) (SignInPolicy, error) {
	def, own, _, err := s.readSettings(ctx, id, "")
	if err != nil {
		return SignInPolicy{}, err
	}
	return EffectivePolicy(def, own), nil
}

// PolicyBySlug is PolicyFor for a client_id: one that names no directory client (idp-admin
// included) gives the default's. "" demands nothing: no client, no policy.
func (s *Service) PolicyBySlug(ctx context.Context, slug string) (SignInPolicy, error) {
	if slug == "" {
		return SignInPolicy{}, nil
	}
	def, own, _, err := s.readSettings(ctx, DefaultSettingsID, slug)
	if err != nil {
		return SignInPolicy{}, err
	}
	return EffectivePolicy(def, own), nil
}

// LockedError refuses setting a field the default does not let clients override.
type LockedError struct{ Field string }

func (e *LockedError) Error() string { return e.Field + ": locked by the default" }

// PolicyPatch changes the fields set: set to null, a field is unset. Overridable, the default's
// only, replaces the list when non-nil.
type PolicyPatch struct {
	RequireMFA, RequirePasskey, AllowSignup, RequireApproval Change[bool]
	Passkeys                                                 [4]Change[string] // by PasskeyKind
	SignupFolderID                                           Change[uuid.UUID]
	Overridable                                              *[]string
}

// field is Policy.Field for a patch: the change of the boolean field name; nil for an unknown
// name and for the fields that are not booleans.
func (p *PolicyPatch) field(name string) *Change[bool] {
	switch name {
	case "require_mfa":
		return &p.RequireMFA
	case "require_passkey":
		return &p.RequirePasskey
	case "allow_signup":
		return &p.AllowSignup
	case "require_approval":
		return &p.RequireApproval
	}
	return nil
}

// canonicalOverridable validates names against PolicyFields and returns them de-duplicated in
// canonical order, space-separated.
func canonicalOverridable(names []string) (string, error) {
	for _, n := range names {
		if !slices.Contains(PolicyFields, n) {
			return "", invalid("overridable", "unknown field "+n)
		}
	}
	var out []string
	for _, f := range PolicyFields {
		if slices.Contains(names, f) {
			out = append(out, f)
		}
	}
	return strings.Join(out, " "), nil
}

// boolVal is how the audit trail shows a nullable boolean: null, true or false.
func boolVal(b *bool) any {
	if b == nil {
		return nil
	}
	return *b
}

// strVal is how the audit trail shows a nullable text: null or the text.
func strVal(v *string) any {
	if v == nil {
		return nil
	}
	return *v
}

// uuidVal is how the audit trail shows a nullable id: null or the id.
func uuidVal(id *uuid.UUID) any {
	if id == nil {
		return nil
	}
	return *id
}

// UpdatePolicy applies p to the sign-in policy of id (DefaultSettingsID or a client's id) and
// returns the default's settings and id's (both the default's for the default). The event
// policy.update lists each changed field with its old and new value; a patch that changes
// nothing writes nothing. A sign-up folder set must name a folder (else an *InvalidError on
// signup_folder_id); whether the caller may name it is the caller's check.
func (s *Service) UpdatePolicy(ctx context.Context, actor Actor, id uuid.UUID, p PolicyPatch) (def, own Settings, err error) {
	for k, v := range p.Passkeys {
		if v.Set && v.Value != nil {
			if _, ok := ParsePasskeyUse(*v.Value); !ok {
				return def, own, invalid(PasskeyFields[k], "must be sign-in, second-factor or none")
			}
		}
	}
	var ovr *string
	if p.Overridable != nil {
		if id != DefaultSettingsID {
			return def, own, invalid("overridable", "only the default has overridable fields")
		}
		c, err := canonicalOverridable(*p.Overridable)
		if err != nil {
			return def, own, err
		}
		ovr = &c
	}
	if sc, ok := s.configuredScope(id); ok {
		if err := sc.policyConfigured(&p, &ovr); err != nil {
			return def, own, err
		}
	}
	err = s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		sc, err := lockScope(tx, id, "policy")
		if err != nil {
			return err
		}
		var found bool
		if own, found, err = takeSettings(tx, id); err != nil {
			return err
		}
		if id == DefaultSettingsID {
			def = own
		} else {
			// Read without a lock (design.md Decision 10): the check is a courtesy, EffectivePolicy
			// is the enforcement.
			var rows []Settings
			if err := tx.Select(settingsCols).Where("id = ?", DefaultSettingsID).Find(&rows).Error; err != nil {
				return err
			}
			if len(rows) == 1 {
				def = rows[0]
				def.UpdatedAt = utc(def.UpdatedAt)
			}
			// The locks a configured overridable list sets are the ones EffectivePolicy applies.
			if conf, ok := s.configuredScope(DefaultSettingsID); ok && conf.has("overridable") {
				def.Policy.Overridable = conf.Settings.Policy.Overridable
			}
		}
		locked := []string{}
		if id != DefaultSettingsID {
			locked = Locked(def)
		}
		changes, cols := map[string]any{}, map[string]any{}
		for _, name := range policyBools {
			v, dst := p.field(name), own.Policy.Field(name)
			if !v.Set || eqBool(v.Value, *dst) {
				continue
			}
			if v.Value != nil && slices.Contains(locked, name) {
				return &LockedError{Field: name}
			}
			changes[name] = [2]any{boolVal(*dst), boolVal(v.Value)}
			cols[name] = v.Value
			*dst = v.Value
		}
		for k, v := range p.Passkeys {
			name, dst := PasskeyFields[k], own.Policy.passkey(PasskeyKind(k))
			if !v.Set || eqStr(v.Value, *dst) {
				continue
			}
			if v.Value != nil && slices.Contains(locked, name) {
				return &LockedError{Field: name}
			}
			changes[name] = [2]any{strVal(*dst), strVal(v.Value)}
			cols[name] = v.Value
			*dst = v.Value
		}
		if f := p.SignupFolderID; f.Set && !eqUUID(f.Value, own.Policy.SignupFolderID) {
			if f.Value != nil && slices.Contains(locked, "signup_folder_id") {
				return &LockedError{Field: "signup_folder_id"}
			}
			if f.Value != nil {
				if found, err := exists(tx, &Folder{}, "id = ?", *f.Value); err != nil {
					return err
				} else if !found {
					return invalid("signup_folder_id", "not a folder")
				}
			}
			changes["signup_folder_id"] = [2]any{uuidVal(own.Policy.SignupFolderID), uuidVal(f.Value)}
			cols["signup_folder_id"] = f.Value
			own.Policy.SignupFolderID = f.Value
		}
		if ovr != nil && *ovr != own.Policy.Overridable {
			changes["overridable"] = [2]any{own.Policy.OverridableList(), Policy{Overridable: *ovr}.OverridableList()}
			cols["overridable"] = *ovr
			own.Policy.Overridable = *ovr
		}
		if len(changes) == 0 {
			return nil
		}
		if err := s.saveSettings(tx, &own, found, cols); err != nil {
			return err
		}
		if id == DefaultSettingsID {
			def = own
		}
		sc.detail["changes"] = changes
		return s.record(tx, actor, "policy.update", sc.target, sc.kind, nil, sc.detail)
	})
	if err != nil {
		return Settings{}, Settings{}, err
	}
	return def, own, nil
}

func eqBool(a, b *bool) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }

func eqStr(a, b *string) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }

func eqUUID(a, b *uuid.UUID) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

// SignUp is the sign-up of one scope (self-signup design.md Decision 3): open, into Folder,
// needing approval.
type SignUp struct {
	Open     bool
	Folder   Folder // when Open
	Approval bool
	ClientID string // the scope's client_id, "" for the default (for the audit detail)
}

// SignUpFor returns the sign-up of the client whose client_id is slug, the default's for "" and
// for one that names no directory client (idp-admin included). Open only when the effective
// allow_signup is on and the effective folder exists. Settings through readSettings; one more
// query for the folder, and one for a client without a settings row.
func (s *Service) SignUpFor(ctx context.Context, slug string) (SignUp, error) {
	def, own, found, err := s.readSettings(ctx, DefaultSettingsID, slug)
	if err != nil {
		return SignUp{}, err
	}
	out := SignUp{ClientID: slug}
	if slug != "" && !found {
		if _, err := s.ClientBySlug(ctx, slug); errors.Is(err, ErrNotFound) {
			out.ClientID = ""
		} else if err != nil {
			return SignUp{}, err
		}
	}
	p := EffectivePolicy(def, own)
	out.Approval = p.RequireApproval
	if !p.AllowSignup || p.SignupFolderID == nil {
		return out, nil
	}
	var f Folder
	switch err := take(s.db.WithContext(ctx), &f, *p.SignupFolderID); {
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
	line, err := FolderLine(tx, folderID)
	if errors.Is(err, ErrNotFound) {
		return []uuid.UUID{}, nil
	} else if err != nil {
		return nil, err
	}
	out := []uuid.UUID{}
	err = tx.Model(&ClientPrincipal{}).Distinct("client_id").
		Where("principal_id IN ? AND client_id <> ?", line, AdminClientID).Pluck("client_id", &out).Error
	return out, err
}

// levelUses are the passkey uses IDP_PASSKEY_LEVEL stood for (passkey-matrix design.md Decision
// 10), by PasskeyKind.
var levelUses = map[string][4]PasskeyUse{
	"none":          {UseSecondFactor, UseNone, UseSecondFactor, UseNone},
	"second-factor": builtinPasskeys,
	"sign-in":       {UseSignIn, UseSignIn, UseSignIn, UseSignIn},
}

// MigratePasskeyLevel stores the passkey uses the former IDP_PASSKEY_LEVEL value level stood for
// in the default, as the system, when neither the stored default nor the configuration sets any
// passkey use (passkey-matrix design.md Decision 10). It reports whether it wrote them; "" and an
// unknown level write nothing.
func (s *Service) MigratePasskeyLevel(ctx context.Context, level string) (bool, error) {
	uses, ok := levelUses[level]
	if !ok {
		return false, nil
	}
	def, _, _, err := s.readSettings(ctx, DefaultSettingsID, "") // configured values laid over
	if err != nil {
		return false, err
	}
	for k := range PasskeyFields {
		if def.Policy.Passkey(PasskeyKind(k)) != nil {
			return false, nil
		}
	}
	var p PolicyPatch
	for k, u := range uses {
		p.Passkeys[k] = Change[string]{Set: true, Value: new(u.String())}
	}
	_, _, err = s.UpdatePolicy(ctx, System, DefaultSettingsID, p)
	return err == nil, err
}
