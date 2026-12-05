package web

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// adminPath reports a path of the admin app: /admin or below.
func adminPath(ret string) bool {
	u, err := url.Parse(ret)
	return err == nil && u.Host == "" && u.Scheme == "" && (u.Path == "/admin" || strings.HasPrefix(u.Path, "/admin/"))
}

// returnPolicy is the sign-in policy that governs a return target (sign-in-policy design.md
// Decision 6): an authorization request's client's, the default's for the admin app on this host,
// and none (governed false, no query) for anything else.
func (h *handler) returnPolicy(ctx context.Context, ret string) (pol directory.SignInPolicy, governed bool, err error) {
	if id := authorizeClient(ret); id != "" {
		pol, err = h.dir.PolicyBySlug(ctx, id)
		return pol, true, err
	}
	if h.adminURL == "" && adminPath(ret) {
		pol, err = h.dir.PolicyFor(ctx, directory.DefaultSettingsID)
		return pol, true, err
	}
	return pol, false, nil
}

// passkeyPolicy is the sign-in policy whose passkey uses govern a ceremony for ret: ret's
// governing policy, the default's where none governs (passkey-matrix design.md Decision 5).
func (h *handler) passkeyPolicy(ctx context.Context, ret string) (directory.SignInPolicy, error) {
	pol, governed, err := h.returnPolicy(ctx, ret)
	if err != nil || governed {
		return pol, err
	}
	return h.dir.PolicyFor(ctx, directory.DefaultSettingsID)
}

// demand is what ret demands of a session (passkey-matrix design.md Decision 8): its governing
// policy's demands and, for an authorization request with acr_values=mfa, a second factor;
// governed is false where no policy governs ret.
func (h *handler) demand(ctx context.Context, ret string) (d auth.Demand, governed bool, err error) {
	d.Policy, governed, err = h.returnPolicy(ctx, ret)
	if err != nil || !governed {
		return d, governed, err
	}
	if authorizeClient(ret) != "" {
		if u, err := url.Parse(ret); err == nil {
			d.MFA = slices.Contains(strings.Fields(u.Query().Get("acr_values")), "mfa")
		}
	}
	return d, true, nil
}

// passkeyDemand is the demand of ret for the passwordless sign-in (passkey-signin-mfa design.md
// Decision 1): ret's demand where a policy governs it; else the default's passkey uses with
// nothing required (passkey-matrix design.md Decision 5: My profile is exempt from Require MFA),
// so that only the first factor counts.
func (h *handler) passkeyDemand(ctx context.Context, ret string) (auth.Demand, error) {
	d, governed, err := h.demand(ctx, ret)
	if err != nil || governed {
		return d, err
	}
	pol, err := h.dir.PolicyFor(ctx, directory.DefaultSettingsID)
	pol.RequireMFA, pol.RequirePasskey = false, false
	return auth.Demand{Policy: pol}, err
}

// shortfall is the notice of the sign-in page for a session without the password that falls
// short of what ret demands (passkey-signin-mfa design.md Decision 4); "" when there is none.
func (h *handler) shortfall(ctx context.Context, cur *auth.Current, ret string) (string, error) {
	if cur == nil || auth.HasPassword(cur.Session.AMR) {
		return "", nil
	}
	d, governed, err := h.demand(ctx, ret)
	if err != nil || !governed || d.Met(cur.Session) {
		return "", err
	}
	if d.TwoFactors() {
		for _, k := range directory.ParseKinds(cur.Session.Passkeys) {
			if d.Policy.Use(k.WithUV()) == directory.UseSignIn {
				return requirer(ret) + msgShortUV, nil
			}
		}
	}
	return requirer(ret) + msgShortAlone, nil
}

// profileSession reports whether cur may use My profile: its first factor counts under the
// default's passkey uses (passkey-matrix design.md Decision 5). A session holding the password
// always may, without a query.
func (h *handler) profileSession(ctx context.Context, cur *auth.Current) (bool, error) {
	if auth.HasPassword(cur.Session.AMR) {
		return true, nil
	}
	pol, err := h.dir.PolicyFor(ctx, directory.DefaultSettingsID)
	return err == nil && auth.FirstFactor(cur.Session.AMR, cur.Session.Passkeys, pol), err
}

// adminGateOneHost is the admin app's gate without IDP_ADMIN_URL: a session that meets the
// default's sign-in policy passes; one that does not goes to the step-up when it holds the
// password and its user has a factor that would meet it, back through /login when it does not
// hold the password, and else gets a page pointing to the profile (sign-in-policy design.md
// Decision 8, passkey-matrix design.md Decision 8). The session is kept either way.
func (h *handler) adminGateOneHost(w http.ResponseWriter, r *http.Request) bool {
	st, err := h.lookup(w, r)
	if err != nil {
		h.fail(w, r, err)
		return false
	}
	path := strings.ReplaceAll(url.QueryEscape(r.URL.Path), "%2F", "/")
	if st.cur == nil {
		redirect(w, "/login?return="+path)
		return false
	}
	pol, err := h.dir.PolicyFor(r.Context(), directory.DefaultSettingsID)
	if err != nil {
		h.fail(w, r, err)
		return false
	}
	if auth.Meets(st.cur.Session.AMR, st.cur.Session.Passkeys, pol, false) {
		return true
	}
	if !auth.HasPassword(st.cur.Session.AMR) {
		redirect(w, "/login?return="+path)
		return false
	}
	has, err := h.auth.HasFactor(r.Context(), st.cur.User.ID, pol, pol.RequirePasskey)
	if err != nil {
		h.fail(w, r, err)
		return false
	}
	if has {
		redirect(w, "/login/mfa?return="+path)
		return false
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", csp)
	v := &view{st: st, Notice: "The administration requires two-step sign-in. Set up an authenticator app or a passkey in your profile.",
		Link: "/profile/security", LinkText: "Set up two-step sign-in"}
	if pol.RequirePasskey {
		v.Notice, v.LinkText = "The administration requires a passkey. Add a passkey in your profile.", "Add a passkey"
	}
	h.render(w, r, http.StatusForbidden, "notice", v)
	return false
}

// mfaCancel is GET /login/mfa/cancel, the way out of a passkey-only second-factor step: the
// pending sign-in ends and the profile's sign-in, which every factor completes, starts.
func (h *handler) mfaCancel(w http.ResponseWriter, _ *http.Request, _ *state) {
	clearPending(w)
	redirect(w, "/login?return=/profile/security")
}
