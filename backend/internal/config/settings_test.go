package config

import (
	"bytes"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// settingsFile writes content to a file in a fresh directory and returns its path.
func settingsFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "settings.yaml")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// loadFile loads the valid configuration with the settings file content and extra variables.
func loadFile(t *testing.T, content string, extra ...string) (*Config, error) {
	t.Helper()
	env := with(extra...)
	if content != "" {
		env = append(env, "IDP_SETTINGS_FILE="+settingsFile(t, content))
	}
	c, _, err := Load(env)
	return c, err
}

// refused loads and returns the error's text, failing when the start would go on.
func refused(t *testing.T, content string, extra ...string) string {
	t.Helper()
	_, err := loadFile(t, content, extra...)
	if err == nil {
		t.Fatalf("accepted:\n%s %v", content, extra)
	}
	return err.Error()
}

func wantIn(t *testing.T, msg string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(msg, p) {
			t.Errorf("message lacks %q:\n%s", p, msg)
		}
	}
}

func TestSettingsUnset(t *testing.T) {
	c, err := loadFile(t, "")
	if err != nil || c.Settings != nil {
		t.Fatalf("%v %+v", err, c.Settings)
	}
	for _, content := range []string{"# only a comment\n", "\n", "default:\nclients:\n  crm:\n"} {
		c, err := loadFile(t, content)
		if err != nil || c.Settings != nil {
			t.Errorf("%q: %v %+v", content, err, c.Settings)
		}
	}
}

func TestSettingsFileItself(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope.yaml")
	_, _, err := Load(with("IDP_SETTINGS_FILE=" + missing))
	if err == nil {
		t.Fatal("missing file accepted")
	}
	wantIn(t, err.Error(), "IDP_SETTINGS_FILE: ", "no such file or directory")

	_, _, err = Load(with("IDP_SETTINGS_FILE=" + t.TempDir()))
	if err == nil {
		t.Fatal("directory accepted")
	}
	wantIn(t, err.Error(), "IDP_SETTINGS_FILE: must be a regular file")

	if os.Getuid() != 0 {
		p := settingsFile(t, "default:\n  wordmark: ACME\n")
		if err := os.Chmod(p, 0); err != nil {
			t.Fatal(err)
		}
		_, _, err = Load(with("IDP_SETTINGS_FILE=" + p))
		if err == nil {
			t.Fatal("unreadable file accepted")
		}
		wantIn(t, err.Error(), "IDP_SETTINGS_FILE: ", "permission denied")
	}

	big := "# " + strings.Repeat("x", 64<<10) + "\n"
	wantIn(t, refused(t, big[:64<<10+1]), "IDP_SETTINGS_FILE: must be at most 64 KiB")
	if _, err := loadFile(t, big[:64<<10-1]+"\n"); err != nil {
		t.Errorf("64 KiB refused: %v", err)
	}
}

func TestSettingsNoSecretsQuoted(t *testing.T) {
	for _, content := range []string{
		"PASSWORD=s3cret\nTOKEN=s3cret\n",
		"database_password: s3cret\n",
		"default:\n  database_password: s3cret\n",
		"default:\n  require_mfa: s3cret\n",
		"default:\n  wordmark: [s3cret]\n",
		"default: {wordmark: 's3cret\n",
		"key: \"s3cret\n",
		"default:\n  overridable: s3cret\n",
		"default:\n  require_mfa: true\n---\npassword: s3cret\n",
	} {
		msg := refused(t, content)
		if strings.Contains(msg, "s3cret") {
			t.Errorf("%q quoted: %s", content, msg)
		}
	}
	wantIn(t, refused(t, "database_password: s3cret\n"), "IDP_SETTINGS_FILE: line 1: database_password: unknown setting")
	wantIn(t, refused(t, "PASSWORD=s3cret\n"), "IDP_SETTINGS_FILE: line 1: must be a mapping")
	wantIn(t, refused(t, "default: {wordmark: 'x\n"), "IDP_SETTINGS_FILE: not valid YAML (line")
}

