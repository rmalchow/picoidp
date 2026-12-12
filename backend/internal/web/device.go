package web

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/i18n"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
	"gitlab.rand0m.me/share/idp/backend/internal/oidc"
)

// The device flow's pages (device-code design.md Decision 6): /device takes the user code a device
// shows, /device/confirm asks the user to allow the device's sign-in. Every protocol decision is
// oidc's.

// deviceCookie binds a device authorization to the browser that entered its user code: 32 random
// bytes, as long as a code lives; the row stores only its hash.
const deviceCookie = "__Host-idp_device"

// deviceValue is the browser's device cookie, "" for none or one the idp did not make.
func deviceValue(r *http.Request) string {
	c, err := r.Cookie(deviceCookie)
	if err != nil {
		return ""
	}
	if b, err := base64.RawURLEncoding.DecodeString(c.Value); err != nil || len(b) != 32 {
		return ""
	}
	return c.Value
}

// browserHash is the hex SHA-256 of a device cookie's value, "" for none.
func browserHash(value string) string {
	if value == "" {
		return ""
	}
	h := sha256.Sum256([]byte(value))
	return hex.EncodeToString(h[:])
}

// deviceConfirmView is what the confirmation page shows and posts.
type deviceConfirmView struct {
	Client  string
	Rows    []consentRow
	ID      uuid.UUID
	Session uuid.UUID
	Scope   string // the effective scopes shown, space-separated
}

// deviceForm is GET /device: the entry form, prefilled from user_code (verification_uri_complete);
// nothing is looked up.
func (h *handler) deviceForm(w http.ResponseWriter, r *http.Request, st *state) {
	v := &view{st: st, picker: "/device"}
	if code, ok := oidc.NormUserCode(r.URL.Query().Get("user_code")); ok {
		v.DeviceCode = [2]string{code[:4], code[4:]}
	}
	h.render(w, r, http.StatusOK, "device", v)
}

// device is POST /device: a malformed entry is refused uncounted; a counted one that names no
// pending code is refused the same for every reason; a right one binds its authorization to this
// browser and goes on to the confirmation.
func (h *handler) device(w http.ResponseWriter, r *http.Request, st *state) {
	code, ok := oidc.NormUserCode(strings.Join(r.PostForm["code"], ""))
	if !ok {
		h.render(w, r, http.StatusBadRequest, "device", &view{st: st, picker: "/device", Error: i18n.MsgDeviceCodeMalformed, Field: "code"})
		return
	}
	addr := h.ip.of(r)
	if err := h.auth.DeviceCodeAttempt(addr); err != nil {
		var th *auth.ThrottledError
		if errors.As(err, &th) {
			h.throttledView(w, r, &view{st: st, picker: "/device"}, th.RetryAfter)
			return
		}
		h.fail(w, r, err)
		return
	}
	value := deviceValue(r)
	if value == "" {
		value = kek.Token()
	}
	id, ok, err := h.oidc.DeviceByUserCode(r.Context(), code, browserHash(value))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if !ok {
		h.render(w, r, http.StatusUnauthorized, "device", &view{st: st, picker: "/device", Error: i18n.MsgDeviceCodeWrong, Field: "code"})
		return
	}
	h.auth.DeviceCodeRight(addr)
	cookie(w, deviceCookie, value, int(oidc.DeviceTTL.Seconds()), http.SameSiteLaxMode)
	redirect(w, oidc.DeviceTarget(id))
}

// deviceSessionFor is the session lookup of the confirmation: the browser's session for the
// device's client, shown in the top bar, the confirmation the return target.
func (h *handler) deviceSessionFor(r *http.Request, st *state, id uuid.UUID) func(app string) (*auth.Session, error) {
	return func(app string) (*auth.Session, error) {
		cur, err := h.auth.Session(r.Context(), st.cookie, app)
		if err != nil {
			return nil, err
		}
		st.app, st.cur, st.ret = app, cur, oidc.DeviceTarget(id)
		if cur == nil {
			return nil, nil
		}
		return &cur.Session, nil
	}
}

// deviceConfirmForm is GET /device/confirm?id=….
func (h *handler) deviceConfirmForm(w http.ResponseWriter, r *http.Request, st *state) {
	id, err := uuid.Parse(r.URL.Query().Get("id"))
	if err != nil {
		redirect(w, "/device")
		return
	}
	res, err := h.oidc.Device(r.Context(), id, browserHash(deviceValue(r)), h.deviceSessionFor(r, st, id))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.answerDevice(w, r, st, id, res)
}

