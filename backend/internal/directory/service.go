package directory

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gitlab.rand0m.me/share/idp/backend/internal/clientaddr"
)

// Service is the directory. Every write runs in one transaction together with its audit event.
type Service struct {
	db  *gorm.DB
	log *slog.Logger
	now func() time.Time

	// conf is the configured settings' overlay, nil when nothing is configured: set once by
	// Configure before the Service is shared, never written again.
	conf *overlay

	// EndSessions, when set (by auth.New), deletes the user's sessions inside UpdateUser's
	// transaction whenever the user is inactive before or after the update.
	EndSessions func(tx *gorm.DB, userID uuid.UUID) error

	// EmailChanged, when set (by auth.New), is called inside UpdateUser's transaction when the
	// user's email changes; auth ends the user's mail codes.
	EmailChanged func(tx *gorm.DB, userID uuid.UUID) error

	// EndGrants, when set (by oidc.New), deletes the user's sign-ins to clients, under the same
	// condition and in the same transaction as EndSessions.
	EndGrants func(tx *gorm.DB, userID uuid.UUID) error

	// EndPasswordlessSessions (set by auth.New) and EndPasswordlessGrants (set by oidc.New) end
	// every session and every grant made without a password, inside UpdatePolicy's transaction
	// when passkey sign-in is switched off.
	EndPasswordlessSessions, EndPasswordlessGrants func(tx *gorm.DB) error

	// ACL, set by access.New, keeps ACL entries in step with directory writes, inside their
	// transaction. Unset (directory's own tests), the writes leave ACL entries alone.
	ACL struct {
		// Moved rewrites the target paths starting with oldPath to start with newPath.
		Moved func(tx *gorm.DB, oldPath, newPath string) error
		// Deleted removes the entries naming id as target or principal, returning their count.
		Deleted func(tx *gorm.DB, id uuid.UUID) (int64, error)
		// Bootstrapped grants the bootstrap's admins group admin on the root, recursively.
		Bootstrapped func(tx *gorm.DB, groupID uuid.UUID) error
	}
}

// New returns the directory service on db. log receives the bootstrap and purge messages.
func New(db *gorm.DB, log *slog.Logger) *Service {
	return &Service{db: db, log: log, now: time.Now}
}

// ts is the current time in the storage convention: UTC, microseconds.
func (s *Service) ts() time.Time { return utc(s.now()) }

func utc(t time.Time) time.Time { return t.UTC().Truncate(time.Microsecond) }

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	n := utc(*t)
	return &n
}

// write runs fn in a transaction after checking the actor, and maps database errors. fk is what
// a foreign-key violation means for this operation (ErrNotFound or ErrNotEmpty).
func (s *Service) write(ctx context.Context, actor Actor, fk error, fn func(tx *gorm.DB) error) error {
	if !actor.valid() {
		return ErrNoActor
	}
	return mapErr(s.db.WithContext(ctx).Transaction(fn), fk)
}

func mapErr(err error, fk error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, gorm.ErrDuplicatedKey):
		// The backstop: the constraint's name is lost in translation, so no field.
		return &ConflictError{}
	case errors.Is(err, gorm.ErrForeignKeyViolated):
		return fk
	case errors.Is(err, gorm.ErrRecordNotFound):
		return ErrNotFound
	}
	return err
}

// LockTree takes the tree lock: a row lock on the root folder. It must be the first statement
// of its transaction (design.md Decision 5). SQLite drops FOR UPDATE; its transactions are
// serialised by BEGIN IMMEDIATE.
func LockTree(tx *gorm.DB) error {
	var root Folder
	return tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("id = ?", RootID).Take(&root).Error
}

// record writes one audit event. detail is built from explicit fields by the caller, never by
// serialising a whole row.
func (s *Service) record(tx *gorm.DB, actor Actor, action string, target uuid.UUID, kind string, related *uuid.UUID, detail map[string]any) error {
	d, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	ev := AuditEvent{
		ID:         uuid.Must(uuid.NewV7()),
		OccurredAt: s.ts(),
		ActorName:  actor.Name,
		Action:     action,
		RelatedID:  related,
		Detail:     string(d),
	}
	if !actor.system {
		id := actor.ID
		ev.ActorID = &id
	}
	if target != uuid.Nil {
		ev.TargetID, ev.TargetKind = &target, &kind
	}
	// The request's client address, in the form IDP_AUDIT_CLIENT_ADDRESS chose; none for work
	// outside a request (sign-in-statistics design.md Decision 1).
	if a := clientaddr.From(tx.Statement.Context); a != "" {
		ev.ClientAddr = &a
	}
	return tx.Create(&ev).Error
}

