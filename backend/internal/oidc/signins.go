package oidc

import (
	"context"
	"crypto/subtle"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// The sign-ins of a user as their owner (My profile) and an administrator see them
// (device-sign-ins design.md Decisions 1 and 3; device-grants-outlive-sessions Decision 3). A sign-in is a
// grant that holds a refresh token and has not ended. A device sign-in is one made by the device flow.

// SignInEntry is one sign-in as the lists show it.
type SignInEntry struct {
	Ref        string    // the grant's reference (grantRef), never its id
	Client     string    // the client's client id
	ClientName string    // the client's display name
	Device     bool      // made by the device flow
	Allowed    time.Time // when it was made
	LastUsed   time.Time // the first exchange or the last refresh
	ValidUntil time.Time // when it ends, judged now
}

// deviceSignIn is a device sign-in with offline_access: the kind My profile lists.
func deviceSignIn(g grant) bool { return g.Device && g.offline() }

// anySignIn is every sign-in an administrator lists: all kinds except the admin app's own sessions.
func anySignIn(g grant) bool { return g.ClientID != directory.AdminClientID }

// signIns lists the grants of user that keep, exchanged and not ended, with their clients' names.
func (s *Service) signIns(ctx context.Context, userID uuid.UUID, keep func(grant) bool) ([]SignInEntry, error) {
	var gs []grant
	if err := s.db.WithContext(ctx).Where("user_id = ? AND refresh_hash IS NOT NULL", userID).Order("created_at DESC").Find(&gs).Error; err != nil {
		return nil, err
	}
	now := s.ts()
	out := []SignInEntry{}
	for _, g := range gs {
		end := s.grantEnd(g)
		if !keep(g) || !now.Before(end) {
			continue
		}
		c, err := s.dir.Client(ctx, g.ClientID)
		if errors.Is(err, directory.ErrNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		out = append(out, SignInEntry{Ref: s.grantRef(g.ID), Client: c.Slug, ClientName: c.Name, Device: g.Device,
			Allowed: g.CreatedAt, LastUsed: g.UpdatedAt, ValidUntil: end})
	}
	return out, nil
}

// DeviceSignIns lists the caller's device sign-ins with offline_access (GET /api/me/device-sign-ins).
func (s *Service) DeviceSignIns(ctx context.Context, userID uuid.UUID) ([]SignInEntry, error) {
	return s.signIns(ctx, userID, deviceSignIn)
}

// findSignIn finds, among the user's grants that keep, the one whose reference is ref; ok is false for none.
func (s *Service) findSignIn(tx *gorm.DB, userID uuid.UUID, ref string, keep func(grant) bool) (grant, bool, error) {
	var gs []grant
	if err := tx.Where("user_id = ? AND refresh_hash IS NOT NULL", userID).Find(&gs).Error; err != nil {
		return grant{}, false, err
	}
	now := s.ts()
	for _, g := range gs {
		if keep(g) && now.Before(s.grantEnd(g)) && subtle.ConstantTimeCompare([]byte(s.grantRef(g.ID)), []byte(ref)) == 1 {
			return g, true, nil
		}
	}
	return grant{}, false, nil
}

// EndDeviceSignIn ends one of the caller's device sign-ins by its reference (DELETE
// /api/me/device-sign-ins/{ref}). Another reference, the caller's own sessions included, changes nothing;
// ok reports whether one ended.
func (s *Service) EndDeviceSignIn(ctx context.Context, userID uuid.UUID, ref string) (bool, error) {
	tx := s.db.WithContext(ctx)
	g, ok, err := s.findSignIn(tx, userID, ref, deviceSignIn)
	if err != nil || !ok {
		return false, err
	}
	return true, tx.Where("id = ?", g.ID).Delete(&grant{}).Error
}

// AdminSignIns lists a user's sign-ins for an administrator (GET /api/users/{id}/sign-ins): browser and
// device sign-ins alike, not the admin app's own.
func (s *Service) AdminSignIns(ctx context.Context, userID uuid.UUID) ([]SignInEntry, error) {
	return s.signIns(ctx, userID, anySignIn)
}

// AdminEndSignIn ends one of a user's sign-ins for an administrator (DELETE /api/users/{id}/sign-ins/{ref})
// in one transaction with its audit entry user.sign_in.revoke; the user is mailed once it ended. ok is
// false for a reference that is not one of the user's sign-ins.
func (s *Service) AdminEndSignIn(ctx context.Context, actor directory.Actor, userID uuid.UUID, ref string) (bool, error) {
	var g grant
	var ok bool
	var c directory.Client
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		if g, ok, err = s.findSignIn(tx, userID, ref, anySignIn); err != nil || !ok {
			return err
		}
		if c, err = s.dir.Client(ctx, g.ClientID); err != nil {
			return err
		}
		if err := tx.Where("id = ?", g.ID).Delete(&grant{}).Error; err != nil {
			return err
		}
		related := g.ClientID
		return s.dir.Record(tx, actor, "user.sign_in.revoke", userID, directory.KindUser, &related,
			map[string]any{"client": c.Slug, "device": g.Device})
	})
	if err != nil || !ok {
		return false, err
	}
	s.mailSignInsChanged(ctx, userID)
	return true, nil
}

