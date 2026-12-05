package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"testing"

	"github.com/go-webauthn/webauthn/protocol"

	"gitlab.rand0m.me/share/idp/backend/internal/auth/authtest"
)

var allLevels = []PasskeyLevel{PasskeyNone, PasskeySecondFactor, PasskeySignIn}

// TestPasskeyLevelTable is passkey-levels design.md Decisions 1 and 2: acceptance and the requested user
// verification of every setting × UV × ceremony.
func TestPasskeyLevelTable(t *testing.T) {
	type row struct {
		reg, mfa, login [2]bool // accepted without UV, with UV
		regV, mfaV      protocol.UserVerificationRequirement
		loginV          protocol.UserVerificationRequirement // "" = not offered
	}
	req, pref, disc := protocol.VerificationRequired, protocol.VerificationPreferred, protocol.VerificationDiscouraged
	want := map[PasskeyLevel]row{
		PasskeyNone:         {[2]bool{false, true}, [2]bool{false, true}, [2]bool{false, false}, req, req, ""},
		PasskeySecondFactor: {[2]bool{true, true}, [2]bool{true, true}, [2]bool{false, true}, pref, disc, req},
		PasskeySignIn:       {[2]bool{true, true}, [2]bool{true, true}, [2]bool{true, true}, pref, disc, pref},
		"":                  {[2]bool{true, true}, [2]bool{true, true}, [2]bool{false, true}, pref, disc, req},
	}
	for l, w := range want {
		for i, uv := range []bool{false, true} {
			for c, acc := range map[ceremony]bool{ceremonyRegister: w.reg[i], ceremonySecondFactor: w.mfa[i], ceremonyPasswordless: w.login[i]} {
				if got := l.accepts(c, uv); got != acc {
					t.Errorf("%q ceremony %d uv=%v: accepts %v", l, c, uv, got)
				}
			}
		}
		for c, v := range map[ceremony]protocol.UserVerificationRequirement{ceremonyRegister: w.regV, ceremonySecondFactor: w.mfaV, ceremonyPasswordless: w.loginV} {
			got, offered := l.verification(c)
			if offered != (v != "") || offered && got != v {
				t.Errorf("%q ceremony %d: verification %q offered %v", l, c, got, offered)
			}
		}
	}
	if PasskeyLevel("pin").accepts(ceremonyRegister, true) {
		t.Error("unknown level accepts")
	}
}

func TestUnknownPasskeyLevelPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("no panic")
		}
	}()
	New(nil, nil, nil, nil, Config{BaseURL: "https://www.idp.acmealias.org", PasskeyLevel: "pin"}, nil)
}

// registerKey registers a new software key for cur at level l, answering with or without UV.
func (f *fixture) registerKey(t *testing.T, cur *Current, l PasskeyLevel, uv bool) (*authtest.SoftKey, protocol.UserVerificationRequirement, error) {
	t.Helper()
	f.s.level = l
	opts, state, err := f.s.BeginPasskeyRegistration(ctx, cur)
	if err != nil {
		t.Fatal(err)
	}
	if sel := opts.Response.AuthenticatorSelection; sel.ResidentKey != protocol.ResidentKeyRequirementRequired ||
		sel.RequireResidentKey == nil || !*sel.RequireResidentKey {
		t.Errorf("registration options lost the resident key: %+v", sel)
	}
	k := authtest.NewSoftKey(t)
	_, _, err = f.s.FinishPasskeyRegistration(ctx, cur, "Key", state, k.Register(opts, uv))
	return k, opts.Response.AuthenticatorSelection.UserVerification, err
}

