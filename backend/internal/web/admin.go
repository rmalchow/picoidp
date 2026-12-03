package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// adminCookie names the admin session on a separate admin host (admin-api design.md Decision 6).
const adminCookie = "__Host-idp_admin"

func setAdminCookie(w http.ResponseWriter, value string) {
	http.SetCookie(w, &http.Cookie{Name: adminCookie, Value: value, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

func clearAdminCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: adminCookie, Value: "", Path: "/", MaxAge: -1, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

// adm is a request of the admin API: its caller.
type adm struct{ user directory.User }

func (a adm) id() uuid.UUID { return a.user.ID }

func (a adm) actor() directory.Actor { return directory.Actor{ID: a.user.ID, Name: a.user.Username} }

// caller finds the user an admin request acts for: the idp session's in the one-host layout, the
// admin session's on the admin host, whose cookie is cleared when it names nothing valid. nil
// when there is none.
func (h *handler) caller(w http.ResponseWriter, r *http.Request) (*directory.User, error) {
	if h.adminURL == "" {
		st, err := h.lookup(w, r)
		if err != nil || st.cur == nil {
			return nil, err
		}
		return &st.cur.User, nil
	}
	c, err := r.Cookie(adminCookie)
	if err != nil || c.Value == "" {
		return nil, nil
	}
	as, err := h.oidc.AdminSession(r.Context(), c.Value)
	if err != nil {
		return nil, err
	}
	if as == nil {
		clearAdminCookie(w)
		return nil, nil
	}
	return &as.User, nil
}

// adminAPI sets the API headers, refuses cross-origin writes and requires a caller.
func (h *handler) adminAPI(fn func(http.ResponseWriter, *http.Request, adm)) http.Handler {
	cop := http.NewCrossOriginProtection()
	cop.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		apiError(w, http.StatusForbidden, "forbidden", "cross-origin request refused", "")
	}))
	return cop.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		u, err := h.caller(w, r)
		if err != nil {
			h.adminFail(w, r, err)
			return
		}
		if u == nil {
			apiError(w, http.StatusUnauthorized, "unauthenticated", "sign in first", "")
			return
		}
		fn(w, r, adm{user: *u})
	}))
}

// mountAdminAPI adds the admin API under /api/ (everything but /api/me/…).
func (h *handler) mountAdminAPI(mux *http.ServeMux) {
	for pattern, fn := range map[string]func(http.ResponseWriter, *http.Request, adm){
		"GET /api/session":                                h.adminSession,
		"GET /api/folders/{id}/children":                  h.children,
		"GET /api/objects/{id}":                           h.getObject,
		"PATCH /api/objects/{id}":                         h.patchObject,
		"DELETE /api/objects/{id}":                        h.deleteObject,
		"POST /api/folders/{id}/folders":                  h.createObject,
		"POST /api/folders/{id}/users":                    h.createObject,
		"POST /api/folders/{id}/groups":                   h.createObject,
		"POST /api/folders/{id}/clients":                  h.createObject,
		"POST /api/objects/{id}/move":                     h.moveObject,
		"GET /api/search":                                 h.search,
		"GET /api/audit":                                  h.audit,
		"GET /api/groups/{id}/members":                    h.members,
		"POST /api/groups/{id}/members":                   h.addMember,
		"DELETE /api/groups/{id}/members/{member}":        h.removeMember,
		"GET /api/principals/{id}/memberships":            h.memberships,
		"GET /api/objects/{id}/acl":                       h.acl,
		"POST /api/objects/{id}/acl":                      h.grant,
		"DELETE /api/objects/{id}/acl/{entry}":            h.revoke,
		"GET /api/objects/{id}/effective":                 h.effective,
		"POST /api/users/{id}/password-reset":             h.passwordReset,
		"DELETE /api/users/{id}/mfa":                      h.removeMFA,
		"DELETE /api/users/{id}/avatar":                   h.removeUserAvatar,
		"POST /api/clients/{id}/secret":                   h.rotateSecret,
		"POST /api/clients/{id}/principals":               h.addClientPrincipal,
		"DELETE /api/clients/{id}/principals/{principal}": h.removeClientPrincipal,
	} {
		mux.Handle(pattern, h.adminAPI(fn))
	}
}