// ClientCount is the number of device sign-ins ended at one client.
type ClientCount struct {
	Client string `json:"client"`
	Name   string `json:"name"`
	Count  int    `json:"count"`
}

// RevokeDeviceResult is what the bulk end did: the total and the count per client, by name.
type RevokeDeviceResult struct {
	Total   int           `json:"total"`
	Clients []ClientCount `json:"clients"`
}

// AdminRevokeDevices ends every device sign-in of a user (POST /api/users/{id}/sign-ins/revoke-devices),
// exchanged or not, with or without offline_access, in one transaction under the user's row lock, with
// one audit entry user.device_sign_ins.revoke carrying the counts. Browser sign-ins, sessions, consents and
// pending device authorizations stay. The user is mailed when any ended.
func (s *Service) AdminRevokeDevices(ctx context.Context, actor directory.Actor, userID uuid.UUID) (RevokeDeviceResult, error) {
	var res RevokeDeviceResult
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := auth.LockUser(tx, userID); err != nil {
			return err
		}
		var gs []grant
		if err := tx.Select("id", "client_id").Where("user_id = ? AND device = ?", userID, true).Find(&gs).Error; err != nil {
			return err
		}
		if len(gs) == 0 {
			return nil
		}
		counts := map[uuid.UUID]int{}
		var ids []uuid.UUID
		for _, g := range gs {
			ids = append(ids, g.ID)
			counts[g.ClientID]++
		}
		if err := tx.Where("id IN ?", ids).Delete(&grant{}).Error; err != nil {
			return err
		}
		for id, n := range counts {
			c, err := s.dir.Client(ctx, id)
			if err != nil && !errors.Is(err, directory.ErrNotFound) {
				return err
			}
			name := c.Slug
			if err == nil {
				name = c.Name
			}
			res.Clients = append(res.Clients, ClientCount{Client: c.Slug, Name: name, Count: n})
			res.Total += n
		}
		slices.SortFunc(res.Clients, func(a, b ClientCount) int {
			if a.Name < b.Name {
				return -1
			} else if a.Name > b.Name {
				return 1
			}
			return 0
		})
		detail := map[string]any{"total": res.Total, "clients": res.Clients}
		return s.dir.Record(tx, actor, "user.device_sign_ins.revoke", userID, directory.KindUser, nil, detail)
	})
	if err != nil {
		return RevokeDeviceResult{}, err
	}
	if res.Total > 0 {
		s.mailSignInsChanged(ctx, userID)
	}
	return res, nil
}

// mailSignInsChanged mails the user that their sign-in settings changed, after the commit; a failure
// is logged and does not undo the change.
func (s *Service) mailSignInsChanged(ctx context.Context, userID uuid.UUID) {
	u, err := s.dir.User(ctx, userID)
	if err != nil {
		s.log.WarnContext(ctx, "sign-in change not mailed", "error", err)
		return
	}
	s.auth.SettingsChanged(u, "")
}
