package web

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// The admin API of the sign-in setting (one-sign-in-setting design.md Decision 1): /api/policy,
// checked on the root folder. The sign-up fields (self-signup design.md Decision 14) name folders,
// which the answer carries as refs, and the clients admitting users of the effective sign-up
// folder. The answer gives the stored values and the effective ones, built-ins included, and the
// enabled users by the second factors they hold (sign-in-methods design.md Decision 6).

type effectivePolicyOut struct {
	SecondFactors   []string   `json:"second_factors"`
	PasskeySignIn   bool       `json:"passkey_sign_in"`
	AllowSignup     bool       `json:"allow_signup"`
	RequireApproval bool       `json:"require_approval"`
	SignupFolderID  *uuid.UUID `json:"signup_folder_id"`
}

type policyOut struct {
	SecondFactors   []string                     `json:"second_factors"` // null: unset
	PasskeySignIn   *bool                        `json:"passkey_sign_in"`
	AllowSignup     *bool                        `json:"allow_signup"`
	RequireApproval *bool                        `json:"require_approval"`
	SignupFolderID  *uuid.UUID                   `json:"signup_folder_id"`
	Effective       effectivePolicyOut           `json:"effective"`
	Configured      map[string]string            `json:"configured"`
	SignupClients   []map[string]any             `json:"signup_clients"`
	Refs            map[uuid.UUID]map[string]any `json:"refs"`
	Enrolment       auth.Enrolment               `json:"enrolment"`
}

// existing is a sign-up folder id as the answers give it: the nil UUID, a configured folder
// that was not found at start, as null (settings-provisioning design.md Decision 6).
func existing(f *uuid.UUID) *uuid.UUID {
	if f == nil || *f == uuid.Nil {
		return nil
	}
	return f
}

// policyOf is the answer from the default's settings as read (configured values laid over).
func (h *handler) policyOf(ctx context.Context, a adm, def directory.Settings) (policyOut, error) {
	e := directory.EffectivePolicy(def)
	e.SignupFolderID = existing(e.SignupFolderID)
	p := def.Policy
	p.SignupFolderID = existing(p.SignupFolderID)
	// The clients admitting users of the effective sign-up folder, when it exists.
	clients := []uuid.UUID{}
	var ids []uuid.UUID
	if f := e.SignupFolderID; f != nil {
		ids = append(ids, *f)
		switch _, err := h.dir.Folder(ctx, *f); {
		case errors.Is(err, directory.ErrNotFound):
		case err != nil:
			return policyOut{}, err
		default:
			if clients, err = h.dir.SignupClients(ctx, *f); err != nil {
				return policyOut{}, err
			}
		}
	}
	rs, err := h.refsOf(ctx, a, append(ids, clients...))
	if err != nil {
		return policyOut{}, err
	}
	counts, err := h.auth.EnrolmentCounts(ctx)
	if err != nil {
		return policyOut{}, err
	}
	var own []string // null while unset
	if v := p.SecondFactors; v != nil {
		own = directory.EffectivePolicy(directory.Settings{Policy: directory.Policy{SecondFactors: v}}).SecondFactors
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
	return policyOut{
		SecondFactors: own, PasskeySignIn: p.PasskeySignIn, AllowSignup: p.AllowSignup,
		RequireApproval: p.RequireApproval, SignupFolderID: p.SignupFolderID,
		Effective: effectivePolicyOut{
			SecondFactors: e.SecondFactors, PasskeySignIn: e.PasskeySignIn, AllowSignup: e.AllowSignup,
			RequireApproval: e.RequireApproval, SignupFolderID: e.SignupFolderID,
		},
		Configured: h.configured(directory.DefaultSettingsID, policyFields), SignupClients: clientRefs, Refs: folders,
		Enrolment: counts,
	}, nil
}

// writePolicy answers with the sign-in setting as read, after a write too.
func (h *handler) writePolicy(w http.ResponseWriter, r *http.Request, a adm) {
	def, err := h.dir.Settings(r.Context(), directory.DefaultSettingsID)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	ans, err := h.policyOf(r.Context(), a, def)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, ans)
}

func (h *handler) getPolicy(w http.ResponseWriter, r *http.Request, a adm) {
	if _, ok := h.settingsTarget(w, r, a, access.Read); !ok {
		return
	}
	h.writePolicy(w, r, a)
}

// settingError refuses a sign-in setting the caller's own sign-in would not meet.
type settingError struct{ field string }

func (e *settingError) Error() string {
	return e.field + ": sign in with what that setting accepts first"
}

// allowFor is the check of a write by a (sign-in-methods design.md Decision 8): a's own sign-in
// must meet the setting after it, and passkey sign-in may not be switched off from a sign-in made
// without a password, which it would end.
func allowFor(a adm) func(directory.SignInPolicy) error {
	return func(after directory.SignInPolicy) error {
		switch {
		case !after.PasskeySignIn && !a.factors.Has(directory.FactorPassword):
			return &settingError{"passkey_sign_in"}
		case !after.Meets(a.factors, directory.NeedSetting):
			return &settingError{"second_factors"}
		}
		return nil
	}
}

func (h *handler) patchPolicy(w http.ResponseWriter, r *http.Request, a adm) {
	if _, ok := h.settingsTarget(w, r, a, access.Write); !ok {
		return
	}
	var in struct {
		SecondFactors   optional[[]string]  `json:"second_factors"`
		PasskeySignIn   optional[bool]      `json:"passkey_sign_in"`
		AllowSignup     optional[bool]      `json:"allow_signup"`
		RequireApproval optional[bool]      `json:"require_approval"`
		SignupFolderID  optional[uuid.UUID] `json:"signup_folder_id"`
	}
	if !decode(w, r, &in) {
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
			if ok, err = h.access.Can(r.Context(), a.id(), access.Create, *f); err != nil {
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
		SecondFactors: in.SecondFactors.patch(), PasskeySignIn: in.PasskeySignIn.patch(),
		AllowSignup: in.AllowSignup.patch(), RequireApproval: in.RequireApproval.patch(),
		SignupFolderID: in.SignupFolderID.patch(),
	}
	_, err := h.dir.UpdatePolicy(r.Context(), a.actor(), p, allowFor(a))
	var le *settingError
	switch {
	case errors.As(err, &le):
		apiError(w, http.StatusForbidden, "forbidden", "sign in with what that setting accepts first", le.field)
	case err != nil:
		h.adminFail(w, r, err)
	default:
		h.writePolicy(w, r, a)
	}
}
