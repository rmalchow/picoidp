package web

import (
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// sendSignIn is POST /api/users/{id}/sign-in-mail, "Send sign-in": the user's address may receive
// sign-in codes for seven days and the user is mailed where to sign in; no secret travels
// (sign-in-by-code design.md Decision 9). Credentials on the user; an inactive user is 409.
func (h *handler) sendSignIn(w http.ResponseWriter, r *http.Request, a adm) {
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
		apiError(w, http.StatusConflict, "inactive", "", "")
		return
	}
	if err := h.auth.SendSignIn(r.Context(), a.actor(), u.ID); errors.Is(err, auth.ErrSignInMailTooSoon) {
		w.Header().Set("Retry-After", "60")
		apiError(w, http.StatusTooManyRequests, "too_soon", "", "")
		return
	} else if err != nil {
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
	h.writeObject(w, r, a, u.ID, http.StatusOK, nil)
}

// deletePassword is DELETE /api/users/{id}/password (admin-credential-actions design.md):
// credentials on the user, never the caller's own (409 own_password); a user without a password
// is 409 no_password.
func (h *handler) deletePassword(w http.ResponseWriter, r *http.Request, a adm) {
	obj, set, ok := h.target(w, r, a, "id", directory.KindUser)
	if !ok || !need(w, set, access.Credentials) {
		return
	}
	err := h.auth.DeletePassword(r.Context(), a.actor(), obj.ID)
	switch {
	case errors.Is(err, auth.ErrOwnPassword):
		apiError(w, http.StatusConflict, "own_password", "", "")
	case errors.Is(err, auth.ErrNoPassword):
		apiError(w, http.StatusConflict, "no_password", "", "")
	case err != nil:
		h.adminFail(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// removeTOTP is DELETE /api/users/{id}/totp: the user's authenticator app, removed by an administrator with
// credentials on the user; a user without one is 404 not_found.
func (h *handler) removeTOTP(w http.ResponseWriter, r *http.Request, a adm) {
	obj, set, ok := h.target(w, r, a, "id", directory.KindUser)
	if !ok || !need(w, set, access.Credentials) {
		return
	}
	if err := h.auth.AdminRemoveTOTP(r.Context(), a.actor(), obj.ID); err != nil {
		h.factorFail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// removePasskey is DELETE /api/users/{id}/passkeys/{passkey}: one passkey of the user, removed by an
// administrator with credentials on the user; a passkey that is not the user's is 404 not_found.
func (h *handler) removePasskey(w http.ResponseWriter, r *http.Request, a adm) {
	obj, set, ok := h.target(w, r, a, "id", directory.KindUser)
	if !ok || !need(w, set, access.Credentials) {
		return
	}
	pid, err := uuid.Parse(r.PathValue("passkey"))
	if err != nil {
		badParam(w, "passkey")
		return
	}
	if err := h.auth.AdminRemovePasskey(r.Context(), a.actor(), obj.ID, pid); err != nil {
		h.factorFail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// factorFail answers a single-factor removal: nothing to remove is 404 not_found, anything else the usual failure.
func (h *handler) factorFail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, auth.ErrNotFound) {
		apiError(w, http.StatusNotFound, "not_found", "", "")
		return
	}
	h.adminFail(w, r, err)
}

// removeMFA is DELETE /api/users/{id}/mfa: TOTP, passkeys and recovery codes, at once; the
// user's sessions and offline sign-ins end and the user is mailed.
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
		apiError(w, http.StatusConflict, "public_client", "", "")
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
	if ok, err := h.access.Can(r.Context(), a.id(), access.Read, in.PrincipalID); err != nil {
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
	h.writeObject(w, r, a, obj.ID, http.StatusOK, nil)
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
	h.writeObject(w, r, a, obj.ID, http.StatusOK, nil)
}
