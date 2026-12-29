package web

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// adminCookie names the admin session, in both layouts (admin-session design.md Decision 1).
const adminCookie = "__Host-idp_admin"

func setAdminCookie(w http.ResponseWriter, value string) {
	cookie(w, adminCookie, value, 0, http.SameSiteStrictMode)
}

func clearAdminCookie(w http.ResponseWriter) { cookie(w, adminCookie, "", -1, http.SameSiteStrictMode) }

// adm is a request of the admin API: its caller, and the factor kinds of the sign-in its admin
// session was made from.
type adm struct {
	user    directory.User
	factors directory.Factors
}

func (a adm) id() uuid.UUID { return a.user.ID }

func (a adm) actor() directory.Actor { return directory.Actor{ID: a.user.ID, Name: a.user.Username} }

// caller finds the caller of an admin request from the admin session cookie alone, in both
// layouts; the idp session cookie is never read for it. A cookie that names nothing valid is
// cleared. nil when there is none, and for an admin session whose stored factor kinds do not meet
// the sign-in setting: that one is kept (sign-in-policy design.md Decision 8).
func (h *handler) caller(w http.ResponseWriter, r *http.Request) (*adm, error) {
	c, err := r.Cookie(adminCookie)
	if err != nil || c.Value == "" {
		return nil, nil
	}
	as, meets, err := h.oidc.AdminSession(r.Context(), c.Value)
	if err != nil {
		return nil, err
	}
	if as == nil {
		clearAdminCookie(w)
		return nil, nil
	}
	if !meets {
		return nil, nil
	}
	return &adm{user: as.User, factors: as.Factors}, nil
}

// adminAPI sets the API headers, refuses cross-origin writes and requires a caller.
func (h *handler) adminAPI(fn func(http.ResponseWriter, *http.Request, adm)) http.Handler {
	cop := http.NewCrossOriginProtection()
	cop.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		apiError(w, http.StatusForbidden, "forbidden", "cross_origin", "")
	}))
	return cop.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		a, err := h.caller(w, r)
		if err != nil {
			h.adminFail(w, r, err)
			return
		}
		if a == nil {
			apiError(w, http.StatusUnauthorized, "unauthenticated", "", "")
			return
		}
		fn(w, r, *a)
	}))
}

