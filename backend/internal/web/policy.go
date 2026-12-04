package web

import (
	"context"
	"net/http"
	"net/url"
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

// meetsDefault reports whether sess meets the default's sign-in policy, which governs the admin
// app, and whether that policy demands a passkey.
func (h *handler) meetsDefault(ctx context.Context, sess auth.Session) (meets, passkey bool, err error) {
	pol, err := h.dir.PolicyFor(ctx, directory.DefaultSettingsID)
	if err != nil {
		return false, false, err
	}
	return auth.Meets(sess.AMR, pol.MFA(), pol.RequirePasskey), pol.RequirePasskey, nil
}

// adminGateOneHost is the admin app's gate without IDP_ADMIN_URL: a session that meets the
// default's sign-in policy passes; one that does not goes back through /login when its user has
// a factor that would meet it, else gets a page pointing to the profile (Decision 8). The
// session is kept either way: the profile accepts it.
func (h *handler) adminGateOneHost(w http.ResponseWriter, r *http.Request) bool {
	st, err := h.lookup(w, r)
	if err != nil {
		h.fail(w, r, err)
		return false
	}
	back := "/login?return=" + strings.ReplaceAll(url.QueryEscape(r.URL.Path), "%2F", "/")
	if st.cur == nil {
		redirect(w, back)
		return false
	}
	meets, passkey, err := h.meetsDefault(r.Context(), st.cur.Session)
	if err != nil || meets {
		if err != nil {
			h.fail(w, r, err)
		}
		return err == nil
	}
	has, err := h.auth.HasFactor(r.Context(), st.cur.User.ID, passkey)
	if err != nil {
		h.fail(w, r, err)
		return false
	}
	if has {
		redirect(w, back)
		return false
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", csp)
	v := &view{st: st, Notice: "The administration requires two-step sign-in. Set up an authenticator app or a passkey in your profile.",
		Link: "/profile/security", LinkText: "Set up two-step sign-in"}
	if passkey {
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
