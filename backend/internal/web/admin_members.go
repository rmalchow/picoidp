package web

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// memberQuery reads a members or memberships listing's q, expiring, after and limit; false after
// answering 400.
func memberQuery(w http.ResponseWriter, r *http.Request) (directory.MemberQuery, bool) {
	v := r.URL.Query()
	q := directory.MemberQuery{Q: v.Get("q")}
	var ok bool
	if utf8.RuneCountInString(q.Q) > 100 {
		badParam(w, "q")
		return q, false
	}
	switch v.Get("expiring") {
	case "", "0":
	case "1":
		q.Expiring = true
	default:
		badParam(w, "expiring")
		return q, false
	}
	if q.After, q.Limit, ok = pageParams(w, r); !ok {
		return q, false
	}
	return q, true
}

// pageParams reads a paged listing's after (an id) and limit (1 to 200, searchLimit when absent);
// false after answering 400 naming the parameter.
func pageParams(w http.ResponseWriter, r *http.Request) (*uuid.UUID, int, bool) {
	v := r.URL.Query()
	var after *uuid.UUID
	if s := v.Get("after"); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			badParam(w, "after")
			return nil, 0, false
		}
		after = &id
	}
	limit := searchLimit
	if s := v.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 200 {
			badParam(w, "limit")
			return nil, 0, false
		}
		limit = n
	}
	return after, limit, true
}

// relations answers a members or memberships listing (admin-ux design.md Decision 9): the page
// of page, each entry's other side as a reference under key. The entries may be unreadable (the
// relation read on the object shows); q matches only their name then, through ReadScope.
func (h *handler) relations(w http.ResponseWriter, r *http.Request, a adm, key, kind string,
	page func(context.Context, uuid.UUID, directory.MemberQuery) (directory.MemberList, error)) {
	obj, _, ok := h.target(w, r, a, "id", kind)
	if !ok {
		return
	}
	q, ok := memberQuery(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	var err error
	if q.Q != "" {
		if q.ReadScope, err = h.access.Scope(ctx, a.id(), access.Read); err != nil {
			h.adminFail(w, r, err)
			return
		}
	}
	list, err := page(ctx, obj.ID, q)
	if errors.Is(err, directory.ErrUnknownCursor) {
		badParam(w, "after")
		return
	} else if err != nil {
		h.adminFail(w, r, err)
		return
	}
	ids := make([]uuid.UUID, len(list.Items))
	for i, m := range list.Items {
		ids[i] = m.ID
	}
	rs, err := h.refsJSON(ctx, a, ids)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	other := directory.KindUser
	if kind == directory.KindUser {
		other = directory.KindGroup
	}
	items := make([]map[string]any, 0, len(list.Items))
	for _, m := range list.Items {
		items = append(items, map[string]any{key: rs.of(m.ID, other, ""), "expires_at": m.ExpiresAt, "note": m.Note})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "next": list.Next, "total": list.Total})
}

// members is GET /api/groups/{id}/members: the members, readable or not, paged.
func (h *handler) members(w http.ResponseWriter, r *http.Request, a adm) {
	h.relations(w, r, a, "member", directory.KindGroup, h.dir.MemberPage)
}

// addMember is POST /api/groups/{id}/members: members on the group, read on the member; a
// readable member that is not a user answers 422 naming member_id (the directory's rule).
func (h *handler) addMember(w http.ResponseWriter, r *http.Request, a adm) {
	g, set, ok := h.target(w, r, a, "id", directory.KindGroup)
	if !ok {
		return
	}
	var in struct {
		MemberID  uuid.UUID           `json:"member_id"`
		ExpiresAt optional[time.Time] `json:"expires_at"` // absent or null: no expiry
		Note      string              `json:"note"`
	}
	if !decode(w, r, &in) || !need(w, set, access.Members) {
		return
	}
	if ok, err := h.usable(r.Context(), a, access.Read, in.MemberID); err != nil {
		h.adminFail(w, r, err)
		return
	} else if !ok {
		forbidden(w)
		return
	}
	if err := h.dir.AddMember(r.Context(), a.actor(), g.ID, in.MemberID, in.ExpiresAt.value, in.Note); err != nil {
		h.adminFail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// removeMember is DELETE /api/groups/{id}/members/{member}: members on the group; the member
// need not be readable (Decision 9).
func (h *handler) removeMember(w http.ResponseWriter, r *http.Request, a adm) {
	g, set, ok := h.target(w, r, a, "id", directory.KindGroup)
	if !ok {
		return
	}
	member, err := uuid.Parse(r.PathValue("member"))
	if err != nil {
		badParam(w, "member")
		return
	}
	if !need(w, set, access.Members) {
		return
	}
	if err := h.dir.RemoveMember(r.Context(), a.actor(), g.ID, member); err != nil {
		h.adminFail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// memberships is GET /api/principals/{id}/memberships: the memberships of a user, paged. Groups
// do not nest, so any other kind answers 404 like a kind-specific route.
func (h *handler) memberships(w http.ResponseWriter, r *http.Request, a adm) {
	h.relations(w, r, a, "group", directory.KindUser, h.dir.MembershipPage)
}
