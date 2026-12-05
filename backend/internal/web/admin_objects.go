package web

import (
	"context"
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

// searchLimit is the most results a search without kind returns, and a listing's default page.
const searchLimit = 50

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
		folders = append(folders, directory.Ancestors(it.Path)...)
	}
	names, err := h.folderNames(ctx, folders)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	for i, it := range items {
		ids, err := directory.PathIDs(it.Path)
		if err != nil {
			h.adminFail(w, r, err)
			return
		}
		path := []ref{}
		for _, id := range ids[:len(ids)-1] {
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

// children is GET /api/folders/{id}/children: a page of the folder's readable objects, filtered
// by the caller's read scope in SQL (folder-children-pagination design.md Decisions 3, 6).
func (h *handler) children(w http.ResponseWriter, r *http.Request, a adm) {
	obj, _, ok := h.target(w, r, a, "id", directory.KindFolder)
	if !ok {
		return
	}
	after, limit, ok := pageParams(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	scope, err := h.access.Scope(ctx, a.id(), access.Read)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	page, err := h.dir.Children(ctx, obj.ID, directory.FindQuery{Scope: scope, After: after, Limit: limit})
	if errors.Is(err, directory.ErrUnknownCursor) {
		badParam(w, "after")
		return
	}
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	paths := make([]string, len(page.Items))
	for i, it := range page.Items {
		paths[i] = it.Path
	}
	perms, err := h.access.Effective(ctx, a.id(), paths)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	out, err := h.objectsJSON(ctx, page.Items, perms)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "next": page.Next, "total": page.Total})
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
		SendGroups     *bool         `json:"send_groups"`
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
		var u directory.User
		if u, err = h.dir.User(ctx, obj.ID); err != nil {
			break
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
		var allowed bool
		if allowed, err = h.access.CanUpdateUser(ctx, actor, obj.ID, p); err != nil {
			break
		} else if !allowed {
			forbidden(w)
			return
		}
		_, err = h.dir.UpdateUser(ctx, actor, obj.ID, p)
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
			LaunchURL: in.LaunchURL, SendGroups: in.SendGroups, GroupsFormat: in.GroupsFormat,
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

// createObject is POST /api/folders/{id}/{folders|users|groups|clients}, one route per kind. The
// answer carries the caller's permissions on the new object, which may be none (design.md
// Decision 8).
func (h *handler) createObject(kind string) func(http.ResponseWriter, *http.Request, adm) {
	return func(w http.ResponseWriter, r *http.Request, a adm) {
		folder, set, ok := h.target(w, r, a, "id", directory.KindFolder)
		if !ok {
			return
		}
		ctx, actor := r.Context(), a.actor()
		var (
			id     uuid.UUID
			extra  map[string]any
			err    error
			failed = h.adminFail
		)
		switch kind {
		case directory.KindFolder:
			var in folderJSON
			if !decode(w, r, &in) || !need(w, set, access.Create) {
				return
			}
			var f directory.Folder
			f, err = h.dir.CreateFolder(ctx, actor, folder.ID, val(in.Name))
			id = f.ID
		case directory.KindUser:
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
		case directory.KindGroup:
			var in groupJSON
			if !decode(w, r, &in) || !need(w, set, access.Create) {
				return
			}
			var g directory.Group
			g, err = h.dir.CreateGroup(ctx, actor, folder.ID, val(in.Name), val(in.Description))
			id = g.ID
		case directory.KindClient:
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
				GrantTypes: val(in.GrantTypes), LaunchURL: val(in.LaunchURL), SendGroups: in.SendGroups,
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

// findQuery reads search's parameters but under, which names a folder search resolves; it
// answers 400 itself. The permission is read unless the query names another.
func findQuery(w http.ResponseWriter, r *http.Request) (directory.FindQuery, access.Permission, bool) {
	v := r.URL.Query()
	fq := directory.FindQuery{Q: v.Get("q"), Kind: v.Get("kind"), Limit: searchLimit}
	fail := func(name string) (directory.FindQuery, access.Permission, bool) {
		badParam(w, name)
		return directory.FindQuery{}, "", false
	}
	if fq.Kind != "" && !contains([]string{directory.KindFolder, directory.KindUser, directory.KindGroup, directory.KindClient}, fq.Kind) {
		return fail("kind")
	}
	if n := utf8.RuneCountInString(fq.Q); n > 100 || (fq.Kind == "" && n < 2) {
		return fail("q")
	}
	switch v.Get("inactive") {
	case "", "0":
	case "1":
		fq.Inactive = true
	default:
		return fail("inactive")
	}
	switch v.Get("awaiting") {
	case "", "0":
	case "1":
		// Only the users awaiting approval, whatever inactive says (self-signup Decision 15).
		if fq.Kind != directory.KindUser {
			return fail("awaiting")
		}
		fq.Awaiting = true
	default:
		return fail("awaiting")
	}
	p := access.Read
	if s := v.Get("permission"); s != "" {
		if p = access.Permission(s); !p.Valid() {
			return fail("permission")
		}
	}
	if fq.Kind == "" && (v.Has("after") || v.Has("limit")) {
		if !v.Has("after") {
			return fail("limit")
		}
		return fail("after")
	}
	if s := v.Get("after"); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			return fail("after")
		}
		fq.After = &id
	}
	if s := v.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 || n > 200 {
			return fail("limit")
		}
		fq.Limit = n
	}
	return fq, p, true
}

// search is GET /api/search (admin-ux design.md Decision 5): objects the caller holds a
// permission on (read by default), filtered in SQL by the caller's scope. Without kind a ranked
// mix of every kind, at most 50; with kind a page by the listing cursor, with the total.
func (h *handler) search(w http.ResponseWriter, r *http.Request, a adm) {
	fq, p, ok := findQuery(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	if s := r.URL.Query().Get("under"); s != "" {
		// A folder named in a query parameter: missing, unreadable or not a folder is 403 alike.
		id, err := uuid.Parse(s)
		if err != nil {
			badParam(w, "under")
			return
		}
		f, err := h.dir.Locate(ctx, id)
		if errors.Is(err, directory.ErrNotFound) {
			forbidden(w)
			return
		} else if err != nil {
			h.adminFail(w, r, err)
			return
		}
		if ok, err := h.usable(ctx, a, access.Read, id); err != nil {
			h.adminFail(w, r, err)
			return
		} else if !ok || f.Kind != directory.KindFolder {
			forbidden(w)
			return
		}
		fq.Under = f.Path
	}
	var err error
	if fq.Scope, err = h.access.Scope(ctx, a.id(), p); err != nil {
		h.adminFail(w, r, err)
		return
	}
	if fq.Kind == "" {
		items, err := h.dir.Search(ctx, fq)
		if err != nil {
			h.adminFail(w, r, err)
			return
		}
		out, err := h.listJSON(ctx, a, items)
		if err != nil {
			h.adminFail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": out})
		return
	}
	page, err := h.dir.Find(ctx, fq)
	if errors.Is(err, directory.ErrUnknownCursor) {
		badParam(w, "after")
		return
	} else if err != nil {
		h.adminFail(w, r, err)
		return
	}
	out, err := h.listJSON(ctx, a, page.Items)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "next": page.Next, "total": page.Total})
}

type eventOut struct {
	ID         uuid.UUID      `json:"id"`
	OccurredAt time.Time      `json:"occurred_at"`
	Actor      map[string]any `json:"actor"`
	Action     string         `json:"action"`
	Target     map[string]any `json:"target"`
	RelatedID  *uuid.UUID     `json:"related_id"`
	Detail     map[string]any `json:"detail"`
	// ClientAddr is shown to instance administrators only (sign-in-statistics Decision 8).
	ClientAddr *string `json:"client_addr,omitempty"`
}

// recordedName is the name an event's detail records for its target: the first of username,
// client_id, name, target.name and group.name; "" when it records none.
func recordedName(d map[string]any) string {
	for _, k := range []string{"username", "client_id", "name"} {
		if v, ok := d[k].(string); ok && v != "" {
			return v
		}
	}
	for _, k := range []string{"target", "group"} {
		if m, ok := d[k].(map[string]any); ok {
			if v, ok := m["name"].(string); ok && v != "" {
				return v
			}
		}
	}
	return ""
}

// auditQuery reads audit's parameters: object, before, limit (the page, 50 by default) and an
// RFC 3339 time range, since inclusive, until exclusive. It answers 400 itself.
func auditQuery(w http.ResponseWriter, r *http.Request) (directory.AuditQuery, bool) {
	v := r.URL.Query()
	q := directory.AuditQuery{Limit: 50}
	for name, dst := range map[string]**uuid.UUID{"object": &q.Object, "before": &q.Before} {
		if s := v.Get(name); s != "" {
			id, err := uuid.Parse(s)
			if err != nil {
				badParam(w, name)
				return q, false
			}
			*dst = &id
		}
	}
	if s := v.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 200 {
			badParam(w, "limit")
			return q, false
		}
		q.Limit = n
	}
	for name, dst := range map[string]**time.Time{"since": &q.Since, "until": &q.Until} {
		if s := v.Get(name); s != "" {
			t, err := time.Parse(time.RFC3339, s)
			if err != nil {
				badParam(w, name)
				return q, false
			}
			*dst = &t
		}
	}
	return q, true
}

// visibleEvents keeps the events of an object's trail the caller may see, each by its target: acl
// for acl.*, read for the rest; a gone target is unreadable. The whole trail (object nil) is
// shown whole.
func (h *handler) visibleEvents(ctx context.Context, a adm, object *uuid.UUID, evs []directory.AuditEvent) ([]directory.AuditEvent, error) {
	if object == nil {
		return evs, nil
	}
	paths := map[uuid.UUID]string{}
	var list []string
	for _, e := range evs {
		if _, done := paths[e.Target()]; done || e.TargetID == nil {
			continue
		}
		paths[e.Target()] = ""
		if o, err := h.dir.Locate(ctx, e.Target()); err == nil {
			paths[e.Target()] = o.Path
			list = append(list, o.Path)
		} else if !errors.Is(err, directory.ErrNotFound) {
			return nil, err
		}
	}
	perms, err := h.access.Effective(ctx, a.id(), list)
	if err != nil {
		return nil, err
	}
	var shown []directory.AuditEvent
	for _, e := range evs {
		p := paths[e.Target()]
		switch {
		case p == "":
		case strings.HasPrefix(e.Action, "acl."):
			if perms[p].Has(access.ACL) {
				shown = append(shown, e)
			}
		case perms[p].Has(access.Read):
			shown = append(shown, e)
		}
	}
	return shown, nil
}

// audit is GET /api/audit (design.md Decision 17): an object's events, each shown only when the
// caller may see its target, or the whole trail for a recursive administrator of the root.
func (h *handler) audit(w http.ResponseWriter, r *http.Request, a adm) {
	q, ok := auditQuery(w, r)
	if !ok {
		return
	}
	ctx, object, limit := r.Context(), q.Object, q.Limit
	// An instance administrator (admin recursively on the root folder) reads the whole trail and
	// the client addresses; any other caller reads an object's events without them.
	instance, err := h.access.CanRecursively(ctx, a.id(), access.Admin, directory.RootID)
	ok = instance
	if err == nil && object != nil {
		ok, err = h.usable(ctx, a, access.Read, *object)
	}
	if err != nil {
		h.adminFail(w, r, err)
		return
	} else if !ok {
		forbidden(w)
		return
	}
	// One event beyond the page tells whether another page follows, so the last page has no cursor.
	q.Limit = limit + 1
	evs, err := h.dir.Audit(ctx, q)
	if errors.Is(err, directory.ErrUnknownEvent) {
		badParam(w, "before")
		return
	} else if err != nil {
		h.adminFail(w, r, err)
		return
	}
	more := len(evs) > limit
	evs = evs[:min(len(evs), limit)]
	shown, err := h.visibleEvents(ctx, a, object, evs)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	var ids []uuid.UUID
	for _, e := range shown {
		if e.TargetID != nil {
			ids = append(ids, *e.TargetID)
		}
		if e.ActorID != nil {
			ids = append(ids, *e.ActorID)
		}
	}
	// Targets and actors as references (admin-ux Decision 13). A gone target keeps the name its
	// event recorded; an actor is a reference only as an existing user the caller can read, and
	// is marked deleted only in the whole trail, where the caller reads every existing user.
	rs, err := h.refsJSON(ctx, a, ids)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	items := []eventOut{}
	for _, e := range shown {
		var detail map[string]any
		_ = json.Unmarshal([]byte(e.Detail), &detail)
		// An event without a target (a failed sign-in for an unknown name) has none: null.
		var target map[string]any
		if e.TargetID != nil {
			var ok bool
			if target, ok = rs[*e.TargetID]; !ok {
				target = map[string]any{"id": e.TargetID, "kind": e.Kind(), "deleted": true, "permissions": []access.Permission{}}
				if n := recordedName(detail); n != "" {
					target["name"] = n
				}
			}
		}
		actor := map[string]any{"id": e.ActorID, "name": e.ActorName}
		if e.ActorID != nil {
			ref, ok := rs[*e.ActorID]
			switch {
			case ok && ref["kind"] == directory.KindUser && ref["path"] != nil:
				actor = ref
			case !ok && object == nil:
				actor["deleted"] = true
			}
		}
		out := eventOut{
			ID: e.ID, OccurredAt: e.OccurredAt, Actor: actor, Action: e.Action, Target: target,
			RelatedID: e.RelatedID, Detail: detail,
		}
		if instance {
			out.ClientAddr = e.ClientAddr
		}
		items = append(items, out)
	}
	var next *uuid.UUID
	if more {
		next = &evs[len(evs)-1].ID
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "next": next})
}
