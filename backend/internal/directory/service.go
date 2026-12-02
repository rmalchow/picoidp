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
)

// Service is the directory. Every write runs in one transaction together with its audit event.
type Service struct {
	db  *gorm.DB
	log *slog.Logger
	now func() time.Time

	// EndSessions, when set (by auth.New), deletes the user's sessions inside UpdateUser's
	// transaction whenever the user is inactive before or after the update.
	EndSessions func(tx *gorm.DB, userID uuid.UUID) error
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

// lockTree takes the tree lock: a row lock on the root folder. It must be the first statement
// of its transaction (design.md Decision 5). SQLite drops FOR UPDATE; its transactions are
// serialised by BEGIN IMMEDIATE.
func lockTree(tx *gorm.DB) error {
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
		TargetID:   target,
		TargetKind: kind,
		RelatedID:  related,
		Detail:     string(d),
	}
	if !actor.system {
		id := actor.ID
		ev.ActorID = &id
	}
	return tx.Create(&ev).Error
}

// Record writes an audit event inside tx, for directory writes made outside this package
// (the password hash, written by auth).
func (s *Service) Record(tx *gorm.DB, actor Actor, action string, target uuid.UUID, kind string, detail map[string]any) error {
	if !actor.valid() {
		return ErrNoActor
	}
	return s.record(tx, actor, action, target, kind, nil, detail)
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

// Kind reports whether id is a folder, user or group.
func (s *Service) Kind(ctx context.Context, id uuid.UUID) (string, error) {
	return kind(s.db.WithContext(ctx), id)
}

func kind(tx *gorm.DB, id uuid.UUID) (string, error) {
	for _, k := range []struct {
		model any
		kind  string
	}{{&Folder{}, KindFolder}, {&User{}, KindUser}, {&Group{}, KindGroup}} {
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

// ref is how audit details name an object.
func ref(id uuid.UUID, name string) map[string]any { return map[string]any{"id": id, "name": name} }
