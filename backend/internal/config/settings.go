package config

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// Settings configuration (settings-provisioning design.md Decisions 1–5): the YAML file
// IDP_SETTINGS_FILE names and the IDP_SETTING_<KEY> variables, read and validated here, before
// anything is opened. Messages name the key and its line; they never quote the file's content
// other than a refused setting's value, nor the YAML parser's own text.

const (
	settingsFileVar  = "IDP_SETTINGS_FILE"
	settingVarPrefix = "IDP_SETTING_"
	maxSettingsFile  = 64 << 10
	nullHint         = `no value; omit the key to leave it unconfigured, and quote a value starting with "#"`
	varNullHint      = `no value; quote a value starting with "#", like '"#0b5cad"'`
)

// field kinds of the configuration.
const (
	kText = iota
	kAccent
	kFont
	kLook
	kImage
	kBool
	kFolder
	kMethods
	kThemeOverridable
)

// settingFields are the configuration's field names (the file's keys; upper-cased, the
// variables' suffixes) with their kind and their API name.
type settingField struct {
	name, api string
	kind      int
}

var settingFields = []settingField{
	{"wordmark", "wordmark", kText}, {"heading", "heading", kText}, {"message", "message", kText},
	{"accent", "accent", kAccent}, {"font", "font", kFont},
	{"corners", "corners", kLook}, {"shadow", "shadow", kLook}, {"topbar", "topbar", kLook}, {"logo_plate", "logo_plate", kLook},
	{"logo", "logo", kImage}, {"background", "background", kImage},
	{"background_preset", "background_preset", kLook},
	{"passkey_first_factor", "passkey_first_factor", kBool}, {"second_factor_required", "second_factor_required", kBool},
	{"second_factor_methods", "second_factor_methods", kMethods},
	{"second_factor_user_verification", "second_factor_user_verification", kBool}, {"mail_fallback", "mail_fallback", kBool},
	{"admin_require_second_factor", "admin_require_second_factor", kBool},
	{"admin_second_factor_methods", "admin_second_factor_methods", kMethods},
	{"admin_require_user_verification", "admin_require_user_verification", kBool},
	{"admin_refuse_passkey_alone", "admin_refuse_passkey_alone", kBool},
	{"admin_refuse_mail_fallback", "admin_refuse_mail_fallback", kBool},
	{"allow_signup", "allow_signup", kBool}, {"require_approval", "require_approval", kBool},
	{"signup_folder", "signup_folder_id", kFolder},
	{"theme_overridable", "theme_overridable", kThemeOverridable},
}

// serverWide reports a field only the default has: the sign-in setting's and theme_overridable
// (one-sign-in-setting design.md Decision 1).
func (f settingField) serverWide() bool {
	return f.kind == kThemeOverridable || f.api == "admin_require_second_factor" || slices.Contains(directory.PolicyFields, f.api)
}

var yamlLine = regexp.MustCompile(`line (\d+)`)

// settingsReader collects the configured values and the problems found.
type settingsReader struct {
	errs   Error
	images map[[2]string]imageResult // by (path, kind), each normalised once
	lines  map[string]int            // the file's line of each client field, for the lock check
}

type imageResult struct {
	img    *directory.ThemeImage
	reason string
}

func (r *settingsReader) bad(prefix string, line int, key, msg string) {
	switch {
	case line > 0 && key != "":
		r.errs = append(r.errs, fmt.Sprintf("%s: line %d: %s: %s", prefix, line, key, msg))
	case key != "":
		r.errs = append(r.errs, fmt.Sprintf("%s: %s: %s", prefix, key, msg))
	case line > 0:
		r.errs = append(r.errs, fmt.Sprintf("%s: line %d: %s", prefix, line, msg))
	default:
		r.errs = append(r.errs, prefix+": "+msg)
	}
}