// TestPasskeyLevelsEndToEnd is every level × UV cell through real answers (passkey-levels design.md Decision 8).
func TestPasskeyLevelsEndToEnd(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		cur := f.current(t)
		cell := 0
		for _, l := range allLevels {
			for _, uv := range []bool{false, true} {
				cell++
				name := fmt.Sprintf("%s uv=%v", l, uv)
				cl := Client{Addr: netip.AddrFrom4([4]byte{198, 51, 100, byte(cell)}), UserAgent: client.UserAgent}

				// Registration.
				before := f.count(t, &Passkey{})
				k, v, err := f.registerKey(t, cur, l, uv)
				wantV, _ := l.verification(ceremonyRegister)
				if v != wantV {
					t.Errorf("%s: registration requests %q", name, v)
				}
				if l.accepts(ceremonyRegister, uv) {
					if err != nil || f.count(t, &Passkey{}) != before+1 {
						t.Errorf("%s: registration refused: %v", name, err)
					}
				} else {
					if !errors.Is(err, ErrPasskeyFailed) || f.count(t, &Passkey{}) != before {
						t.Errorf("%s: registration accepted: %v", name, err)
					}
					if !strings.Contains(f.log.String(), "passkey registration refused") {
						t.Errorf("%s: refusal not logged", name)
					}
					// A key to sign in with all the same, registered where it is accepted.
					if k, _, err = f.registerKey(t, cur, PasskeySignIn, uv); err != nil {
						t.Fatal(err)
					}
					f.s.level = l
				}

				// Second-factor step.
				o, err := f.s.Login(ctx, "alice", "correct horse battery", "/profile/", cl, "", nil)
				if err != nil || o.Pending == "" {
					t.Fatal(o, err)
				}
				p, err := f.s.PendingSignIn(ctx, o.Pending)
				if err != nil || p.Passkey == nil {
					t.Fatal(p, err)
				}
				if got, want := requestedUV(t, p.Passkey.JSON), func() string { v, _ := l.verification(ceremonySecondFactor); return string(v) }(); got != want {
					t.Errorf("%s: second factor requests %q", name, got)
				}
				cookie, _, err := f.s.SecondFactor(ctx, o.Pending, Factor{Method: MethodPasskey, State: p.Passkey.State, Credential: k.Assert(p.Passkey.JSON, uv)}, cl, "")
				if l.accepts(ceremonySecondFactor, uv) {
					if err != nil {
						t.Errorf("%s: second factor refused: %v", name, err)
					} else if s := f.cur(t, cookie.Cookie).Session; s.AMR != "pwd hwk mfa" {
						t.Errorf("%s: second factor amr %q", name, s.AMR)
					}
				} else if !errors.Is(err, ErrWrongCode) {
					t.Errorf("%s: second factor accepted: %v", name, err)
				}

				// Passwordless.
				po, err := f.s.LoginPasskeyOptions()
				if wantV, offered := l.verification(ceremonyPasswordless); !offered {
					if !errors.Is(err, ErrPasskeyOff) {
						t.Errorf("%s: passwordless offered: %v", name, err)
					}
					// An answer posted all the same, to options of another level, is refused.
					f.s.level = PasskeySignIn
					if po, err = f.s.LoginPasskeyOptions(); err != nil {
						t.Fatal(err)
					}
					f.s.level = l
				} else if err != nil || requestedUV(t, po.JSON) != string(wantV) {
					t.Errorf("%s: passwordless options %q: %v", name, requestedUV(t, po.JSON), err)
				}
				cookie, err = f.s.PasskeyLogin(ctx, po.State, k.Assert(po.JSON, uv), "", cl, "")
				if l.accepts(ceremonyPasswordless, uv) {
					wantAMR := "hwk"
					if uv {
						wantAMR = "hwk mfa"
					}
					if err != nil {
						t.Errorf("%s: passwordless refused: %v", name, err)
					} else if s := f.cur(t, cookie.Cookie).Session; s.AMR != wantAMR || (s.ACR() == "mfa") != uv {
						t.Errorf("%s: passwordless amr %q acr %q", name, s.AMR, s.ACR())
					}
				} else if !errors.Is(err, ErrWrongCode) {
					t.Errorf("%s: passwordless accepted: %v", name, err)
				}
			}
		}
	})
}

