package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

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
	// Each root with the folders above it, from the root down ([] for the root folder), as
	// objectOf gives them: all of them, since read extends upwards (read-upwards Decision 6).
	roots, err := h.objectsOf(ctx, a, items)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	brand, err := h.brand(ctx)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"brand": brand,
		"user": map[string]any{
			"id": a.user.ID, "username": a.user.Username, "display_name": a.user.DisplayName,
			"avatar_url": avatarURL(a.user.ID, digest),
		},
		"roots":       roots,
		"profile_url": h.baseURL + "/profile/",
		"version":     h.version,
		"build_date":  h.buildDate,
		"language":    h.appLang(r),
	})
}

// patchAdminSession is PATCH /api/session: the caller's language chosen in the admin app, {"language":
// "de"}, stored as the user's and kept as this host's pick (i18n-admin design.md Decision 2,
// language-pick design.md); 204.
func (h *handler) patchAdminSession(w http.ResponseWriter, r *http.Request, a adm) {
	var in struct {
		Language string `json:"language"`
	}
	if !decode(w, r, &in) {
		return
	}
	if h.setLanguage(w, r, a.id(), in.Language, "language") {
		w.WriteHeader(http.StatusNoContent)
	}
}

func (h *handler) getObject(w http.ResponseWriter, r *http.Request, a adm) {
	obj, _, ok := h.target(w, r, a, "id")
	if !ok {
		return
	}
	h.writeObject(w, r, a, obj.ID, http.StatusOK, nil)
}

// The bodies of PATCH, per kind; a field of another kind is unknown and refused (Decision 11).
type (
	folderIn struct {
		Name        *string `json:"name"`
		Description *string `json:"description"`
	}
	userIn struct {
		Username    *string             `json:"username"`
		Email       *string             `json:"email"`
		DisplayName *string             `json:"display_name"`
		GivenName   *string             `json:"given_name"`
		FamilyName  *string             `json:"family_name"`
		Enabled     *bool               `json:"enabled"`
		ExpiresAt   optional[time.Time] `json:"expires_at"`
	}
	groupIn struct {
		Name        *string `json:"name"`
		Description *string `json:"description"`
	}
	clientIn struct {
		ClientID        *string   `json:"client_id"`
		DisplayName     *string   `json:"display_name"`
		Confidential    *bool     `json:"confidential"`
		RedirectURIs    *[]string `json:"redirect_uris"`
		PostLogoutURIs  *[]string `json:"post_logout_redirect_uris"`
		GrantTypes      *[]string `json:"grant_types"`
		LaunchURL       *string   `json:"launch_url"`
		SendGroups      *bool     `json:"send_groups"`
		GroupsFormat    *string   `json:"groups_format"`
		AskEveryTime    *bool     `json:"ask_every_time"`
		ImplicitConsent *bool     `json:"implicit_consent"`
		RequirePKCE     *bool     `json:"require_pkce"`
		Logo            *string   `json:"logo"`
		// The client's sign-in requirement (sign-in-requirement design.md Decision 4).
		RequireSecondFactor     *bool     `json:"require_second_factor"`
		SecondFactorMethods     *[]string `json:"second_factor_methods"`
		RequireUserVerification *bool     `json:"require_user_verification"`
		RefusePasskeyAlone      *bool     `json:"refuse_passkey_alone"`
		RefuseMailFallback      *bool     `json:"refuse_mail_fallback"`
	}
)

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
		var in folderIn
		if !decode(w, r, &in) || !need(w, set, access.Write) {
			return
		}
		_, err = h.dir.UpdateFolder(ctx, actor, obj.ID, directory.FolderPatch{Name: in.Name, Description: in.Description})
	case directory.KindUser:
		var in userIn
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
		if _, err = h.dir.UpdateUser(ctx, actor, obj.ID, p); err == nil && p.Email != nil {
			h.auth.SendEmailChanged(u) // to the old address
		}
	case directory.KindGroup:
		var in groupIn
		if !decode(w, r, &in) || !need(w, set, access.Write) {
			return
		}
		_, err = h.dir.UpdateGroup(ctx, actor, obj.ID, directory.GroupPatch{Name: in.Name, Description: in.Description})
	case directory.KindClient:
		var in clientIn
		if !decode(w, r, &in) || !need(w, set, access.Write) {
			return
		}
		_, err = h.dir.UpdateClient(ctx, actor, obj.ID, directory.ClientPatch{
			Slug: in.ClientID, Confidential: in.Confidential, Name: in.DisplayName,
			RedirectURIs: in.RedirectURIs, PostLogoutURIs: in.PostLogoutURIs, GrantTypes: in.GrantTypes,
			LaunchURL: in.LaunchURL, SendGroups: in.SendGroups, GroupsFormat: in.GroupsFormat, Logo: in.Logo,
			AskEveryTime: in.AskEveryTime, ImplicitConsent: in.ImplicitConsent, RequirePKCE: in.RequirePKCE,
			RequireSecondFactor: in.RequireSecondFactor, SecondFactorMethods: in.SecondFactorMethods,
			RequireUserVerification: in.RequireUserVerification, RefusePasskeyAlone: in.RefusePasskeyAlone,
			RefuseMailFallback: in.RefuseMailFallback,
		})
		if err != nil {
			h.adminFail(w, r, err)
			return
		}
	}
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	h.writeObject(w, r, a, obj.ID, http.StatusOK, nil)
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
			id    uuid.UUID
			extra map[string]any
			err   error
		)
		switch kind {
		case directory.KindFolder:
			var in folderIn
			if !decode(w, r, &in) || !need(w, set, access.Create) {
				return
			}
			var f directory.Folder
			f, err = h.dir.CreateFolderWithDescription(ctx, actor, folder.ID, val(in.Name), val(in.Description))
			id = f.ID
		case directory.KindUser:
			var in userIn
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
			var in groupIn
			if !decode(w, r, &in) || !need(w, set, access.Create) {
				return
			}
			var g directory.Group
			g, err = h.dir.CreateGroup(ctx, actor, folder.ID, val(in.Name), val(in.Description))
			id = g.ID
		case directory.KindClient:
			var in clientIn
			if !decode(w, r, &in) || !need(w, set, access.Create) {
				return
			}
			var c directory.Client
			var secret string
			c, secret, err = h.dir.CreateClient(ctx, actor, folder.ID, directory.ClientInput{
				Slug: val(in.ClientID), Name: val(in.DisplayName), Confidential: val(in.Confidential),
				RedirectURIs: val(in.RedirectURIs), PostLogoutURIs: val(in.PostLogoutURIs),
				GrantTypes: val(in.GrantTypes), LaunchURL: val(in.LaunchURL), SendGroups: in.SendGroups,
				GroupsFormat: val(in.GroupsFormat), AskEveryTime: in.AskEveryTime, ImplicitConsent: in.ImplicitConsent, RequirePKCE: in.RequirePKCE, Logo: val(in.Logo),
				RequireSecondFactor: val(in.RequireSecondFactor), SecondFactorMethods: val(in.SecondFactorMethods),
				RequireUserVerification: val(in.RequireUserVerification), RefusePasskeyAlone: val(in.RefusePasskeyAlone),
				RefuseMailFallback: val(in.RefuseMailFallback),
			})
			id = c.ID
			if secret != "" {
				extra = map[string]any{"secret": secret}
			}
		}
		if err != nil {
			h.adminFail(w, r, err)
			return
		}
		h.writeObject(w, r, a, id, http.StatusCreated, extra)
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
	h.writeObject(w, r, a, obj.ID, http.StatusOK, nil)
}

