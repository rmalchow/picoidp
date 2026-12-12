package web

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// My profile's Groups section (membership-requests design.md Decisions 3, 6, 8): the caller's
// groups, the groups the caller may apply to, and the caller's own requests.

// requestOut is the caller's open request about a group.
type requestOut struct {
	Kind      string    `json:"kind"`
	Reason    string    `json:"reason"`
	CreatedAt time.Time `json:"created_at"`
}

func requestOf(r directory.MembershipRequest, ok bool) *requestOut {
	if !ok {
		return nil
	}
	return &requestOut{Kind: r.Kind, Reason: r.Reason, CreatedAt: r.CreatedAt}
}

type ownGroupOut struct {
	ID          uuid.UUID   `json:"id"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Path        []ref       `json:"path"`
	ExpiresAt   *time.Time  `json:"expires_at"`
	Request     *requestOut `json:"request"`
}

type availableGroupOut struct {
	ID          uuid.UUID   `json:"id"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Path        []ref       `json:"path"`
	Request     *requestOut `json:"request"`
}

// groupsQuery reads a Groups listing's q, after and limit; false after answering.
func groupsQuery(w http.ResponseWriter, r *http.Request) (q string, after *uuid.UUID, limit int, ok bool) {
	v := r.URL.Query()
	if !single(w, v) {
		return "", nil, 0, false
	}
	if q, ok = textParam(w, v); !ok {
		return "", nil, 0, false
	}
	after, limit, ok = pageParams(w, v, 1)
	return q, after, limit, ok
}

// groupPaths names the folders above each listed group, root first: every folder, as seeing a group
// (a member of it, or reading it) is seeing where it lives.
func (h *handler) groupPaths(ctx context.Context, items []directory.Item) (map[uuid.UUID][]ref, error) {
	paths := make([]string, len(items))
	for i, it := range items {
		paths[i] = it.Path
	}
	names, err := h.dir.PathNames(ctx, paths)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID][]ref, len(items))
	for _, it := range items {
		ids, err := directory.FolderIDs(it.Path)
		if err != nil {
			return nil, err
		}
		refs := []ref{}
		for _, id := range ids {
			refs = append(refs, ref{ID: id, Name: names[id]})
		}
		out[it.ID] = refs
	}
	return out, nil
}

// requestFail answers the directory's refusals of a request, falling back to the admin API's table.
func (h *handler) requestFail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, directory.ErrMember):
		apiError(w, http.StatusConflict, "member", err.Error(), "")
	case errors.Is(err, directory.ErrNotMember):
		apiError(w, http.StatusConflict, "not_member", err.Error(), "")
	case errors.Is(err, directory.ErrNoExpiry):
		apiError(w, http.StatusConflict, "no_expiry", err.Error(), "")
	case errors.Is(err, directory.ErrRequested):
		apiError(w, http.StatusConflict, "requested", err.Error(), "")
	case errors.Is(err, directory.ErrNotFound):
		apiError(w, http.StatusNotFound, "not_found", "no such group", "")
	default:
		h.adminFail(w, r, err)
	}
}

// myGroups is GET /api/me/groups: the groups the caller currently is in, by name, paged by the
// listing cursor, q as the admin search.
func (h *handler) myGroups(w http.ResponseWriter, r *http.Request, m me) {
	q, after, limit, ok := groupsQuery(w, r)
	if !ok {
		return
	}
	ctx, id := r.Context(), m.cur.User.ID
	page, expires, err := h.dir.OwnGroups(ctx, id, q, after, limit)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	paths, err := h.groupPaths(ctx, page.Items)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	reqs, err := h.dir.RequestsOf(ctx, id)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	items := make([]ownGroupOut, 0, len(page.Items))
	for _, it := range page.Items {
		rq, ok := reqs[it.ID]
		items = append(items, ownGroupOut{ID: it.ID, Name: it.Name, Description: it.Description, Path: paths[it.ID],
			ExpiresAt: expires[it.ID], Request: requestOf(rq, ok)})
	}
	writePage(w, items, page.Next, page.Total)
}

// availableGroups is GET /api/me/groups/available: the groups the caller reads and is not a
// current member of, by name, paged by the listing cursor, q as the admin search.
func (h *handler) availableGroups(w http.ResponseWriter, r *http.Request, m me) {
	q, after, limit, ok := groupsQuery(w, r)
	if !ok {
		return
	}
	ctx, id := r.Context(), m.cur.User.ID
	cond, err := h.access.Allowed(ctx, id, access.Read, false)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	page, err := h.dir.Find(ctx, directory.ObjectQuery{
		Kinds: []string{directory.KindGroup}, Q: q, NotMember: &id, Allowed: cond, After: after, Limit: limit,
	})
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	paths, err := h.groupPaths(ctx, page.Items)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	reqs, err := h.dir.RequestsOf(ctx, id)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	items := make([]availableGroupOut, 0, len(page.Items))
	for _, it := range page.Items {
		rq, ok := reqs[it.ID]
		items = append(items, availableGroupOut{ID: it.ID, Name: it.Name, Description: it.Description, Path: paths[it.ID], Request: requestOf(rq, ok)})
	}
	writePage(w, items, page.Next, page.Total)
}

// requestGroup is POST /api/me/groups/{id}/request: the caller's join or extend request. A group
// the caller neither reads nor is a current member of answers 404, as one that does not exist.
func (h *handler) requestGroup(w http.ResponseWriter, r *http.Request, m me) {
	var in struct {
		Kind   string `json:"kind"`
		Reason string `json:"reason"`
	}
	if !decode(w, r, &in) {
		return
	}
	groupID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		h.requestFail(w, r, directory.ErrNotFound)
		return
	}
	ctx, u := r.Context(), m.cur.User
	readable, err := h.access.Can(ctx, u.ID, access.Read, groupID)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	cur, err := h.dir.CurrentMembership(ctx, groupID, u.ID)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	if !readable && cur == nil {
		h.requestFail(w, r, directory.ErrNotFound)
		return
	}
	req, err := h.dir.RequestMembership(ctx, m.actor(), groupID, u.ID, in.Kind, in.Reason)
	if err != nil {
		h.requestFail(w, r, err)
		return
	}
	g, err := h.dir.Group(ctx, groupID)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	var expires *time.Time
	if cur != nil && req.Kind == directory.RequestExtend {
		expires = cur.ExpiresAt
	}
	h.auth.MailRequestDeciders(req, g, u, expires)
	writeJSON(w, http.StatusCreated, requestOf(req, true))
}

// withdrawRequest is DELETE /api/me/groups/{id}/request: 404 when the caller has none there.
func (h *handler) withdrawRequest(w http.ResponseWriter, r *http.Request, m me) {
	groupID, err := uuid.Parse(r.PathValue("id"))
	if err == nil {
		err = h.dir.WithdrawRequest(r.Context(), m.actor(), groupID, m.cur.User.ID)
	} else {
		err = directory.ErrNotFound
	}
	if err != nil {
		if errors.Is(err, directory.ErrNotFound) {
			apiError(w, http.StatusNotFound, "not_found", "no such request", "")
			return
		}
		h.apiFail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
