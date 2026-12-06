package web

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// The query parameters of the listings (search and the relation listings). Each reader answers
// 400 naming the parameter and returns false when it is malformed or out of range.

// single refuses a parameter given more than once, but for the repeatable ones.
func single(w http.ResponseWriter, v url.Values, repeatable ...string) bool {
	for name, vs := range v {
		if len(vs) > 1 && !slices.Contains(repeatable, name) {
			badParam(w, name)
			return false
		}
	}
	return true
}

// flagParam reads a 0/1 parameter into dst; absent is 0.
func flagParam(w http.ResponseWriter, v url.Values, name string, dst *bool) bool {
	switch v.Get(name) {
	case "", "0":
		*dst = false
	case "1":
		*dst = true
	default:
		badParam(w, name)
		return false
	}
	return true
}

// kindsParam reads the repeatable kind, each a kind's name, without duplicates.
func kindsParam(w http.ResponseWriter, v url.Values) ([]string, bool) {
	var kinds []string
	for _, k := range v["kind"] {
		if !slices.Contains([]string{directory.KindFolder, directory.KindUser, directory.KindGroup, directory.KindClient}, k) {
			badParam(w, "kind")
			return nil, false
		}
		if !slices.Contains(kinds, k) {
			kinds = append(kinds, k)
		}
	}
	return kinds, true
}

// textParam reads q, at most 100 characters.
func textParam(w http.ResponseWriter, v url.Values) (string, bool) {
	q := v.Get("q")
	if utf8.RuneCountInString(q) > 100 {
		badParam(w, "q")
		return "", false
	}
	return q, true
}

// pageParams reads a paged listing's after (an id) and limit (minLimit to 200, searchLimit when
// absent; a search may ask for 0, a count only).
func pageParams(w http.ResponseWriter, v url.Values, minLimit int) (*uuid.UUID, int, bool) {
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
		if err != nil || n < minLimit || n > 200 {
			badParam(w, "limit")
			return nil, 0, false
		}
		limit = n
	}
	return after, limit, true
}

// writePage answers one page of a listing: {items, next, total}.
func writePage[T any](w http.ResponseWriter, items []T, next *uuid.UUID, total int64) {
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "next": next, "total": total})
}

// mappingQuery reads a relation listing's q, expiring (memberships only), kind (principals
// only), after and limit; the read condition is added when q is set. false after answering.
func (h *handler) mappingQuery(w http.ResponseWriter, r *http.Request, a adm, expiring, kinds bool) (q directory.MappingQuery, ok bool) {
	v := r.URL.Query()
	repeatable := []string{}
	if kinds {
		repeatable = append(repeatable, "kind")
	}
	if !single(w, v, repeatable...) {
		return q, false
	}
	if q.Q, ok = textParam(w, v); !ok {
		return q, false
	}
	if expiring && !flagParam(w, v, "expiring", &q.Expiring) {
		return q, false
	}
	if kinds {
		if q.Kinds, ok = kindsParam(w, v); !ok {
			return q, false
		}
	}
	if q.After, q.Limit, ok = pageParams(w, v, 1); !ok {
		return q, false
	}
	if q.Q != "" {
		cond, err := h.access.Allowed(r.Context(), a.id(), access.Read, false)
		if err != nil {
			h.adminFail(w, r, err)
			return q, false
		}
		q.Read = cond
	}
	return q, true
}

// relations answers a members or memberships listing (object-query design.md Decision 17): a
// page of membership rows, the related objects named by id only, readable or not.
func (h *handler) relations(w http.ResponseWriter, r *http.Request, a adm, kind string) {
	obj, _, ok := h.target(w, r, a, "id", kind)
	if !ok {
		return
	}
	q, ok := h.mappingQuery(w, r, a, true, false)
	if !ok {
		return
	}
	if kind == directory.KindGroup {
		q.Group = &obj.ID
	} else {
		q.User = &obj.ID
	}
	rows, err := h.dir.MembershipRows(r.Context(), q)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	// The note is free text about the other side: only for a row whose other side the caller reads.
	others := make([]uuid.UUID, 0, len(rows.Items))
	for _, m := range rows.Items {
		others = append(others, other(m, kind))
	}
	if q.Read == nil && len(others) > 0 {
		if q.Read, err = h.access.Allowed(r.Context(), a.id(), access.Read, false); err != nil {
			h.adminFail(w, r, err)
			return
		}
	}
	readable, err := h.dir.Readable(r.Context(), q.Read, others)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	items := make([]map[string]any, 0, len(rows.Items))
	for _, m := range rows.Items {
		row := map[string]any{
			"id": m.ID, "group_id": m.GroupID, "member_user_id": m.MemberUserID,
			"expires_at": m.ExpiresAt, "created_at": m.CreatedAt,
		}
		if readable[other(m, kind)] {
			row["note"] = m.Note
		}
		items = append(items, row)
	}
	writePage(w, items, rows.Next, rows.Total)
}

// other is a membership row's other side in a listing anchored on an object of kind.
func other(m directory.Membership, kind string) uuid.UUID {
	if kind == directory.KindGroup {
		return m.MemberUserID
	}
	return m.GroupID
}

// members is GET /api/groups/{id}/members: the group's membership rows, paged.
func (h *handler) members(w http.ResponseWriter, r *http.Request, a adm) {
	h.relations(w, r, a, directory.KindGroup)
}

// clientPrincipals is GET /api/clients/{id}/principals: read on the client; its principal rows,
// readable or not, newest first (object-query design.md Decision 17).
func (h *handler) clientPrincipals(w http.ResponseWriter, r *http.Request, a adm) {
	obj, _, ok := h.target(w, r, a, "id", directory.KindClient)
	if !ok {
		return
	}
	q, ok := h.mappingQuery(w, r, a, false, true)
	if !ok {
		return
	}
	rows, err := h.dir.ClientPrincipalRows(r.Context(), obj.ID, q)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	items := make([]map[string]any, 0, len(rows.Items))
	for _, p := range rows.Items {
		items = append(items, map[string]any{
			"client_id": p.ClientID, "principal_id": p.PrincipalID, "principal_kind": p.PrincipalKind, "created_at": p.CreatedAt,
		})
	}
	writePage(w, items, rows.Next, rows.Total)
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
	if ok, err := h.access.Can(r.Context(), a.id(), access.Read, in.MemberID); err != nil {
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
	h.relations(w, r, a, directory.KindUser)
}