// mountAdminAPI adds the admin API under /api/ (everything but /api/me/…).
func (h *handler) mountAdminAPI(mux *http.ServeMux) {
	for pattern, fn := range map[string]func(http.ResponseWriter, *http.Request, adm){
		"GET /api/session":                                h.adminSession,
		"PATCH /api/session":                              h.patchAdminSession,
		"GET /api/objects/{id}":                           h.getObject,
		"PATCH /api/objects/{id}":                         h.patchObject,
		"DELETE /api/objects/{id}":                        h.deleteObject,
		"POST /api/folders/{id}/folders":                  h.createObject(directory.KindFolder),
		"POST /api/folders/{id}/users":                    h.createObject(directory.KindUser),
		"POST /api/folders/{id}/groups":                   h.createObject(directory.KindGroup),
		"POST /api/folders/{id}/clients":                  h.createObject(directory.KindClient),
		"POST /api/objects/{id}/move":                     h.moveObject,
		"GET /api/search":                                 h.search,
		"GET /api/audit":                                  h.audit,
		"GET /api/audit/actions":                          h.auditActions,
		"GET /api/statistics":                             h.statistics,
		"GET /api/groups/{id}/members":                    h.members,
		"POST /api/groups/{id}/members":                   h.addMember,
		"DELETE /api/groups/{id}/members/{member}":        h.removeMember,
		"GET /api/principals/{id}/memberships":            h.memberships,
		"GET /api/principals/{id}/acl":                    h.principalACL,
		"GET /api/objects/{id}/acl":                       h.acl,
		"POST /api/objects/{id}/acl":                      h.grant,
		"DELETE /api/objects/{id}/acl/{entry}":            h.revoke,
		"GET /api/objects/{id}/effective":                 h.effective,
		"POST /api/users/{id}/sign-in-mail":               h.sendSignIn,
		"POST /api/users/{id}/approve":                    h.approveUser,
		"GET /api/approvals":                              h.approvals,
		"GET /api/requests":                               h.requests,
		"POST /api/requests/{id}/approve":                 h.approveRequest,
		"POST /api/requests/{id}/decline":                 h.declineRequest,
		"DELETE /api/users/{id}/mfa":                      h.removeMFA,
		"DELETE /api/users/{id}/totp":                     h.removeTOTP,
		"DELETE /api/users/{id}/passkeys/{passkey}":       h.removePasskey,
		"DELETE /api/users/{id}/password":                 h.deletePassword,
		"GET /api/users/{id}/sign-ins":                    h.userSignIns,
		"DELETE /api/users/{id}/sign-ins/{ref}":           h.endUserSignIn,
		"POST /api/users/{id}/sign-ins/revoke-devices":    h.revokeDeviceSignIns,
		"DELETE /api/users/{id}/avatar":                   h.removeUserAvatar,
		"POST /api/clients/{id}/secret":                   h.rotateSecret,
		"PUT /api/clients/{id}/logo":                      h.putClientLogo,
		"GET /api/clients/{id}/principals":                h.clientPrincipals,
		"POST /api/clients/{id}/principals":               h.addClientPrincipal,
		"DELETE /api/clients/{id}/principals/{principal}": h.removeClientPrincipal,
		"GET /api/theme":                                  h.getTheme,
		"PATCH /api/theme":                                h.patchTheme,
		"PUT /api/theme/logo":                             h.putThemeImage("logo"),
		"PUT /api/theme/background":                       h.putThemeImage("background"),
		"DELETE /api/theme/logo":                          h.deleteThemeImage("logo"),
		"DELETE /api/theme/background":                    h.deleteThemeImage("background"),
		"GET /api/clients/{id}/theme":                     h.getTheme,
		"PATCH /api/clients/{id}/theme":                   h.patchTheme,
		"PUT /api/clients/{id}/theme/logo":                h.putThemeImage("logo"),
		"PUT /api/clients/{id}/theme/background":          h.putThemeImage("background"),
		"DELETE /api/clients/{id}/theme/logo":             h.deleteThemeImage("logo"),
		"DELETE /api/clients/{id}/theme/background":       h.deleteThemeImage("background"),
		"GET /api/policy":                                 h.getPolicy,
		"PATCH /api/policy":                               h.patchPolicy,
	} {
		mux.Handle(pattern, h.adminAPI(fn))
	}
	// As /api/me/applications (app-navigation design Decision 1).
	mux.Handle("GET /api/applications", h.adminAPI(h.adminApplications))
}

// adminFail answers err with the admin API's error table (design.md Decision 11), falling back
// to the self-service API's.
func (h *handler) adminFail(w http.ResponseWriter, r *http.Request, err error) {
	var (
		locked     *directory.LockedError
		configured *directory.ConfiguredError
	)
	switch {
	case errors.As(err, &configured):
		apiError(w, http.StatusConflict, "configured", "", configured.Field)
	case errors.As(err, &locked):
		apiError(w, http.StatusConflict, "locked", "", locked.Field)
	case errors.Is(err, directory.ErrNotFound):
		apiError(w, http.StatusNotFound, "not_found", "", "")
	case errors.Is(err, access.ErrForbidden):
		apiError(w, http.StatusForbidden, "forbidden", "", "")
	case errors.Is(err, directory.ErrNotEmpty):
		apiError(w, http.StatusConflict, "not_empty", "", "")
	case errors.Is(err, directory.ErrRoot):
		apiError(w, http.StatusConflict, "root", "", "")
	case errors.Is(err, directory.ErrCycle): // a folder moved below itself
		apiError(w, http.StatusConflict, "cycle", "", "")
	case errors.Is(err, directory.ErrNotAwaiting):
		apiError(w, http.StatusConflict, "not_awaiting", "", "")
	case errors.Is(err, directory.ErrTooDeep):
		apiError(w, http.StatusUnprocessableEntity, "too_deep", "", "")
	case errors.Is(err, directory.ErrUnknownCursor): // a listing's after names no row it lists
		badParam(w, "after")
	default:
		h.apiFail(w, r, err)
	}
}