// loadSettings reads the settings file (path "" for none) and the IDP_SETTING_* variables (by
// name, empty ones included). It returns nil when nothing is configured.
func loadSettings(path string, vars map[string]string) (*directory.Configured, Error) {
	r := &settingsReader{images: map[[2]string]imageResult{}, lines: map[string]int{}}
	c := &directory.Configured{File: path, Clients: map[string]directory.ConfiguredScope{}}
	if path != "" {
		if root := r.readFile(path); root != nil {
			r.walkFile(root, c)
		}
	}
	r.readVars(vars, c)
	r.checkClientLocks(c)
	r.checkBackgrounds(c)
	if r.errs != nil {
		return nil, r.errs
	}
	if len(c.Default.Source) == 0 && !slices.ContainsFunc(slices.Collect(maps.Values(c.Clients)), func(s directory.ConfiguredScope) bool {
		return len(s.Source) > 0
	}) {
		return nil, nil
	}
	return c, nil
}

// readFile opens, reads and parses the file into its root node; nil for an empty file and on
// an error, which it has recorded.
func (r *settingsReader) readFile(path string) *yaml.Node {
	fi, err := os.Stat(path)
	if err != nil {
		r.bad(settingsFileVar, 0, "", err.Error())
		return nil
	}
	if !fi.Mode().IsRegular() {
		r.bad(settingsFileVar, 0, "", "must be a regular file")
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		r.bad(settingsFileVar, 0, "", err.Error())
		return nil
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxSettingsFile+1))
	if err != nil {
		r.bad(settingsFileVar, 0, "", err.Error())
		return nil
	}
	if len(data) > maxSettingsFile {
		r.bad(settingsFileVar, 0, "", "must be at most 64 KiB")
		return nil
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); errors.Is(err, io.EOF) {
		return nil
	} else if err != nil {
		r.syntax(err)
		return nil
	}
	var more yaml.Node
	if err := dec.Decode(&more); err == nil {
		r.bad(settingsFileVar, more.Line, "", "must hold one YAML document")
		return nil
	} else if !errors.Is(err, io.EOF) {
		r.syntax(err)
		return nil
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 {
		return nil
	}
	return doc.Content[0]
}

// syntax reports a parser error by its line alone: its text may quote the file.
func (r *settingsReader) syntax(err error) {
	if m := yamlLine.FindStringSubmatch(err.Error()); m != nil {
		r.errs = append(r.errs, settingsFileVar+": not valid YAML (line "+m[1]+")")
		return
	}
	r.errs = append(r.errs, settingsFileVar+": not valid YAML")
}

// plain refuses what the walk does not support on any node: anchors, aliases and explicit tags.
func (r *settingsReader) plain(n *yaml.Node, key string) bool {
	return r.plainIn(settingsFileVar, n, key)
}

// plainIn is plain for a value read from prefix: the file or one variable.
func (r *settingsReader) plainIn(prefix string, n *yaml.Node, key string) bool {
	switch {
	case n.Kind == yaml.AliasNode || n.Anchor != "":
		r.bad(prefix, lineOf(prefix, n), key, "anchors and aliases are not supported")
	case n.Style&yaml.TaggedStyle != 0:
		r.bad(prefix, lineOf(prefix, n), key, "tags are not supported")
	default:
		return true
	}
	return false
}

// lineOf is n's line in the file; a variable's value has no line worth naming.
func lineOf(prefix string, n *yaml.Node) int {
	if prefix != settingsFileVar {
		return 0
	}
	return n.Line
}

func isNull(n *yaml.Node) bool { return n.Kind == yaml.ScalarNode && n.ShortTag() == "!!null" }

// pair is one key and value of a mapping.
type pair struct {
	key  string
	line int
	val  *yaml.Node
}

