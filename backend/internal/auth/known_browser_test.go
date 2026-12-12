package auth

import (
	"cmp"
	"net/netip"
	"strings"
	"testing"
	"time"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/mail"
)

// otherDevice is the device value of another machine (16|Linux|NVIDIA GeForce RTX 3060|Europe/Berlin).
const otherDevice = "jGplYth3roOidVBwie32OXRF-X31BphgYXdsJ2SxYaE"

// networks is the number of the user's known networks.
func (f *fixture) networks(t *testing.T) int64 {
	t.Helper()
	var n int64
	if err := f.gdb.Model(&knownNetwork{}).Where("user_id = ?", f.alice.ID).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// TestRememberDevice: a remembered sign-in is made only with a well-formed device value and stores
// its keyed hash, bound to the row; the flow keeps the value posted with the key it keeps.
func TestRememberDevice(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		key := newBrowserKey(t)
		for name, device := range map[string]string{"none": "", "short": "abc", "not base64url": strings.Repeat("+", 43)} {
			req := requester
			req.Device = device
			req.Choice = Choice{Remember: true, Key: key.spki(t)}
			o, err := f.s.Login(ctx, "", "alice", "correct horse battery", "/profile/", req, "")
			if err != nil || o.Cookie == "" || o.Remember != "" {
				t.Errorf("%s: %+v %v", name, o, err)
			}
		}
		if f.count(t, &Remembered{}) != 0 {
			t.Fatal("remembered without a device value")
		}
		_, a := f.rememberMe(t, "alice", "/profile/", key, "")
		_, b := f.rememberMe(t, "alice", "/profile/", newBrowserKey(t), "")
		ra, rb := f.row(t, *a.Remembered), f.row(t, *b.Remembered)
		if len(ra.DeviceHash) != 64 || ra.DeviceHash == rb.DeviceHash || strings.Contains(ra.DeviceHash, testDevice) ||
			ra.DeviceHash != f.s.deviceHash(ra.ID, testDevice) {
			t.Errorf("hashes: %q %q", ra.DeviceHash, rb.DeviceHash)
		}
		// A post without a new key keeps the flow's key and its device value; a new key takes the
		// value posted with it.
		st := flowState{}
		applyChoice(&st, Choice{Remember: true, Key: key.spki(t)}, testDevice)
		applyChoice(&st, Choice{Remember: true}, otherDevice)
		if st.D != testDevice || st.Q == nil {
			t.Errorf("kept: %+v", st)
		}
		applyChoice(&st, Choice{Remember: true, Key: newBrowserKey(t).spki(t)}, "bad")
		if st.D != "" {
			t.Errorf("new key, bad value: %+v", st)
		}
		applyChoice(&st, Choice{}, testDevice)
		if st.B || st.Q != nil || st.D != "" {
			t.Errorf("unticked: %+v", st)
		}
		if strings.Contains(f.log.String(), testDevice) || strings.Contains(f.trail(t), testDevice) {
			t.Error("the device value was logged or audited")
		}
	})
}

