package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"testing"

	"github.com/go-webauthn/webauthn/protocol"

	"gitlab.rand0m.me/share/idp/backend/internal/auth/authtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// defaultOf is the PolicyOf of a return target no policy governs: the default's passkey uses.
func (f *fixture) defaultOf(ctx context.Context, _ string) (directory.SignInPolicy, error) {
	return f.dir.PolicyFor(ctx, directory.DefaultSettingsID)
}

// defaultDemand is the DemandOf of a return target no policy governs: the default's passkey uses,
// nothing required (the fixture's default requires nothing).
func (f *fixture) defaultDemand(ctx context.Context, ret string) (Demand, error) {
	p, err := f.defaultOf(ctx, ret)
	return Demand{Policy: p}, err
}

func (f *fixture) defaultPolicy(t *testing.T) directory.SignInPolicy {
	t.Helper()
	p, err := f.defaultOf(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// setUses stores the default's passkey uses in the order key-uv key synced-uv synced, "" unset.
func (f *fixture) setUses(t *testing.T, u ...string) {
	t.Helper()
	var p directory.PolicyPatch
	for i, n := range u {
		p.Passkeys[i] = directory.Change[string]{Set: true, Value: new(n)}
		if n == "" {
			p.Passkeys[i].Value = nil
		}
	}
	if _, _, err := f.dir.UpdatePolicy(ctx, directory.System, directory.DefaultSettingsID, p); err != nil {
		t.Fatal(err)
	}
}

// registerKey registers a new software security key for cur, answering with or without UV.
func (f *fixture) registerKey(t *testing.T, cur *Current, uv bool) (*authtest.SoftKey, protocol.UserVerificationRequirement, error) {
	t.Helper()
	return f.registerKind(t, cur, false, uv)
}

// registerKind registers a new software key, synced (backup eligible) or not, for cur.
func (f *fixture) registerKind(t *testing.T, cur *Current, synced, uv bool) (*authtest.SoftKey, protocol.UserVerificationRequirement, error) {
	t.Helper()
	opts, state, err := f.s.BeginPasskeyRegistration(ctx, cur)
	if err != nil {
		t.Fatal(err)
	}
	if sel := opts.Response.AuthenticatorSelection; sel.ResidentKey != protocol.ResidentKeyRequirementRequired ||
		sel.RequireResidentKey == nil || !*sel.RequireResidentKey {
		t.Errorf("registration options lost the resident key: %+v", sel)
	}
	k := authtest.NewSoftKey(t)
	k.BackupEligible = synced
	_, _, err = f.s.FinishPasskeyRegistration(ctx, cur, "Key", state, k.Register(opts, uv))
	return k, opts.Response.AuthenticatorSelection.UserVerification, err
}

// tables are the passkey uses the tests run under (key-uv key synced-uv synced): the built-ins
// (all unset), strict keys, a loose table and synced passkeys refused.
var tables = map[string][4]string{
	"built-in":   {"", "", "", ""},
	"strict":     {"sign-in", "none", "sign-in", "second-factor"},
	"loose":      {"sign-in", "sign-in", "sign-in", "sign-in"},
	"no synced":  {"sign-in", "second-factor", "none", "none"},
	"perverse":   {"second-factor", "sign-in", "second-factor", "none"}, // Decision 4: UV never counts less
	"all none":   {"none", "none", "none", "none"},
	"mixed keys": {"second-factor", "none", "second-factor", "second-factor"},
}

func policyOf(u [4]string) directory.SignInPolicy {
	var d, o directory.Settings
	for k, n := range u {
		if n != "" {
			v := n
			switch k {
			case 0:
				d.Policy.PasskeyKeyUV = &v
			case 1:
				d.Policy.PasskeyKey = &v
			case 2:
				d.Policy.PasskeySyncedUV = &v
			case 3:
				d.Policy.PasskeySynced = &v
			}
		}
	}
	return directory.EffectivePolicy(d, o)
}

// TestPasskeyUseTable is passkey-matrix design.md Decisions 4 and 6: acceptance and the requested
// user verification of every table × kind × ceremony.
func TestPasskeyUseTable(t *testing.T) {
	req, pref, disc := protocol.VerificationRequired, protocol.VerificationPreferred, protocol.VerificationDiscouraged
	type row struct {
		// accepted, by kind key-uv key synced-uv synced
		reg, mfa, login [4]bool
		// the request for both kinds (registration, passwordless) and, at the second factor, for
		// a security key alone, a synced passkey alone and both; "" = not offered
		regV, loginV            protocol.UserVerificationRequirement
		mfaKey, mfaSynced, mfaB protocol.UserVerificationRequirement
	}
	T, F := true, false
	want := map[string]row{
		"built-in":   {[4]bool{T, T, T, T}, [4]bool{T, T, T, T}, [4]bool{T, F, T, F}, pref, req, disc, disc, disc},
		"strict":     {[4]bool{T, F, T, T}, [4]bool{T, F, T, T}, [4]bool{T, F, T, F}, pref, req, req, disc, pref},
		"loose":      {[4]bool{T, T, T, T}, [4]bool{T, T, T, T}, [4]bool{T, T, T, T}, pref, pref, disc, disc, disc},
		"no synced":  {[4]bool{T, T, F, F}, [4]bool{T, T, F, F}, [4]bool{T, F, F, F}, pref, req, disc, "", disc},
		"perverse":   {[4]bool{T, T, T, F}, [4]bool{T, T, T, F}, [4]bool{T, T, F, F}, pref, pref, disc, req, pref},
		"all none":   {[4]bool{F, F, F, F}, [4]bool{F, F, F, F}, [4]bool{F, F, F, F}, "", "", "", "", ""},
		"mixed keys": {[4]bool{T, F, T, T}, [4]bool{T, F, T, T}, [4]bool{F, F, F, F}, pref, "", req, disc, pref},
	}
	check := func(name string, pol directory.SignInPolicy, cands []bool, c ceremony, w protocol.UserVerificationRequirement) {
		t.Helper()
		got, offered := verification(pol, cands, c, false)
		if offered != (w != "") || offered && got != w {
			t.Errorf("%s ceremony %d %v: verification %q offered %v, want %q", name, c, cands, got, offered, w)
		}
	}
	for name, w := range want {
		pol := policyOf(tables[name])
		for k := directory.KindKeyUV; k <= directory.KindSynced; k++ {
			for c, acc := range map[ceremony][4]bool{ceremonyRegister: w.reg, ceremonySecondFactor: w.mfa, ceremonyPasswordless: w.login} {
				if got := accepts(pol, k, c); got != acc[k] {
					t.Errorf("%s ceremony %d %s: accepts %v", name, c, k, got)
				}
			}
		}
		check(name, pol, anyKind, ceremonyRegister, w.regV)
		check(name, pol, anyKind, ceremonyPasswordless, w.loginV)
		check(name, pol, []bool{false}, ceremonySecondFactor, w.mfaKey)
		check(name, pol, []bool{true}, ceremonySecondFactor, w.mfaSynced)
		check(name, pol, []bool{false, true}, ceremonySecondFactor, w.mfaB)
	}
	// The built-ins are what an unset default stands for.
	if b := policyOf(tables["built-in"]); b.Passkeys != [4]directory.PasskeyUse{directory.UseSignIn, directory.UseSecondFactor, directory.UseSignIn, directory.UseSecondFactor} {
		t.Errorf("built-ins %v", b.Passkeys)
	}
}

// TestPasskeyUsesEndToEnd is every table × kind × UV × ceremony through real answers
// (passkey-matrix design.md Decisions 5, 6, 7): registration under the default's uses, the
// second-factor step and passwordless sign-in under the uses the return target's PolicyOf gives.
func TestPasskeyUsesEndToEnd(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		cur := f.current(t)
		cell := 0
		for _, name := range []string{"built-in", "strict", "loose", "no synced"} {
			u := tables[name]
			pol := policyOf(u)
			for _, synced := range []bool{false, true} {
				for _, uv := range []bool{false, true} {
					cell++
					kind := directory.KindOf(synced, uv)
					label := fmt.Sprintf("%s %s", name, kind)
					cl := Requester{Addr: netip.AddrFrom4([4]byte{198, 51, 100, byte(cell)}), UserAgent: requester.UserAgent}

					// Each cell with this one passkey alone.
					if err := f.gdb.Where("user_id = ?", f.alice.ID).Delete(&Passkey{}).Error; err != nil {
						t.Fatal(err)
					}
					// Registration, under the default's uses.
					f.setUses(t, u[:]...)
					before := f.count(t, &Passkey{})
					k, v, err := f.registerKind(t, cur, synced, uv)
					if wantV, _ := verification(pol, anyKind, ceremonyRegister, false); v != wantV {
						t.Errorf("%s: registration requests %q", label, v)
					}
					if accepts(pol, kind, ceremonyRegister) {
						if err != nil || f.count(t, &Passkey{}) != before+1 {
							t.Errorf("%s: registration refused: %v", label, err)
						}
					} else {
						if !errors.Is(err, ErrPasskeyFailed) || f.count(t, &Passkey{}) != before {
							t.Errorf("%s: registration accepted: %v", label, err)
						}
						if !strings.Contains(f.log.String(), "step=policy") {
							t.Errorf("%s: refusal not logged", label)
						}
						// A key to sign in with all the same, registered where it is accepted.
						f.setUses(t, "sign-in", "sign-in", "sign-in", "sign-in")
						if k, _, err = f.registerKind(t, cur, synced, uv); err != nil {
							t.Fatal(err)
						}
					}
					// The ceremonies below are governed by the return target's table, the
					// default's being the loose one: the table is the PolicyOf's, not the default's.
					f.setUses(t, "sign-in", "sign-in", "sign-in", "sign-in")
					governed := func(context.Context, string) (directory.SignInPolicy, error) { return pol, nil }

					// Second-factor step.
					o, err := f.s.Login(ctx, "alice", "correct horse battery", "/oauth2/authorize?client_id=x", cl, "", nil)
					if err != nil || o.Pending == "" {
						t.Fatal(o, err)
					}
					p, err := f.s.PendingSignIn(ctx, o.Pending, governed)
					if err != nil {
						t.Fatal(err)
					}
					if accepts(pol, directory.KindOf(synced, true), ceremonySecondFactor) != (p.Passkey != nil) {
						t.Fatalf("%s: second factor offered %v", label, p.Passkey != nil)
					}
					if p.Passkey != nil {
						if got := requestedUV(t, p.Passkey.JSON); got == "" {
							t.Errorf("%s: no user verification requested", label)
						}
						out, _, err := f.s.SecondFactor(ctx, o.Pending, Factor{Method: MethodPasskey, State: p.Passkey.State, Credential: k.Assert(p.Passkey.JSON, uv)}, cl, "", governed)
						if accepts(pol, kind, ceremonySecondFactor) {
							if err != nil {
								t.Errorf("%s: second factor refused: %v", label, err)
							} else if s := f.cur(t, out.Cookie).Session; s.AMR != "pwd hwk mfa" || s.Passkeys != kind.String() {
								t.Errorf("%s: second factor amr %q passkeys %q", label, s.AMR, s.Passkeys)
							}
						} else if !errors.Is(err, ErrWrongCode) {
							t.Errorf("%s: second factor accepted: %v", label, err)
						}
					}

					// Passwordless.
					po, err := f.s.LoginPasskeyOptions(Demand{Policy: pol})
					if wantV, offered := verification(pol, anyKind, ceremonyPasswordless, false); !offered {
						if !errors.Is(err, ErrPasskeyOff) {
							t.Errorf("%s: passwordless offered: %v", label, err)
						}
						if po, err = f.s.LoginPasskeyOptions(Demand{Policy: policyOf(tables["loose"])}); err != nil {
							t.Fatal(err)
						}
					} else if err != nil || requestedUV(t, po.JSON) != string(wantV) {
						t.Errorf("%s: passwordless options %q: %v", label, requestedUV(t, po.JSON), err)
					}
					out, err := f.s.PasskeyLogin(ctx, po.State, k.Assert(po.JSON, uv), "", cl, "", func(context.Context, string) (Demand, error) { return Demand{Policy: pol}, nil })
					if accepts(pol, kind, ceremonyPasswordless) {
						wantAMR := "hwk"
						if uv {
							wantAMR = "hwk mfa"
						}
						if err != nil {
							t.Errorf("%s: passwordless refused: %v", label, err)
						} else if s := f.cur(t, out.Cookie).Session; s.AMR != wantAMR || s.Passkeys != kind.String() || (s.ACR() == "mfa") != uv {
							t.Errorf("%s: passwordless amr %q passkeys %q acr %q", label, s.AMR, s.Passkeys, s.ACR())
						}
					} else if !errors.Is(err, ErrWrongCode) {
						t.Errorf("%s: passwordless accepted: %v", label, err)
					}
				}
			}
		}
	})
}

