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
// default, the built-in value (false).
type Policy struct {
	RequireMFA      *bool      `gorm:"column:require_mfa"`
	RequirePasskey  *bool      `gorm:"column:require_passkey"`
	AllowSignup     *bool      `gorm:"column:allow_signup"`
	RequireApproval *bool      `gorm:"column:require_approval"`
	SignupFolderID  *uuid.UUID `gorm:"column:signup_folder_id"` // no foreign key: a deleted folder closes sign-up
	Overridable     string     `gorm:"column:overridable"`      // the default's only; space-separated, canonical order
}

// IsZero reports a policy that sets nothing.
func (p Policy) IsZero() bool {
	return p.RequireMFA == nil && p.RequirePasskey == nil && p.AllowSignup == nil &&
		p.RequireApproval == nil && p.SignupFolderID == nil && p.Overridable == ""
}

// PolicyFields are the policy's field names, in canonical order: the API's field names and the
// names in the default's overridable list.
var PolicyFields = []string{"require_mfa", "require_passkey", "allow_signup", "require_approval", "signup_folder_id"}

// field returns the storage of the boolean policy field name; nil for an unknown name and for
// signup_folder_id, the one field that is not a boolean.
func (p *Policy) field(name string) **bool {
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
}

// MFA reports whether a second factor is demanded: a passkey requirement implies one.
func (p SignInPolicy) MFA() bool { return p.RequireMFA || p.RequirePasskey }

// Effective lays own (a client's row, or empty settings) over def: per field, the default's value
// when the default does not let clients override it, else own's when set, else the default's; an
// unset default counts as false, an unset default folder as none.
func Effective(def, own Settings) SignInPolicy {
	ovr := def.Policy.OverridableList()
	value := func(name string) bool {
		v := *def.Policy.field(name)
		if o := *own.Policy.field(name); o != nil && slices.Contains(ovr, name) {
			v = o
		}
		return v != nil && *v
	}
	folder := def.Policy.SignupFolderID
	if o := own.Policy.SignupFolderID; o != nil && slices.Contains(ovr, "signup_folder_id") {
		folder = o
	}
	return SignInPolicy{
		RequireMFA: value("require_mfa"), RequirePasskey: value("require_passkey"),
		AllowSignup: value("allow_signup"), RequireApproval: value("require_approval"),
		SignupFolderID: folder,
	}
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
	return Effective(def, own), nil
}

// PolicyBySlug is PolicyFor for a client_id: one that names no directory client (idp-admin
// included) gives the default's. "" demands nothing: no client, no policy.
func (s *Service) PolicyBySlug(ctx context.Context, clientID string) (SignInPolicy, error) {
	if clientID == "" {
		return SignInPolicy{}, nil
	}
	def, own, _, err := s.readSettings(ctx, DefaultSettingsID, clientID)
	if err != nil {
		return SignInPolicy{}, err
	}
	return Effective(def, own), nil
}

// LockedError refuses setting a field the default does not let clients override.
type LockedError struct{ Field string }

func (e *LockedError) Error() string { return e.Field + ": locked by the default" }

// PolicyPatch changes the non-nil fields: a non-nil pointer to nil unsets one. Overridable, the
// default's only, replaces the list.
type PolicyPatch struct {
	RequireMFA, RequirePasskey, AllowSignup, RequireApproval **bool
	SignupFolderID                                           **uuid.UUID
	Overridable                                              *[]string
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
			// Read without a lock (design.md Decision 10): the check is a courtesy, Effective
			// is the enforcement.
			var rows []Settings
			if err := tx.Select(settingsCols).Where("id = ?", DefaultSettingsID).Find(&rows).Error; err != nil {
				return err
			}
			if len(rows) == 1 {
				def = rows[0]
				def.UpdatedAt = utc(def.UpdatedAt)
			}
			// The locks a configured overridable list sets are the ones Effective applies.
			if sc, ok := s.configuredScope(DefaultSettingsID); ok && sc.has("overridable") {
				def.Policy.Overridable = sc.Settings.Policy.Overridable
			}
		}
		locked := []string{}
		if id != DefaultSettingsID {
			locked = Locked(def)
		}
		changes, cols := map[string]any{}, map[string]any{}
		for _, f := range []struct {
			name string
			v    **bool
		}{{"require_mfa", p.RequireMFA}, {"require_passkey", p.RequirePasskey},
			{"allow_signup", p.AllowSignup}, {"require_approval", p.RequireApproval}} {
			dst := own.Policy.field(f.name)
			if f.v == nil || eqBool(*f.v, *dst) {
				continue
			}
			if *f.v != nil && slices.Contains(locked, f.name) {
				return &LockedError{Field: f.name}
			}
			changes[f.name] = [2]any{boolVal(*dst), boolVal(*f.v)}
			cols[f.name] = *f.v
			*dst = *f.v
		}
		if f := p.SignupFolderID; f != nil && !eqUUID(*f, own.Policy.SignupFolderID) {
			if *f != nil && slices.Contains(locked, "signup_folder_id") {
				return &LockedError{Field: "signup_folder_id"}
			}
			if *f != nil {
				if found, err := exists(tx, &Folder{}, "id = ?", **f); err != nil {
					return err
				} else if !found {
					return invalid("signup_folder_id", "not a folder")
				}
			}
			changes["signup_folder_id"] = [2]any{uuidVal(own.Policy.SignupFolderID), uuidVal(*f)}
			cols["signup_folder_id"] = *f
			own.Policy.SignupFolderID = *f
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
	p := Effective(def, own)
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