// adminFail answers err with the admin API's error table (design.md Decision 11), falling back
// to the self-service API's.
func (h *handler) adminFail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, directory.ErrNotFound):
		apiError(w, http.StatusNotFound, "not_found", "no such object", "")
	case errors.Is(err, access.ErrForbidden):
		apiError(w, http.StatusForbidden, "forbidden", "you may not do this", "")
	case errors.Is(err, directory.ErrNotEmpty):
		apiError(w, http.StatusConflict, "not_empty", err.Error(), "")
	case errors.Is(err, directory.ErrRoot):
		apiError(w, http.StatusConflict, "root", err.Error(), "")
	case errors.Is(err, directory.ErrCycle): // a folder moved below itself
		apiError(w, http.StatusConflict, "cycle", err.Error(), "")
	case errors.Is(err, directory.ErrTooDeep):
		apiError(w, http.StatusUnprocessableEntity, "too_deep", err.Error(), "")
	default:
		h.apiFail(w, r, err)
	}
}

func forbidden(w http.ResponseWriter) {
	apiError(w, http.StatusForbidden, "forbidden", "you may not do this", "")
}

func notFound(w http.ResponseWriter) {
	apiError(w, http.StatusNotFound, "not_found", "no such object", "")
}

func badParam(w http.ResponseWriter, field string) {
	apiError(w, http.StatusBadRequest, "bad_request", "malformed or out of range", field)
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
	if !set.Has(access.Read) || (len(kinds) > 0 && !contains(kinds, obj.Kind)) {
		notFound(w)
		return obj, 0, false
	}
	return obj, set, true
}

func contains(vs []string, v string) bool {
	for _, x := range vs {
		if x == v {
			return true
		}
	}
	return false
}

// need answers 403 unless set has p.
func need(w http.ResponseWriter, set access.Set, p access.Permission) bool {
	if !set.Has(p) {
		forbidden(w)
		return false
	}
	return true
}

