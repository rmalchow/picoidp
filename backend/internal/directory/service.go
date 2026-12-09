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
	"gitlab.rand0m.me/share/idp/backend/internal/db"
)

// Service is the directory. Every write runs in one transaction together with its audit event.
type Service struct {
	db  *gorm.DB
	log *slog.Logger
	now func() time.Time

	// conf is the configured settings' overlay, nil when nothing is configured: set once by
	// Configure before the Service is shared, never written again.
	conf *overlay

	// UserInactive's subscribers (auth.New: the user's sessions and mail codes end; oidc.New: their
	// sign-ins to clients end) run inside UpdateUser's transaction whenever the user is inactive
	// before or after the update.
	UserInactive []func(tx *gorm.DB, userID uuid.UUID) error

	// ClientRemoved's subscribers (auth.New: the client's sessions end) run inside
	// DeleteClient's transaction with the deleted client's id; an error rolls the deletion back.
	ClientRemoved []func(tx *gorm.DB, clientID uuid.UUID) error

	// PasswordlessOff's subscribers (auth.New, oidc.New) end every session and every grant made
	// without a password, inside UpdatePolicy's transaction when passkey sign-in is switched off.
	PasswordlessOff []func(tx *gorm.DB) error

	// EmailChanged, when set (by auth.New), is called inside UpdateUser's transaction when the
	// user's email changes; auth ends the user's mail codes.
	EmailChanged func(tx *gorm.DB, userID uuid.UUID) error

	// ACL, set by access.New, lets access take part in directory writes, inside their
	// transaction. Unset (directory's own tests), the writes leave ACL entries to the cascades.
	ACL struct {
		// Deleting counts the entries naming id as target or principal, before the delete
		// cascades them (object-query design.md Decision 5).
		Deleting func(tx *gorm.DB, id uuid.UUID) (int64, error)
		// Bootstrapped grants the bootstrap's admins group admin on the root, recursively.
		Bootstrapped func(tx *gorm.DB, groupID uuid.UUID) error
	}
}

// New returns the directory service on db. log receives the bootstrap and purge messages.
func New(db *gorm.DB, log *slog.Logger) *Service {
	if log != nil {
		unreadableLog.Store(log)
	}
	return &Service{db: db, log: log, now: time.Now}
}

// ts is the current time in the storage convention: UTC, microseconds.
func (s *Service) ts() time.Time { return db.UTC(s.now()) }

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	n := db.UTC(*t)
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

// lockUpdate is SELECT … FOR UPDATE. SQLite drops it; its transactions are serialised by BEGIN
// IMMEDIATE.
var lockUpdate = clause.Locking{Strength: "UPDATE"}

// LockTree takes the tree lock: a row lock on the root folder's common row. It must be the first
// statement of its transaction (design.md Decision 5).
func LockTree(tx *gorm.DB) error {
	var root objectRow
	return tx.Clauses(lockUpdate).Select("id").Where("id = ?", RootID).Take(&root).Error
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

// deleting calls the ACL.Deleting hook when set and puts the count into the audit detail d.
func (s *Service) deleting(tx *gorm.DB, id uuid.UUID, d map[string]any) error {
	if s.ACL.Deleting == nil {
		return nil
	}
	n, err := s.ACL.Deleting(tx, id)
	d["acl_entries_removed"] = n
	return err
}

// exists reports whether model has a row matching the condition.
func exists(tx *gorm.DB, model any, query string, args ...any) (bool, error) {
	var n int64
	err := tx.Model(model).Where(query, args...).Limit(1).Count(&n).Error
	return n > 0, err
}

// taken refuses key as the name key of another object (not id) of kind, in parent when set: the
// pre-check that names the field, which mapErr cannot (the unique indexes are the backstop).
func taken(tx *gorm.DB, field string, kind int, parent *uuid.UUID, key string, id uuid.UUID) error {
	cond, args := "kind = ? AND name_key = ? AND id <> ?", []any{kind, key, id}
	if parent != nil {
		cond, args = "parent_id = ? AND "+cond, append([]any{*parent}, args...)
	}
	if found, err := exists(tx, &objectRow{}, cond, args...); err != nil || !found {
		return err
	}
	return &ConflictError{Field: field}
}

// remove is every delete's tail (object-query design.md Decision 5), after the caller locked o and
// put what it counts into the audit detail d: the client lists o leaves are recorded (a client is
// on none), its ACL entries counted, o deleted with its cascades, the delete recorded.
func (s *Service) remove(tx *gorm.DB, actor Actor, o Object, d map[string]any) error {
	if o.Kind != KindClient {
		if err := s.recordUnadmit(tx, actor, o.ID, o.Kind, o.Name); err != nil {
			return err
		}
	}
	if err := s.deleting(tx, o.ID, d); err != nil {
		return err
	}
	if err := deleteObject(tx, o.ID); err != nil {
		return err
	}
	return s.record(tx, actor, o.Kind+".delete", o.ID, o.Kind, nil, d)
}

// Object is an object's kind, name, path and folder (uuid.Nil for the root): its common row. A
// client's name is its client_id.
type Object struct {
	ID               uuid.UUID
	Kind, Name, Path string
	ParentID         uuid.UUID
}

// Locate reads id's common row inside tx: one primary-key lookup. ErrNotFound if it names no
// object (the reserved admin client included).
func Locate(tx *gorm.DB, id uuid.UUID) (Object, error) {
	if id == AdminClientID {
		return Object{}, ErrNotFound
	}
	var r objectRow
	err := tx.Select("id", "kind", "name", "path", "parent_id").Where("id = ?", id).Take(&r).Error
	if err != nil {
		return Object{}, mapErr(err, ErrNotFound)
	}
	return r.object(), nil
}

// ref is how audit details name an object.
func ref(id uuid.UUID, name string) map[string]any { return map[string]any{"id": id, "name": name} }