// objectQuery reads search's parameters (object-query design.md Decision 16); it answers 400
// (malformed, out of range, given twice) and 403 (a named object missing, unreadable or of the
// wrong kind) itself. The permission is read unless the query names another. scope is the path of
// the folder that parent or under confines the listing to, "" for none.
func (h *handler) objectQuery(w http.ResponseWriter, r *http.Request, a adm) (q directory.ObjectQuery, p access.Permission, scope string, ok bool) {
	v := r.URL.Query()
	fail := func(name string) (directory.ObjectQuery, access.Permission, string, bool) {
		badParam(w, name)
		return directory.ObjectQuery{}, "", "", false
	}
	no := func() (directory.ObjectQuery, access.Permission, string, bool) {
		return directory.ObjectQuery{}, "", "", false
	}
	if !single(w, v, "kind", "id") {
		return no()
	}
	if q.Kinds, ok = kindsParam(w, v); !ok {
		return no()
	}
	if len(v["id"]) > 100 {
		return fail("id")
	}
	for _, s := range v["id"] {
		id, err := uuid.Parse(s)
		if err != nil {
			return fail("id")
		}
		q.IDs = append(q.IDs, id)
	}
	if q.Q, ok = textParam(w, v); !ok {
		return no()
	}
	var inactive, awaiting bool
	if !flagParam(w, v, "inactive", &inactive) || !flagParam(w, v, "awaiting", &awaiting) {
		return no()
	}
	switch {
	case awaiting: // wins over inactive (Decision 9)
		q.Users = directory.UsersAwaiting
	case inactive:
		q.Users = directory.UsersAll
	default:
		q.Users = directory.UsersActive
	}
	p = access.Read
	if s := v.Get("permission"); s != "" {
		if p = access.Permission(s); !p.Valid() {
			return fail("permission")
		}
	}
	if q.After, q.Limit, ok = pageParams(w, v, 0); !ok {
		return no()
	}
	// The named objects: each must exist, be readable and be of the parameter's kind, else 403 alike.
	ctx := r.Context()
	for _, n := range []struct {
		name, kind string
		set        func(directory.Object)
	}{
		{"under", directory.KindFolder, func(o directory.Object) { q.Under = o.Path }},
		{"parent", directory.KindFolder, func(o directory.Object) { q.Parent, scope = &o.ID, o.Path }},
		{"member_of", directory.KindGroup, func(o directory.Object) { q.MemberOf = &o.ID }},
		{"member", directory.KindUser, func(o directory.Object) { q.Member = &o.ID }},
		{"principal_of", directory.KindClient, func(o directory.Object) { q.PrincipalOf = &o.ID }},
	} {
		s := v.Get(n.name)
		if s == "" {
			continue
		}
		id, err := uuid.Parse(s)
		if err != nil {
			return fail(n.name)
		}
		o, err := h.dir.Locate(ctx, id)
		if errors.Is(err, directory.ErrNotFound) {
			forbidden(w)
			return no()
		} else if err != nil {
			h.adminFail(w, r, err)
			return no()
		}
		if ok, err := h.access.Can(ctx, a.id(), access.Read, id); err != nil {
			h.adminFail(w, r, err)
			return no()
		} else if !ok || o.Kind != n.kind {
			forbidden(w)
			return no()
		}
		n.set(o)
	}
	if scope == "" {
		scope = q.Under
	}
	return q, p, scope, true
}

