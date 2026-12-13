package web

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
)

// My profile shows, adds and removes (profile-show-remove, profile-factors design.md): it lists
// what the user holds, proves a held factor in place ("Confirm it's you"; a mailed confirm code for
// a user holding none), and after such a recent proof (auth.Proved) adds an authenticator app or a
// passkey, removes one, or issues new recovery codes. Changing the password is a link into the
// sign-in flow.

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
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"` // auth.TOTPUsedAt: nil while unused since enrolment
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
	factors, err := h.auth.SecondFactors(ctx, []uuid.UUID{uid})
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
		out.TOTP = &totpOut{CreatedAt: *created, LastUsedAt: factors[uid].TOTPUsedAt}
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

// prove is POST /api/me/proof: {method: totp|passkey|mail, code, state, credential}; it answers
// until when the proof counts and, for a mailed code, the mail proof a first factor's set-up needs.
func (h *handler) prove(w http.ResponseWriter, r *http.Request, m me) {
	var in struct {
		Method     string          `json:"method"`
		Code       string          `json:"code"`
		State      string          `json:"state"`
		Credential json.RawMessage `json:"credential"`
	}
	if !decode(w, r, &in) {
		return
	}
	until, mailProof, err := h.auth.Prove(r.Context(), m.cur, auth.Factor{Method: in.Method, Code: in.Code, State: in.State, Credential: in.Credential}, h.requester(r))
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	out := map[string]any{"proved_until": until}
	if mailProof != "" {
		out["mail_proof"] = mailProof
	}
	writeJSON(w, http.StatusOK, out)
}

// proofPasskey is POST /api/me/proof/passkey: request options for the caller's passkeys, bound
// to the session; 409 no_second_factor without a passkey.
func (h *handler) proofPasskey(w http.ResponseWriter, r *http.Request, m me) {
	o, err := h.auth.ProofPasskeyOptions(r.Context(), m.cur)
	if err == nil && o == nil {
		err = auth.ErrNoSecondFactor
	}
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"options": json.RawMessage(o.JSON), "state": o.State})
}

// proofMail is POST /api/me/proof/mail: a confirm code to the caller's address, for a caller
// holding no second factor.
func (h *handler) proofMail(w http.ResponseWriter, r *http.Request, m me) {
	if err := h.auth.SendProofCode(r.Context(), m.cur, h.requester(r)); err != nil {
		h.apiFail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// setupProof reads a set-up's optional body, {mail_proof}: the proof's mail proof, which a user
// holding no second factor needs to add the first (profile-first-factor-mail). No body is none.
func setupProof(w http.ResponseWriter, r *http.Request) (string, bool) {
	var in struct {
		MailProof string `json:"mail_proof"`
	}
	if r.ContentLength == 0 {
		return "", true
	}
	if !decode(w, r, &in) {
		return "", false
	}
	return in.MailProof, true
}

// totpSetup is POST /api/me/mfa/totp/setup: a new seed (key, otpauth URI, QR code) and its state.
func (h *handler) totpSetup(w http.ResponseWriter, r *http.Request, m me) {
	proof, ok := setupProof(w, r)
	if !ok {
		return
	}
	setup, err := h.auth.BeginProfileTOTP(r.Context(), m.cur, proof)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, setup)
}

// addTOTP is POST /api/me/mfa/totp: {state, code}.
func (h *handler) addTOTP(w http.ResponseWriter, r *http.Request, m me) {
	var in struct {
		State string `json:"state"`
		Code  string `json:"code"`
	}
	if !decode(w, r, &in) {
		return
	}
	a, err := h.auth.AddProfileTOTP(r.Context(), m.cur, in.State, in.Code)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"recovery_codes": codesOf(a.Codes)})
}

// passkeySetup is POST /api/me/mfa/passkeys/setup: registration options and their state.
func (h *handler) passkeySetup(w http.ResponseWriter, r *http.Request, m me) {
	proof, ok := setupProof(w, r)
	if !ok {
		return
	}
	c, err := h.auth.BeginProfilePasskey(r.Context(), m.cur, proof)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"options": json.RawMessage(c.JSON), "state": c.State})
}

// addPasskey is POST /api/me/mfa/passkeys: {name, state, credential}.
func (h *handler) addPasskey(w http.ResponseWriter, r *http.Request, m me) {
	var in struct {
		Name       string          `json:"name"`
		State      string          `json:"state"`
		Credential json.RawMessage `json:"credential"`
	}
	if !decode(w, r, &in) {
		return
	}
	a, err := h.auth.AddProfilePasskey(r.Context(), m.cur, in.Name, in.State, in.Credential)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"passkey": passkeyOf(a.Passkey), "recovery_codes": codesOf(a.Codes), "pin_hint": a.PINHint})
}
