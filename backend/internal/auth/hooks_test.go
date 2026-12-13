package auth

import (
	"context"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// plainHooks sets the hooks the web layer sets, in their plainest form: every target is My
// profile, the server's methods count with nothing required, and no target asks for the account.
func plainHooks(s *Service) {
	s.App = func(context.Context, string) (string, error) { return AppProfile, nil }
	s.Requirement = func(ctx context.Context, _ string) (directory.Requirement, error) {
		pol, err := s.dir.Policy(ctx)
		r := pol.Floor()
		r.SecondFactor = false
		return r, err
	}
	s.Asks = func(context.Context, string) (bool, error) { return false, nil }
	s.Chosen = func(string, uuid.UUID) bool { return false }
}
