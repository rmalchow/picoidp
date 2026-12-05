package web

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// The admin API of the sign-in policy (sign-in-policy design.md Decision 10): the default's at
// /api/policy, checked on the root folder, and a client's at /api/clients/{id}/policy, checked on
// the client. The sign-up fields (self-signup design.md Decision 14) name folders, which the
// answer carries as refs, and the clients admitting users of the effective sign-up folder. The
// passkey uses (passkey-matrix design.md Decision 12) are four more fields; both answers give the
// effective values, the default's built-ins included, and a client's also the default's effective
// values, which its editor names as the "Default" choice.

type effectivePolicyJSON struct {
	RequireMFA      bool       `json:"require_mfa"`
	RequirePasskey  bool       `json:"require_passkey"`
	PasskeyKeyUV    string     `json:"passkey_key_uv"`
	PasskeyKey      string     `json:"passkey_key"`
	PasskeySyncedUV string     `json:"passkey_synced_uv"`
	PasskeySynced   string     `json:"passkey_synced"`
	AllowSignup     bool       `json:"allow_signup"`
	RequireApproval bool       `json:"require_approval"`
	SignupFolderID  *uuid.UUID `json:"signup_folder_id"`
}

type defaultPolicyJSON struct {
	RequireMFA      *bool                        `json:"require_mfa"`
	RequirePasskey  *bool                        `json:"require_passkey"`
	PasskeyKeyUV    *string                      `json:"passkey_key_uv"`
	PasskeyKey      *string                      `json:"passkey_key"`
	PasskeySyncedUV *string                      `json:"passkey_synced_uv"`
	PasskeySynced   *string                      `json:"passkey_synced"`
	AllowSignup     *bool                        `json:"allow_signup"`
	RequireApproval *bool                        `json:"require_approval"`
	SignupFolderID  *uuid.UUID                   `json:"signup_folder_id"`
	Overridable     []string                     `json:"overridable"`
	Effective       effectivePolicyJSON          `json:"effective"`
	Configured      map[string]string            `json:"configured"`
	SignupClients   []map[string]any             `json:"signup_clients"`
	Refs            map[uuid.UUID]map[string]any `json:"refs"`
}

type clientPolicyJSON struct {
	RequireMFA      *bool                        `json:"require_mfa"`
	RequirePasskey  *bool                        `json:"require_passkey"`
	PasskeyKeyUV    *string                      `json:"passkey_key_uv"`
	PasskeyKey      *string                      `json:"passkey_key"`
	PasskeySyncedUV *string                      `json:"passkey_synced_uv"`
	PasskeySynced   *string                      `json:"passkey_synced"`
	AllowSignup     *bool                        `json:"allow_signup"`
	RequireApproval *bool                        `json:"require_approval"`
	SignupFolderID  *uuid.UUID                   `json:"signup_folder_id"`
	Locked          []string                     `json:"locked"`
	Effective       effectivePolicyJSON          `json:"effective"`
	Default         effectivePolicyJSON          `json:"default"`
	Configured      map[string]string            `json:"configured"`
	SignupAdmitted  *bool                        `json:"signup_admitted"`
	SignupClients   []map[string]any             `json:"signup_clients"`
	Refs            map[uuid.UUID]map[string]any `json:"refs"`
}

// existing is a sign-up folder id as the answers give it: the nil UUID, a configured folder
// that was not found at start, as null (settings-provisioning design.md Decision 6).
func existing(f *uuid.UUID) *uuid.UUID {
	if f == nil || *f == uuid.Nil {
		return nil
	}
	return f
}

// policyAnswer is the answer for id from the default's settings and id's own, as read
// (configured values laid over).
func (h *handler) policyAnswer(ctx context.Context, a adm, id uuid.UUID, def, own directory.Settings) (any, error) {
	e := directory.Effective(def, own)
	e.SignupFolderID = existing(e.SignupFolderID)
	def.Policy.SignupFolderID, own.Policy.SignupFolderID = existing(def.Policy.SignupFolderID), existing(own.Policy.SignupFolderID)
	// The clients admitting users of the effective sign-up folder, when it exists.
	clients := []uuid.UUID{}
	var admitted *bool
	if f := e.SignupFolderID; f != nil {
		switch _, err := h.dir.Folder(ctx, *f); {
		case errors.Is(err, directory.ErrNotFound):
		case err != nil:
			return nil, err
		default:
			if clients, err = h.dir.SignupClients(ctx, *f); err != nil {
				return nil, err
			}
			in := contains(uuidStrings(clients), id.String())
			admitted = &in
		}
	}
	// The folders named: own, effective, and the default's.
	var ids []uuid.UUID
	for _, f := range []*uuid.UUID{own.Policy.SignupFolderID, e.SignupFolderID, def.Policy.SignupFolderID} {
		if f != nil {
			ids = append(ids, *f)
		}
	}
	rs, err := h.refsJSON(ctx, a, append(ids, clients...))
	if err != nil {
		return nil, err
	}
	folders := map[uuid.UUID]map[string]any{}
	for _, f := range ids {
		if o, ok := rs[f]; ok {
			folders[f] = o
		}
	}
	clientRefs := make([]map[string]any, 0, len(clients))
	for _, c := range clients {
		if o, ok := rs[c]; ok {
			clientRefs = append(clientRefs, o)
		}
	}
	eff := effectiveJSON(e)
	if id == directory.DefaultSettingsID {
		p := def.Policy
		return defaultPolicyJSON{
			RequireMFA: p.RequireMFA, RequirePasskey: p.RequirePasskey,
			PasskeyKeyUV: p.PasskeyKeyUV, PasskeyKey: p.PasskeyKey, PasskeySyncedUV: p.PasskeySyncedUV, PasskeySynced: p.PasskeySynced,
			AllowSignup: p.AllowSignup, RequireApproval: p.RequireApproval, SignupFolderID: p.SignupFolderID,
			Overridable: p.OverridableList(), Effective: eff, Configured: h.configured(id, policyFields),
			SignupClients: clientRefs, Refs: folders,
		}, nil
	}
	p := own.Policy
	return clientPolicyJSON{
		RequireMFA: p.RequireMFA, RequirePasskey: p.RequirePasskey,
		PasskeyKeyUV: p.PasskeyKeyUV, PasskeyKey: p.PasskeyKey, PasskeySyncedUV: p.PasskeySyncedUV, PasskeySynced: p.PasskeySynced,
		AllowSignup: p.AllowSignup, RequireApproval: p.RequireApproval, SignupFolderID: p.SignupFolderID,
		Locked: directory.Locked(def), Effective: eff, Default: effectiveJSON(directory.Effective(def, directory.Settings{})),
		Configured: h.configured(id, policyFields), SignupAdmitted: admitted, SignupClients: clientRefs, Refs: folders,
	}, nil
}

