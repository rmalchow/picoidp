package web

import (
	"net/http"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// The admin API of the sign-in policy (sign-in-policy design.md Decision 10): the default's at
// /api/policy, checked on the root folder, and a client's at /api/clients/{id}/policy, checked on
// the client.

type effectivePolicyJSON struct {
	RequireMFA     bool `json:"require_mfa"`
	RequirePasskey bool `json:"require_passkey"`
}

// policyAnswer is the answer for id from the default's settings and id's own.
func policyAnswer(id uuid.UUID, def, own directory.Settings) any {
	if id == directory.DefaultSettingsID {
		p := def.Policy
		return struct {
			RequireMFA     *bool    `json:"require_mfa"`
			RequirePasskey *bool    `json:"require_passkey"`
			Overridable    []string `json:"overridable"`
		}{p.RequireMFA, p.RequirePasskey, p.OverridableList()}
	}
	e := directory.Effective(def, own)
	return struct {
		RequireMFA     *bool               `json:"require_mfa"`
		RequirePasskey *bool               `json:"require_passkey"`
		Locked         []string            `json:"locked"`
		Effective      effectivePolicyJSON `json:"effective"`
	}{own.Policy.RequireMFA, own.Policy.RequirePasskey, directory.Locked(def), effectivePolicyJSON{e.RequireMFA, e.RequirePasskey}}
}

func (h *handler) getPolicy(w http.ResponseWriter, r *http.Request, a adm) {
	id, ok := h.settingsTarget(w, r, a, access.Read)
	if !ok {
		return
	}
	def, own, _, err := h.dir.SettingsPair(r.Context(), id)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, policyAnswer(id, def, own))
}

func (h *handler) patchPolicy(w http.ResponseWriter, r *http.Request, a adm) {
	id, ok := h.settingsTarget(w, r, a, access.Write)
	if !ok {
		return
	}
	var p directory.PolicyPatch
	if id == directory.DefaultSettingsID {
		var in struct {
			RequireMFA     optional[bool]     `json:"require_mfa"`
			RequirePasskey optional[bool]     `json:"require_passkey"`
			Overridable    optional[[]string] `json:"overridable"`
		}
		if !decode(w, r, &in) {
			return
		}
		if in.Overridable.set && in.Overridable.value == nil {
			badParam(w, "overridable") // [] is the one spelling of "none"
			return
		}
		p = directory.PolicyPatch{RequireMFA: in.RequireMFA.patch(), RequirePasskey: in.RequirePasskey.patch(), Overridable: in.Overridable.value}
	} else {
		var in struct {
			RequireMFA     optional[bool] `json:"require_mfa"`
			RequirePasskey optional[bool] `json:"require_passkey"`
		}
		if !decode(w, r, &in) {
			return
		}
		p = directory.PolicyPatch{RequireMFA: in.RequireMFA.patch(), RequirePasskey: in.RequirePasskey.patch()}
	}
	def, own, err := h.dir.UpdatePolicy(r.Context(), a.actor(), id, p)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, policyAnswer(id, def, own))
}
