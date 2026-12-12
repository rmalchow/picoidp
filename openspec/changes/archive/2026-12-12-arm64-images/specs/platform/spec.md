## MODIFIED Requirements

### Requirement: Static build
The binary SHALL build with cgo disabled, for all three databases, into one executable. The published
images SHALL each name one multi-platform image for `linux/amd64` and `linux/arm64` under every tag.

#### Scenario: Structural check
- **WHEN** the structural checks run
- **THEN** `backend/scripts/check.sh` builds `cmd/idp` with `CGO_ENABLED=0` and fails if that build fails

#### Scenario: Both architectures
- **WHEN** a release tag `v0.6.1` is pushed after main's pipeline published its images
- **THEN** `picoidp:v0.6.1` and `picoidp-rp:v0.6.1` each pull on an amd64 and on an arm64 host
