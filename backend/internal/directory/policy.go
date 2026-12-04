package directory

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Policy is the sign-in policy, the second group of columns of a Settings row (sign-in-policy
// design.md Decisions 1, 2). A nil field inherits: on a client, the default's value; on the
// default, the built-in value (false).
type Policy struct {
	RequireMFA     *bool  `gorm:"column:require_mfa"`
	RequirePasskey *bool  `gorm:"column:require_passkey"`
	Overridable    string `gorm:"column:overridable"` // the default's only; space-separated, canonical order
}

// IsZero reports a policy that sets nothing.
func (p Policy) IsZero() bool {
	return p.RequireMFA == nil && p.RequirePasskey == nil && p.Overridable == ""
}

// PolicyFields are the policy's field names, in canonical order: the API's field names and the
// names in the default's overridable list.
var PolicyFields = []string{"require_mfa", "require_passkey"}

// field returns the storage of the policy field name; nil for an unknown name.
func (p *Policy) field(name string) **bool {
	switch name {
	case "require_mfa":
		return &p.RequireMFA
	case "require_passkey":
		return &p.RequirePasskey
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
type SignInPolicy struct{ RequireMFA, RequirePasskey bool }

// MFA reports whether a second factor is demanded: a passkey requirement implies one.
func (p SignInPolicy) MFA() bool { return p.RequireMFA || p.RequirePasskey }

// Effective lays own (a client's row, or empty settings) over def: per field, the default's value
// when the default does not let clients override it, else own's when set, else the default's; an
// unset default counts as false.
func Effective(def, own Settings) SignInPolicy {
	ovr := def.Policy.OverridableList()
	value := func(name string) bool {
		v := *def.Policy.field(name)
		if o := *own.Policy.field(name); o != nil && slices.Contains(ovr, name) {
			v = o
		}
		return v != nil && *v
	}
	return SignInPolicy{RequireMFA: value("require_mfa"), RequirePasskey: value("require_passkey")}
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
	RequireMFA, RequirePasskey **bool
	Overridable                *[]string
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

// UpdatePolicy applies p to the sign-in policy of id (DefaultSettingsID or a client's id) and
// returns the default's settings and id's (both the default's for the default). The event
// policy.update lists each changed field with its old and new value; a patch that changes
// nothing writes nothing.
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
		}
		locked := []string{}
		if id != DefaultSettingsID {
			locked = Locked(def)
		}
		changes, cols := map[string]any{}, map[string]any{}
		for _, f := range []struct {
			name string
			v    **bool
		}{{"require_mfa", p.RequireMFA}, {"require_passkey", p.RequirePasskey}} {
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
