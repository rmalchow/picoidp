package web

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

type entryOut struct {
	ID         uuid.UUID         `json:"id"`
	Permission access.Permission `json:"permission"`
	Recursive  bool              `json:"recursive"`
	Inherited  bool              `json:"inherited"`
	Principal  map[string]any    `json:"principal"`
	Target     map[string]any    `json:"target"`
	Via        map[string]any    `json:"via,omitempty"`
}

// entriesOf names the principals and targets of entries as references (admin-ux Decision 12),
// in one batch.
func (h *handler) entriesOf(ctx context.Context, a adm, es []access.Applied) ([]entryOut, error) {
	ids := make([]uuid.UUID, 0, 2*len(es))
	for _, e := range es {
		ids = append(ids, e.PrincipalID, e.TargetID)
	}
	rs, err := h.refsOf(ctx, a, ids)
	if err != nil {
		return nil, err
	}
	out := make([]entryOut, 0, len(es))
	for _, e := range es {
		out = append(out, entryOut{
			ID: e.ID, Permission: e.Permission, Recursive: e.Inherit, Inherited: e.Inherited,
			Principal: rs.of(e.PrincipalID, e.PrincipalKind, ""), Target: rs.of(e.TargetID, "", ""),
		})
	}
	return out, nil
}

// principalACL is GET /api/principals/{id}/acl (admin-ux design.md Decision 11): the entries naming
// a user, group or folder whose target the caller holds acl on; with scope=all also those naming
// a principal it stands for, each with via. No other entry is hinted at.
func (h *handler) principalACL(w http.ResponseWriter, r *http.Request, a adm) {
	obj, _, ok := h.target(w, r, a, "id", directory.KindUser, directory.KindGroup, directory.KindFolder)
	if !ok {
		return
	}
	ctx := r.Context()
	principals := []uuid.UUID{obj.ID}
	switch r.URL.Query().Get("scope") {
	case "", "direct":
	case "all":
		more, err := h.access.StandsFor(ctx, obj.ID)
		if err != nil {
			h.adminFail(w, r, err)
			return
		}
		principals = append(principals, more...)
	default:
		badParam(w, "scope")
		return
	}
	es, err := h.access.EntriesOf(ctx, principals)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	paths := make([]string, len(es))
	for i, e := range es {
		paths[i] = e.TargetPath
	}
	perms, err := h.access.Effective(ctx, a.id(), paths)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	var keep []access.Applied
	for _, e := range es {
		if perms[e.TargetPath].Has(access.ACL) {
			keep = append(keep, access.Applied{Entry: e})
		}
	}
	out, err := h.entriesOf(ctx, a, keep)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	for i := range out {
		if keep[i].PrincipalID != obj.ID {
			out[i].Via = out[i].Principal
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

// acl is GET /api/objects/{id}/acl: every entry applying to the object, from the root down.
func (h *handler) acl(w http.ResponseWriter, r *http.Request, a adm) {
	obj, set, ok := h.target(w, r, a, "id")
	if !ok || !need(w, set, access.ACL) {
		return
	}
	es, err := h.access.Entries(r.Context(), obj.ID)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	out, err := h.entriesOf(r.Context(), a, es)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

// grant is POST /api/objects/{id}/acl under access.Grant's own rule.
func (h *handler) grant(w http.ResponseWriter, r *http.Request, a adm) {
	obj, _, ok := h.target(w, r, a, "id")
	if !ok {
		return
	}
	var in struct {
		PrincipalID uuid.UUID `json:"principal_id"`
		Permission  string    `json:"permission"`
		Recursive   bool      `json:"recursive"`
	}
	if !decode(w, r, &in) {
		return
	}
	p, err := access.Parse(in.Permission)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	e, err := h.access.Grant(r.Context(), a.actor(), obj.ID, in.PrincipalID, p, in.Recursive)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	out, err := h.entriesOf(r.Context(), a, []access.Applied{{Entry: e}})
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out[0])
}

// revoke is DELETE /api/objects/{id}/acl/{entry}: only an entry targeting this object.
func (h *handler) revoke(w http.ResponseWriter, r *http.Request, a adm) {
	obj, _, ok := h.target(w, r, a, "id")
	if !ok {
		return
	}
	id, err := uuid.Parse(r.PathValue("entry"))
	if err != nil {
		badParam(w, "entry")
		return
	}
	e, err := h.access.Entry(r.Context(), id)
	if err == nil && e.TargetID != obj.ID {
		err = directory.ErrNotFound
	}
	if err == nil {
		err = h.access.Revoke(r.Context(), a.actor(), e.ID)
	}
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// effective is GET /api/objects/{id}/effective?user=: what a user (default: the caller) holds on
// the object, and through which entries (Decision 13).
func (h *handler) effective(w http.ResponseWriter, r *http.Request, a adm) {
	obj, set, ok := h.target(w, r, a, "id")
	if !ok || !need(w, set, access.ACL) {
		return
	}
	ctx, user := r.Context(), a.id()
	if v := r.URL.Query().Get("user"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			badParam(w, "user")
			return
		}
		if id != user {
			u, err := h.dir.Locate(ctx, id)
			readable, cerr := h.access.Can(ctx, a.id(), access.Read, id)
			if cerr != nil {
				h.adminFail(w, r, cerr)
				return
			}
			if err != nil || u.Kind != directory.KindUser || !readable {
				forbidden(w)
				return
			}
		}
		user = id
	}
	perms, err := h.access.Effective(ctx, user, []string{obj.Path})
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	es, err := h.access.EntriesFor(ctx, user, obj.ID)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	out, err := h.entriesOf(ctx, a, es)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	member, err := h.access.ReadsAsMember(ctx, user, obj.ID)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	// read from below: held, yet given by no listed entry. Every entry gives read (every
	// permission implies it), so that is read held with no entry at all (read-upwards Decision 4),
	// unless the user reads the group as its member (member-reads-group).
	held := perms[obj.Path]
	writeJSON(w, http.StatusOK, map[string]any{
		"permissions": held.List(), "entries": out, "read_as_member": member,
		"read_from_below": held.Has(access.Read) && len(es) == 0 && !member,
	})
}
