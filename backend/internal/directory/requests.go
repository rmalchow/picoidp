package directory

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
)

// Membership requests (membership-requests design.md): a user asking to join a group or to have a
// membership extended, at most one open request per user and group. A request is deleted when it
// is decided, withdrawn or moot; its history is the audit trail. Who may ask and decide is
// access's and the web layer's: the service trusts its caller.

// Kinds of request.
const (
	RequestJoin   = "join"
	RequestExtend = "extend"
)

// MaxReason is the most characters of a request's reason.
const MaxReason = 200

var (
	// ErrMember refuses a join request of a current member.
	ErrMember = errors.New("already a member of the group")
	// ErrNotMember refuses an extend request without a current membership.
	ErrNotMember = errors.New("not a member of the group")
	// ErrNoExpiry refuses an extend request for a membership without an expiry.
	ErrNoExpiry = errors.New("the membership has no expiry")
	// ErrRequested refuses a second open request for the same group.
	ErrRequested = errors.New("a request for this group is already open")
)

// MembershipRequest is one open request of UserID about GroupID.
type MembershipRequest struct {
	ID        uuid.UUID `gorm:"column:id;primaryKey"`
	GroupID   uuid.UUID `gorm:"column:group_id"`
	UserID    uuid.UUID `gorm:"column:user_id"`
	Kind      string    `gorm:"column:kind"`
	Reason    string    `gorm:"column:reason"`
	CreatedAt time.Time `gorm:"column:created_at"`
}

func (MembershipRequest) TableName() string { return "membership_requests" }

func (r *MembershipRequest) utc() { r.CreatedAt = db.UTC(r.CreatedAt) }

// validateReason checks a request's reason: up to MaxReason characters on one line.
func validateReason(v string) error {
	if err := checkLen("reason", v, 0, MaxReason); err != nil {
		return err
	}
	return checkNoCcCf("reason", v)
}

func requestDetail(g Group, m Object, r MembershipRequest) map[string]any {
	return map[string]any{"group": ref(g.ID, g.Name), "member": principalRef(m), "kind": r.Kind}
}

// currentMembership is the pair's membership row when it is current at now.
func currentMembership(tx *gorm.DB, groupID, userID uuid.UUID, now time.Time) (*Membership, error) {
	cur, args := CurrentMembership("memberships", now)
	var ms Membership
	err := tx.Where("group_id = ? AND member_user_id = ?", groupID, userID).Where(cur, args...).Take(&ms).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &ms, err
}

// RequestMembership stores actor's request of kind about groupID for the user userID (the actor
// itself in every caller). A join request of a current member is ErrMember; an extend request
// without a current membership ErrNotMember, of one without an expiry ErrNoExpiry; a second open
// request ErrRequested; ErrNotFound when the group or user does not exist.
func (s *Service) RequestMembership(ctx context.Context, actor Actor, groupID, userID uuid.UUID, kind, reason string) (MembershipRequest, error) {
	var r MembershipRequest
	if kind != RequestJoin && kind != RequestExtend {
		return r, &InvalidError{Field: "kind", Code: "request_kind", Reason: "must be join or extend"}
	}
	if err := validateReason(reason); err != nil {
		return r, err
	}
	err := s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		// The tree lock orders the request after any membership write in flight.
		if err := LockTree(tx); err != nil {
			return err
		}
		g, err := loadGroup(tx, groupID)
		if err != nil {
			return err
		}
		m, err := loadMember(tx, userID)
		if err != nil {
			return err
		}
		ms, err := currentMembership(tx, groupID, userID, s.now())
		if err != nil {
			return err
		}
		switch {
		case kind == RequestJoin && ms != nil:
			return ErrMember
		case kind == RequestExtend && ms == nil:
			return ErrNotMember
		case kind == RequestExtend && ms.ExpiresAt == nil:
			return ErrNoExpiry
		}
		var n int64
		if err := tx.Model(&MembershipRequest{}).Where("group_id = ? AND user_id = ?", groupID, userID).Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			return ErrRequested
		}
		r = MembershipRequest{ID: uuid.Must(uuid.NewV7()), GroupID: groupID, UserID: userID, Kind: kind, Reason: reason, CreatedAt: s.ts()}
		if err := tx.Create(&r).Error; err != nil {
			return err
		}
		d := requestDetail(g, m, r)
		d["reason"] = reason
		return s.record(tx, actor, "membership.request", g.ID, KindGroup, &m.ID, d)
	})
	if errors.Is(err, ErrConflict) {
		err = ErrRequested // two at once: the unique pair was the backstop
	}
	return r, err
}

// WithdrawRequest deletes userID's open request about groupID; ErrNotFound when there is none.
func (s *Service) WithdrawRequest(ctx context.Context, actor Actor, groupID, userID uuid.UUID) error {
	return s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		var r MembershipRequest
		if err := tx.Where("group_id = ? AND user_id = ?", groupID, userID).Take(&r).Error; err != nil {
			return err
		}
		_, err := s.endRequest(tx, actor, r, "membership.request.withdraw", nil)
		return err
	})
}