// TestPasskeyUseLowered is passkey-matrix design.md Decision 5: a challenge issued under a higher
// use and answered after the use was lowered is refused, and nothing is recorded.
func TestPasskeyUseLowered(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		cur := f.current(t)
		f.setUses(t, "sign-in", "sign-in", "sign-in", "sign-in")
		k, _, err := f.registerKey(t, cur, false)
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
		addr := AddrKey(requester.Addr)
		failures := func() int {
			f.s.throttle.mu.Lock()
			defer f.s.throttle.mu.Unlock()
			if c := f.s.throttle.addresses[addr]; c != nil {
				return c.n
			}
			return 0
		}

		// Registration: second-factor → none, refused by the idp's own check.
		f.setUses(t, "", "", "", "")
		opts, state, err := f.s.BeginPasskeyRegistration(ctx, cur)
		if err != nil {
			t.Fatal(err)
		}
		f.setUses(t, "", "none", "", "")
		if _, _, err := f.s.FinishPasskeyRegistration(ctx, cur, "Key", state, authtest.NewSoftKey(t).Register(opts, false)); !errors.Is(err, ErrPasskeyFailed) ||
			f.count(t, &Passkey{}) != 1 || !strings.Contains(f.log.String(), "step=policy") {
			t.Errorf("registration: %v, %d passkeys", err, f.count(t, &Passkey{}))
		}

		// /login: sign-in → second-factor, the use read when the answer arrives.
		f.setUses(t, "", "sign-in", "", "")
		po, err := f.s.LoginPasskeyOptions(Demand{Policy: f.defaultPolicy(t)})
		if err != nil {
			t.Fatal(err)
		}
		f.setUses(t, "", "", "", "")
		n := failures()
		if _, err := f.s.PasskeyLogin(ctx, po.State, k.Assert(po.JSON, false), "", requester, "", f.defaultDemand); !errors.Is(err, ErrWrongCode) {
			t.Errorf("/login: %v", err)
		}
		if failures() != n+1 {
			t.Errorf("/login: throttle %d → %d", n, failures())
		}
		unchanged("/login")

		// /login/mfa: second-factor → none.
		o, err := f.s.Login(ctx, "alice", "correct horse battery", "/profile/", requester, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		p, err := f.s.PendingSignIn(ctx, o.Pending, f.defaultOf)
		if err != nil || p.Passkey == nil {
			t.Fatal(p, err)
		}
		f.setUses(t, "", "none", "", "")
		n = failures()
		if _, _, err := f.s.SecondFactor(ctx, o.Pending, Factor{Method: MethodPasskey, State: p.Passkey.State, Credential: k.Assert(p.Passkey.JSON, false)}, requester, "", f.defaultOf); !errors.Is(err, ErrWrongCode) {
			t.Errorf("/login/mfa: %v", err)
		}
		if failures() != n+1 {
			t.Errorf("/login/mfa: throttle %d → %d", n, failures())
		}
		unchanged("/login/mfa")

		// Nothing qualifies any more: the step offers no factor (Decision 15).
		if p, err := f.s.PendingSignIn(ctx, o.Pending, f.defaultOf); err != nil || p.Passkey == nil {
			t.Errorf("a key with PIN would still count: %+v %v", p, err)
		}
		f.setUses(t, "none", "none", "", "")
		if err := f.gdb.Where("user_id = ?", f.alice.ID).Delete(&recoveryCode{}).Error; err != nil {
			t.Fatal(err)
		}
		if p, err := f.s.PendingSignIn(ctx, o.Pending, f.defaultOf); err != nil || !p.None() {
			t.Errorf("no factor: %+v %v", p, err)
		}
	})
}

