package web

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
)

// recentAuth is how recently a session must have authenticated to change second factors
// (design.md Decision 11).
const recentAuth = 15 * time.Minute

// recent answers 403 reauth_required unless the caller's session authenticated recently.
func recent(fn func(http.ResponseWriter, *http.Request, me)) func(http.ResponseWriter, *http.Request, me) {
	return func(w http.ResponseWriter, r *http.Request, m me) {
		if time.Since(m.cur.Session.AuthTime) > recentAuth {
			apiError(w, http.StatusForbidden, "reauth_required", "sign in again to change this", "")
			return
		}
		fn(w, r, m)
	}
}

type passkeyOut struct {
	ID         uuid.UUID  `json:"id"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

func passkeyOf(p auth.Passkey) passkeyOut {
	return passkeyOut{ID: p.ID, Name: p.Name, CreatedAt: p.CreatedAt, LastUsedAt: p.LastUsedAt}
}

type totpOut struct {
	CreatedAt time.Time `json:"created_at"`
}

// codesOut is a response carrying recovery codes, never null.
func codesOut(codes []string) []string {
	if codes == nil {
		return []string{}
	}
	return codes
}

func (h *handler) getMFA(w http.ResponseWriter, r *http.Request, m me) {
	ctx, uid := r.Context(), m.cur.User.ID
	created, err := h.auth.TOTPCreatedAt(ctx, uid)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	keys, err := h.auth.Passkeys(ctx, uid)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	left, err := h.auth.RecoveryCodesLeft(ctx, uid)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	out := struct {
		TOTP          *totpOut     `json:"totp"`
		Passkeys      []passkeyOut `json:"passkeys"`
		RecoveryCodes int          `json:"recovery_codes"`
	}{Passkeys: []passkeyOut{}, RecoveryCodes: left}
	if created != nil {
		out.TOTP = &totpOut{CreatedAt: *created}
	}
	for _, p := range keys {
		out.Passkeys = append(out.Passkeys, passkeyOf(p))
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handler) beginTOTP(w http.ResponseWriter, r *http.Request, m me) {
	setup, err := h.auth.BeginTOTP(r.Context(), m.cur)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, setup)
}

func (h *handler) confirmTOTP(w http.ResponseWriter, r *http.Request, m me) {
	var in struct {
		State string `json:"state"`
		Code  string `json:"code"`
	}
	if !decode(w, r, &in) {
		return
	}
	codes, err := h.auth.ConfirmTOTP(r.Context(), m.cur, in.State, in.Code)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"recovery_codes": codesOut(codes)})
}

func (h *handler) deleteTOTP(w http.ResponseWriter, r *http.Request, m me) {
	if err := h.auth.RemoveTOTP(r.Context(), m.actor(), m.cur.User.ID); err != nil {
		h.apiFail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) passkeyOptions(w http.ResponseWriter, r *http.Request, m me) {
	opts, state, err := h.auth.BeginPasskeyRegistration(r.Context(), m.cur)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"options": opts, "state": state})
}

func (h *handler) addPasskey(w http.ResponseWriter, r *http.Request, m me) {
	var in struct {
		Name       string          `json:"name"`
		State      string          `json:"state"`
		Credential json.RawMessage `json:"credential"`
	}
	if !decode(w, r, &in) {
		return
	}
	p, codes, err := h.auth.FinishPasskeyRegistration(r.Context(), m.cur, in.Name, in.State, in.Credential)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"passkey": passkeyOf(p), "recovery_codes": codesOut(codes)})
}

func (h *handler) renamePasskey(w http.ResponseWriter, r *http.Request, m me) {
	var in struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &in) {
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		h.apiFail(w, r, auth.ErrNotFound)
		return
	}
	p, err := h.auth.RenamePasskey(r.Context(), m.actor(), m.cur.User.ID, id, in.Name)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, passkeyOf(p))
}

// deletePasskey removes one of the caller's passkeys; an unparsable or foreign id removes
// nothing and answers the same.
func (h *handler) deletePasskey(w http.ResponseWriter, r *http.Request, m me) {
	if id, err := uuid.Parse(r.PathValue("id")); err == nil {
		if err := h.auth.RemovePasskey(r.Context(), m.actor(), m.cur.User.ID, id); err != nil {
			h.apiFail(w, r, err)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) issueRecoveryCodes(w http.ResponseWriter, r *http.Request, m me) {
	codes, err := h.auth.IssueRecoveryCodes(r.Context(), m.cur)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"recovery_codes": codesOut(codes)})
}
