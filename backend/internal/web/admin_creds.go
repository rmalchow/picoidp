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
		apiError(w, http.StatusConflict, "inactive", "the user is disabled, expired or awaiting approval", "")
		return
	}
	if err := h.auth.SendReset(r.Context(), a.actor(), u.ID); err != nil {
		h.adminFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, struct{}{})
}

// approveUser is POST /api/users/{id}/approve (self-signup design.md Decision 13): write on the
// user; consume-once, a user not awaiting approval is 409 not_awaiting. The user is mailed after
// the commit, when active.
func (h *handler) approveUser(w http.ResponseWriter, r *http.Request, a adm) {
	obj, set, ok := h.target(w, r, a, "id", directory.KindUser)
	if !ok || !need(w, set, access.Write) {
		return
	}
	u, err := h.dir.ApproveUser(r.Context(), a.actor(), obj.ID)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	h.auth.SendApproved(u)
	h.answerObject(w, r, a, u.ID, http.StatusOK, nil)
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

// addClientPrincipal is POST /api/clients/{id}/principals: write on the client, read on the
// principal; a missing or unreadable principal is 403 (client-admission design.md Decision 9).
func (h *handler) addClientPrincipal(w http.ResponseWriter, r *http.Request, a adm) {
	obj, set, ok := h.target(w, r, a, "id", directory.KindClient)
	if !ok {
		return
	}
	var in struct {
		PrincipalID uuid.UUID `json:"principal_id"`
	}
	if !decode(w, r, &in) || !need(w, set, access.Write) {
		return
	}
	if ok, err := h.usable(r.Context(), a, access.Read, in.PrincipalID); err != nil {
		h.adminFail(w, r, err)
		return
	} else if !ok {
		forbidden(w)
		return
	}
	if err := h.dir.AddClientPrincipal(r.Context(), a.actor(), obj.ID, in.PrincipalID); err != nil {
		h.adminFail(w, r, err)
		return
	}
	h.answerObject(w, r, a, obj.ID, http.StatusOK, nil)
}

// removeClientPrincipal is DELETE /api/clients/{id}/principals/{principal}: write on the client;
// the principal need not be readable. 404 when it is not listed.
func (h *handler) removeClientPrincipal(w http.ResponseWriter, r *http.Request, a adm) {
	obj, set, ok := h.target(w, r, a, "id", directory.KindClient)
	if !ok {
		return
	}
	principal, err := uuid.Parse(r.PathValue("principal"))
	if err != nil {
		badParam(w, "principal")
		return
	}
	if !need(w, set, access.Write) {
		return
	}
	if err := h.dir.RemoveClientPrincipal(r.Context(), a.actor(), obj.ID, principal); err != nil {
		h.adminFail(w, r, err)
		return
	}
	h.answerObject(w, r, a, obj.ID, http.StatusOK, nil)
}
