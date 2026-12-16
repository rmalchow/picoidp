package web

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// The admin API of the sign-in setting (one-sign-in-setting design.md Decision 1, sign-in-requirement
// design.md Decisions 1, 5 and 9): /api/policy,
// checked on the root folder. The sign-up fields (self-signup design.md Decision 14) name folders,
// which the answer carries as refs, and the clients admitting users of the effective sign-up
// folder. The answer gives the stored values and the effective ones, built-ins included, and the
// enabled users by the second factors they hold (sign-in-methods design.md Decision 6).

type effectivePolicyOut struct {
	PasskeyFirstFactor           bool       `json:"passkey_first_factor"`
	SecondFactorRequired         bool       `json:"second_factor_required"`
	SecondFactorMethods          []string   `json:"second_factor_methods"`
	SecondFactorUserVerification bool       `json:"second_factor_user_verification"`
	MailFallback                 bool       `json:"mail_fallback"`
	AdminRequireSecondFactor     bool       `json:"admin_require_second_factor"`
	AdminSecondFactorMethods     []string   `json:"admin_second_factor_methods"`
	AdminRequireUserVerification bool       `json:"admin_require_user_verification"`
	AdminRefusePasskeyAlone      bool       `json:"admin_refuse_passkey_alone"`
	AdminRefuseMailFallback      bool       `json:"admin_refuse_mail_fallback"`
	AllowSignup                  bool       `json:"allow_signup"`
	RequireApproval              bool       `json:"require_approval"`
	SignupFolderID               *uuid.UUID `json:"signup_folder_id"`
}

// policyOut is the sign-in setting's answer: the stored values (null: unset; never
// admin_require_second_factor, which only configuration sets), the effective ones, the configured
// sources.
type policyOut struct {
	PasskeyFirstFactor           *bool                        `json:"passkey_first_factor"`
	SecondFactorRequired         *bool                        `json:"second_factor_required"`
	SecondFactorMethods          []string                     `json:"second_factor_methods"` // null: unset
	SecondFactorUserVerification *bool                        `json:"second_factor_user_verification"`
	MailFallback                 *bool                        `json:"mail_fallback"`
	AdminSecondFactorMethods     []string                     `json:"admin_second_factor_methods"` // null: unset
	AdminRequireUserVerification *bool                        `json:"admin_require_user_verification"`
	AdminRefusePasskeyAlone      *bool                        `json:"admin_refuse_passkey_alone"`
	AdminRefuseMailFallback      *bool                        `json:"admin_refuse_mail_fallback"`
	AllowSignup                  *bool                        `json:"allow_signup"`
	RequireApproval              *bool                        `json:"require_approval"`
	SignupFolderID               *uuid.UUID                   `json:"signup_folder_id"`
	Effective                    effectivePolicyOut           `json:"effective"`
	Configured                   map[string]string            `json:"configured"`
	SignupClients                []map[string]any             `json:"signup_clients"`
	Refs                         map[uuid.UUID]map[string]any `json:"refs"`
	Enrolment                    *auth.Enrolment              `json:"enrolment"` // null unless the caller may read the statistics
}

// storedMethods is a stored list of methods as the answer gives it: null while unset.
func storedMethods(v *string) []string {
	if v == nil {
		return nil
	}
	ms, ok := directory.SplitMethods(*v)
	if !ok {
		return []string{}
	}
	return ms
}