// TestPasskeyKindChanged: an answer whose backup-eligible flag differs from the stored one is
// refused (go-webauthn's check, on which the kind relies: Decision 3).
func TestPasskeyKindChanged(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.setUses(t, "sign-in", "sign-in", "sign-in", "sign-in")
		k, _, err := f.registerKey(t, f.current(t), true)
		if err != nil {
			t.Fatal(err)
		}
		k.BackupEligible = true
		po, err := f.s.LoginPasskeyOptions(Demand{Policy: f.defaultPolicy(t)})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.s.PasskeyLogin(ctx, po.State, k.Assert(po.JSON, true), "", requester, "", f.defaultDemand); !errors.Is(err, ErrWrongCode) {
			t.Errorf("answer with a changed kind: %v", err)
		}
	})
}

// TestPasskeysOff is passkey-matrix design.md Decision 14.
func TestPasskeysOff(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.setUses(t, "none", "none", "none", "none")
		if _, _, err := f.s.BeginPasskeyRegistration(ctx, f.current(t)); !errors.Is(err, ErrPasskeysOff) {
			t.Errorf("registration: %v", err)
		}
	})
}

// TestNoKindRefused is passkey-matrix design.md Decision 7: no session names a passkey without
// its kind.
func TestNoKindRefused(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		if _, err := f.s.completeLogin(ctx, f.alice, nil, methods{AMR: "hwk mfa"}, f.s.ts(), requester, ""); !errors.Is(err, errNoKind) {
			t.Errorf("hwk without kind: %v", err)
		}
		if f.count(t, &Session{}) != 0 {
			t.Error("session created")
		}
	})
}

// TestHasFactor is passkey-matrix design.md Decision 8's qualifying factor.
func TestHasFactor(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		cur := f.current(t)
		strict := policyOf([4]string{"none", "none", "sign-in", "second-factor"})
		has := func(pol directory.SignInPolicy, passkey bool) bool {
			t.Helper()
			ok, err := f.s.HasFactor(ctx, f.alice.ID, pol, passkey)
			if err != nil {
				t.Fatal(err)
			}
			return ok
		}
		if has(strict, false) || has(strict, true) {
			t.Error("nothing yet")
		}
		if _, _, err := f.registerKey(t, cur, true); err != nil {
			t.Fatal(err)
		}
		if has(strict, false) || has(strict, true) || !has(policyOf(tables["built-in"]), true) {
			t.Error("security key")
		}
		f.enrolTOTP(t, cur)
		if !has(strict, false) || has(strict, true) {
			t.Error("TOTP")
		}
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
