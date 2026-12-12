package directory

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
)

// PurgeExpired deletes the memberships expired at now and records one membership.expire event
// for each row it actually deleted. A membership renewed in the meantime survives. It returns
// the number deleted.
func (s *Service) PurgeExpired(ctx context.Context, now time.Time) (int, error) {
	now = db.UTC(now)
	var rows []Membership
	if err := s.db.WithContext(ctx).Where("expires_at <= ?", now).Find(&rows).Error; err != nil {
		return 0, err
	}
	n := 0
	for _, ms := range rows {
		deleted := false
		err := s.write(ctx, System, ErrNotFound, func(tx *gorm.DB) error {
			g, err := loadGroup(tx, ms.GroupID)
			if err != nil {
				return err
			}
			m, err := loadMember(tx, ms.MemberUserID)
			if err != nil {
				return err
			}
			res := tx.Where("id = ? AND expires_at <= ?", ms.ID, now).Delete(&Membership{})
			if res.Error != nil || res.RowsAffected != 1 {
				return res.Error
			}
			if err := dropExtend(tx, g.ID, m.ID); err != nil {
				return err
			}
			deleted = true
			return s.record(tx, System, "membership.expire", g.ID, KindGroup, &m.ID, membershipDetail(g, m, ms))
		})
		switch {
		case errors.Is(err, ErrNotFound):
			// Group or member deleted since the listing: the cascade took the row.
		case err != nil:
			return n, err
		case deleted:
			n++
		}
	}
	return n, nil
}

// RunPurge runs PurgeExpired at once and then every interval until ctx is done. A failed
// run is logged and the schedule continues.
func (s *Service) RunPurge(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		if n, err := s.PurgeExpired(ctx, s.now()); err != nil {
			if ctx.Err() != nil {
				return
			}
			s.log.Error("membership purge failed", "error", err)
		} else if n > 0 {
			s.log.Info("expired memberships purged", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
