package web

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/oidc"
)

// requirementOf is the effective requirement of a return target (sign-in-requirement design.md
// Decision 4): for an authorization request its client's, the admin app's for the built-in admin
// client, with mfa when its acr_values names it; for anything else, My profile included, the
// server's setting itself. An unknown client gets the server's setting: the authorization
// endpoint refuses it anyway. The admin app is entered by the built-in admin client's
// authorization request, in both layouts (admin-session design.md), never by a path of its own.
func (h *handler) requirementOf(ctx context.Context, ret string) (directory.Requirement, error) {
	pol, err := h.dir.Policy(ctx)
	if err != nil {
		return directory.Requirement{}, err
	}
	q, ok := authorizeQuery(ret)
	if !ok || q.Get("client_id") == "" {
		return pol.Floor(), nil
	}
	var req directory.Requirement
	switch slug := q.Get("client_id"); {
	case slug == oidc.AdminClientSlug:
		req = pol.Admin()
	default:
		c, err := h.dir.ClientBySlug(ctx, slug)
		switch {
		case errors.Is(err, directory.ErrNotFound):
			return pol.Floor(), nil
		case err != nil:
			return directory.Requirement{}, err
		}
		req = pol.For(c.Req)
	}
	if slices.Contains(strings.Fields(q.Get("acr_values")), "mfa") {
		req = req.WithMFA()
	}
	return req, nil
}

// appOf is the application of a return target (per-app-sign-ins design.md Decision 5): for an
// authorization request of a known client that client's object id, directory.AdminClientID for
// the built-in admin client; My profile (auth.AppProfile) for every other target, an unknown
// client's request included, which the authorization endpoint refuses before it ever sends a
// browser to sign in.
func (h *handler) appOf(ctx context.Context, ret string) (string, error) {
	q, ok := authorizeQuery(ret)
	if !ok || q.Get("client_id") == "" || len(q["client_id"]) > 1 {
		return auth.AppProfile, nil
	}
	if slug := q.Get("client_id"); slug == oidc.AdminClientSlug {
		return directory.AdminClientID.String(), nil
	}
	c, err := h.dir.ClientBySlug(ctx, q.Get("client_id"))
	switch {
	case errors.Is(err, directory.ErrNotFound):
		return auth.AppProfile, nil
	case err != nil:
		return "", err
	}
	return c.ID.String(), nil
}

// appName is the application's name as the pages and My profile show it: "My profile", the
// built-in admin client's display name ("Administration"), or the client's display name; "" for
// a client that no longer exists.
func (h *handler) appName(ctx context.Context, app string) (string, error) {
	switch app {
	case auth.AppProfile:
		return "My profile", nil
	case directory.AdminClientID.String():
		return oidc.AdminClientName, nil
	}
	id, err := uuid.Parse(app)
	if err != nil {
		return "", nil
	}
	c, err := h.dir.Client(ctx, id)
	if errors.Is(err, directory.ErrNotFound) {
		return "", nil
	}
	return c.Name, err
}