// search is GET /api/search (object-query design.md Decision 16): a page of the objects the
// caller holds a permission on (read by default), every filter mixable, the access condition in
// SQL; always {items, next, total}.
func (h *handler) search(w http.ResponseWriter, r *http.Request, a adm) {
	q, p, scope, ok := h.objectQuery(w, r, a)
	if !ok {
		return
	}
	ctx := r.Context()
	g, err := h.access.Grants(ctx, a.id())
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	q.Allowed = g.Scoped(p, false, scope)
	page, err := h.dir.Find(ctx, q)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	out, err := h.rowsOf(ctx, a, page.Items)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	writePage(w, out, page.Next, page.Total)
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
	for name, dst := range map[string]**uuid.UUID{"object": &q.Object, "actor": &q.Actor, "before": &q.Before} {
		if s := v.Get(name); s != "" {
			id, err := uuid.Parse(s)
			if err != nil {
				badParam(w, name)
				return q, false
			}
			*dst = &id
		}
	}
	if s := v.Get("action"); s != "" {
		if !directory.ValidAuditAction(s) {
			badParam(w, "action")
			return q, false
		}
		q.Action = s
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

// auditActions lists every action an audit event is recorded with (directory.AuditActions), for the
// admin app's action filter. Any admin caller may read it; it names no data.
func (h *handler) auditActions(w http.ResponseWriter, r *http.Request, _ adm) {
	writeJSON(w, http.StatusOK, map[string][]string{"actions": directory.AuditActions})
}

// visibleEvents keeps the events of an object's trail the caller may see: those whose target it
// holds admin on (admin implies acl, so ACL events alike); a gone target or none is not shown.
// The whole trail (object nil) is shown whole: its reader holds admin recursively on the root.
func (h *handler) visibleEvents(ctx context.Context, a adm, object *uuid.UUID, evs []directory.AuditEvent) ([]directory.AuditEvent, error) {
	if object == nil {
		return evs, nil
	}
	var ids []uuid.UUID
	for _, e := range evs {
		if e.TargetID != nil && !slices.Contains(ids, *e.TargetID) {
			ids = append(ids, *e.TargetID)
		}
	}
	paths, err := h.dir.Paths(ctx, ids)
	if err != nil {
		return nil, err
	}
	list := make([]string, 0, len(paths))
	for _, id := range ids {
		if p, ok := paths[id]; ok {
			list = append(list, p)
		}
	}
	perms, err := h.access.Effective(ctx, a.id(), list)
	if err != nil {
		return nil, err
	}
	var shown []directory.AuditEvent
	for _, e := range evs {
		if p := paths[e.Target()]; p != "" && perms[p].Has(access.Admin) {
			shown = append(shown, e)
		}
	}
	return shown, nil
}

// audit is GET /api/audit (design.md Decision 17, audit-admin-only): an object's events for an
// admin of it, each shown only when the caller holds admin on its target, or the whole trail for a
// recursive administrator of the root.
func (h *handler) audit(w http.ResponseWriter, r *http.Request, a adm) {
	q, ok := auditQuery(w, r)
	if !ok {
		return
	}
	ctx, object, limit := r.Context(), q.Object, q.Limit
	// An instance administrator (admin recursively on the root folder) reads the whole trail and
	// the client addresses; any other caller reads, as an admin of the object, its events without them.
	instance, err := h.access.CanRecursively(ctx, a.id(), access.Admin, directory.RootID)
	ok = instance
	if err == nil && object != nil {
		ok, err = h.access.Can(ctx, a.id(), access.Admin, *object)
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
	rs, err := h.refsOf(ctx, a, ids)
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