// mapping returns the pairs of a mapping node, null read as an empty mapping; a node that is not
// one, and every refused key, is recorded and left out.
func (r *settingsReader) mapping(n *yaml.Node, key string) []pair {
	if !r.plain(n, key) || isNull(n) {
		return nil
	}
	if n.Kind != yaml.MappingNode {
		r.bad(settingsFileVar, n.Line, key, "must be a mapping")
		return nil
	}
	var out []pair
	seen := map[string]bool{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if k.Kind == yaml.ScalarNode && k.ShortTag() == "!!merge" {
			r.bad(settingsFileVar, k.Line, key, "merge keys are not supported")
			continue
		}
		if k.Kind != yaml.ScalarNode {
			r.bad(settingsFileVar, k.Line, key, "keys must be plain names")
			continue
		}
		path := k.Value
		if key != "" {
			path = key + "." + k.Value
		}
		if !r.plain(k, path) {
			continue
		}
		if seen[k.Value] {
			r.bad(settingsFileVar, k.Line, path, "duplicate key")
			continue
		}
		seen[k.Value] = true
		out = append(out, pair{k.Value, k.Line, v})
	}
	return out
}

func (r *settingsReader) walkFile(root *yaml.Node, c *directory.Configured) {
	top := r.mapping(root, "")
	for _, p := range top {
		switch p.key {
		case "default":
			c.Default = r.scope(p.val, "default", true)
		case "clients":
			clients := r.mapping(p.val, "clients")
			for _, cp := range clients {
				key := "clients." + cp.key
				if err := directory.ValidateSlug(cp.key); err != nil {
					r.bad(settingsFileVar, cp.line, key, "not a valid client id: "+reason(err))
					continue
				}
				if cp.key == "idp-admin" {
					r.bad(settingsFileVar, cp.line, key, "the built-in admin client has no settings of its own")
					continue
				}
				c.Clients[cp.key] = r.scope(cp.val, key, false)
			}
		default:
			r.bad(settingsFileVar, p.line, p.key, "unknown setting")
		}
	}
}

// scope reads one scope's mapping of fields.
func (r *settingsReader) scope(n *yaml.Node, key string, isDefault bool) directory.ConfiguredScope {
	sc := directory.ConfiguredScope{Source: map[string]string{}}
	pairs := r.mapping(n, key)
	for _, p := range pairs {
		path := key + "." + p.key
		i := slices.IndexFunc(settingFields, func(f settingField) bool {
			return f.name == p.key
		})
		if i < 0 {
			r.bad(settingsFileVar, p.line, path, "unknown setting")
			continue
		}
		f := settingFields[i]
		if f.serverWide() && !isDefault {
			r.bad(settingsFileVar, p.line, path, "server-wide: set it under default")
			continue
		}
		v := p.val
		val, ok := r.value(f, v, settingsFileVar, path)
		if !ok {
			continue
		}
		if r.set(&sc, f.api, f.kind, val, settingsFileVar, v.Line, path) && !isDefault {
			r.lines[path] = p.line
		}
	}
	return sc
}

// value reads field f's value v from prefix (the file, or one variable's value parsed as YAML);
// false when refused, which it has recorded.
func (r *settingsReader) value(f settingField, v *yaml.Node, prefix, path string) (any, bool) {
	if !r.plainIn(prefix, v, path) {
		return nil, false
	}
	if isNull(v) {
		hint := nullHint
		if prefix != settingsFileVar {
			hint = varNullHint
		}
		r.bad(prefix, lineOf(prefix, v), path, hint)
		return nil, false
	}
	var (
		val  any
		msg  string
		okay bool
	)
	switch f.kind {
	case kBool:
		if v.Kind == yaml.ScalarNode && v.Style == 0 && (v.Value == "true" || v.Value == "false") {
			val, okay = v.Value == "true", true
		} else {
			msg = "must be true or false"
		}
	case kThemeOverridable, kMethods:
		listMsg := "must be a list of theme fields, like [wordmark, heading]"
		if f.kind == kMethods {
			listMsg = "must be a list of methods, like [totp, passkey]; [] for none"
			if f.api == "admin_second_factor_methods" {
				listMsg = "must be a list of methods, like [passkey]; [] for the server's"
			}
		}
		if v.Kind != yaml.SequenceNode {
			msg = listMsg
			break
		}
		var names []string
		okay = true
		for _, item := range v.Content {
			if !r.plainIn(prefix, item, path) {
				okay, msg = false, ""
				break
			}
			if item.Kind != yaml.ScalarNode || item.ShortTag() != "!!str" {
				okay, msg = false, listMsg
				break
			}
			names = append(names, item.Value)
		}
		if okay {
			val = names
		}
	default:
		if v.Kind == yaml.ScalarNode && v.ShortTag() == "!!str" {
			val, okay = v.Value, true
		} else {
			msg = `must be a text; quote it ("…") to write a number or true/false as text`
		}
	}
	if !okay && msg != "" {
		r.bad(prefix, lineOf(prefix, v), path, msg)
	}
	return val, okay
}

