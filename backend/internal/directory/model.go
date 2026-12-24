// Package directory is the internal directory and the one writer of it: the tree of folders
// with its users, groups and OIDC clients (folders.go, users.go, groups.go, clients.go; paths in
// path.go), group memberships of users with expiry (memberships.go, purge.go), user avatars
// (avatar.go), the settings of the default and of each client (settings.go: login theme and its
// images in theme.go and image.go, sign-in and sign-up policy in policy.go, values fixed by
// configuration in configured.go), lookups by id, page and search (browse.go, search.go), and
// the audit trail of every write (model.go). Not here: credentials and sessions (package auth,
// which owns users.password_hash), grants and signing keys (oidc), ACL entries (access).
// Every write goes through Service, in one transaction with its audit event, which keeps the
// tree's paths, the memberships and the audit record consistent. The service trusts its
// caller: permission checks are package access's.
package directory

import (
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
)

// RootID is the root folder's fixed id, created by the migration.
var RootID = uuid.MustParse("00000000-0000-0000-0000-000000000001")

// AdminClientID is the id of the reserved client rows (the baseline migration) under which the
// built-in admin client's sign-ins are stored. It is not a directory object: Locate, Client,
// ClientBySlug, listings and search never return it.
var AdminClientID = uuid.MustParse("00000000-0000-0000-0000-000000000002")

// MaxDepth is the deepest a folder may sit, the root counting as 1.
const MaxDepth = 16

// Kinds of object, as stored in audit_events.target_kind and named by the API, and the numbers
// directory_objects.kind stores for them, in the listing order (the baselines' name_unique column
// relies on them too).
const (
	KindFolder = "folder"
	KindUser   = "user"
	KindGroup  = "group"
	KindClient = "client" // an OIDC client (a relying party)

	KindFolderN = 0
	KindUserN   = 1
	KindGroupN  = 2
	KindClientN = 3
)