// effectiveJSON is an effective policy as the answers give it.
func effectiveJSON(e directory.SignInPolicy) effectivePolicyJSON {
	return effectivePolicyJSON{
		RequireMFA: e.RequireMFA, RequirePasskey: e.RequirePasskey,
		PasskeyKeyUV: e.Passkeys[directory.KindKeyUV].String(), PasskeyKey: e.Passkeys[directory.KindKey].String(),
		PasskeySyncedUV: e.Passkeys[directory.KindSyncedUV].String(), PasskeySynced: e.Passkeys[directory.KindSynced].String(),
		AllowSignup: e.AllowSignup, RequireApproval: e.RequireApproval, SignupFolderID: existing(e.SignupFolderID),
	}
}

func uuidStrings(ids []uuid.UUID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out
}

// writePolicy answers with id's policy as read, after a write too.
func (h *handler) writePolicy(w http.ResponseWriter, r *http.Request, a adm, id uuid.UUID) {
	def, own, _, err := h.dir.SettingsPair(r.Context(), id)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	ans, err := h.policyAnswer(r.Context(), a, id, def, own)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, ans)
}

func (h *handler) getPolicy(w http.ResponseWriter, r *http.Request, a adm) {
	id, ok := h.settingsTarget(w, r, a, access.Read)
	if !ok {
		return
	}
	h.writePolicy(w, r, a, id)
}

func (h *handler) patchPolicy(w http.ResponseWriter, r *http.Request, a adm) {
	id, ok := h.settingsTarget(w, r, a, access.Write)
	if !ok {
		return
	}
	var in struct {
		RequireMFA      optional[bool]      `json:"require_mfa"`
		RequirePasskey  optional[bool]      `json:"require_passkey"`
		PasskeyKeyUV    optional[string]    `json:"passkey_key_uv"`
		PasskeyKey      optional[string]    `json:"passkey_key"`
		PasskeySyncedUV optional[string]    `json:"passkey_synced_uv"`
		PasskeySynced   optional[string]    `json:"passkey_synced"`
		AllowSignup     optional[bool]      `json:"allow_signup"`
		RequireApproval optional[bool]      `json:"require_approval"`
		SignupFolderID  optional[uuid.UUID] `json:"signup_folder_id"`
		Overridable     optional[[]string]  `json:"overridable"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Overridable.set && (id != directory.DefaultSettingsID || in.Overridable.value == nil) {
		badParam(w, "overridable") // a client has none; [] is the one spelling of "none"
		return
	}
	// A sign-up folder must be one the caller could create users in (Decision 14): a missing
	// object, another kind and a folder without create are refused alike.
	if f := in.SignupFolderID.value; f != nil {
		obj, err := h.dir.Locate(r.Context(), *f)
		ok := err == nil && obj.Kind == directory.KindFolder
		if err != nil && !errors.Is(err, directory.ErrNotFound) {
			h.adminFail(w, r, err)
			return
		}
		if ok {
			if ok, err = h.usable(r.Context(), a, access.Create, *f); err != nil {
				h.adminFail(w, r, err)
				return
			}
		}
		if !ok {
			apiError(w, http.StatusUnprocessableEntity, "invalid", "not a folder you may create users in", "signup_folder_id")
			return
		}
	}
	p := directory.PolicyPatch{
		RequireMFA: in.RequireMFA.patch(), RequirePasskey: in.RequirePasskey.patch(),
		AllowSignup: in.AllowSignup.patch(), RequireApproval: in.RequireApproval.patch(),
		Passkeys: [4]directory.Change[string]{directory.KindKeyUV: in.PasskeyKeyUV.patch(), directory.KindKey: in.PasskeyKey.patch(),
			directory.KindSyncedUV: in.PasskeySyncedUV.patch(), directory.KindSynced: in.PasskeySynced.patch()},
		SignupFolderID: in.SignupFolderID.patch(), Overridable: in.Overridable.value,
	}
	if _, _, err := h.dir.UpdatePolicy(r.Context(), a.actor(), id, p); err != nil {
		h.adminFail(w, r, err)
		return
	}
	h.writePolicy(w, r, a, id)
}