// set validates val for the field api of kind and stores it in sc with its source; false when
// it was refused (recorded under prefix, line and key).
func (r *settingsReader) set(sc *directory.ConfiguredScope, api string, kind int, val any, prefix string, line int, key string) bool {
	fail := func(msg string) bool { r.bad(prefix, line, key, msg); return false }
	st := &sc.Settings
	switch kind {
	case kText:
		v, err := directory.NormalizeThemeText(api, val.(string))
		if err != nil {
			return fail(reason(err))
		}
		switch api {
		case "wordmark":
			st.Theme.Wordmark = v
		case "heading":
			st.Theme.Heading = v
		case "message":
			st.Theme.Message = v
		}
	case kAccent:
		v, err := directory.NormalizeAccent(val.(string))
		if err != nil {
			return fail(reason(err))
		}
		st.Theme.Accent = v
	case kFont:
		v, err := directory.NormalizeFont(val.(string))
		if err != nil {
			return fail(reason(err))
		}
		st.Theme.Font = v
	case kLook:
		v, err := directory.NormalizeLook(api, val.(string))
		if err != nil {
			return fail(reason(err))
		}
		switch api {
		case "corners":
			st.Theme.Corners = v
		case "shadow":
			st.Theme.Shadow = v
		case "topbar":
			st.Theme.Topbar = v
		case "logo_plate":
			st.Theme.LogoPlate = v
		case "background_preset":
			st.Theme.BackgroundPreset = v
		}
	case kImage:
		img, msg := r.image(val.(string), api)
		if img == nil {
			return fail(msg)
		}
		if api == "logo" {
			sc.Logo = img
		} else {
			sc.Background = img
		}
	case kBool:
		b := val.(bool)
		*st.Policy.Field(api) = &b
	case kMethods:
		ms, ok := directory.ParseMethods(val.([]string))
		if !ok {
			return fail("must name totp or passkey, each once")
		}
		v := directory.FormatMethods(ms)
		*st.Policy.List(api) = &v
	case kFolder:
		p := val.(string)
		if msg := folderPathProblem(p); msg != "" {
			return fail(msg)
		}
		sc.SignupFolder = p
	case kThemeOverridable:
		// Stored negatively, as the column theme_locked (theming-follow-default design.md
		// Decision 4).
		names := val.([]string)
		for _, n := range names {
			if !slices.Contains(directory.ThemeFields, n) {
				return fail("unknown theme field " + n)
			}
		}
		locked, err := directory.ThemeLocked(names)
		if err != nil {
			return fail(reason(err))
		}
		st.Theme.Locked = locked
	}
	sc.Source[api] = prefix
	return true
}

// folderPathProblem checks a folder path's syntax: "/" or "/a/b", each segment a folder name.
func folderPathProblem(p string) string {
	if !strings.HasPrefix(p, "/") {
		return `must be a folder path starting with "/", like /people/signups`
	}
	if p == "/" {
		return ""
	}
	for seg := range strings.SplitSeq(p[1:], "/") {
		if seg == "" {
			return `must be a folder path without empty segments or a trailing "/", like /people/signups`
		}
		if err := directory.ValidateFolderName(seg); err != nil {
			return "a folder name in the path: " + reason(err)
		}
	}
	return ""
}