// endRequest deletes r, ErrNotFound when another transaction did first, and records action.
func (s *Service) endRequest(tx *gorm.DB, actor Actor, r MembershipRequest, action string, extra map[string]any) (Group, error) {
	res := tx.Where("id = ?", r.ID).Delete(&MembershipRequest{})
	if res.Error != nil {
		return Group{}, res.Error
	}
	if res.RowsAffected != 1 {
		return Group{}, ErrNotFound
	}
	g, err := loadGroup(tx, r.GroupID)
	if err != nil {
		return g, err
	}
	m, err := loadMember(tx, r.UserID)
	if err != nil {
		return g, err
	}
	d := requestDetail(g, m, r)
	for k, v := range extra {
		d[k] = v
	}
	return g, s.record(tx, actor, action, g.ID, KindGroup, &m.ID, d)
}

// Request returns the request id; ErrNotFound when there is none.
func (s *Service) Request(ctx context.Context, id uuid.UUID) (MembershipRequest, error) {
	var r MembershipRequest
	err := s.db.WithContext(ctx).Where("id = ?", id).Take(&r).Error
	r.utc()
	return r, mapErr(err, ErrNotFound)
}

// ApproveRequest approves the request id: a join adds the membership, an extend renews it, with
// expiresAt (nil: none) and note (nil: an extend keeps its note, a join has none). It returns the
// request and its group; ErrNotFound when the request no longer exists (decided meanwhile).
func (s *Service) ApproveRequest(ctx context.Context, actor Actor, id uuid.UUID, expiresAt *time.Time, note *string) (MembershipRequest, Group, error) {
	if note != nil {
		if err := validateLong("note", *note); err != nil {
			return MembershipRequest{}, Group{}, err
		}
	}
	var r MembershipRequest
	var g Group
	err := s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		if err := LockTree(tx); err != nil {
			return err
		}
		if err := tx.Where("id = ?", id).Take(&r).Error; err != nil {
			return err
		}
		n := ""
		if note != nil {
			n = *note
		} else if r.Kind == RequestExtend {
			var ms Membership
			err := tx.Where("group_id = ? AND member_user_id = ?", r.GroupID, r.UserID).Take(&ms).Error
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			n = ms.Note
		}
		var err error
		if g, err = s.endRequest(tx, actor, r, "membership.request.approve", map[string]any{"expires_at": utcPtr(expiresAt)}); err != nil {
			return err
		}
		m, err := loadMember(tx, r.UserID)
		if err != nil {
			return err
		}
		return s.addMember(tx, actor, g, m, expiresAt, n)
	})
	r.utc()
	return r, g, err
}

// DeclineRequest declines the request id, returning it and its group; ErrNotFound when it no
// longer exists.
func (s *Service) DeclineRequest(ctx context.Context, actor Actor, id uuid.UUID) (MembershipRequest, Group, error) {
	var r MembershipRequest
	var g Group
	err := s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		if err := tx.Where("id = ?", id).Take(&r).Error; err != nil {
			return err
		}
		var err error
		g, err = s.endRequest(tx, actor, r, "membership.request.decline", nil)
		return err
	})
	r.utc()
	return r, g, err
}

// Group returns the group id; ErrNotFound when there is none.
func (s *Service) Group(ctx context.Context, id uuid.UUID) (Group, error) {
	g, err := loadGroup(s.db.WithContext(ctx), id)
	return g, mapErr(err, ErrNotFound)
}

// CurrentMembership is userID's membership in groupID when current, nil otherwise.
func (s *Service) CurrentMembership(ctx context.Context, groupID, userID uuid.UUID) (*Membership, error) {
	ms, err := currentMembership(s.db.WithContext(ctx), groupID, userID, s.now())
	if ms != nil {
		ms.ExpiresAt = utcPtr(ms.ExpiresAt)
	}
	return ms, err
}

// RequestsOf returns userID's open requests, by group id.
func (s *Service) RequestsOf(ctx context.Context, userID uuid.UUID) (map[uuid.UUID]MembershipRequest, error) {
	var rs []MembershipRequest
	if err := s.db.WithContext(ctx).Where("user_id = ?", userID).Find(&rs).Error; err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]MembershipRequest, len(rs))
	for _, r := range rs {
		r.utc()
		out[r.GroupID] = r
	}
	return out, nil
}