// TestPasskeyLevelLowered is passkey-levels design.md Decision 3a: a challenge issued at a higher level and
// answered without UV after the level was lowered is refused, and nothing is recorded.
func TestPasskeyLevelLowered(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		cur := f.current(t)
		k, _, err := f.registerKey(t, cur, PasskeySignIn, false)
		if err != nil {
			t.Fatal(err)
		}
		var stored Passkey
		if err := f.gdb.Where("user_id = ?", f.alice.ID).Take(&stored).Error; err != nil {
			t.Fatal(err)
		}
		unchanged := func(what string) {
			t.Helper()
			var p Passkey
			if err := f.gdb.Where("id = ?", stored.ID).Take(&p).Error; err != nil {
				t.Fatal(err)
			}
			if p.SignCount != stored.SignCount || p.LastUsedAt != nil {
				t.Errorf("%s: passkey use recorded: count %d last use %v", what, p.SignCount, p.LastUsedAt)
			}
		}
		addr := AddrKey(client.Addr)
		failures := func() int {
			f.s.throttle.mu.Lock()
			defer f.s.throttle.mu.Unlock()
			if c := f.s.throttle.addresses[addr]; c != nil {
				return c.n
			}
			return 0
		}

		// Registration: second-factor → none, refused by the idp's own check.
		f.s.level = PasskeySecondFactor
		opts, state, err := f.s.BeginPasskeyRegistration(ctx, cur)
		if err != nil {
			t.Fatal(err)
		}
		f.s.level = PasskeyNone
		if _, _, err := f.s.FinishPasskeyRegistration(ctx, cur, "Key", state, authtest.NewSoftKey(t).Register(opts, false)); !errors.Is(err, ErrPasskeyFailed) ||
			f.count(t, &Passkey{}) != 1 || !strings.Contains(f.log.String(), "step=level") {
			t.Errorf("registration: %v, %d passkeys", err, f.count(t, &Passkey{}))
		}

		// /login: sign-in → second-factor.
		f.s.level = PasskeySignIn
		po, err := f.s.LoginPasskeyOptions()
		if err != nil {
			t.Fatal(err)
		}
		f.s.level = PasskeySecondFactor
		n := failures()
		if _, err := f.s.PasskeyLogin(ctx, po.State, k.Assert(po.JSON, false), "", client, ""); !errors.Is(err, ErrWrongCode) {
			t.Errorf("/login: %v", err)
		}
		if failures() != n+1 {
			t.Errorf("/login: throttle %d → %d", n, failures())
		}
		unchanged("/login")

		// /login/mfa: second-factor → none.
		o, err := f.s.Login(ctx, "alice", "correct horse battery", "/profile/", client, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		p, err := f.s.PendingSignIn(ctx, o.Pending)
		if err != nil || p.Passkey == nil {
			t.Fatal(p, err)
		}
		f.s.level = PasskeyNone
		n = failures()
		if _, _, err := f.s.SecondFactor(ctx, o.Pending, Factor{Method: MethodPasskey, State: p.Passkey.State, Credential: k.Assert(p.Passkey.JSON, false)}, client, ""); !errors.Is(err, ErrWrongCode) {
			t.Errorf("/login/mfa: %v", err)
		}
		if failures() != n+1 {
			t.Errorf("/login/mfa: throttle %d → %d", n, failures())
		}
		unchanged("/login/mfa")
	})
}

// requestedUV is the userVerification of request options (PasskeyOptions.JSON).
func requestedUV(t *testing.T, optionsJSON string) string {
	t.Helper()
	var o struct {
		UserVerification string `json:"userVerification"`
	}
	if err := json.Unmarshal([]byte(optionsJSON), &o); err != nil {
		t.Fatal(err)
	}
	return o.UserVerification
}