// Record writes an audit event inside tx, for directory writes made outside this package
// (the password hash, written by auth; ACL entries, written by access) and for events that are no
// write (a sign-in). related is a second object the event concerns, nil if none; a target of
// uuid.Nil records an event without a target.
func (s *Service) Record(tx *gorm.DB, actor Actor, action string, target uuid.UUID, kind string, related *uuid.UUID, detail map[string]any) error {
	if !actor.valid() {
		return ErrNoActor
	}
	return s.record(tx, actor, action, target, kind, related, detail)
}

// moved calls the ACL.Moved hook when set.
func (s *Service) moved(tx *gorm.DB, oldPath, newPath string) error {
	if s.ACL.Moved == nil {
		return nil
	}
	return s.ACL.Moved(tx, oldPath, newPath)
}

// deleted calls the ACL.Deleted hook when set and puts the count into the audit detail d.
func (s *Service) deleted(tx *gorm.DB, id uuid.UUID, d map[string]any) error {
	if s.ACL.Deleted == nil {
		return nil
	}
	n, err := s.ACL.Deleted(tx, id)
	d["acl_entries_removed"] = n
	return err
}

// take reads one row by id into dst, ErrNotFound if there is none.
func take(tx *gorm.DB, dst any, id uuid.UUID) error {
	err := tx.Where("id = ?", id).Take(dst).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return err
}

// exists reports whether model has a row matching the condition.
func exists(tx *gorm.DB, model any, query string, args ...any) (bool, error) {
	var n int64
	err := tx.Model(model).Where(query, args...).Limit(1).Count(&n).Error
	return n > 0, err
}

// Kind reports whether id is a folder, user, group or client.
func (s *Service) Kind(ctx context.Context, id uuid.UUID) (string, error) {
	return kind(s.db.WithContext(ctx), id)
}

func kind(tx *gorm.DB, id uuid.UUID) (string, error) {
	if id == AdminClientID {
		return "", ErrNotFound
	}
	for _, k := range []struct {
		model any
		kind  string
	}{{&Folder{}, KindFolder}, {&User{}, KindUser}, {&Group{}, KindGroup}, {&Client{}, KindClient}} {
		ok, err := exists(tx, k.model, "id = ?", id)
		if err != nil {
			return "", err
		}
		if ok {
			return k.kind, nil
		}
	}
	return "", ErrNotFound
}

// Object is an object's kind, name and path. A user's, group's or client's path is its folder's
// path plus its own id (LeafPath); a client's name is its client_id.
type Object struct {
	ID               uuid.UUID
	Kind, Name, Path string
}

// Locate finds id among folders, users, groups and clients inside tx. ErrNotFound if it is none of them.
func Locate(tx *gorm.DB, id uuid.UUID) (Object, error) {
	if id == AdminClientID {
		return Object{}, ErrNotFound
	}
	var f Folder
	err := tx.Where("id = ?", id).Take(&f).Error
	if err == nil {
		return Object{ID: id, Kind: KindFolder, Name: f.Name, Path: f.Path}, nil
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return Object{}, err
	}
	for _, k := range []struct{ kind, table, name string }{
		{KindUser, "users", "username"}, {KindGroup, "user_groups", "name"}, {KindClient, "clients", "slug"},
	} {
		var row struct{ Name, Path string }
		err := tx.Table(k.table+" o").Select("o."+k.name+" AS name, folders.path AS path").
			Joins("JOIN folders ON folders.id = o.folder_id").Where("o.id = ?", id).Take(&row).Error
		if err == nil {
			return Object{ID: id, Kind: k.kind, Name: row.Name, Path: LeafPath(row.Path, id)}, nil
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return Object{}, err
		}
	}
	return Object{}, ErrNotFound
}

// ref is how audit details name an object.
func ref(id uuid.UUID, name string) map[string]any { return map[string]any{"id": id, "name": name} }
