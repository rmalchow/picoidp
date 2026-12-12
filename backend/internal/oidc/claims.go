package oidc

import (
	"context"
	"slices"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// knownScopes are the scopes the provider understands; others are dropped.
var knownScopes = []string{"openid", "profile", "email", "groups", "offline_access"}

// scopeClaims returns the claims of the scopes for user u (design.md Decision 11). groups are
// the user's groups as the gate found them.
func (s *Service) scopeClaims(ctx context.Context, tx *gorm.DB, c directory.Client, u directory.User, groups []directory.Group, scope string) (map[string]any, error) {
	m := map[string]any{}
	if hasScope(scope, "profile") {
		m["name"] = u.DisplayName
		m["preferred_username"] = u.Username
		if u.GivenName != "" {
			m["given_name"] = u.GivenName
		}
		if u.FamilyName != "" {
			m["family_name"] = u.FamilyName
		}
		if u.Locale != "" {
			m["locale"] = u.Locale
		}
		m["updated_at"] = u.UpdatedAt.Unix()
		d, err := s.dir.AvatarDigest(ctx, u.ID)
		if err != nil {
			return nil, err
		}
		if d != "" {
			m["picture"] = s.issuer + "/avatars/" + u.ID.String() + "?v=" + d[:8]
		}
	}
	if hasScope(scope, "email") {
		m["email"] = u.Email
		m["email_verified"] = u.EmailVerified
	}
	if hasScope(scope, "groups") && c.SendGroups {
		gs, err := groupsClaim(tx, c, groups)
		if err != nil {
			return nil, err
		}
		m["groups"] = gs
	}
	return m, nil
}

func groupsClaim(tx *gorm.DB, c directory.Client, groups []directory.Group) ([]string, error) {
	listed, err := listedGroups(tx, c.ID)
	if err != nil {
		return nil, err
	}
	groups = slices.DeleteFunc(slices.Clone(groups), func(g directory.Group) bool { return !listed[g.ID] })
	out := []string{}
	if c.GroupsFormat != "path" {
		for _, g := range groups {
			out = append(out, g.Name)
		}
		slices.Sort(out)
		return out, nil
	}
	// The names of every folder on the groups' paths, read in one statement; the root is left out.
	paths := make([]string, len(groups))
	for i, g := range groups {
		paths[i] = g.Path
	}
	names, err := directory.PathNames(tx, paths)
	if err != nil {
		return nil, err
	}
	for _, g := range groups {
		p, err := directory.NamedPath(names, g.Path)
		if err != nil {
			return nil, err
		}
		out = append(out, p+"/"+g.Name)
	}
	slices.Sort(out)
	return out, nil
}
