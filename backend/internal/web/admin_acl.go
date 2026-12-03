package web

import (
	"context"
	"errors"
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
	Principal  ref               `json:"principal"`
	Target     ref               `json:"target"`
}

// entriesJSON names the principals and targets of entries, one Locate per distinct object.
func (h *handler) entriesJSON(ctx context.Context, es []access.Applied) ([]entryOut, error) {
	names := map[uuid.UUID]directory.Object{}
	name := func(id uuid.UUID) (directory.Object, error) {
		if o, ok := names[id]; ok {
			return o, nil
		}
		o, err := h.dir.Locate(ctx, id)
		if errors.Is(err, directory.ErrNotFound) {
			o, err = directory.Object{ID: id}, nil
		}
		names[id] = o
		return o, err
	}
	out := make([]entryOut, 0, len(es))
	for _, e := range es {
		p, err := name(e.PrincipalID)
		if err != nil {
			return nil, err
		}
		t, err := name(e.TargetID)
		if err != nil {
			return nil, err
		}
		out = append(out, entryOut{
			ID: e.ID, Permission: e.Permission, Recursive: e.Inherit, Inherited: e.Inherited,
			Principal: ref{ID: e.PrincipalID, Kind: e.PrincipalKind, Name: p.Name}, Target: ref{ID: e.TargetID, Name: t.Name},
		})
	}
	return out, nil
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
	out, err := h.entriesJSON(r.Context(), es)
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
	out, err := h.entriesJSON(r.Context(), []access.Applied{{Entry: e}})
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
			readable, cerr := h.usable(ctx, a, access.Read, id)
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
	out, err := h.entriesJSON(ctx, es)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	// read from below: held, yet given by no listed entry. Every entry gives read (every
	// permission implies it), so that is read held with no entry at all (read-upwards Decision 4).
	held := perms[obj.Path]
	writeJSON(w, http.StatusOK, map[string]any{
		"permissions": held.List(), "entries": out, "read_from_below": held.Has(access.Read) && len(es) == 0,
	})
}
