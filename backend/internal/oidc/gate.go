package oidc

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// Admitted reports whether the client's gate lets the user in at now: the user is active, and
// the client lists the user, one of the user's groups (memberships not expired), or the user's
// folder or a folder above it (design.md Decisions 2 and 5). An empty list admits nobody; the
// built-in admin client admits every active user without a list (Decision 4). It also returns the
// user and their groups, for the claims.
func Admitted(tx *gorm.DB, c directory.Client, userID uuid.UUID, now time.Time) (bool, directory.User, []directory.Group, error) {
	u, groups, ids, ok, err := admission(tx, userID, now)
	if !ok || c.ID == directory.AdminClientID {
		return ok, u, groups, err
	}
	var hit []uuid.UUID
	if err := tx.Model(&directory.ClientPrincipal{}).Where("client_id = ? AND principal_id IN ?", c.ID, ids).
		Limit(1).Pluck("principal_id", &hit).Error; err != nil {
		return false, u, nil, err
	}
	return len(hit) > 0, u, groups, nil
}

// admission is who the user is to a client's list at now: ok when the user exists and is active,
// their groups, and the ids a list may name to admit them: the folders from the root down to the
// user's (read from the user's path), the user, the groups.
func admission(tx *gorm.DB, userID uuid.UUID, now time.Time) (u directory.User, groups []directory.Group, ids []uuid.UUID, ok bool, err error) {
	u, err = directory.LoadUser(tx, userID)
	if errors.Is(err, directory.ErrNotFound) || (err == nil && !u.Active(now)) {
		return u, nil, nil, false, nil
	} else if err != nil {
		return
	}
	if groups, err = directory.GroupsOfTx(tx, userID, now); err != nil {
		return
	}
	if ids, err = directory.PathIDs(u.Path); err != nil {
		return
	}
	for _, g := range groups {
		ids = append(ids, g.ID)
	}
	return u, groups, ids, true, nil
}

// listedGroups are the group principals of a client, for the groups claim.
func listedGroups(tx *gorm.DB, clientID uuid.UUID) (map[uuid.UUID]bool, error) {
	var ids []uuid.UUID
	if err := tx.Table("client_principals cp").Joins("JOIN directory_objects o ON o.id = cp.principal_id").
		Where("cp.client_id = ? AND o.kind = ?", clientID, directory.KindGroupN).
		Pluck("cp.principal_id", &ids).Error; err != nil {
		return nil, err
	}
	m := map[uuid.UUID]bool{}
	for _, id := range ids {
		m[id] = true
	}
	return m, nil
}

// Application is a client a user may open from My apps. ID and Logo are the client's object id
// and logo value, from which the web layer fills LogoURL (client-logos design.md Decision 6).
type Application struct {
	ID        uuid.UUID `json:"-"`
	Logo      string    `json:"-"`
	ClientID  string    `json:"client_id"`
	Name      string    `json:"name"`
	LaunchURL string    `json:"launch_url"`
	LogoURL   string    `json:"logo_url,omitempty"`
}

// Applications lists the clients with a launch URL whose gate admits the user, by name, then
// client id (design.md Decision 16): one query for the clients listing any of the user's
// principal ids (client-admission design.md Decision 6).
func (s *Service) Applications(ctx context.Context, userID uuid.UUID) ([]Application, error) {
	tx := s.db.WithContext(ctx)
	out := []Application{}
	_, _, ids, ok, err := admission(tx, userID, s.now())
	if err != nil || !ok {
		return out, err
	}
	cs, err := directory.ClientsWhere(tx, "o.address <> ? AND o.id IN (?)", "",
		tx.Model(&directory.ClientPrincipal{}).Distinct("client_id").Where("principal_id IN ?", ids))
	if err != nil {
		return nil, err
	}
	for _, c := range cs {
		out = append(out, Application{ID: c.ID, Logo: c.Logo, ClientID: c.Slug, Name: c.Name, LaunchURL: c.LaunchURL})
	}
	slices.SortFunc(out, func(a, b Application) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ClientID, b.ClientID))
	})
	return out, nil
}