// usable reports whether the caller holds p on an object named in a body or query; a missing
// object is not usable (design.md Decision 8).
func (h *handler) usable(ctx context.Context, a adm, p access.Permission, id uuid.UUID) (bool, error) {
	return h.access.Can(ctx, a.id(), p, id)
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

// objectsJSON renders items with the caller's permissions (perms, by path) on each
// (design.md Decision 10).
func (h *handler) objectsJSON(ctx context.Context, items []directory.Item, perms map[string]access.Set) ([]map[string]any, error) {
	var userIDs []uuid.UUID
	for _, it := range items {
		if it.Kind == directory.KindUser {
			userIDs = append(userIDs, it.ID)
		}
	}
	digests, err := h.dir.AvatarDigests(ctx, userIDs)
	if err != nil {
		return nil, err
	}
	factors, err := h.auth.SecondFactors(ctx, userIDs)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	out := make([]map[string]any, 0, len(items))
	for _, it := range items {
		o := map[string]any{
			"id": it.ID, "kind": it.Kind, "name": it.Name, "permissions": perms[it.Path].List(),
		}
		switch row := it.Row.(type) {
		case directory.Folder:
			o["folder_id"], o["created_at"], o["updated_at"] = row.ParentID, row.CreatedAt, row.UpdatedAt
		case directory.User:
			o["folder_id"], o["created_at"], o["updated_at"] = row.FolderID, row.CreatedAt, row.UpdatedAt
			o["username"], o["email"], o["display_name"] = row.Username, row.Email, row.DisplayName
			o["given_name"], o["family_name"], o["enabled"] = row.GivenName, row.FamilyName, row.Enabled
			o["expires_at"], o["active"] = row.ExpiresAt, row.Active(now)
			o["avatar_url"], o["second_factor"] = avatarURL(row.ID, digests[row.ID]), factors[row.ID]
		case directory.Group:
			o["folder_id"], o["created_at"], o["updated_at"] = row.FolderID, row.CreatedAt, row.UpdatedAt
			o["description"] = row.Description
		case directory.Client:
			o["folder_id"], o["created_at"], o["updated_at"] = row.FolderID, row.CreatedAt, row.UpdatedAt
			o["client_id"], o["display_name"], o["confidential"] = row.Slug, row.Name, row.Confidential
			o["redirect_uris"], o["post_logout_redirect_uris"] = row.RedirectURIs, row.PostLogoutURIs
			o["grant_types"], o["launch_url"] = strings.Fields(row.GrantTypes), row.LaunchURL
			o["groups_claim"], o["groups_format"] = row.GroupsClaim, row.GroupsFormat
			o["access_token_ttl"], o["online_ttl"] = row.AccessTokenTTL, row.OnlineTTL
			o["offline_idle_ttl"], o["offline_max_ttl"] = row.OfflineIdleTTL, row.OfflineMaxTTL
		}
		out = append(out, o)
	}
	return out, nil
}

// readable renders the items the caller can read, at most limit (0: all).
func (h *handler) readable(ctx context.Context, a adm, items []directory.Item, limit int) ([]map[string]any, error) {
	paths := make([]string, len(items))
	for i, it := range items {
		paths[i] = it.Path
	}
	perms, err := h.access.Effective(ctx, a.id(), paths)
	if err != nil {
		return nil, err
	}
	var keep []directory.Item
	for _, it := range items {
		if perms[it.Path].Has(access.Read) && (limit == 0 || len(keep) < limit) {
			keep = append(keep, it)
		}
	}
	return h.objectsJSON(ctx, keep, perms)
}

// objectAnswer is one object with its permissions and the folders above it, from the root down;
// extra fields (a client's secret) are added beside them. The folders above a readable object
// are readable (read extends upwards), so the filter below keeps them all; it stays for a
// client's principals, which are located only when readable.
func (h *handler) objectAnswer(ctx context.Context, a adm, id uuid.UUID) (map[string]any, error) {
	it, err := h.dir.Item(ctx, id)
	if err != nil {
		return nil, err
	}
	ancestors := above(it.Path)
	paths := append(slices.Clone(ancestors), it.Path)
	var principals []directory.Object
	if it.Kind == directory.KindClient {
		// A client's principals, in single-object answers only (client-admission design.md
		// Decision 9); the one Effective call below covers their paths too.
		if principals, err = h.dir.ClientPrincipals(ctx, id); err != nil {
			return nil, err
		}
		for _, p := range principals {
			paths = append(paths, p.Path)
			paths = append(paths, above(p.Path)...)
		}
	}
	perms, err := h.access.Effective(ctx, a.id(), paths)
	if err != nil {
		return nil, err
	}
	objs, err := h.objectsJSON(ctx, []directory.Item{it}, perms)
	if err != nil {
		return nil, err
	}
	// The folders above the object and above each readable principal, named in one query.
	readable := func(folders []string) []string {
		return slices.DeleteFunc(slices.Clone(folders), func(p string) bool { return !perms[p].Has(access.Read) })
	}
	named := readable(ancestors)
	for _, p := range principals {
		if perms[p.Path].Has(access.Read) {
			named = append(named, readable(above(p.Path))...)
		}
	}
	names, err := h.folderNames(ctx, named)
	if err != nil {
		return nil, err
	}
	refs := func(folders []string) []ref {
		out := []ref{}
		for _, p := range readable(folders) {
			id := lastID(p)
			out = append(out, ref{ID: id, Name: names[id]})
		}
		return out
	}
	objs[0]["path"] = refs(ancestors)
	if it.Kind == directory.KindClient {
		out := make([]principalOut, 0, len(principals))
		for _, p := range principals {
			po := principalOut{ID: p.ID, Kind: p.Kind, Name: p.Name}
			if perms[p.Path].Has(access.Read) {
				path := refs(above(p.Path))
				po.Path = &path
			}
			out = append(out, po)
		}
		objs[0]["principals"] = out
	}
	return objs[0], nil
}

// principalOut is a client's principal: a reference, with the folders above it when the caller
// can read it.
type principalOut struct {
	ID   uuid.UUID `json:"id"`
	Kind string    `json:"kind"`
	Name string    `json:"name"`
	Path *[]ref    `json:"path,omitempty"` // nil when the caller cannot read the principal
}

// above returns the paths of the folders above the object at path, from the root down: every
// proper prefix of "/<root-id>/…/<own-id>/".
func above(path string) []string {
	var out []string
	for i := 1; i < len(path)-1; i++ {
		if path[i] == '/' {
			out = append(out, path[:i+1])
		}
	}
	return out
}

// lastID is the id a materialized path ends with.
func lastID(path string) uuid.UUID {
	return uuid.MustParse(path[strings.LastIndex(path[:len(path)-1], "/")+1 : len(path)-1])
}

// folderNames names the folders at the given paths, in one query.
func (h *handler) folderNames(ctx context.Context, paths []string) (map[uuid.UUID]string, error) {
	ids := make([]uuid.UUID, 0, len(paths))
	for _, p := range paths {
		ids = append(ids, lastID(p))
	}
	return h.dir.FolderNames(ctx, ids)
}

func (h *handler) answerObject(w http.ResponseWriter, r *http.Request, a adm, id uuid.UUID, status int, extra map[string]any) {
	o, err := h.objectAnswer(r.Context(), a, id)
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
		return err
	}
	o.value = &v
	return nil
}

// patch turns a set optional into the directory's "change to this, or clear" double pointer.
func (o optional[T]) patch() **T {
	if !o.set {
		return nil
	}
	v := o.value
	return &v
}