func TestSettingsStrictness(t *testing.T) {
	for _, c := range []struct {
		content string
		want    []string
	}{
		{"colour: red\n", []string{"line 1: colour: unknown setting"}},
		{"default:\n  colour: red\n", []string{"line 2: default.colour: unknown setting"}},
		{"clients:\n  crm:\n    colour: red\n", []string{"line 3: clients.crm.colour: unknown setting"}},
		{"default:\n  signup_folder_id: /x\n", []string{"default.signup_folder_id: unknown setting"}},
		{"default:\n  wordmark: A\n  wordmark: B\n", []string{"line 3: default.wordmark: duplicate key"}},
		{"clients:\n  crm: {}\n  crm: {}\n", []string{"line 3: clients.crm: duplicate key"}},
		{"default:\n  wordmark: A\n---\ndefault:\n  wordmark: B\n", []string{"must hold one YAML document"}},
		{"default: &d {accent: \"#0b5cad\"}\nclients:\n  crm: *d\n", []string{"line 1: default: anchors and aliases are not supported", "line 3: clients.crm: anchors and aliases are not supported"}},
		{"default:\n  <<: {wordmark: A}\n", []string{"line 2: default: merge keys are not supported"}},
		{"default:\n  wordmark: !!str ACME\n", []string{"line 2: default.wordmark: tags are not supported"}},
		{"default:\n  wordmark: !secret ACME\n", []string{"default.wordmark: tags are not supported"}},
		{"default:\n  require_mfa:\n", []string{"line 2: default.require_mfa: no value", `quote a value starting with "#"`}},
		{"default:\n  heading: ~\n", []string{"default.heading: no value"}},
		{"default:\n  accent: #0b5cad\n", []string{"line 2: default.accent: no value", `"#"`}},
		{"clients:\n  crm:\n    allow_signup: yes\n", []string{"line 3: clients.crm.allow_signup: must be true or false"}},
		{"default:\n  require_mfa: \"true\"\n", []string{"default.require_mfa: must be true or false"}},
		{"default:\n  require_mfa: True\n", []string{"default.require_mfa: must be true or false"}},
		{"default:\n  wordmark: 2026\n", []string{"line 2: default.wordmark: must be a text"}},
		{"default:\n  heading: true\n", []string{"default.heading: must be a text"}},
		{"clients:\n  crm:\n    overridable: [require_mfa]\n", []string{"line 3: clients.crm.overridable: only the default has overridable fields"}},
		{"default:\n  overridable: [accent]\n", []string{"default.overridable: accent is a theming field"}},
		{"default:\n  overridable: [require_mfa, colour]\n", []string{"default.overridable: unknown policy field colour"}},
		{"default:\n  overridable: [signup_folder_id]\n", []string{"unknown policy field signup_folder_id"}},
		{"default:\n  overridable: require_mfa\n", []string{"default.overridable: must be a list"}},
		{"clients:\n  idp-admin:\n    heading: x\n", []string{"line 2: clients.idp-admin: the built-in admin client"}},
		{"clients:\n  CRM:\n    heading: x\n", []string{"line 2: clients.CRM: not a valid client id"}},
		{"clients:\n  crm portal:\n    heading: x\n", []string{"clients.crm portal: not a valid client id"}},
		{"default:\n  signup_folder: people/signups\n", []string{"line 2: default.signup_folder: must be a folder path"}},
		{"default:\n  signup_folder: /people//signups\n", []string{"default.signup_folder: must be a folder path without empty segments"}},
		{"default:\n  signup_folder: /people/signups/\n", []string{"default.signup_folder: must be a folder path without empty segments"}},
		{"default:\n  signup_folder: \"/people/ signups\"\n", []string{"default.signup_folder: a folder name in the path"}},
		{"default:\n  logo: logo.png\n", []string{"line 2: default.logo: must be an absolute path"}},
		{"default:\n  logo: \"\"\n", []string{"default.logo: must be an absolute path"}},
		{"default:\n  accent: \"#f59e0b\"\n", []string{"line 2: default.accent: white text on #f59e0b has a contrast of 2.14:1"}},
		{"default:\n  heading: \"Sign in\\nnow\"\n", []string{"default.heading: must be one line"}},
		{"default:\n  wordmark: " + strings.Repeat("x", 41) + "\n", []string{"default.wordmark: must be at most 40 characters"}},
		{"default: [a]\n", []string{"line 1: default: must be a mapping"}},
		{"default:\n  overridable: [require_mfa]\nclients:\n  crm:\n    allow_signup: true\n",
			[]string{"line 5: clients.crm.allow_signup: the default does not let clients override allow_signup"}},
	} {
		msg := refused(t, c.content)
		wantIn(t, msg, c.want...)
		if !strings.HasPrefix(msg, "invalid configuration:\n  IDP_SETTINGS_FILE: ") {
			t.Errorf("%q: %s", c.content, msg)
		}
	}
}

