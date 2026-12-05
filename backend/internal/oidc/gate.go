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
// folder or a folder above it (design.md Decisions 2 and 5). An empty list admits nobody; the built-in admin client admits every active user without a list
// (Decision 4). It also returns the user and their groups, for the claims.
func Admitted(tx *gorm.DB, c directory.Client, userID uuid.UUID, now time.Time) (bool, directory.User, []directory.Group, error) {
	var u directory.User
	err := tx.Where("id = ?", userID).Take(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, u, nil, nil
	} else if err != nil || !u.Active(now) {
		return false, u, nil, err
	}
	groups, err := directory.GroupsOfTx(tx, userID, now)
	if err != nil || c.ID == directory.AdminClientID {
		return err == nil, u, groups, err
	}
	ids, err := principalIDs(tx, u, groups)
	if err != nil {
		return false, u, nil, err
	}
	var hit []uuid.UUID
	if err := tx.Model(&directory.ClientPrincipal{}).Where("client_id = ? AND principal_id IN ?", c.ID, ids).
		Limit(1).Pluck("principal_id", &hit).Error; err != nil {
		return false, u, nil, err
	}
	return len(hit) > 0, u, groups, nil
}

// principalIDs are the ids a client's list may name to admit u: u, u's groups and every folder
// from the root down to u's folder.
func principalIDs(tx *gorm.DB, u directory.User, groups []directory.Group) ([]uuid.UUID, error) {
	line, err := directory.FolderLine(tx, u.FolderID)
	if err != nil {
		return nil, err
	}
	ids := append([]uuid.UUID{u.ID}, line...)
	for _, g := range groups {
		ids = append(ids, g.ID)
	}
	return ids, nil
}

// listedGroups are the group principals of a client, for the groups claim.
func listedGroups(tx *gorm.DB, clientID uuid.UUID) (map[uuid.UUID]bool, error) {
	var ids []uuid.UUID
	if err := tx.Model(&directory.ClientPrincipal{}).Where("client_id = ? AND principal_kind = ?", clientID, directory.KindGroup).
		Pluck("principal_id", &ids).Error; err != nil {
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
	var u directory.User
	if err := tx.Where("id = ?", userID).Take(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return out, nil
		}
		return nil, err
	}
	now := s.now()
	if !u.Active(now) {
		return out, nil
	}
	groups, err := directory.GroupsOfTx(tx, userID, now)
	if err != nil {
		return nil, err
	}
	ids, err := principalIDs(tx, u, groups)
	if err != nil {
		return nil, err
	}
	var cs []directory.Client
	if err := tx.Where("launch_url <> ? AND id IN (?)", "",
		tx.Model(&directory.ClientPrincipal{}).Distinct("client_id").Where("principal_id IN ?", ids)).Find(&cs).Error; err != nil {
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