func forbidden(w http.ResponseWriter) {
	apiError(w, http.StatusForbidden, "forbidden", "", "")
}

func notFound(w http.ResponseWriter) {
	apiError(w, http.StatusNotFound, "not_found", "", "")
}

func badParam(w http.ResponseWriter, field string) {
	apiError(w, http.StatusBadRequest, "bad_request", "", field)
}

// target finds the object named by the path parameter name, of one of kinds (any when none),
// with the caller's permissions on it. An object the caller cannot read is answered 404, exactly
// as one that does not exist (design.md Decision 8).
func (h *handler) target(w http.ResponseWriter, r *http.Request, a adm, name string, kinds ...string) (directory.Object, access.Set, bool) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		badParam(w, name)
		return directory.Object{}, 0, false
	}
	return h.targetOf(w, r, a, id, kinds...)
}

// targetOf is target for an id the route does not carry (the root folder, for the default theme).
func (h *handler) targetOf(w http.ResponseWriter, r *http.Request, a adm, id uuid.UUID, kinds ...string) (directory.Object, access.Set, bool) {
	obj, err := h.dir.Locate(r.Context(), id)
	if err != nil {
		h.adminFail(w, r, err)
		return obj, 0, false
	}
	perms, err := h.access.Effective(r.Context(), a.id(), []string{obj.Path})
	if err != nil {
		h.adminFail(w, r, err)
		return obj, 0, false
	}
	set := perms[obj.Path]
	if !set.Has(access.Read) || (len(kinds) > 0 && !slices.Contains(kinds, obj.Kind)) {
		notFound(w)
		return obj, 0, false
	}
	return obj, set, true
}

// need answers 403 unless set has p.
func need(w http.ResponseWriter, set access.Set, p access.Permission) bool {
	if !set.Has(p) {
		forbidden(w)
		return false
	}
	return true
}

// ref is how a response names a related object.
type ref struct {
	ID   uuid.UUID `json:"id"`
	Kind string    `json:"kind,omitempty"`
	Name string    `json:"name"`
}

func avatarURL(id uuid.UUID, digest string) *string {
	if digest == "" {
		return nil
	}
	u := "/avatars/" + id.String() + "?v=" + digest[:8]
	return &u
}