func TestSettingsValues(t *testing.T) {
	c, err := loadFile(t, `default:
  wordmark: ACME
  heading: ""
  message: |
    Use your
    company account.
  accent: "#0B5CAD"
  require_mfa: true
  allow_signup: false
  signup_folder: /people/signups
  overridable: [signup_folder, require_mfa, require_mfa]
clients:
  123:
    heading: Numbers
  crm:
    require_mfa: false
    signup_folder: /
  empty:
`)
	if err != nil {
		t.Fatal(err)
	}
	s := c.Settings
	d := s.Default
	if d.Settings.Theme.Wordmark != "ACME" || d.Settings.Theme.Heading != "" || d.Settings.Theme.Message != "Use your\ncompany account." ||
		d.Settings.Theme.Accent != "#0b5cad" || *d.Settings.Policy.RequireMFA != true || *d.Settings.Policy.AllowSignup != false ||
		d.SignupFolder != "/people/signups" || d.Settings.Policy.Overridable != "require_mfa signup_folder_id" {
		t.Errorf("default: %+v", d)
	}
	want := map[string]string{"wordmark": "IDP_SETTINGS_FILE", "heading": "IDP_SETTINGS_FILE", "message": "IDP_SETTINGS_FILE",
		"accent": "IDP_SETTINGS_FILE", "require_mfa": "IDP_SETTINGS_FILE", "allow_signup": "IDP_SETTINGS_FILE",
		"signup_folder_id": "IDP_SETTINGS_FILE", "overridable": "IDP_SETTINGS_FILE"}
	if len(d.Source) != len(want) {
		t.Errorf("sources %v", d.Source)
	}
	for k, v := range want {
		if d.Source[k] != v {
			t.Errorf("source of %s: %q", k, d.Source[k])
		}
	}
	if n := s.Clients["123"]; n.Settings.Theme.Heading != "Numbers" {
		t.Errorf("123: %+v", n)
	}
	if crm := s.Clients["crm"]; *crm.Settings.Policy.RequireMFA != false || crm.SignupFolder != "/" || len(crm.Source) != 2 {
		t.Errorf("crm: %+v", crm)
	}
	if e := s.Clients["empty"]; len(e.Source) != 0 {
		t.Errorf("empty: %+v", e)
	}

	// overridable: [] fixes "nothing"; the empty list is configured.
	c, err = loadFile(t, "default:\n  overridable: []\n")
	if err != nil || c.Settings.Default.Source["overridable"] == "" || c.Settings.Default.Settings.Policy.Overridable != "" {
		t.Errorf("empty overridable: %v %+v", err, c)
	}
}

func TestSettingsWithOtherErrors(t *testing.T) {
	env := []string{"IDP_BASE_URL=https://www.idp.acmealias.org", "IDP_DATABASE_URL=sqlite:/x.db",
		"IDP_PASSWORD_PEPPER=" + testPepper, "IDP_KEY_ENCRYPTION_KEY=" + testKEK,
		"IDP_SETTINGS_FILE=" + settingsFile(t, "default:\n  accent: \"#f59e0b\"\n")}
	_, _, err := Load(env)
	if err == nil {
		t.Fatal("accepted")
	}
	wantIn(t, err.Error(), "IDP_SMTP_URL: required", "IDP_SETTINGS_FILE: line 2: default.accent: ")
}

