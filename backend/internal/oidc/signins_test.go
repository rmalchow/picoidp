package oidc

import (
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// approvedDevice allows a device authorization of c for scope in sess and exchanges its code: the
// device sign-in's first tokens, with the refresh token that starts it.
func (f *fx) approvedDevice(c directory.Client, sess *auth.Session, scope string) (started, string) {
	f.t.Helper()
	d := f.start(c, scope)
	page := f.confirm(d, sess)
	if o := f.answerDevice(d, sess, page, true); o != DeviceDone {
		f.t.Fatalf("allow: %v", o)
	}
	tok, err := f.poll(c, d)
	if err != nil || tok.RefreshToken == "" {
		f.t.Fatalf("exchange: %+v %v", tok, err)
	}
	return d, tok.RefreshToken
}

// renew refreshes with the refresh token rt of client c and returns the token that replaces it.
func (f *fx) renew(c directory.Client, rt string) (string, error) {
	tok, err := f.s.token(ctx, c, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {rt}})
	return tok.RefreshToken, err
}

// TestDeviceSignInOutlivesSessionEnd: a device sign-in with offline_access survives the end of the
// session it was allowed in, while a device sign-in without it ends with the session (device-grants-
// outlive-sessions Decisions 1 and 6).
func TestDeviceSignInOutlivesSessionEnd(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		kc := f.kubectl("kubectl")
		_, sess := f.login("")
		_, rt := f.approvedDevice(kc, sess, "openid offline_access")
		_, rtOnline := f.approvedDevice(kc, sess, "openid")

		if err := f.s.EndSession(ctx, f.alice.ID, sess.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := f.renew(kc, rt); err != nil {
			t.Errorf("device sign-in with offline_access after the sign-out: %v", err)
		}
		if _, err := f.renew(kc, rtOnline); err == nil {
			t.Errorf("device sign-in without offline_access must end with its session")
		}
	})
}

// TestDeviceSignInLifetimes: unused for the idle limit it ends; used every 80 days it lives on until
// the maximum from its first exchange; the limits are the settings (SetDeviceLifetimes).
func TestDeviceSignInLifetimes(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		kc := f.kubectl("kubectl")
		_, sess := f.login("")
		day := 24 * time.Hour

		// Refreshed on day 80, then unused for 91 days: the idle limit of 90 days has passed.
		_, rt := f.approvedDevice(kc, sess, "openid offline_access")
		*f.clock = f.clock.Add(80 * day)
		rt, err := f.renew(kc, rt)
		if err != nil {
			t.Fatalf("refresh on day 80: %v", err)
		}
		*f.clock = f.clock.Add(91 * day)
		if _, err := f.renew(kc, rt); err == nil {
			t.Errorf("refresh 91 days after the last use must be refused")
		}

		// Used every 80 days: the maximum of 365 days from the exchange ends it on day 366.
		_, rt = f.approvedDevice(kc, sess, "openid offline_access")
		for range 4 {
			*f.clock = f.clock.Add(80 * day)
			if rt, err = f.renew(kc, rt); err != nil {
				t.Fatalf("refresh every 80 days: %v", err)
			}
		}
		*f.clock = f.clock.Add(46 * day)
		if _, err := f.renew(kc, rt); err == nil {
			t.Errorf("refresh after the maximum must be refused")
		}

		// A shortened idle limit applies to a sign-in made before it: unused for 20 days, limit 10.
		f.s.SetDeviceLifetimes(10*day, 365*day)
		_, rt = f.approvedDevice(kc, sess, "openid offline_access")
		*f.clock = f.clock.Add(20 * day)
		if _, err := f.renew(kc, rt); err == nil {
			t.Errorf("a shortened idle limit must end a sign-in unused for 20 days")
		}
	})
}

// TestDeviceSignInsOwnList: the caller lists her device sign-ins with their references and ends one
// by its reference; another reference or another person's changes nothing.
func TestDeviceSignInsOwnList(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		kc := f.kubectl("kubectl")
		_, sess := f.login("")
		_, rt := f.approvedDevice(kc, sess, "openid offline_access")
		_, rtOnline := f.approvedDevice(kc, sess, "openid")

		list, err := f.s.DeviceSignIns(ctx, f.alice.ID)
		if err != nil || len(list) != 1 || list[0].Client != "kubectl" || list[0].Ref == "" || !list[0].Device {
			t.Fatalf("list: %+v %v", list, err)
		}
		if ok, err := f.s.EndDeviceSignIn(ctx, f.alice.ID, "not-a-reference"); err != nil || ok {
			t.Errorf("unknown reference: %v %v", ok, err)
		}
		if ok, err := f.s.EndDeviceSignIn(ctx, uuid.New(), list[0].Ref); err != nil || ok {
			t.Errorf("another person's reference: %v %v", ok, err)
		}
		if rt, err = f.renew(kc, rt); err != nil {
			t.Fatalf("unchanged by the others: %v", err)
		}
		if ok, err := f.s.EndDeviceSignIn(ctx, f.alice.ID, list[0].Ref); err != nil || !ok {
			t.Fatalf("end: %v %v", ok, err)
		}
		if _, err := f.renew(kc, rt); err == nil {
			t.Errorf("an ended device sign-in refreshes no more")
		}
		// The sign-in without offline_access is not in the list and the list does not end it.
		if _, err := f.renew(kc, rtOnline); err != nil {
			t.Errorf("online sign-in: %v", err)
		}
	})
}

