package web

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

type memberOut struct {
	Member    ref        `json:"member"`
	ExpiresAt *time.Time `json:"expires_at"`
	Note      string     `json:"note"`
}

type membershipOut struct {
	Group     ref        `json:"group"`
	ExpiresAt *time.Time `json:"expires_at"`
	Note      string     `json:"note"`
}

// members is GET /api/groups/{id}/members: the direct members, readable or not (Decision 8).
func (h *handler) members(w http.ResponseWriter, r *http.Request, a adm) {
	g, _, ok := h.target(w, r, a, "id", directory.KindGroup)
	if !ok {
		return
	}
	ms, err := h.dir.Memberships(r.Context(), g.ID)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	items := make([]memberOut, 0, len(ms))
	for _, m := range ms {
		items = append(items, memberOut{Member: ref{ID: m.MemberID, Kind: m.MemberKind, Name: m.MemberName}, ExpiresAt: m.ExpiresAt, Note: m.Note})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// addMember is POST /api/groups/{id}/members: members on the group, read on the member.
func (h *handler) addMember(w http.ResponseWriter, r *http.Request, a adm) {
	g, set, ok := h.target(w, r, a, "id", directory.KindGroup)
	if !ok {
		return
	}
	var in struct {
		MemberID  uuid.UUID  `json:"member_id"`
		ExpiresAt *time.Time `json:"expires_at"`
		Note      string     `json:"note"`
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
	if err := h.dir.AddMember(r.Context(), a.actor(), g.ID, in.MemberID, in.ExpiresAt, in.Note); err != nil {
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

// memberships is GET /api/principals/{id}/memberships: the direct memberships of a user or group
// and every group it is in through nesting.
func (h *handler) memberships(w http.ResponseWriter, r *http.Request, a adm) {
	p, _, ok := h.target(w, r, a, "id", directory.KindUser, directory.KindGroup)
	if !ok {
		return
	}
	ms, err := h.dir.MembershipsOf(r.Context(), p.ID)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	all, err := h.dir.GroupsOf(r.Context(), p.ID, time.Now())
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	direct := make([]membershipOut, 0, len(ms))
	for _, m := range ms {
		direct = append(direct, membershipOut{Group: ref{ID: m.GroupID, Name: m.GroupName}, ExpiresAt: m.ExpiresAt, Note: m.Note})
	}
	groups := make([]ref, 0, len(all))
	for _, g := range all {
		groups = append(groups, ref{ID: g.ID, Name: g.Name})
	}
	writeJSON(w, http.StatusOK, map[string]any{"direct": direct, "all": groups})
}