func TestSettingVariables(t *testing.T) {
	c, err := loadFile(t, "default:\n  require_mfa: false\n  accent: \"#0b5cad\"\n",
		"IDP_SETTING_REQUIRE_MFA=true", "IDP_SETTING_ACCENT=", "IDP_SETTING_WORDMARK=ACME",
		"IDP_SETTING_HEADING=Welcome", "IDP_SETTING_MESSAGE=Line one\nLine two", "IDP_SETTING_REQUIRE_PASSKEY=false",
		"IDP_SETTING_ALLOW_SIGNUP=true", "IDP_SETTING_REQUIRE_APPROVAL=true", "IDP_SETTING_SIGNUP_FOLDER=/signups",
		"IDP_SETTING_OVERRIDABLE=require_mfa, signup_folder ,allow_signup", "IDP_SETTING_FOO=")
	if err != nil {
		t.Fatal(err)
	}
	d := c.Settings.Default
	if !*d.Settings.Policy.RequireMFA || d.Source["require_mfa"] != "IDP_SETTING_REQUIRE_MFA" {
		t.Errorf("variable over the file: %+v", d)
	}
	if d.Settings.Theme.Accent != "#0b5cad" || d.Source["accent"] != "IDP_SETTINGS_FILE" {
		t.Errorf("empty variable: %+v", d)
	}
	if d.Settings.Theme.Message != "Line one\nLine two" || d.Settings.Theme.Wordmark != "ACME" || d.Settings.Theme.Heading != "Welcome" ||
		*d.Settings.Policy.RequirePasskey || !*d.Settings.Policy.AllowSignup || !*d.Settings.Policy.RequireApproval ||
		d.SignupFolder != "/signups" || d.Source["signup_folder_id"] != "IDP_SETTING_SIGNUP_FOLDER" {
		t.Errorf("variables: %+v", d)
	}
	if d.Settings.Policy.Overridable != "require_mfa allow_signup signup_folder_id" || d.Source["overridable"] != "IDP_SETTING_OVERRIDABLE" {
		t.Errorf("overridable: %q", d.Settings.Policy.Overridable)
	}

	for _, c := range []struct {
		env  string
		want string
	}{
		{"IDP_SETTING_REQUIRE_MFA=TRUE", "IDP_SETTING_REQUIRE_MFA: must be true or false"},
		{"IDP_SETTING_REQUIRE_MFA=1", "IDP_SETTING_REQUIRE_MFA: must be true or false"},
		{"IDP_SETTING_OVERRIDABLE=require_mfa,,allow_signup", "IDP_SETTING_OVERRIDABLE: must be policy field names"},
		{"IDP_SETTING_OVERRIDABLE=require_mfa,", "IDP_SETTING_OVERRIDABLE: must be policy field names"},
		{"IDP_SETTING_OVERRIDABLE=accent", "IDP_SETTING_OVERRIDABLE: accent is a theming field"},
		{"IDP_SETTING_REQUIRE_MFAA=true", "IDP_SETTING_REQUIRE_MFAA: unknown setting"},
		{"IDP_SETTING_require_mfa=true", "IDP_SETTING_require_mfa: unknown setting"},
		{"IDP_SETTING_ACCENT=#f59e0b", "IDP_SETTING_ACCENT: white text on #f59e0b has a contrast of 2.14:1"},
		{"IDP_SETTING_LOGO=logo.png", "IDP_SETTING_LOGO: must be an absolute path"},
		{"IDP_SETTING_SIGNUP_FOLDER=signups", "IDP_SETTING_SIGNUP_FOLDER: must be a folder path"},
	} {
		_, unknown, err := Load(with(c.env))
		if err == nil {
			t.Errorf("%s accepted", c.env)
			continue
		}
		wantIn(t, err.Error(), c.want)
		if len(unknown) != 0 {
			t.Errorf("%s: returned as unknown %v", c.env, unknown)
		}
	}
	if _, unknown, err := Load(with("IDP_SETTING_FOO=")); err != nil || len(unknown) != 0 {
		t.Errorf("empty unknown: %v %v", err, unknown)
	}

	// A variable's lock contradicting the file's client.
	wantIn(t, refused(t, "clients:\n  crm:\n    allow_signup: true\n", "IDP_SETTING_OVERRIDABLE=require_mfa"),
		"line 3: clients.crm.allow_signup: the default does not let clients override allow_signup")
}

