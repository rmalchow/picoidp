package web

import (
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// Pending approvals over the admin API (membership-requests design.md Decisions 4, 6): the
// summary for the sidebar and the Overview, and the membership requests the caller may decide.
// Sign-ups waiting are listed by the search (kind=user&awaiting=1&permission=write).

// approvals is GET /api/approvals: whether the caller may approve anything, and how many sign-ups
// and requests wait for them. No permission needed: everything counted is the caller's to decide.
func (h *handler) approvals(w http.ResponseWriter, r *http.Request, a adm) {
	ctx := r.Context()
	perms := []access.Permission{access.Write, access.Members, access.Read}
	conds := make(map[access.Permission]*directory.Condition, len(perms))
	for _, p := range perms {
		c, err := h.access.Allowed(ctx, a.id(), p, false)
		if err != nil {
			h.adminFail(w, r, err)
			return
		}
		conds[p] = c
	}
	writes, err := h.dir.Exists(ctx, directory.ObjectQuery{Kinds: []string{directory.KindUser}, Allowed: conds[access.Write]})
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	manages := writes
	if !manages {
		if manages, err = h.dir.Exists(ctx, directory.ObjectQuery{Kinds: []string{directory.KindGroup}, Allowed: conds[access.Members]}); err != nil {
			h.adminFail(w, r, err)
			return
		}
	}
	out := map[string]any{"approver": manages, "signups": 0, "requests": 0}
	if writes {
		p, err := h.dir.Find(ctx, directory.ObjectQuery{Kinds: []string{directory.KindUser}, Users: directory.UsersAwaiting, Allowed: conds[access.Write]})
		if err != nil {
			h.adminFail(w, r, err)
			return
		}
		out["signups"] = p.Total
	}
	if manages {
		rows, err := h.dir.RequestRows(ctx, directory.RequestQuery{Groups: conds[access.Members], Users: conds[access.Read]})
		if err != nil {
			h.adminFail(w, r, err)
			return
		}
		out["requests"] = rows.Total
	}
	writeJSON(w, http.StatusOK, out)
}

// requests is GET /api/requests: the requests the caller may decide (members on the group, read
// on the user), newest first, paged; group and user rendered as objects.
func (h *handler) requests(w http.ResponseWriter, r *http.Request, a adm) {
	v := r.URL.Query()
	if !single(w, v) {
		return
	}
	after, limit, ok := pageParams(w, v, 1)
	if !ok {
		return
	}
	ctx := r.Context()
	members, err := h.access.Allowed(ctx, a.id(), access.Members, false)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	read, err := h.access.Allowed(ctx, a.id(), access.Read, false)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	rows, err := h.dir.RequestRows(ctx, directory.RequestQuery{Groups: members, Users: read, After: after, Limit: limit})
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	var ids []uuid.UUID
	for _, x := range rows.Items {
		ids = append(ids, x.GroupID, x.UserID)
	}
	refs, err := h.refsOf(ctx, a, ids)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	items := make([]map[string]any, 0, len(rows.Items))
	for _, x := range rows.Items {
		row := map[string]any{
			"id": x.ID, "kind": x.Kind, "reason": x.Reason, "created_at": x.CreatedAt,
			"group": refs.of(x.GroupID, directory.KindGroup, ""), "user": refs.of(x.UserID, directory.KindUser, ""),
		}
		if x.Kind == directory.RequestExtend {
			row["expires_at"], row["suggested_expires_at"] = x.ExpiresAt, x.Suggested
		}
		items = append(items, row)
	}
	writePage(w, items, rows.Next, rows.Total)
}

// decidable finds the request {id} for a decision: 404 when it does not exist or its group or user
// is unreadable to the caller, 403 without members on the group.
func (h *handler) decidable(w http.ResponseWriter, r *http.Request, a adm) (directory.MembershipRequest, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		badParam(w, "id")
		return directory.MembershipRequest{}, false
	}
	req, err := h.dir.Request(r.Context(), id)
	if err != nil {
		h.decisionFail(w, r, err)
		return req, false
	}
	var paths []string
	for _, oid := range []uuid.UUID{req.GroupID, req.UserID} {
		o, err := h.dir.Locate(r.Context(), oid)
		if err != nil {
			h.decisionFail(w, r, err)
			return req, false
		}
		paths = append(paths, o.Path)
	}
	perms, err := h.access.Effective(r.Context(), a.id(), paths)
	if err != nil {
		h.adminFail(w, r, err)
		return req, false
	}
	if !perms[paths[0]].Has(access.Read) || !perms[paths[1]].Has(access.Read) {
		h.decisionFail(w, r, directory.ErrNotFound)
		return req, false
	}
	return req, need(w, perms[paths[0]], access.Members)
}

func (h *handler) decisionFail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, directory.ErrNotFound) {
		apiError(w, http.StatusNotFound, "not_found", "no such request: decided meanwhile, or never made", "")
		return
	}
	h.adminFail(w, r, err)
}

// approveRequest is POST /api/requests/{id}/approve: the membership added or renewed with the
// body's expiry (absent or null: none) and note (absent: the directory's default); the requester
// is mailed after the commit.
func (h *handler) approveRequest(w http.ResponseWriter, r *http.Request, a adm) {
	var in struct {
		ExpiresAt optional[time.Time] `json:"expires_at"`
		Note      *string             `json:"note"`
	}
	if !decode(w, r, &in) {
		return
	}
	req, ok := h.decidable(w, r, a)
	if !ok {
		return
	}
	_, g, err := h.dir.ApproveRequest(r.Context(), a.actor(), req.ID, in.ExpiresAt.value, in.Note)
	if err != nil {
		h.decisionFail(w, r, err)
		return
	}
	h.tellRequester(r, req, g, true, in.ExpiresAt.value)
	w.WriteHeader(http.StatusNoContent)
}

// declineRequest is POST /api/requests/{id}/decline; the requester is mailed after the commit.
func (h *handler) declineRequest(w http.ResponseWriter, r *http.Request, a adm) {
	req, ok := h.decidable(w, r, a)
	if !ok {
		return
	}
	_, g, err := h.dir.DeclineRequest(r.Context(), a.actor(), req.ID)
	if err != nil {
		h.decisionFail(w, r, err)
		return
	}
	h.tellRequester(r, req, g, false, nil)
	w.WriteHeader(http.StatusNoContent)
}

// tellRequester mails the decision; a requester that cannot be read now is logged, not answered:
// the decision is made.
func (h *handler) tellRequester(r *http.Request, req directory.MembershipRequest, g directory.Group, approved bool, expires *time.Time) {
	u, err := h.dir.User(r.Context(), req.UserID)
	if err != nil {
		h.log.ErrorContext(r.Context(), "requester not mailed", "user_id", req.UserID, "error", err)
		return
	}
	h.auth.SendRequestDecided(u, g, approved, expires)
}