// orNone is a list as the answer gives an effective one: [] for none.
func orNone(ms []string) []string {
	if ms == nil {
		return []string{}
	}
	return ms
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
	// The counts are statistics: only for those who may read /api/statistics (finding X-05).
	var counts *auth.Enrolment
	if ok, err := h.access.CanRecursively(ctx, a.id(), access.Admin, directory.RootID); err != nil {
		return policyOut{}, err
	} else if ok {
		c, err := h.auth.EnrolmentCounts(ctx)
		if err != nil {
			return policyOut{}, err
		}
		counts = &c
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
		PasskeyFirstFactor: p.PasskeyFirstFactor, SecondFactorRequired: p.SecondFactorRequired,
		SecondFactorMethods: storedMethods(p.SecondFactorMethods), SecondFactorUserVerification: p.SecondFactorUserVerification,
		MailFallback: p.MailFallback, AdminSecondFactorMethods: storedMethods(p.AdminSecondFactorMethods),
		AdminRequireUserVerification: p.AdminRequireUserVerification, AdminRefusePasskeyAlone: p.AdminRefusePasskeyAlone,
		AdminRefuseMailFallback: p.AdminRefuseMailFallback, AllowSignup: p.AllowSignup,
		RequireApproval: p.RequireApproval, SignupFolderID: p.SignupFolderID,
		Effective: effectivePolicyOut{
			PasskeyFirstFactor: e.PasskeyFirstFactor, SecondFactorRequired: e.SecondFactorRequired,
			SecondFactorMethods: orNone(e.SecondFactorMethods), SecondFactorUserVerification: e.SecondFactorUserVerification,
			MailFallback: e.MailFallback, AdminRequireSecondFactor: e.AdminRequireSecondFactor,
			AdminSecondFactorMethods:     orNone(e.AdminRequirement.Methods),
			AdminRequireUserVerification: e.AdminRequirement.RequireUV, AdminRefusePasskeyAlone: e.AdminRequirement.RefusePasskeyAlone,
			AdminRefuseMailFallback: e.AdminRequirement.RefuseMailFallback, AllowSignup: e.AllowSignup,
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

// settingError refuses a sign-in setting the caller's own sign-in would not meet, or, with
// unmeetable, one that nobody could meet.
type settingError struct {
	field      string
	unmeetable bool
}

func (e *settingError) Error() string {
	return e.field + ": " + e.message()
}

// message is the English reason, for the error text an operator reads.
func (e *settingError) message() string {
	if e.unmeetable {
		return "nobody could sign in to the admin app with that setting"
	}
	return "sign in with what that setting accepts first"
}

// reason names why a setting is refused: nobody could sign in with it, or it asks what the sign-in does not offer.
func (e *settingError) reason() string {
	if e.unmeetable {
		return "setting_unmeetable"
	}
	return "setting_unacceptable"
}

// firstChanged is the field a refusal names: the first changed one of lockoutFields, else the
// first changed one.
func firstChanged(changed []string) string {
	for _, f := range lockoutFields {
		if slices.Contains(changed, f) {
			return f
		}
	}
	if len(changed) > 0 {
		return changed[0]
	}
	return "second_factor_methods"
}

// lockoutFields are the fields a refusal of the self-lockout check names, in API order: the
// first one the write changes (sign-in-requirement design.md Decision 9).
var lockoutFields = []string{"second_factor_methods", "second_factor_user_verification", "mail_fallback",
	"admin_second_factor_methods", "admin_require_user_verification", "admin_refuse_mail_fallback"}

// allowFor is the check of a write by a naming the fields changed (sign-in-requirement design.md
// Decision 9): a's own admin session must meet the admin app's requirement after it. The refusal
// names passkey_first_factor or admin_refuse_passkey_alone where a signed in with a passkey alone
// that would no longer count, else the first changed field of lockoutFields.
func allowFor(a adm, changed []string) func(directory.SignInPolicy) error {
	return func(after directory.SignInPolicy) error {
		// The API never leaves the admin app's requirement unmeetable, judged as if the break-glass
		// were gone: otherwise the next start without the variable is refused (Decision 9). The
		// floor is covered too: an unmeetable floor leaves the admin app unmeetable.
		if len(changed) > 0 {
			forced := after
			forced.AdminRequireSecondFactor = true
			if forced.Admin().Unmeetable() {
				return &settingError{field: firstChanged(changed), unmeetable: true}
			}
		}
		req := after.Admin()
		if req.Meets(a.factors) {
			return nil
		}
		if a.factors.Has(directory.FactorPasskeyAlone) && !req.PasskeyAlone {
			if !after.PasskeyFirstFactor {
				return &settingError{field: "passkey_first_factor"}
			}
			return &settingError{field: "admin_refuse_passkey_alone"}
		}
		return &settingError{field: firstChanged(changed)}
	}
}

func (h *handler) patchPolicy(w http.ResponseWriter, r *http.Request, a adm) {
	if _, ok := h.settingsTarget(w, r, a, access.Write); !ok {
		return
	}
	var in struct {
		PasskeyFirstFactor           optional[bool]      `json:"passkey_first_factor"`
		SecondFactorRequired         optional[bool]      `json:"second_factor_required"`
		SecondFactorMethods          optional[[]string]  `json:"second_factor_methods"`
		SecondFactorUserVerification optional[bool]      `json:"second_factor_user_verification"`
		MailFallback                 optional[bool]      `json:"mail_fallback"`
		AdminRequireSecondFactor     optional[bool]      `json:"admin_require_second_factor"`
		AdminSecondFactorMethods     optional[[]string]  `json:"admin_second_factor_methods"`
		AdminRequireUserVerification optional[bool]      `json:"admin_require_user_verification"`
		AdminRefusePasskeyAlone      optional[bool]      `json:"admin_refuse_passkey_alone"`
		AdminRefuseMailFallback      optional[bool]      `json:"admin_refuse_mail_fallback"`
		AllowSignup                  optional[bool]      `json:"allow_signup"`
		RequireApproval              optional[bool]      `json:"require_approval"`
		SignupFolderID               optional[uuid.UUID] `json:"signup_folder_id"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.AdminRequireSecondFactor.set {
		// The break-glass field (design.md Decision 5): configuration alone sets it.
		apiError(w, http.StatusConflict, "configured", "", "admin_require_second_factor")
		return
	}
	var changed []string
	for _, f := range []struct {
		name string
		set  bool
	}{
		{"passkey_first_factor", in.PasskeyFirstFactor.set}, {"second_factor_required", in.SecondFactorRequired.set},
		{"second_factor_methods", in.SecondFactorMethods.set}, {"second_factor_user_verification", in.SecondFactorUserVerification.set},
		{"mail_fallback", in.MailFallback.set}, {"admin_second_factor_methods", in.AdminSecondFactorMethods.set},
		{"admin_require_user_verification", in.AdminRequireUserVerification.set},
		{"admin_refuse_passkey_alone", in.AdminRefusePasskeyAlone.set}, {"admin_refuse_mail_fallback", in.AdminRefuseMailFallback.set},
	} {
		if f.set {
			changed = append(changed, f.name)
		}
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
			apiError(w, http.StatusUnprocessableEntity, "invalid", "not_folder", "signup_folder_id")
			return
		}
	}
	p := directory.PolicyPatch{
		PasskeyFirstFactor: in.PasskeyFirstFactor.patch(), SecondFactorRequired: in.SecondFactorRequired.patch(),
		SecondFactorMethods: in.SecondFactorMethods.patch(), SecondFactorUserVerification: in.SecondFactorUserVerification.patch(),
		MailFallback: in.MailFallback.patch(), AdminSecondFactorMethods: in.AdminSecondFactorMethods.patch(),
		AdminRequireUserVerification: in.AdminRequireUserVerification.patch(),
		AdminRefusePasskeyAlone:      in.AdminRefusePasskeyAlone.patch(), AdminRefuseMailFallback: in.AdminRefuseMailFallback.patch(),
		AllowSignup: in.AllowSignup.patch(), RequireApproval: in.RequireApproval.patch(),
		SignupFolderID: in.SignupFolderID.patch(),
	}
	_, err := h.dir.UpdatePolicy(r.Context(), a.actor(), p, allowFor(a, changed))
	var le *settingError
	switch {
	case errors.As(err, &le):
		apiError(w, http.StatusForbidden, "forbidden", le.reason(), le.field)
	case err != nil:
		h.adminFail(w, r, err)
	default:
		h.writePolicy(w, r, a)
	}
}
