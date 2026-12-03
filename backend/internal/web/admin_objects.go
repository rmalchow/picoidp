package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// searchLimit is the most results a search returns; searchPerKind the most read per kind before
// filtering by permission (design.md Decision 16).
const (
	searchLimit   = 50
	searchPerKind = 200
)

// adminSession is GET /api/session: the caller, their roots and the profile app's URL.
func (h *handler) adminSession(w http.ResponseWriter, r *http.Request, a adm) {
	ctx := r.Context()
	digest, err := h.dir.AvatarDigest(ctx, a.id())
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	ids, err := h.access.Roots(ctx, a.id())
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	var items []directory.Item
	for _, id := range ids {
		it, err := h.dir.Item(ctx, id)
		if errors.Is(err, directory.ErrNotFound) {
			continue
		} else if err != nil {
			h.adminFail(w, r, err)
			return
		}
		items = append(items, it)
	}
	paths := make([]string, len(items))
	for i, it := range items {
		paths[i] = it.Path
	}
	perms, err := h.access.Effective(ctx, a.id(), paths)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	roots, err := h.objectsJSON(ctx, items, perms)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	// Each root with the folders above it, from the root down ([] for the root folder), as
	// objectAnswer gives them; all readable, since read extends upwards (read-upwards Decision 6).
	var folders []string
	for _, it := range items {
		folders = append(folders, above(it.Path)...)
	}
	names, err := h.folderNames(ctx, folders)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	for i, it := range items {
		path := []ref{}
		for _, p := range above(it.Path) {
			id := lastID(p)
			path = append(path, ref{ID: id, Name: names[id]})
		}
		roots[i]["path"] = path
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user": map[string]any{
			"id": a.user.ID, "username": a.user.Username, "display_name": a.user.DisplayName,
			"avatar_url": avatarURL(a.user.ID, digest),
		},
		"roots":       roots,
		"profile_url": h.baseURL + "/profile/",
	})
}

