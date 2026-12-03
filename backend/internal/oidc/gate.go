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
// the client is open or the user is in one of its admitted groups, directly or transitively
// (design.md Decision 5). A restricted client without groups admits nobody. It also returns the
// user and their groups, for the claims.
func Admitted(tx *gorm.DB, c directory.Client, userID uuid.UUID, now time.Time) (bool, directory.User, []directory.Group, error) {
	var u directory.User
	err := tx.Where("id = ?", userID).Take(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, u, nil, nil
	} else if err != nil || !u.Active(now) {
		return false, u, nil, err
	}
	groups, err := directory.GroupsOfTx(tx, userID, now)
	if err != nil || !c.Restricted {
		return err == nil, u, groups, err
	}
	admitted, err := admittedGroups(tx, c.ID)
	if err != nil {
		return false, u, nil, err
	}
	return slices.ContainsFunc(groups, func(g directory.Group) bool { return admitted[g.ID] }), u, groups, nil
}

func admittedGroups(tx *gorm.DB, clientID uuid.UUID) (map[uuid.UUID]bool, error) {
	var ids []uuid.UUID
	if err := tx.Model(&directory.ClientGroup{}).Where("client_id = ?", clientID).Pluck("group_id", &ids).Error; err != nil {
		return nil, err
	}
	m := map[uuid.UUID]bool{}
	for _, id := range ids {
		m[id] = true
	}
	return m, nil
}

// Application is a client a user may open from My apps.
type Application struct {
	ClientID  string `json:"client_id"`
	Name      string `json:"name"`
	LaunchURL string `json:"launch_url"`
}

// Applications lists the clients with a launch URL whose gate admits the user, by name, then
// client id (design.md Decision 16).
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
	var cs []directory.Client
	if err := tx.Where("launch_url <> ?", "").Find(&cs).Error; err != nil {
		return nil, err
	}
	var links []directory.ClientGroup
	if err := tx.Find(&links).Error; err != nil {
		return nil, err
	}
	groups, err := directory.GroupsOfTx(tx, userID, now)
	if err != nil {
		return nil, err
	}
	in := map[uuid.UUID]bool{}
	for _, g := range groups {
		in[g.ID] = true
	}
	member := map[uuid.UUID]bool{}
	for _, l := range links {
		if in[l.GroupID] {
			member[l.ClientID] = true
		}
	}
	for _, c := range cs {
		if !c.Restricted || member[c.ID] {
			out = append(out, Application{ClientID: c.Slug, Name: c.Name, LaunchURL: c.LaunchURL})
		}
	}
	slices.SortFunc(out, func(a, b Application) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ClientID, b.ClientID))
	})
	return out, nil
}