// TestResumeMismatch: after a verifying signature, another device value or an unknown network ends
// the remembered sign-in, records remember.mismatch naming the check, counts it, mails the user
// once, and leads to the password page; a failing signature never reaches the check.
func TestResumeMismatch(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.remembering(t)
		f.counting()
		key := newBrowserKey(t)
		away := netip.MustParseAddr("203.0.113.7")
		for _, tc := range []struct {
			check  string
			device string
			addr   netip.Addr
		}{
			{"device", otherDevice, requester.Addr},
			{"device", "", requester.Addr},
			{"network", testDevice, away},
			{"both", otherDevice, away},
		} {
			_, req := f.rememberMe(t, "alice", "/profile/", key, "")
			id := *req.Remembered
			sent := len(f.mail.sent)
			req.Device, req.Addr = tc.device, tc.addr
			d, err := f.s.StartResume(ctx, req, "", wikiReturn, false)
			if err != nil || d.Next != ResumeChallenge {
				t.Fatalf("%s: start %+v %v", tc.check, d, err)
			}
			r, err := f.s.Resume(ctx, req, "", d.Challenge, key.sign(t, d.Challenge, id), wikiReturn)
			if err != nil || r.Next != ResumePassword || !r.Clear || r.Flow.Next != "/login/password" || f.row(t, id) != nil {
				t.Fatalf("%s: %+v %v", tc.check, r, err)
			}
			evs := f.action(t, "remember.mismatch")
			last := evs[len(evs)-1]
			if last.Detail != `{"check":"`+tc.check+`"}` || last.ActorID != nil || last.TargetID == nil || *last.TargetID != f.alice.ID {
				t.Errorf("%s: event %+v", tc.check, last)
			}
			if len(f.mail.sent) != sent+1 {
				t.Fatalf("%s: %d mails", tc.check, len(f.mail.sent)-sent)
			}
			m := f.mail.sent[sent]
			if m.Template != mail.RememberEnded || m.To != f.alice.Email || field(m, "Browser") != "" || field(m, "System") != "Linux" ||
				!strings.HasSuffix(field(m, "Made"), " UTC") || !strings.HasSuffix(field(m, "At"), " UTC") {
				t.Errorf("%s: mail %+v", tc.check, m)
			}
			for _, v := range texts(m) {
				if strings.Contains(v, "203.0.113") || (tc.device != "" && strings.Contains(v, tc.device)) {
					t.Errorf("%s: mail names %q", tc.check, v)
				}
			}
		}
		// A signature that does not verify: remember.forget, no mismatch, no mail.
		_, req := f.rememberMe(t, "alice", "/profile/", key, "")
		sent, mismatches := len(f.mail.sent), len(f.action(t, "remember.mismatch"))
		req.Device = otherDevice
		d, _ := f.s.StartResume(ctx, req, "", wikiReturn, false)
		if r, err := f.s.Resume(ctx, req, "", d.Challenge, newBrowserKey(t).sign(t, d.Challenge, *req.Remembered), wikiReturn); err != nil || !r.Clear {
			t.Fatal(r, err)
		}
		if len(f.mail.sent) != sent || len(f.action(t, "remember.mismatch")) != mismatches {
			t.Error("a failed signature reached the device check")
		}
		if c := f.counts(t); c["resume/mismatch"] != 4 || c["resume/failure"] != 1 || c["resume/success"] != 0 {
			t.Errorf("counts: %v", c)
		}
		if strings.Contains(f.trail(t), otherDevice) || strings.Contains(f.log.String(), otherDevice) {
			t.Error("a device value was audited or logged")
		}
	})
}