// rowsOf renders objects by their list records (object-query design.md Decisions 1, 16): id,
// kind, name and the caller's permissions always (empty when it holds none); the readable folders
// above and the listed attributes only when the caller can read the object. Batched: one
// Effective, one folder-name read, and per page the users' avatar digests, second factors and last
// sign-ins.
func (h *handler) rowsOf(ctx context.Context, a adm, items []directory.Item) ([]map[string]any, error) {
	var paths []string
	seen := map[string]bool{}
	for _, it := range items {
		for _, p := range append(directory.Ancestors(it.Path), it.Path) {
			if !seen[p] {
				seen[p] = true
				paths = append(paths, p)
			}
		}
	}
	perms, err := h.access.Effective(ctx, a.id(), paths)
	if err != nil {
		return nil, err
	}
	var readable []string
	var userIDs []uuid.UUID
	for _, it := range items {
		if perms[it.Path].Has(access.Read) {
			readable = append(readable, it.Path)
			if it.Kind == directory.KindUser {
				userIDs = append(userIDs, it.ID)
			}
		}
	}
	names, err := h.dir.PathNames(ctx, readable)
	if err != nil {
		return nil, err
	}
	digests, err := h.dir.AvatarDigests(ctx, userIDs)
	if err != nil {
		return nil, err
	}
	factors, err := h.auth.SecondFactors(ctx, userIDs)
	if err != nil {
		return nil, err
	}
	// The details (passkey names and enrolment times) only for the users whose credentials the caller holds.
	var detailIDs []uuid.UUID
	for _, it := range items {
		if it.Kind == directory.KindUser && perms[it.Path].Has(access.Credentials) {
			detailIDs = append(detailIDs, it.ID)
		}
	}
	details, err := h.auth.SecondFactorDetails(ctx, detailIDs)
	if err != nil {
		return nil, err
	}
	signIns, err := h.auth.LastSignIns(ctx, userIDs)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	out := make([]map[string]any, 0, len(items))
	for _, it := range items {
		set := perms[it.Path]
		o := map[string]any{"id": it.ID, "kind": it.Kind, "name": it.Name, "permissions": set.List()}
		out = append(out, o)
		if !set.Has(access.Read) {
			continue
		}
		if o["path"], err = pathRefs(it.Path, perms, names); err != nil {
			return nil, err
		}
		o["folder_id"], o["created_at"], o["updated_at"] = it.ParentID, it.CreatedAt, it.UpdatedAt
		if it.ID == directory.RootID {
			o["folder_id"] = nil
		}
		switch it.Kind {
		case directory.KindUser:
			f := factors[it.ID]
			if perms[it.Path].Has(access.Credentials) {
				f = details[it.ID]
			}
			o["username"], o["email"], o["email_verified"], o["display_name"] = it.Name, it.Address, it.EmailVerified, it.DisplayName
			o["avatar_url"], o["factors"], o["second_factor"] = avatarURL(it.ID, digests[it.ID]), f, f.Any()
			o["enabled"], o["expires_at"], o["active"], o["approved_at"] = it.Enabled, it.ExpiresAt, it.Active(now), it.ApprovedAt
			o["last_sign_in_at"] = nil
			if t, ok := signIns[it.ID]; ok {
				o["last_sign_in_at"] = t
			}
		case directory.KindFolder, directory.KindGroup:
			o["description"] = it.Description
		case directory.KindClient:
			o["client_id"], o["display_name"], o["launch_url"] = it.Name, it.DisplayName, it.Address
			o["logo"], o["logo_url"] = directory.Client{Logo: it.Logo}.LogoName(), clientLogoURL(it.ID, it.Logo)
		}
	}
	return out, nil
}

// pathRefs names the readable folders above the object at path, root first; names holds the
// folders' names, perms the caller's permissions on them.
func pathRefs(path string, perms map[string]access.Set, names map[uuid.UUID]string) ([]ref, error) {
	ids, err := directory.PathIDs(path)
	if err != nil {
		return nil, err
	}
	out := []ref{}
	for i, p := range directory.Ancestors(path) {
		if perms[p].Has(access.Read) {
			out = append(out, ref{ID: ids[i], Name: names[ids[i]]})
		}
	}
	return out, nil
}

// refs are references to related objects by id (admin-ux Decision 12), as refsOf renders them.
type refs map[uuid.UUID]map[string]any

// of is the reference of id; one that no longer exists is named by the kind and name given, with
// no permissions.
func (r refs) of(id uuid.UUID, kind, name string) map[string]any {
	if o, ok := r[id]; ok {
		return o
	}
	o := map[string]any{"id": id, "name": name, "permissions": []access.Permission{}}
	if kind != "" {
		o["kind"] = kind
	}
	return o
}

// refsOf renders the existing objects among ids as references, through rowsOf.
func (h *handler) refsOf(ctx context.Context, a adm, ids []uuid.UUID) (refs, error) {
	its, err := h.dir.Items(ctx, ids)
	if err != nil {
		return nil, err
	}
	items := slices.Collect(maps.Values(its))
	rows, err := h.rowsOf(ctx, a, items)
	if err != nil {
		return nil, err
	}
	out := refs{}
	for i, it := range items {
		out[it.ID] = rows[i]
	}
	return out, nil
}