// deviceConfirm is POST /device/confirm, the confirmation's Deny or Allow.
func (h *handler) deviceConfirm(w http.ResponseWriter, r *http.Request, st *state) {
	id, err := uuid.Parse(r.PostForm.Get("id"))
	if err != nil {
		redirect(w, "/device")
		return
	}
	shown, _ := uuid.Parse(r.PostForm.Get("session"))
	res, err := h.oidc.DeviceAnswer(r.Context(), id, browserHash(deviceValue(r)), csrfOK(r, st.cookie), h.deviceSessionFor(r, st, id),
		shown, strings.Fields(r.PostForm.Get("scope")), r.PostForm.Get("answer") == "allow")
	switch {
	case errors.Is(err, oidc.ErrConsentForm):
		h.render(w, r, http.StatusForbidden, "notice", &view{st: st, Notice: i18n.MsgFormExpired, picker: oidc.DeviceTarget(id)})
	case err != nil:
		h.fail(w, r, err)
	default:
		h.answerDevice(w, r, st, id, res)
	}
}

// answerDevice renders a decision about a device confirmation. A page after the authorization was
// decided, or is gone, has its picker lead to /device; an undecided one back to the confirmation.
func (h *handler) answerDevice(w http.ResponseWriter, r *http.Request, st *state, id uuid.UUID, res oidc.DeviceResult) {
	back := oidc.DeviceTarget(id)
	switch res.Outcome {
	case oidc.DeviceElsewhere:
		redirect(w, "/device")
	case oidc.DeviceRetry:
		redirect(w, back)
	case oidc.DeviceGone:
		h.render(w, r, http.StatusBadRequest, "notice", &view{st: st, Notice: i18n.MsgDeviceExpired, picker: "/device"})
	case oidc.DeviceUnmeetable:
		h.render(w, r, http.StatusForbidden, "notice", &view{st: st, Notice: i18n.M(i18n.MsgDeviceUnmeetable, "app", res.ClientName), picker: back})
	case oidc.DeviceDone:
		h.render(w, r, http.StatusOK, "notice", &view{st: st, Notice: i18n.MsgDeviceDone, picker: "/device"})
	case oidc.DeviceCancelled:
		h.render(w, r, http.StatusOK, "notice", &view{st: st, Notice: i18n.MsgDeviceCancelled, picker: "/device"})
	case oidc.DeviceConfirm:
		dv := &deviceConfirmView{Client: res.ClientName, ID: id, Session: res.Session, Scope: strings.Join(res.Scopes, " ")}
		for _, sc := range res.Scopes {
			if row, ok := consentRows[sc]; ok {
				dv.Rows = append(dv.Rows, row)
			}
		}
		h.render(w, r, http.StatusOK, "device-confirm", &view{st: st, Device: dv, picker: back})
	default: // DeviceJudged: sign-in, step-up, enrolment or the gate, as for an authorization request
		h.answerAuthorization(w, r, st, res.Result)
	}
}

// deviceTargetID is the device authorization a return target /device/confirm?id=… names.
func deviceTargetID(ret string) (uuid.UUID, bool) {
	u, err := url.Parse(ret)
	if err != nil || u.Path != "/device/confirm" || u.Host != "" || u.Scheme != "" {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(u.Query().Get("id"))
	return id, err == nil
}

// returnClient is the client a return target continues (device-code design.md Decision 6): an
// authorization request's (q its query; the built-in admin client by its client id), or a device
// confirmation's while its authorization exists and has not expired (q nil). ok is false for any
// other target, an unknown client's included.
func (h *handler) returnClient(ctx context.Context, ret string) (c directory.Client, q url.Values, ok bool, err error) {
	if q, isReq := authorizeQuery(ret); isReq {
		slug := q.Get("client_id")
		switch {
		case slug == "" || len(q["client_id"]) > 1:
			return c, nil, false, nil
		case slug == oidc.AdminClientSlug:
			return directory.Client{ID: directory.AdminClientID, Slug: oidc.AdminClientSlug, Name: oidc.AdminClientName}, q, true, nil
		}
		c, err := h.dir.ClientBySlug(ctx, slug)
		if errors.Is(err, directory.ErrNotFound) {
			return c, nil, false, nil
		}
		return c, q, err == nil, err
	}
	id, isDevice := deviceTargetID(ret)
	if !isDevice || h.oidc == nil {
		return c, nil, false, nil
	}
	c, ok, err = h.oidc.DeviceClient(ctx, id)
	return c, nil, ok, err
}

// returnSlug is the client id of the client a return target continues, "" for none: read from an
// authorization request without a look-up, a device confirmation's looked up (an error is logged
// and taken as none: the page is served in the default theme).
func (h *handler) returnSlug(ctx context.Context, ret string) string {
	if _, isReq := authorizeQuery(ret); isReq {
		return authorizeClient(ret)
	}
	if _, isDevice := deviceTargetID(ret); !isDevice {
		return ""
	}
	c, _, ok, err := h.returnClient(ctx, ret)
	if err != nil {
		h.log.ErrorContext(ctx, "client not read", "error", err)
	}
	if !ok {
		return ""
	}
	return c.Slug
}