func pngFile(t *testing.T, dir, name string, w, h int) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.NRGBA{uint8(x), uint8(y), 90, 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSettingsImages(t *testing.T) {
	dir := t.TempDir()
	logo := pngFile(t, dir, "logo.png", 2000, 400)
	c, err := loadFile(t, "default:\n  logo: "+logo+"\n  background: "+logo+"\nclients:\n  crm:\n    logo: "+logo+"\n  wiki:\n    logo: "+logo+"\n")
	if err != nil {
		t.Fatal(err)
	}
	d := c.Settings.Default
	if d.Logo == nil || d.Logo.ContentType != "image/png" || d.Logo.Width != 512 || d.Logo.Height != 102 {
		t.Fatalf("logo: %+v", d.Logo)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(d.Logo.Data))
	if err != nil || format != "png" || cfg.Width != 512 || cfg.Height != 102 {
		t.Errorf("logo bytes: %v %s %+v", err, format, cfg)
	}
	// Normalised once per (path, kind): the scopes share the image.
	if c.Settings.Clients["crm"].Logo != d.Logo || c.Settings.Clients["wiki"].Logo != d.Logo {
		t.Error("logo normalised more than once")
	}
	if d.Background == nil || d.Background == d.Logo || d.Background.ContentType != "image/jpeg" {
		t.Errorf("background: %+v", d.Background)
	}
	if c, err := loadFile(t, "", "IDP_SETTING_LOGO="+logo); err != nil || c.Settings.Default.Logo == nil || c.Settings.Default.Source["logo"] != "IDP_SETTING_LOGO" {
		t.Errorf("logo variable: %v", err)
	}

	// 3 MiB: refused at the limit.
	big := filepath.Join(dir, "big.jpg")
	if err := os.WriteFile(big, bytes.Repeat([]byte{0xff}, 3<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	wantIn(t, refused(t, "default:\n  logo: "+big+"\n"), "IDP_SETTINGS_FILE: line 2: default.logo: must be at most 2 MiB")

	// A header declaring 30000×30000: refused from the header, never decoded.
	bomb := filepath.Join(dir, "bomb.png")
	if err := os.WriteFile(bomb, pngHeader(30000, 30000), 0o600); err != nil {
		t.Fatal(err)
	}
	wantIn(t, refused(t, "default:\n  background: "+bomb+"\n"), "default.background: must be at most 8192×8192 pixels")

	// Not an image; missing.
	txt := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(txt, []byte("password: s3cret"), 0o600); err != nil {
		t.Fatal(err)
	}
	msg := refused(t, "clients:\n  crm:\n    logo: "+txt+"\n", "IDP_SETTING_BACKGROUND="+filepath.Join(dir, "gone.png"))
	wantIn(t, msg, "clients.crm.logo: must be a PNG, JPEG or WebP image", "IDP_SETTING_BACKGROUND: ", "no such file or directory")
	if strings.Contains(msg, "s3cret") {
		t.Errorf("content quoted: %s", msg)
	}
	wantIn(t, refused(t, "default:\n  logo: "+dir+"\n"), "default.logo: must be a regular file")
}

// pngHeader is a PNG signature and IHDR declaring w×h, without pixels.
func pngHeader(w, h int) []byte {
	var b bytes.Buffer
	img := image.NewGray(image.Rect(0, 0, 1, 1))
	_ = png.Encode(&b, img)
	data := b.Bytes()
	// IHDR's width and height follow the signature (8), length (4) and type (4).
	be := func(off, v int) {
		data[off], data[off+1], data[off+2], data[off+3] = byte(v>>24), byte(v>>16), byte(v>>8), byte(v)
	}
	be(16, w)
	be(20, h)
	be(29, int(crc32.ChecksumIEEE(data[12:29])))
	return data
}

// TestSettingsPasskeyUses is the configuration of the passkey uses (passkey-matrix design.md
// Decision 11): by file and by variable, refused unless one of the three uses, overridable by name.
func TestSettingsPasskeyUses(t *testing.T) {
	c, err := loadFile(t, "default:\n  passkey_key: none\n  overridable: [passkey_synced_uv]\nclients:\n  hr:\n    passkey_synced_uv: second-factor\n",
		"IDP_SETTING_PASSKEY_SYNCED=none")
	if err != nil {
		t.Fatal(err)
	}
	d := c.Settings.Default
	if p := d.Settings.Policy; p.PasskeyKey == nil || *p.PasskeyKey != "none" || p.PasskeySynced == nil || *p.PasskeySynced != "none" ||
		p.PasskeyKeyUV != nil || p.PasskeySyncedUV != nil || p.Overridable != "passkey_synced_uv" {
		t.Errorf("default: %+v", p)
	}
	if d.Source["passkey_key"] != "IDP_SETTINGS_FILE" || d.Source["passkey_synced"] != "IDP_SETTING_PASSKEY_SYNCED" {
		t.Errorf("sources: %v", d.Source)
	}
	if v := c.Settings.Clients["hr"].Settings.Policy.PasskeySyncedUV; v == nil || *v != "second-factor" {
		t.Errorf("client: %v", v)
	}
	wantIn(t, refused(t, "default:\n  passkey_key: always\n"), "IDP_SETTINGS_FILE: line 2: default.passkey_key: must be sign-in, second-factor or none")
	wantIn(t, refused(t, "", "IDP_SETTING_PASSKEY_KEY_UV=pin"), "IDP_SETTING_PASSKEY_KEY_UV: must be sign-in, second-factor or none")
	wantIn(t, refused(t, "default:\n  passkey_key: true\n"), "default.passkey_key: must be a text")
	wantIn(t, refused(t, "default:\n  overridable: [passkey_key]\nclients:\n  hr:\n    passkey_synced: none\n"),
		"clients.hr.passkey_synced: the default does not let clients override passkey_synced")
}