// OwnGroups returns a page of the groups userID currently is in, as Find orders and searches them
// (q, after, limit as ObjectQuery's), with each membership's expiry (nil for none). Membership
// alone lists the group: no access condition applies.
func (s *Service) OwnGroups(ctx context.Context, userID uuid.UUID, q string, after *uuid.UUID, limit int) (Page, map[uuid.UUID]*time.Time, error) {
	tx := s.db.WithContext(ctx)
	now := s.now()
	page, err := find(tx, ObjectQuery{Kinds: []string{KindGroup}, Q: q, Member: &userID, Allowed: unrestricted, After: after, Limit: limit}, now)
	if err != nil || len(page.Items) == 0 {
		return page, nil, err
	}
	ids := make([]uuid.UUID, len(page.Items))
	for i, it := range page.Items {
		ids[i] = it.ID
	}
	cur, args := CurrentMembership("memberships", now)
	var ms []Membership
	if err := tx.Where("member_user_id = ? AND group_id IN ?", userID, ids).Where(cur, args...).Find(&ms).Error; err != nil {
		return page, nil, err
	}
	expires := make(map[uuid.UUID]*time.Time, len(ms))
	for _, m := range ms {
		expires[m.GroupID] = utcPtr(m.ExpiresAt)
	}
	return page, expires, nil
}

// RequestRow is a request as an approver's listing shows it: for an extend, its membership's
// expiry and the suggested new one (nil when the membership is gone).
type RequestRow struct {
	MembershipRequest
	ExpiresAt *time.Time
	Suggested *time.Time
}

// SuggestedExpiry is the prefill of an extension (Decision 5): the later of expiresAt and now, plus
// the term from setAt (when that expiry was set) to expiresAt, at least a day.
func SuggestedExpiry(expiresAt, setAt, now time.Time) time.Time {
	term := max(expiresAt.Sub(setAt), 24*time.Hour)
	base := expiresAt
	if now.After(base) {
		base = now
	}
	return db.UTC(base.Add(term))
}

// RequestQuery selects the requests an approver may decide: Groups is the condition on the group
// (members), Users on the user (read). Newest first; After is the cursor (a request id); Limit 0
// counts only.
type RequestQuery struct {
	Groups, Users *Condition
	After         *uuid.UUID
	Limit         int
}

// RequestRows returns a page of the requests q selects, newest first by (created_at, id).
func (s *Service) RequestRows(ctx context.Context, q RequestQuery) (Rows[RequestRow], error) {
	if q.Groups == nil || q.Users == nil {
		return Rows[RequestRow]{}, errNoAccess
	}
	// EXISTS, correlated by id, not IN (SELECT …): the open requests are few and the objects many, and
	// with IN SQLite drove the query from the two lists, probing every group with every user (5 s on a
	// directory of 20 000 users and 4 000 groups, for five requests).
	var p sqlParts
	p.add("EXISTS (SELECT 1 FROM directory_objects o WHERE o.id = r.group_id AND o.kind = ? AND ("+q.Groups.SQL+"))",
		append([]any{KindGroupN}, q.Groups.Args...)...)
	p.add("EXISTS (SELECT 1 FROM directory_objects o WHERE o.id = r.user_id AND o.kind = ? AND ("+q.Users.SQL+"))",
		append([]any{KindUserN}, q.Users.Args...)...)
	type row struct {
		MembershipRequest `gorm:"embedded"`
		MExpiresAt        *time.Time `gorm:"column:m_expires_at"`
		MUpdatedAt        *time.Time `gorm:"column:m_updated_at"`
	}
	base := s.db.WithContext(ctx).Table("membership_requests r").
		Joins("LEFT JOIN memberships m ON m.group_id = r.group_id AND m.member_user_id = r.user_id")
	rows, err := newestFirst(base, p, "r.*, m.expires_at AS m_expires_at, m.updated_at AS m_updated_at", "r.created_at", "r.id",
		q.After, q.Limit, func(x row) (time.Time, uuid.UUID) { return x.CreatedAt, x.ID })
	out := Rows[RequestRow]{Items: make([]RequestRow, 0, len(rows.Items)), Next: rows.Next, Total: rows.Total}
	now := s.now()
	for _, x := range rows.Items {
		x.utc()
		rr := RequestRow{MembershipRequest: x.MembershipRequest}
		if x.Kind == RequestExtend && x.MExpiresAt != nil && x.MUpdatedAt != nil {
			rr.ExpiresAt = utcPtr(x.MExpiresAt)
			sug := SuggestedExpiry(*rr.ExpiresAt, db.UTC(*x.MUpdatedAt), now)
			rr.Suggested = &sug
		}
		out.Items = append(out.Items, rr)
	}
	return out, err
}

// Exists reports whether q selects any object (its Limit and After are ignored).
func (s *Service) Exists(ctx context.Context, q ObjectQuery) (bool, error) {
	q.After, q.Limit = nil, 0
	tx, err := Query(s.db.WithContext(ctx), q, s.now())
	if err != nil {
		return false, err
	}
	var ids []uuid.UUID
	if err := tx.Limit(1).Pluck("o.id", &ids).Error; err != nil {
		return false, err
	}
	return len(ids) > 0, nil
}