// Folder is a node of the tree. Path is "/<root-id>/…/<own-id>/", derived from ParentID. Like
// User, Group and Client it is assembled by the loaders of objects.go from its rows; its
// TableName names no table, so that a GORM query through it fails loudly.
type Folder struct {
	ID       uuid.UUID
	ParentID *uuid.UUID
	Path     string
	Name     string
	NameKey  string
	// Description is optional, as a group's is; DescriptionKey is Key(Description), for search.
	Description    string
	DescriptionKey string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

func (Folder) TableName() string { return "use directory loaders: Folder" }

// Depth is the number of folders from the root down to f, both included.
func (f Folder) Depth() int { return len(f.Path) / pathSegment }

// User is a person or technical account. FolderID is its folder, Path its own full path.
type User struct {
	ID          uuid.UUID
	FolderID    uuid.UUID
	Path        string
	Username    string
	UsernameKey string
	Email       string
	EmailKey    string
	DisplayName string
	// DisplayNameKey is Key(DisplayName), for search (never unique).
	DisplayNameKey string
	GivenName      string
	FamilyName     string
	Enabled        bool
	ExpiresAt      *time.Time
	// ApprovedAt is when the user was approved; nil while the user awaits approval (signed up
	// into a scope that requires it). Every other creation approves at once.
	ApprovedAt *time.Time
	// EmailVerified: the current address was proven to receive mail (a sign-up link, a reset
	// link, a verification code or link). Cleared by every change of Email.
	EmailVerified bool
	// CodeWindowUntil: until when the address, set by an administrator, may receive sign-in codes
	// while unverified (sign-in-by-code design.md); nil for none. Opened by an administrator's
	// creation, email change and "Send sign-in" (CodeWindow from then).
	CodeWindowUntil *time.Time
	// Locale is the user's language (i18n-sign-in design.md Decision 6): an offered tag, "" for
	// none. Set by a sign-in after a pick and by sign-up; it decides the user's mails and, once
	// signed in, pages.
	Locale    string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// CodeWindow is how long an address an administrator set may receive sign-in codes while
// unverified.
const CodeWindow = 7 * 24 * time.Hour

func (User) TableName() string { return "use directory loaders: User" }

// Active reports whether the user is enabled, approved and not expired at now: the one rule
// of who may be let in (self-signup design.md Decision 4).
func (u User) Active(now time.Time) bool {
	return u.Enabled && u.ApprovedAt != nil && (u.ExpiresAt == nil || u.ExpiresAt.After(now))
}

// ActiveUser is Active as SQL on the user row at alias o, with its arguments: the one fragment of
// the rule (as CurrentMembership is of a membership's). The caller guards the kind.
func ActiveUser(o string, now time.Time) (string, []any) {
	return "(" + o + ".enabled = ? AND " + o + ".approved_at IS NOT NULL AND (" + o + ".expires_at IS NULL OR " +
		o + ".expires_at > ?))", []any{true, db.UTC(now)}
}

// Awaiting reports a user awaiting approval.
func (u User) Awaiting() bool { return u.ApprovedAt == nil }

// Group is a set of users. Its name is unique across the directory.
type Group struct {
	ID          uuid.UUID
	FolderID    uuid.UUID
	Path        string
	Name        string
	NameKey     string
	Description string
	// DescriptionKey is Key(Description), for search.
	DescriptionKey string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

func (Group) TableName() string { return "use directory loaders: Group" }

// Membership puts one user into a group.
type Membership struct {
	ID           uuid.UUID  `gorm:"column:id;primaryKey"`
	GroupID      uuid.UUID  `gorm:"column:group_id"`
	MemberUserID uuid.UUID  `gorm:"column:member_user_id"`
	ExpiresAt    *time.Time `gorm:"column:expires_at"`
	Note         string     `gorm:"column:note"`
	CreatedAt    time.Time  `gorm:"column:created_at"`
	UpdatedAt    time.Time  `gorm:"column:updated_at"`
}

func (Membership) TableName() string { return "memberships" }

// AuditEvent is one recorded event. ActorID is nil for the system and the anonymous actor;
// TargetID and TargetKind are nil for an event without a target (a failed sign-in for a name
// that matches no user). ClientAddr is the request's client address in its recorded form, nil
// for events recorded outside a request.
type AuditEvent struct {
	ID         uuid.UUID  `gorm:"column:id;primaryKey"`
	OccurredAt time.Time  `gorm:"column:occurred_at"`
	ActorID    *uuid.UUID `gorm:"column:actor_id"`
	ActorName  string     `gorm:"column:actor_name"`
	Action     string     `gorm:"column:action"`
	TargetID   *uuid.UUID `gorm:"column:target_id"`
	TargetKind *string    `gorm:"column:target_kind"`
	RelatedID  *uuid.UUID `gorm:"column:related_id"`
	Detail     string     `gorm:"column:detail"`
	ClientAddr *string    `gorm:"column:client_addr"`
}

func (AuditEvent) TableName() string { return "audit_events" }

// Target is the event's target id, uuid.Nil when it has none.
func (e AuditEvent) Target() uuid.UUID {
	if e.TargetID == nil {
		return uuid.Nil
	}
	return *e.TargetID
}

// Kind is the event's target kind, "" when it has no target.
func (e AuditEvent) Kind() string {
	if e.TargetKind == nil {
		return ""
	}
	return *e.TargetKind
}

// Actor is who performs a write: a user (non-zero ID and a name), System or Anonymous.
type Actor struct {
	ID     uuid.UUID
	Name   string
	system bool
}

// System is the actor of the bootstrap and the purge job; its events have no actor id.
var System = Actor{Name: "system", system: true}

// Anonymous is the actor of an event caused by someone not signed in who is not acting as a
// user, such as a failed sign-in; its events have no actor id, and its name tells it apart from
// System (a user named "anonymous" always has an id).
var Anonymous = Actor{Name: "anonymous", system: true}

func (a Actor) valid() bool { return a.system || (a.ID != uuid.Nil && a.Name != "") }

var (
	ErrNotFound = errors.New("not found")
	ErrNotEmpty = errors.New("folder is not empty")
	ErrTooDeep  = fmt.Errorf("folders nest at most %d deep", MaxDepth)
	ErrRoot     = errors.New("the root folder cannot be renamed, moved or deleted")
	ErrNoActor  = errors.New("write without an actor")
	ErrConflict = errors.New("already exists")
	// ErrCycle refuses moving a folder below itself.
	ErrCycle = errors.New("would create a cycle")
	// ErrNotAwaiting refuses approving a user who is not awaiting approval.
	ErrNotAwaiting = errors.New("the user is not awaiting approval")
)

// ConflictError is a uniqueness conflict on Field ("" when only the database noticed it).
// errors.Is(err, ErrConflict) holds.
type ConflictError struct{ Field string }

func (e *ConflictError) Error() string {
	if e.Field == "" {
		return ErrConflict.Error()
	}
	return e.Field + " " + ErrConflict.Error()
}

func (e *ConflictError) Is(target error) bool { return target == ErrConflict }

// InvalidError is a value refused by validation, naming the field.
// Code is the machine reason the API sends and the catalogue names (field.<code>): stable, never shown as it is.
type InvalidError struct {
	Field  string
	Code   string
	Reason string
}

func (e *InvalidError) Error() string { return e.Field + ": " + e.Reason }

// Change is a nullable field of a patch: not given (Set false), given as null (Value nil), or
// given a value.
type Change[T any] struct {
	Set   bool
	Value *T // nil: null
}