// image reads and normalises the image file path as a logo or background, once per (path, kind).
func (r *settingsReader) image(path, kind string) (*directory.ThemeImage, string) {
	if !filepath.IsAbs(path) {
		return nil, "must be an absolute path"
	}
	k := [2]string{path, kind}
	if res, ok := r.images[k]; ok {
		return res.img, res.reason
	}
	img, msg := readImage(path, kind)
	r.images[k] = imageResult{img, msg}
	return img, msg
}

func readImage(path, kind string) (*directory.ThemeImage, string) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err.Error()
	}
	if !fi.Mode().IsRegular() {
		return nil, "must be a regular file"
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err.Error()
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, directory.MaxThemeImageBytes+1))
	if err != nil {
		return nil, err.Error()
	}
	if len(data) > directory.MaxThemeImageBytes {
		return nil, "must be at most 2 MiB"
	}
	normalize := directory.NormalizeLogo
	if kind == "background" {
		normalize = directory.NormalizeBackground
	}
	img, err := normalize(context.Background(), data)
	if err != nil {
		return nil, reason(err)
	}
	return &img, ""
}

// reason is a validator's message without its field name.
func reason(err error) string {
	var inv *directory.InvalidError
	if errors.As(err, &inv) {
		return inv.Reason
	}
	return err.Error()
}

// readVars lays the IDP_SETTING_* variables over the file's default: IDP_SETTING_<KEY> sets the
// default's key <key> (lower-cased), its value read as the file's value for that key would be.
// An empty variable is unset.
func (r *settingsReader) readVars(vars map[string]string, c *directory.Configured) {
	if c.Default.Source == nil {
		c.Default.Source = map[string]string{}
	}
	for _, name := range slices.Sorted(maps.Keys(vars)) {
		v := vars[name]
		if v == "" {
			continue
		}
		key := strings.ToLower(strings.TrimPrefix(name, settingVarPrefix))
		i := slices.IndexFunc(settingFields, func(f settingField) bool { return f.name == key })
		if i < 0 {
			r.bad(name, 0, "", "unknown setting")
			continue
		}
		f := settingFields[i]
		var doc yaml.Node
		if err := yaml.Unmarshal([]byte(v), &doc); err != nil {
			r.bad(name, 0, "", "not valid YAML") // the parser's text may quote the value
			continue
		}
		n := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null"} // a comment alone: no value
		if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
			n = doc.Content[0]
		}
		if val, ok := r.value(f, n, name, ""); ok {
			r.set(&c.Default, f.api, f.kind, val, name, 0, "")
		}
	}
}

// checkClientLocks refuses a configured client field that the configured theme_overridable list
// does not let clients override: the configuration contradicts itself.
func (r *settingsReader) checkClientLocks(c *directory.Configured) {
	if c.Default.Source["theme_overridable"] == "" {
		return
	}
	for _, slug := range slices.Sorted(maps.Keys(c.Clients)) {
		for _, f := range settingFields {
			if c.Clients[slug].Source[f.api] == "" || !c.Default.Settings.Theme.IsLocked(directory.LockName(f.api)) {
				continue
			}
			key := "clients." + slug + "." + f.name
			r.bad(settingsFileVar, r.lines[key], key, "the default does not let clients override "+f.name)
		}
	}
}

// checkBackgrounds refuses a scope configuring both a background image and a background preset:
// a theme has one of them (theme-looks design.md Decision 2). Named by the preset's source.
func (r *settingsReader) checkBackgrounds(c *directory.Configured) {
	check := func(key string, sc directory.ConfiguredScope) {
		src := sc.Source["background_preset"]
		if src == "" || sc.Source["background"] == "" {
			return
		}
		if src == settingsFileVar {
			r.bad(settingsFileVar, r.lines[key+".background_preset"], key+".background_preset", "set either background or background_preset, not both")
		} else {
			r.bad(src, 0, "", "set either background or background_preset, not both")
		}
	}
	check("default", c.Default)
	for _, slug := range slices.Sorted(maps.Keys(c.Clients)) {
		check("clients."+slug, c.Clients[slug])
	}
}
