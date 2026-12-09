package web

import (
	"context"
	"errors"
	"slices"
	"strings"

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