// objectsOf renders whole objects (Service.Item's, User or Client set): the list row of rowsOf and every
// attribute of the object's kind (GET /api/objects/{id}, the session's roots).
func (h *handler) objectsOf(ctx context.Context, a adm, items []directory.Item) ([]map[string]any, error) {
	out, err := h.rowsOf(ctx, a, items)
	if err != nil {
		return nil, err
	}
	var userIDs []uuid.UUID
	for _, it := range items {
		if it.Kind == directory.KindUser {
			userIDs = append(userIDs, it.ID)
		}
	}
	passwords, err := h.auth.WithPassword(ctx, userIDs)
	if err != nil {
		return nil, err
	}
	var server map[string]any // the server's requirement, read once for the clients among items
	for i, it := range items {
		o := out[i]
		if u := it.User; u != nil {
			o["given_name"], o["family_name"] = u.GivenName, u.FamilyName
			o["has_password"], o["code_window_until"] = passwords[u.ID], u.CodeWindowUntil
		}
		if row := it.Client; row != nil {
			o["confidential"] = row.Confidential
			o["redirect_uris"], o["post_logout_redirect_uris"] = row.RedirectURIs, row.PostLogoutURIs
			o["grant_types"], o["send_groups"], o["groups_format"] = strings.Fields(row.GrantTypes), row.SendGroups, row.GroupsFormat
			o["ask_every_time"], o["implicit_consent"] = row.AskEveryTime, row.ImplicitConsent
			o["require_pkce"] = row.RequirePKCE
			req := row.Req
			o["require_second_factor"], o["second_factor_methods"] = req.RequireSecondFactor, orNone(req.Methods)
			o["require_user_verification"], o["refuse_passkey_alone"] = req.RequireUV, req.RefusePasskeyAlone
			o["refuse_mail_fallback"] = req.RefuseMailFallback
			if server == nil {
				// Whatever the caller may read of the sign-in setting (admin-api delta).
				pol, err := h.dir.Policy(ctx)
				if err != nil {
					return nil, err
				}
				server = map[string]any{
					"second_factor_required": pol.SecondFactorRequired, "second_factor_methods": orNone(pol.SecondFactorMethods),
					"second_factor_user_verification": pol.SecondFactorUserVerification,
					"passkey_first_factor":            pol.PasskeyFirstFactor, "mail_fallback": pol.MailFallback,
				}
			}
			o["server_requirement"] = server
		}
	}
	return out, nil
}

// objectOf is one object with its permissions and the folders above it, from the root down;
// extra fields (a client's secret) are added beside them. A client's principals are listed by
// GET /api/clients/{id}/principals, not embedded (object-query design.md Decision 17).
func (h *handler) objectOf(ctx context.Context, a adm, id uuid.UUID) (map[string]any, error) {
	it, err := h.dir.Item(ctx, id)
	if err != nil {
		return nil, err
	}
	objs, err := h.objectsOf(ctx, a, []directory.Item{it})
	if err != nil {
		return nil, err
	}
	return objs[0], nil
}

func (h *handler) writeObject(w http.ResponseWriter, r *http.Request, a adm, id uuid.UUID, status int, extra map[string]any) {
	o, err := h.objectOf(r.Context(), a, id)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	for k, v := range extra {
		o[k] = v
	}
	writeJSON(w, status, o)
}

// optional is a body field that distinguishes absent (set false) from null (set, value nil).
type optional[T any] struct {
	set   bool
	value *T
}

func (o *optional[T]) UnmarshalJSON(b []byte) error {
	o.set = true
	if string(b) == "null" {
		o.value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		// As a type error, so that encoding/json adds the field's name and decode names it (a
		// time.Time refuses "2027-01-31" with a plain *time.ParseError otherwise).
		var te *json.UnmarshalTypeError
		if errors.As(err, &te) {
			return te
		}
		return &json.UnmarshalTypeError{Value: "string", Type: reflect.TypeFor[T]()}
	}
	o.value = &v
	return nil
}

// patch is the optional as a field of a directory patch.
func (o optional[T]) patch() directory.Change[T] {
	return directory.Change[T]{Set: o.set, Value: o.value}
}
