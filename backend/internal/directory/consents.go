package directory

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Consent is what a user allowed a client (client-consent design.md Decision 1): the effective
// scopes allowed so far, sorted, and when that set last grew. At most one per user and client.
type Consent struct {
	UserID    uuid.UUID
	ClientID  uuid.UUID
	Scope     []string
	GrantedAt time.Time
}

type consentRow struct {
	UserID    uuid.UUID `gorm:"column:user_id;primaryKey"`
	ClientID  uuid.UUID `gorm:"column:client_id;primaryKey"`
	Scope     string    `gorm:"column:scope"`
	GrantedAt time.Time `gorm:"column:granted_at"`
}

func (consentRow) TableName() string { return "consents" }

func (r consentRow) consent() Consent {
	return Consent{UserID: r.UserID, ClientID: r.ClientID, Scope: strings.Fields(r.Scope), GrantedAt: r.GrantedAt.UTC()}
}

// ConsentOf is the user's stored consent to the client, nil for none.
func ConsentOf(tx *gorm.DB, userID, clientID uuid.UUID) (*Consent, error) {
	var rows []consentRow
	if err := tx.Where("user_id = ? AND client_id = ?", userID, clientID).Limit(1).Find(&rows).Error; err != nil || len(rows) == 0 {
		return nil, err
	}
	c := rows[0].consent()
	return &c, nil
}

// lockUserRow locks the user's directory_objects row (kind user) until tx ends, so that the consent
// stores and withdrawals of one user run one after the other (design.md Decision 15); SQLite's
// immediate transaction already holds the write lock. A user that does not exist is ErrNotFound.
//
// Lock order: the user's row is taken first in a transaction that touches consents, before the
// consents row and, in a revoke or a code issued with its consent, the grants rows. Every such
// transaction takes them in this order, so two of them never wait on each other in a cycle.
func lockUserRow(tx *gorm.DB, userID uuid.UUID) error {
	var o objectRow
	return mapErr(tx.Clauses(lockUpdate).Select("id").Where("id = ? AND kind = ?", userID, KindUserN).Take(&o).Error, ErrNotFound)
}

// StoreConsent adds scopes to the user's stored consent to the client, inside tx: the union of what
// was stored and scopes, inserted when there was none and updated only when it grew, recorded then as
// consent.grant with the scopes after and the scopes added. It returns the stored set after the union
// and whether it grew. Nothing is retried: the user's row lock serialises concurrent stores, so none is lost.
func (s *Service) StoreConsent(tx *gorm.DB, actor Actor, userID, clientID uuid.UUID, scopes []string) ([]string, bool, error) {
	if !actor.valid() {
		return nil, false, ErrNoActor
	}
	if err := lockUserRow(tx, userID); err != nil {
		return nil, false, err
	}
	cur, err := ConsentOf(tx, userID, clientID)
	if err != nil {
		return nil, false, err
	}
	var have []string
	if cur != nil {
		have = cur.Scope
	}
	union := slices.Clone(have)
	var added []string
	for _, sc := range scopes {
		if sc != "" && !slices.Contains(union, sc) {
			union = append(union, sc)
			added = append(added, sc)
		}
	}
	if len(added) == 0 && cur != nil {
		return have, false, nil
	}
	slices.Sort(union)
	slices.Sort(added)
	row := consentRow{UserID: userID, ClientID: clientID, Scope: strings.Join(union, " "), GrantedAt: s.ts()}
	if cur == nil {
		err = tx.Create(&row).Error
	} else {
		err = tx.Model(&consentRow{}).Where("user_id = ? AND client_id = ?", userID, clientID).
			Updates(map[string]any{"scope": row.Scope, "granted_at": row.GrantedAt}).Error
	}
	if err != nil {
		return nil, false, mapErr(err, ErrNotFound)
	}
	return union, true, s.record(tx, actor, "consent.grant", userID, KindUser, &clientID,
		map[string]any{"scope": row.Scope, "added": strings.Join(added, " ")})
}

// WithdrawConsent deletes the user's stored consent to the client inside tx, after taking the user's
// row lock as StoreConsent does, recorded as consent.revoke with the scopes withdrawn; ErrNotFound
// when there is none.
func (s *Service) WithdrawConsent(tx *gorm.DB, actor Actor, userID, clientID uuid.UUID) error {
	if !actor.valid() {
		return ErrNoActor
	}
	if err := lockUserRow(tx, userID); err != nil {
		return err
	}
	cur, err := ConsentOf(tx, userID, clientID)
	if err != nil {
		return err
	} else if cur == nil {
		return ErrNotFound
	}
	if err := tx.Where("user_id = ? AND client_id = ?", userID, clientID).Delete(&consentRow{}).Error; err != nil {
		return err
	}
	return s.record(tx, actor, "consent.revoke", userID, KindUser, &clientID, map[string]any{"scope": strings.Join(cur.Scope, " ")})
}

// AllowedApp is one stored consent with its client, as My profile lists it.
type AllowedApp struct {
	Consent
	Client Client
}

// ListConsents is the user's stored consents with their clients, by the client's name, then client
// id. Consents to clients now implicit are included; the caller decides what to show.
func (s *Service) ListConsents(ctx context.Context, userID uuid.UUID) ([]AllowedApp, error) {
	tx := s.db.WithContext(ctx)
	var rows []consentRow
	if err := tx.Where("user_id = ?", userID).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := []AllowedApp{}
	if len(rows) == 0 {
		return out, nil
	}
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.ClientID
	}
	cs, err := ClientsWhere(tx, "o.id IN ?", ids)
	if err != nil {
		return nil, err
	}
	byID := map[uuid.UUID]Client{}
	for _, c := range cs {
		byID[c.ID] = c
	}
	for _, r := range rows {
		if c, ok := byID[r.ClientID]; ok {
			out = append(out, AllowedApp{Consent: r.consent(), Client: c})
		}
	}
	slices.SortFunc(out, func(a, b AllowedApp) int {
		return cmp.Or(cmp.Compare(a.Client.Name, b.Client.Name), cmp.Compare(a.Client.Slug, b.Client.Slug))
	})
	return out, nil
}