// TestAdminRevokeDevices: the administrator ends every device sign-in of a person at once, counted per
// client, with one audit entry; the person's sessions stay.
func TestAdminRevokeDevices(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		kc := f.kubectl("kubectl")
		pc := f.kubectl("picogit")
		_, sess := f.login("")
		_, rtKc := f.approvedDevice(kc, sess, "openid offline_access")
		_, rtPc := f.approvedDevice(pc, sess, "openid offline_access")
		_, rtPc2 := f.approvedDevice(pc, sess, "openid offline_access")

		admin := directory.Actor{ID: f.alice.ID, Name: f.alice.Username}
		res, err := f.s.AdminRevokeDevices(ctx, admin, f.alice.ID)
		if err != nil {
			t.Fatal(err)
		}
		if res.Total != 3 {
			t.Fatalf("total %d, want 3: %+v", res.Total, res)
		}
		counts := map[string]int{}
		for _, c := range res.Clients {
			counts[c.Client] = c.Count
		}
		if counts["kubectl"] != 1 || counts["picogit"] != 2 {
			t.Errorf("counts by client: %+v", res.Clients)
		}
		if _, err := f.renew(kc, rtKc); err == nil {
			t.Errorf("an ended device sign-in refreshes")
		}
		if _, err := f.renew(pc, rtPc); err == nil {
			t.Errorf("an ended device sign-in refreshes")
		}
		if _, err := f.renew(pc, rtPc2); err == nil {
			t.Errorf("an ended device sign-in refreshes")
		}
		if ok, err := f.a.SessionValid(ctx, sess.ID); err != nil || !ok {
			t.Errorf("the person's session must stay: %v %v", ok, err)
		}
		if ev := f.events("user.device_sign_ins.revoke"); len(ev) != 1 {
			t.Errorf("audit: %+v", ev)
		}
		// Nothing left: the answer says 0 and nothing more is recorded.
		if res, err := f.s.AdminRevokeDevices(ctx, admin, f.alice.ID); err != nil || res.Total != 0 {
			t.Errorf("second bulk end: %+v %v", res, err)
		}
		if ev := f.events("user.device_sign_ins.revoke"); len(ev) != 1 {
			t.Errorf("audit of an empty end: %+v", ev)
		}
	})
}

// TestAdminEndOneSignIn: the administrator lists a person's sign-ins of both kinds and ends one by its
// reference, with its audit entry; an unknown reference or another person's ends nothing.
func TestAdminEndOneSignIn(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		kc := f.kubectl("kubectl")
		pc := f.kubectl("picogit")
		_, sess := f.login("")
		_, rtKc := f.approvedDevice(kc, sess, "openid offline_access")
		_, rtPc := f.approvedDevice(pc, sess, "openid offline_access")

		admin := directory.Actor{ID: f.alice.ID, Name: f.alice.Username}
		list, err := f.s.AdminSignIns(ctx, f.alice.ID)
		if err != nil || len(list) != 2 {
			t.Fatalf("list: %+v %v", list, err)
		}
		var ref string
		for _, e := range list {
			if e.Client == "kubectl" {
				ref = e.Ref
				if !e.Device {
					t.Errorf("kind of kubectl's sign-in: %+v", e)
				}
			}
		}
		if ok, err := f.s.AdminEndSignIn(ctx, admin, uuid.New(), ref); err != nil || ok {
			t.Errorf("another person: %v %v", ok, err)
		}
		if ok, err := f.s.AdminEndSignIn(ctx, admin, f.alice.ID, "nosuch"); err != nil || ok {
			t.Errorf("unknown reference: %v %v", ok, err)
		}
		if ok, err := f.s.AdminEndSignIn(ctx, admin, f.alice.ID, ref); err != nil || !ok {
			t.Fatalf("end: %v %v", ok, err)
		}
		if _, err := f.renew(kc, rtKc); err == nil {
			t.Errorf("an ended sign-in refreshes")
		}
		if _, err := f.renew(pc, rtPc); err != nil {
			t.Errorf("the other sign-in: %v", err)
		}
		if ev := f.events("user.sign_in.revoke"); len(ev) != 1 || ev[0].RelatedID == nil || *ev[0].RelatedID != kc.ID {
			t.Errorf("audit: %+v", ev)
		}
	})
}
