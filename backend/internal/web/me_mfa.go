package web

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
)

// My profile shows and removes (profile-show-remove design.md): it lists what the user holds and
// removes a factor or issues new recovery codes after a recent proof (auth.Proved); it enrols
// nothing. Adding a factor or changing the password is a link into the sign-in flow.

type passkeyOut struct {
	ID         uuid.UUID  `json:"id"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	// TwoFactors: the passkey answered with user verification (a PIN, fingerprint or face) at
	// least once, so it counts as both factors.
	TwoFactors bool `json:"two_factors"`
}

func passkeyOf(p auth.Passkey) passkeyOut {
	return passkeyOut{ID: p.ID, Name: p.Name, CreatedAt: p.CreatedAt, LastUsedAt: p.LastUsedAt, TwoFactors: p.UserVerified}
}

type totpOut struct {
	CreatedAt time.Time `json:"created_at"`
}

// codesOf is a response carrying recovery codes, never null.
func codesOf(codes []string) []string {
	if codes == nil {
		return []string{}
	}
	return codes
}

// getMFA is GET /api/me/mfa: whether the caller has a password, the TOTP secret, the passkeys,
// the number of recovery codes left, the sign-in setting the removals are judged against (the
// second-factor methods switched on, whether passkeys may sign in on their own), and until when the session's last proof lets
// it remove (absent without one).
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
	pw, err := h.auth.WithPassword(ctx, []uuid.UUID{uid})
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	pol, err := h.dir.Policy(ctx)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	out := struct {
		Password      bool         `json:"password"`
		TOTP          *totpOut     `json:"totp"`
		Passkeys      []passkeyOut `json:"passkeys"`
		RecoveryCodes int          `json:"recovery_codes"`
		Required      bool         `json:"second_factor_required"`
		Methods       []string     `json:"second_factor_methods"`
		MailFallback  bool         `json:"mail_fallback"`
		PasskeyAlone  bool         `json:"passkey_first_factor"`
		ProvedUntil   *time.Time   `json:"proved_until,omitempty"`
	}{Password: pw[uid], Passkeys: []passkeyOut{}, RecoveryCodes: left, Required: pol.SecondFactorRequired,
		Methods: orNone(pol.SecondFactorMethods), MailFallback: pol.MailFallback, PasskeyAlone: pol.PasskeyFirstFactor}
	if created != nil {
		out.TOTP = &totpOut{CreatedAt: *created}
	}
	for _, p := range keys {
		out.Passkeys = append(out.Passkeys, passkeyOf(p))
	}
	if h.auth.Proved(m.cur) {
		until := m.cur.Session.ProvedAt.Add(auth.ProofWindow)
		out.ProvedUntil = &until
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handler) deleteTOTP(w http.ResponseWriter, r *http.Request, m me) {
	if err := h.auth.RemoveTOTP(r.Context(), m.cur); err != nil {
		h.apiFail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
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
// nothing and answers the same, after the same proof.
func (h *handler) deletePasskey(w http.ResponseWriter, r *http.Request, m me) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		id = uuid.Nil
	}
	if err := h.auth.RemovePasskey(r.Context(), m.cur, id); err != nil {
		h.apiFail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) issueRecoveryCodes(w http.ResponseWriter, r *http.Request, m me) {
	codes, err := h.auth.IssueRecoveryCodes(r.Context(), m.cur)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"recovery_codes": codesOf(codes)})
}