// children is GET /api/folders/{id}/children: the folder's readable objects.
func (h *handler) children(w http.ResponseWriter, r *http.Request, a adm) {
	obj, _, ok := h.target(w, r, a, "id", directory.KindFolder)
	if !ok {
		return
	}
	items, err := h.dir.List(r.Context(), obj.ID)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	out, err := h.readable(r.Context(), a, items, 0)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (h *handler) getObject(w http.ResponseWriter, r *http.Request, a adm) {
	obj, _, ok := h.target(w, r, a, "id")
	if !ok {
		return
	}
	h.answerObject(w, r, a, obj.ID, http.StatusOK, nil)
}

// The bodies of PATCH, per kind; a field of another kind is unknown and refused (Decision 11).
type (
	folderJSON struct {
		Name *string `json:"name"`
	}
	userJSON struct {
		Username    *string             `json:"username"`
		Email       *string             `json:"email"`
		DisplayName *string             `json:"display_name"`
		GivenName   *string             `json:"given_name"`
		FamilyName  *string             `json:"family_name"`
		Enabled     *bool               `json:"enabled"`
		ExpiresAt   optional[time.Time] `json:"expires_at"`
	}
	groupJSON struct {
		Name        *string `json:"name"`
		Description *string `json:"description"`
	}
	clientJSON struct {
		ClientID       *string       `json:"client_id"`
		DisplayName    *string       `json:"display_name"`
		Confidential   *bool         `json:"confidential"`
		RedirectURIs   *[]string     `json:"redirect_uris"`
		PostLogoutURIs *[]string     `json:"post_logout_redirect_uris"`
		GrantTypes     *[]string     `json:"grant_types"`
		LaunchURL      *string       `json:"launch_url"`
		GroupsClaim    *string       `json:"groups_claim"`
		GroupsFormat   *string       `json:"groups_format"`
		AccessTokenTTL optional[int] `json:"access_token_ttl"`
		OnlineTTL      optional[int] `json:"online_ttl"`
		OfflineIdleTTL optional[int] `json:"offline_idle_ttl"`
		OfflineMaxTTL  optional[int] `json:"offline_max_ttl"`
	}
)

// clientFields maps the directory's field names of a client onto the JSON names.
var clientFields = map[string]string{"name": "display_name", "post_logout_uris": "post_logout_redirect_uris"}

// clientFail is adminFail with a client's field names as the API spells them.
func (h *handler) clientFail(w http.ResponseWriter, r *http.Request, err error) {
	var inv *directory.InvalidError
	if errors.As(err, &inv) {
		if f, ok := clientFields[inv.Field]; ok {
			err = &directory.InvalidError{Field: f, Reason: inv.Reason}
		}
	}
	h.adminFail(w, r, err)
}

func val[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

func (h *handler) patchObject(w http.ResponseWriter, r *http.Request, a adm) {
	obj, set, ok := h.target(w, r, a, "id")
	if !ok {
		return
	}
	ctx, actor := r.Context(), a.actor()
	var err error
	switch obj.Kind {
	case directory.KindFolder:
		var in folderJSON
		if !decode(w, r, &in) || !need(w, set, access.Write) {
			return
		}
		if in.Name != nil {
			_, err = h.dir.UpdateFolder(ctx, actor, obj.ID, *in.Name)
		}
	case directory.KindUser:
		var in userJSON
		if !decode(w, r, &in) {
			return
		}
		u, err := h.dir.User(ctx, obj.ID)
		if err != nil {
			h.adminFail(w, r, err)
			return
		}
		// A field equal to the current value is no change and needs no permission.
		same := func(v *string, cur string) *string {
			if v == nil || *v == cur {
				return nil
			}
			return v
		}
		p := directory.UserPatch{
			Username: same(in.Username, u.Username), Email: same(in.Email, u.Email),
			DisplayName: same(in.DisplayName, u.DisplayName), GivenName: same(in.GivenName, u.GivenName),
			FamilyName: same(in.FamilyName, u.FamilyName), Enabled: in.Enabled, ExpiresAt: in.ExpiresAt.patch(),
		}
		if p.Enabled != nil && *p.Enabled == u.Enabled {
			p.Enabled = nil
		}
		if p == (directory.UserPatch{}) {
			break
		}
		if ok, err := h.access.CanUpdateUser(ctx, actor, obj.ID, p); err != nil {
			h.adminFail(w, r, err)
			return
		} else if !ok {
			forbidden(w)
			return
		}
		if _, err := h.dir.UpdateUser(ctx, actor, obj.ID, p); err != nil {
			h.adminFail(w, r, err)
			return
		}
	case directory.KindGroup:
		var in groupJSON
		if !decode(w, r, &in) || !need(w, set, access.Write) {
			return
		}
		_, err = h.dir.UpdateGroup(ctx, actor, obj.ID, directory.GroupPatch{Name: in.Name, Description: in.Description})
	case directory.KindClient:
		var in clientJSON
		if !decode(w, r, &in) || !need(w, set, access.Write) {
			return
		}
		_, err = h.dir.UpdateClient(ctx, actor, obj.ID, directory.ClientPatch{
			Slug: in.ClientID, Confidential: in.Confidential, Name: in.DisplayName,
			RedirectURIs: in.RedirectURIs, PostLogoutURIs: in.PostLogoutURIs, GrantTypes: in.GrantTypes,
			LaunchURL: in.LaunchURL, GroupsClaim: in.GroupsClaim, GroupsFormat: in.GroupsFormat,
			AccessTokenTTL: in.AccessTokenTTL.patch(), OnlineTTL: in.OnlineTTL.patch(),
			OfflineIdleTTL: in.OfflineIdleTTL.patch(), OfflineMaxTTL: in.OfflineMaxTTL.patch(),
		})
		if err != nil {
			h.clientFail(w, r, err)
			return
		}
	}
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	h.answerObject(w, r, a, obj.ID, http.StatusOK, nil)
}

func (h *handler) deleteObject(w http.ResponseWriter, r *http.Request, a adm) {
	obj, set, ok := h.target(w, r, a, "id")
	if !ok || !need(w, set, access.Delete) {
		return
	}
	ctx, actor := r.Context(), a.actor()
	var err error
	switch obj.Kind {
	case directory.KindFolder:
		err = h.dir.DeleteFolder(ctx, actor, obj.ID)
	case directory.KindUser:
		err = h.dir.DeleteUser(ctx, actor, obj.ID)
	case directory.KindGroup:
		err = h.dir.DeleteGroup(ctx, actor, obj.ID)
	case directory.KindClient:
		err = h.dir.DeleteClient(ctx, actor, obj.ID)
	}
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// createObject is POST /api/folders/{id}/{folders|users|groups|clients}. The answer carries the
// caller's permissions on the new object, which may be none (design.md Decision 8).
func (h *handler) createObject(w http.ResponseWriter, r *http.Request, a adm) {
	folder, set, ok := h.target(w, r, a, "id", directory.KindFolder)
	if !ok {
		return
	}
	ctx, actor := r.Context(), a.actor()
	var (
		id     uuid.UUID
		extra  map[string]any
		err    error
		kind   = r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		failed = h.adminFail
	)
	switch kind {
	case "folders":
		var in folderJSON
		if !decode(w, r, &in) || !need(w, set, access.Create) {
			return
		}
		var f directory.Folder
		f, err = h.dir.CreateFolder(ctx, actor, folder.ID, val(in.Name))
		id = f.ID
	case "users":
		var in userJSON
		if !decode(w, r, &in) || !need(w, set, access.Create) {
			return
		}
		enabled := in.Enabled == nil || *in.Enabled
		var u directory.User
		u, err = h.dir.CreateUser(ctx, actor, folder.ID, directory.UserInput{
			Username: val(in.Username), Email: val(in.Email), DisplayName: val(in.DisplayName),
			GivenName: val(in.GivenName), FamilyName: val(in.FamilyName), Enabled: enabled, ExpiresAt: in.ExpiresAt.value,
		})
		id = u.ID
	case "groups":
		var in groupJSON
		if !decode(w, r, &in) || !need(w, set, access.Create) {
			return
		}
		var g directory.Group
		g, err = h.dir.CreateGroup(ctx, actor, folder.ID, val(in.Name), val(in.Description))
		id = g.ID
	case "clients":
		var in clientJSON
		if !decode(w, r, &in) || !need(w, set, access.Create) {
			return
		}
		failed = h.clientFail
		var c directory.Client
		var secret string
		c, secret, err = h.dir.CreateClient(ctx, actor, folder.ID, directory.ClientInput{
			Slug: val(in.ClientID), Name: val(in.DisplayName), Confidential: val(in.Confidential),
			RedirectURIs: val(in.RedirectURIs), PostLogoutURIs: val(in.PostLogoutURIs),
			GrantTypes: val(in.GrantTypes), LaunchURL: val(in.LaunchURL), GroupsClaim: val(in.GroupsClaim),
			GroupsFormat: val(in.GroupsFormat), AccessTokenTTL: in.AccessTokenTTL.value, OnlineTTL: in.OnlineTTL.value,
			OfflineIdleTTL: in.OfflineIdleTTL.value, OfflineMaxTTL: in.OfflineMaxTTL.value,
		})
		id = c.ID
		if secret != "" {
			extra = map[string]any{"secret": secret}
		}
	}
	if err != nil {
		failed(w, r, err)
		return
	}
	h.answerObject(w, r, a, id, http.StatusCreated, extra)
}

func (h *handler) moveObject(w http.ResponseWriter, r *http.Request, a adm) {
	obj, _, ok := h.target(w, r, a, "id")
	if !ok {
		return
	}
	var in struct {
		FolderID uuid.UUID `json:"folder_id"`
	}
	if !decode(w, r, &in) {
		return
	}
	if ok, err := h.access.CanMove(r.Context(), a.id(), obj.ID, in.FolderID); err != nil {
		h.adminFail(w, r, err)
		return
	} else if !ok {
		forbidden(w)
		return
	}
	if err := h.dir.Move(r.Context(), a.actor(), obj.ID, in.FolderID); err != nil {
		h.adminFail(w, r, err)
		return
	}
	h.answerObject(w, r, a, obj.ID, http.StatusOK, nil)
}

// search is GET /api/search?q=: readable objects by name, username, email or client id.
func (h *handler) search(w http.ResponseWriter, r *http.Request, a adm) {
	q := r.URL.Query().Get("q")
	if n := utf8.RuneCountInString(q); n < 2 || n > 100 {
		badParam(w, "q")
		return
	}
	items, err := h.dir.Search(r.Context(), q, searchPerKind)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	out, err := h.readable(r.Context(), a, items, searchLimit)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

type eventOut struct {
	ID         uuid.UUID      `json:"id"`
	OccurredAt time.Time      `json:"occurred_at"`
	Actor      actorOut       `json:"actor"`
	Action     string         `json:"action"`
	Target     targetOut      `json:"target"`
	RelatedID  *uuid.UUID     `json:"related_id"`
	Detail     map[string]any `json:"detail"`
}

type targetOut struct {
	ID   uuid.UUID `json:"id"`
	Kind string    `json:"kind"`
}

type actorOut struct {
	ID   *uuid.UUID `json:"id"`
	Name string     `json:"name"`
}

// audit is GET /api/audit (design.md Decision 17): an object's events, each shown only when the
// caller may see its target, or the whole trail for a recursive administrator of the root.
func (h *handler) audit(w http.ResponseWriter, r *http.Request, a adm) {
	ctx, q := r.Context(), r.URL.Query()
	var object, before *uuid.UUID
	for name, dst := range map[string]**uuid.UUID{"object": &object, "before": &before} {
		if v := q.Get(name); v != "" {
			id, err := uuid.Parse(v)
			if err != nil {
				badParam(w, name)
				return
			}
			*dst = &id
		}
	}
	limit := 50
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 200 {
			badParam(w, "limit")
			return
		}
		limit = n
	}
	var ok bool
	var err error
	if object != nil {
		ok, err = h.usable(ctx, a, access.Read, *object)
	} else {
		ok, err = h.access.CanRecursively(ctx, a.id(), access.Admin, directory.RootID)
	}
	if err != nil {
		h.adminFail(w, r, err)
		return
	} else if !ok {
		forbidden(w)
		return
	}
	evs, err := h.dir.Audit(ctx, object, before, limit)
	if errors.Is(err, directory.ErrUnknownEvent) {
		badParam(w, "before")
		return
	} else if err != nil {
		h.adminFail(w, r, err)
		return
	}
	visible := func(directory.AuditEvent) bool { return true }
	if object != nil {
		// Each event by its target: acl for acl.*, read for the rest; a gone target is unreadable.
		paths := map[uuid.UUID]string{}
		var list []string
		for _, e := range evs {
			if _, done := paths[e.TargetID]; done {
				continue
			}
			paths[e.TargetID] = ""
			if o, err := h.dir.Locate(ctx, e.TargetID); err == nil {
				paths[e.TargetID] = o.Path
				list = append(list, o.Path)
			} else if !errors.Is(err, directory.ErrNotFound) {
				h.adminFail(w, r, err)
				return
			}
		}
		perms, err := h.access.Effective(ctx, a.id(), list)
		if err != nil {
			h.adminFail(w, r, err)
			return
		}
		visible = func(e directory.AuditEvent) bool {
			p := paths[e.TargetID]
			if p == "" {
				return false
			}
			if strings.HasPrefix(e.Action, "acl.") {
				return perms[p].Has(access.ACL)
			}
			return perms[p].Has(access.Read)
		}
	}
	items := []eventOut{}
	for _, e := range evs {
		if !visible(e) {
			continue
		}
		var detail map[string]any
		_ = json.Unmarshal([]byte(e.Detail), &detail)
		items = append(items, eventOut{
			ID: e.ID, OccurredAt: e.OccurredAt, Actor: actorOut{ID: e.ActorID, Name: e.ActorName},
			Action: e.Action, Target: targetOut{ID: e.TargetID, Kind: e.TargetKind}, RelatedID: e.RelatedID, Detail: detail,
		})
	}
	var next *uuid.UUID
	if len(evs) == limit {
		next = &evs[len(evs)-1].ID
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "next": next})
}
