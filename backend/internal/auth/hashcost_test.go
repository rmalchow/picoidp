package auth

// The suites hash with Argon2id's lowest cost; one test (auth.TestHasher) keeps production's.
func init() { UseTestHashCost() }