// TestKnownNetworks: a completed sign-in and a passing resume make their /24 (/48) known, a step-up
// does not; another address in a known network passes; 14 days unused forget a network, and the
// purge deletes it; the cap of 20 drops the least recently used; credential changes forget all but
// the network they are made from; nothing stored holds the address or the prefix.
func TestKnownNetworks(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.remembering(t)
		key := newBrowserKey(t)
		o, req := f.rememberMe(t, "alice", "/profile/", key, "")
		if f.networks(t) != 1 {
			t.Fatalf("networks after a sign-in: %d", f.networks(t))
		}
		var kn knownNetwork
		f.gdb.Where("user_id = ?", f.alice.ID).Take(&kn)
		if len(kn.NetworkHash) != 64 || strings.Contains(kn.NetworkHash, "198.51.100") {
			t.Errorf("stored: %+v", kn)
		}
		// Another host of the same /24 passes and refreshes it.
		*f.clock = f.clock.Add(10 * 24 * time.Hour)
		near := req
		near.Addr = netip.MustParseAddr("198.51.100.200")
		if r, err := f.resumeOf(t, near, "", wikiReturn, key); err != nil || r.Next != ResumeDone {
			t.Fatalf("same /24: %+v %v", r, err)
		}
		f.gdb.Where("user_id = ?", f.alice.ID).Take(&kn)
		if !kn.LastUsedAt.Equal(f.s.ts()) {
			t.Errorf("not refreshed: %v", kn.LastUsedAt)
		}
		// 14 days unused: unknown, then purged.
		*f.clock = f.clock.Add(NetworkTTL + time.Second)
		d, err := f.s.StartResume(ctx, req, "", wikiReturn, false)
		if err != nil || d.Next != ResumeChallenge {
			t.Fatalf("start: %+v %v", d, err)
		}
		if r, _ := f.s.Resume(ctx, req, "", d.Challenge, key.sign(t, d.Challenge, *req.Remembered), wikiReturn); r.Next != ResumePassword {
			t.Errorf("forgotten network resumed: %+v", r)
		}
		if ev := f.action(t, "remember.mismatch"); len(ev) != 1 || ev[0].Detail != `{"check":"network"}` {
			t.Errorf("events: %+v", ev)
		}
		if _, err := f.s.PurgeExpired(ctx, *f.clock); err != nil || f.networks(t) != 0 {
			t.Errorf("purge: %d %v", f.networks(t), err)
		}
		// IPv6: the /48.
		v6 := requester
		v6.Addr = netip.MustParseAddr("2001:db8:4:1::5")
		_, req6 := f.rememberMe(t, "alice", "/profile/", key, "")
		if _, err := f.s.Login(ctx, "", "alice", "correct horse battery", "/profile/", v6, ""); err != nil {
			t.Fatal(err)
		}
		in48 := v6
		in48.Addr = netip.MustParseAddr("2001:db8:4:ffff::1")
		in48.Remembered = req6.Remembered
		if r, err := f.resumeOf(t, in48, "", wikiReturn, key); err != nil || r.Next != ResumeDone {
			t.Errorf("same /48: %+v %v", r, err)
		}
		// The cap: 21 networks, the least recently used dropped.
		for i := range 21 {
			*f.clock = f.clock.Add(time.Second)
			r := requester
			r.Addr = netip.AddrFrom4([4]byte{10, byte(i), 0, 1})
			if _, err := f.s.Login(ctx, "", "alice", "correct horse battery", "/profile/", r, ""); err != nil {
				t.Fatal(err)
			}
		}
		if n := f.networks(t); n != maxNetworksPerUser {
			t.Errorf("capped at %d", n)
		}
		if ok, _ := f.s.networkKnown(f.gdb, f.alice.ID, netip.MustParseAddr("10.20.0.1")); !ok {
			t.Error("the newest network was dropped")
		}
		if ok, _ := f.s.networkKnown(f.gdb, f.alice.ID, netip.MustParseAddr("10.0.0.1")); ok {
			t.Error("the oldest network kept")
		}
		// Another user's hash of the same network differs.
		bob := f.bob(t)
		p, _ := networkOf(requester.Addr)
		if f.s.networkHash(bob.ID, p) == f.s.networkHash(f.alice.ID, p) {
			t.Error("equal network hashes for two users")
		}
		// A step-up from elsewhere learns nothing.
		o, req = f.rememberMe(t, "alice", "/profile/", key, "")
		seed, _ := f.enrolTOTP(t, f.cur(t, o.Cookie))
		*f.clock = f.clock.Add(time.Minute)
		before := f.networks(t)
		far := req
		far.Addr = netip.MustParseAddr("203.0.113.9")
		stepped, err := f.s.StepUp(ctx, f.cur(t, o.Cookie), o.Cookie, "", Factor{Method: MethodTOTP, Code: f.code(seed, 0)}, far)
		if err != nil {
			t.Fatal(err)
		}
		if ok, _ := f.s.networkKnown(f.gdb, f.alice.ID, far.Addr); ok || f.networks(t) != before {
			t.Errorf("a step-up learned a network: %d", f.networks(t))
		}
		// A credential change in My profile forgets all but its own network; an administrator's all.
		cur := f.proved(f.cur(t, stepped))
		cur.Addr = netip.MustParseAddr("10.20.0.77")
		if err := f.s.RemoveTOTP(ctx, cur); err != nil {
			t.Fatal(err)
		}
		if f.networks(t) != 1 {
			t.Errorf("after the change: %d", f.networks(t))
		}
		if ok, _ := f.s.networkKnown(f.gdb, f.alice.ID, cur.Addr); !ok {
			t.Error("the change's own network forgotten")
		}
		if err := f.s.DeletePassword(ctx, directory.System, f.alice.ID); err != nil {
			t.Fatal(err)
		}
		if f.networks(t) != 0 {
			t.Errorf("after the administrator's change: %d", f.networks(t))
		}
	})
}

func TestDescribeUserAgent(t *testing.T) {
	for ua, want := range map[string]string{
		"Mozilla/5.0 (X11; Linux x86_64; rv:161.0) Gecko/20100101 Firefox/161.0":                                                                  "Firefox on Linux",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/158.0.0.0 Safari/537.36 Edg/158.0.0.0":           "Edge on Windows",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1": "Safari on iPhone",
		"Mozilla/5.0 (Linux; Android 15) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/158.0.0.0 Mobile Safari/537.36":                            "Chrome on Android",
		"curl/8.0": "a browser",
	} {
		b, s := describeUserAgent(ua)
		got := cmp.Or(b, "a browser")
		if s != "" {
			got += " on " + s
		}
		if got != want {
			t.Errorf("%q: %q", ua, got)
		}
	}
}
