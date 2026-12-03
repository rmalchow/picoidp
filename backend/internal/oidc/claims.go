package oidc

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"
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
		m["email_verified"] = true
	}
	if hasScope(scope, "groups") {
		gs, err := groupsClaim(tx, c, groups)
		if err != nil {
			return nil, err
		}
		m["groups"] = gs
	}
	return m, nil
}

func groupsClaim(tx *gorm.DB, c directory.Client, groups []directory.Group) ([]string, error) {
	if c.GroupsClaim != "all" {
		admitted, err := admittedGroups(tx, c.ID)
		if err != nil {
			return nil, err
		}
		groups = slices.DeleteFunc(slices.Clone(groups), func(g directory.Group) bool { return !admitted[g.ID] })
	}
	out := []string{}
	if c.GroupsFormat != "path" {
		for _, g := range groups {
			out = append(out, g.Name)
		}
		slices.Sort(out)
		return out, nil
	}
	folderIDs := map[uuid.UUID]bool{}
	for _, g := range groups {
		folderIDs[g.FolderID] = true
	}
	var folders []directory.Folder
	if len(folderIDs) > 0 {
		if err := tx.Where("id IN ?", mapKeys(folderIDs)).Find(&folders).Error; err != nil {
			return nil, err
		}
	}
	// The names of every folder on the paths, the root excluded.
	need := map[uuid.UUID]bool{}
	for _, f := range folders {
		for _, seg := range strings.Split(strings.Trim(f.Path, "/"), "/")[1:] {
			need[uuid.MustParse(seg)] = true
		}
	}
	names := map[uuid.UUID]string{}
	if len(need) > 0 {
		var all []directory.Folder
		if err := tx.Where("id IN ?", mapKeys(need)).Find(&all).Error; err != nil {
			return nil, err
		}
		for _, f := range all {
			names[f.ID] = f.Name
		}
	}
	paths := map[uuid.UUID]string{}
	for _, f := range folders {
		p := ""
		for _, seg := range strings.Split(strings.Trim(f.Path, "/"), "/")[1:] {
			p += "/" + names[uuid.MustParse(seg)]
		}
		paths[f.ID] = p
	}
	for _, g := range groups {
		out = append(out, paths[g.FolderID]+"/"+g.Name)
	}
	slices.Sort(out)
	return out, nil
}

func mapKeys(m map[uuid.UUID]bool) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
