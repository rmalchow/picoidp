package auth

import (
	"context"
	"time"
)

// PurgeExpired deletes ended sessions (too old, idle, or of an inactive user, awaiting approval
// included), expired reset tokens, expired email verifications and expired pending sign-ups. It
// returns the number of rows deleted.
func (s *Service) PurgeExpired(ctx context.Context, now time.Time) (int64, error) {
	now = utc(now)
	gdb := s.db.WithContext(ctx)
	var n int64
	res := gdb.Where("expires_at < ? OR last_seen_at < ?", now, now.Add(-s.cfg.IdleTimeout)).Delete(&Session{})
	if res.Error != nil {
		return n, res.Error
	}
	n += res.RowsAffected
	res = gdb.Where("user_id IN (SELECT id FROM users WHERE enabled = ? OR approved_at IS NULL OR (expires_at IS NOT NULL AND expires_at <= ?))", false, now).Delete(&Session{})
	if res.Error != nil {
		return n, res.Error
	}
	n += res.RowsAffected
	res = gdb.Where("expires_at < ?", now).Delete(&passwordReset{})
	if res.Error != nil {
		return n, res.Error
	}
	n += res.RowsAffected
	res = gdb.Where("expires_at < ?", now).Delete(&emailVerification{})
	if res.Error != nil {
		return n, res.Error
	}
	n += res.RowsAffected
	res = gdb.Where("expires_at < ?", now).Delete(&pendingSignup{})
	n += res.RowsAffected
	return n, res.Error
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
			s.log.Info("ended sessions, expired reset links and sign-ups purged", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
