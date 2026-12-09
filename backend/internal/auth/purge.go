package auth

import (
	"context"
	"time"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/stats"
)

// PurgeExpired deletes ended sessions (too old, idle, or of an inactive user, awaiting approval
// included), expired mail codes, expired pending sign-ups, ended remembered sign-ins (expired, or
// of an inactive or expired user) and their expired challenges, and
// sign-in statistics older than 13 months. It returns the number of rows deleted.
func (s *Service) PurgeExpired(ctx context.Context, now time.Time) (int64, error) {
	now = db.UTC(now)
	gdb := s.db.WithContext(ctx)
	var n int64
	res := gdb.Where("expires_at < ? OR last_seen_at < ?", now, now.Add(-s.cfg.IdleTimeout)).Delete(&Session{})
	if res.Error != nil {
		return n, res.Error
	}
	n += res.RowsAffected
	active, args := directory.ActiveUser("o", now)
	res = gdb.Where("user_id IN (SELECT o.id FROM directory_objects o WHERE o.kind = ? AND NOT "+active+")",
		append([]any{directory.KindUserN}, args...)...).Delete(&Session{})
	if res.Error != nil {
		return n, res.Error
	}
	n += res.RowsAffected
	res = gdb.Where("expires_at < ?", now).Delete(&mailCode{})
	if res.Error != nil {
		return n, res.Error
	}
	n += res.RowsAffected
	res = gdb.Where("expires_at < ?", now).Delete(&pendingSignup{})
	if res.Error != nil {
		return n, res.Error
	}
	n += res.RowsAffected
	r, err := s.purgeRemembered(gdb, now)
	if err != nil {
		return n, err
	}
	n += r
	m, err := s.Stats.Purge(ctx, now.AddDate(0, -stats.Retention, 0))
	return n + m, err
}

// RunPurge runs PurgeExpired at once and then every interval until ctx is done. A failed run
// is logged and the schedule continues.
func (s *Service) RunPurge(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		if n, err := s.PurgeExpired(ctx, s.now()); err != nil {
			if ctx.Err() != nil {
				return
			}
			s.log.Error("session purge failed", "error", err)
		} else if n > 0 {
			s.log.Info("ended sessions, expired mail codes and sign-ups purged", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
