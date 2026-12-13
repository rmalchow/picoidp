package oidc

import "gitlab.rand0m.me/share/idp/backend/internal/auth"

// The suites hash with Argon2id's lowest cost; one test (auth.TestHasher) keeps production's.
func init() { auth.UseTestHashCost() }
