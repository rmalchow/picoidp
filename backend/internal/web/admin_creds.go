package web

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// passwordReset is POST /api/users/{id}/password-reset: the user gets the email, the caller never
// sees the link (design.md Decision 14).
func (h *handler) passwordReset(w http.ResponseWriter, r *http.Request, a adm) {
	obj, set, ok := h.target(w, r, a, "id", directory.KindUser)
	if !ok || !need(w, set, access.Credentials) {
		return
	}
	u, err := h.dir.User(r.Context(), obj.ID)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	if !u.Active(time.Now()) {
		apiError(w, http.StatusConflict, "inactive", "the user is disabled or expired", "")
		return
	}
	if err := h.auth.SendReset(r.Context(), a.actor(), u.ID); err != nil {
		h.adminFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, struct{}{})
}

// removeMFA is DELETE /api/users/{id}/mfa: TOTP, passkeys and recovery codes, at once.
func (h *handler) removeMFA(w http.ResponseWriter, r *http.Request, a adm) {
	obj, set, ok := h.target(w, r, a, "id", directory.KindUser)
	if !ok || !need(w, set, access.Credentials) {
		return
	}
	if err := h.auth.RemoveSecondFactors(r.Context(), a.actor(), obj.ID); err != nil {
		h.adminFail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// removeUserAvatar is DELETE /api/users/{id}/avatar: write on the user, or being that user.
func (h *handler) removeUserAvatar(w http.ResponseWriter, r *http.Request, a adm) {
	obj, _, ok := h.target(w, r, a, "id", directory.KindUser)
	if !ok {
		return
	}
	if ok, err := h.access.CanChangeAvatar(r.Context(), a.actor(), obj.ID); err != nil {
		h.adminFail(w, r, err)
		return
	} else if !ok {
		forbidden(w)
		return
	}
	if err := h.dir.RemoveAvatar(r.Context(), a.actor(), obj.ID); err != nil {
		h.adminFail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// rotateSecret is POST /api/clients/{id}/secret: the new secret, in this answer only.
func (h *handler) rotateSecret(w http.ResponseWriter, r *http.Request, a adm) {
	obj, set, ok := h.target(w, r, a, "id", directory.KindClient)
	if !ok || !need(w, set, access.Credentials) {
		return
	}
	c, err := h.dir.Client(r.Context(), obj.ID)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	if !c.Confidential {
		apiError(w, http.StatusConflict, "public_client", "a public client has no secret", "")
		return
	}
	secret, err := h.dir.RotateClientSecret(r.Context(), a.actor(), c.ID)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"secret": secret})
}

// setClientGroups is PUT /api/clients/{id}/groups: write on the client, read on every group it
// adds; one already admitted may stay or go without it (Decision 9).
func (h *handler) setClientGroups(w http.ResponseWriter, r *http.Request, a adm) {
	obj, set, ok := h.target(w, r, a, "id", directory.KindClient)
	if !ok {
		return
	}
	var in struct {
		GroupIDs []uuid.UUID `json:"group_ids"`
	}
	if !decode(w, r, &in) || !need(w, set, access.Write) {
		return
	}
	have, err := h.dir.ClientGroups(r.Context(), obj.ID)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	admitted := map[uuid.UUID]bool{}
	for _, g := range have {
		admitted[g.ID] = true
	}
	for _, id := range in.GroupIDs {
		if admitted[id] {
			continue
		}
		o, err := h.dir.Locate(r.Context(), id)
		readable, cerr := h.usable(r.Context(), a, access.Read, id)
		if cerr != nil {
			h.adminFail(w, r, cerr)
			return
		}
		if err != nil || o.Kind != directory.KindGroup || !readable {
			forbidden(w)
			return
		}
	}
	if err := h.dir.SetClientGroups(r.Context(), a.actor(), obj.ID, in.GroupIDs); err != nil {
		h.adminFail(w, r, err)
		return
	}
	h.answerObject(w, r, a, obj.ID, http.StatusOK, nil)
}
