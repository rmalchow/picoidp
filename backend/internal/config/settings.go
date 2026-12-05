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
// IDP_SETTINGS_FILE names and the IDP_SETTING_<FIELD> variables, read and validated here, before
// anything is opened. Messages name the key and its line; they never quote the file's content
// other than a refused setting's value, nor the YAML parser's own text.

const (
	settingsFileVar  = "IDP_SETTINGS_FILE"
	settingVarPrefix = "IDP_SETTING_"
	maxSettingsFile  = 64 << 10
	nullHint         = `no value; omit the key to leave it unconfigured, and quote a value starting with "#"`
)

// field kinds of the configuration.
const (
	kText = iota
	kAccent
	kImage
	kBool
	kFolder
	kOverridable
	kPasskeyUse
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
	{"accent", "accent", kAccent}, {"logo", "logo", kImage}, {"background", "background", kImage},
	{"require_mfa", "require_mfa", kBool}, {"require_passkey", "require_passkey", kBool},
	{"passkey_key_uv", "passkey_key_uv", kPasskeyUse}, {"passkey_key", "passkey_key", kPasskeyUse},
	{"passkey_synced_uv", "passkey_synced_uv", kPasskeyUse}, {"passkey_synced", "passkey_synced", kPasskeyUse},
	{"allow_signup", "allow_signup", kBool}, {"require_approval", "require_approval", kBool},
	{"signup_folder", "signup_folder_id", kFolder}, {"overridable", "overridable", kOverridable},
	{"theme_overridable", "theme_overridable", kThemeOverridable},
}

// overridableNames maps the configuration's policy field names to the API's: the setting fields
// whose API name is a policy field.
var overridableNames = func() map[string]string {
	m := map[string]string{}
	for _, f := range settingFields {
		if slices.Contains(directory.PolicyFields, f.api) {
			m[f.name] = f.api
		}
	}
	return m
}()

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
	switch {
	case n.Kind == yaml.AliasNode || n.Anchor != "":
		r.bad(settingsFileVar, n.Line, key, "anchors and aliases are not supported")
	case n.Style&yaml.TaggedStyle != 0:
		r.bad(settingsFileVar, n.Line, key, "tags are not supported")
	default:
		return true
	}
	return false
}

func isNull(n *yaml.Node) bool { return n.Kind == yaml.ScalarNode && n.ShortTag() == "!!null" }

// pair is one key and value of a mapping.
type pair struct {
	key  string
	line int
	val  *yaml.Node
}

// mapping returns the pairs of a mapping node, null read as an empty mapping; false when n is
// not one, or a key is refused (recorded).
func (r *settingsReader) mapping(n *yaml.Node, key string) ([]pair, bool) {
	if !r.plain(n, key) {
		return nil, false
	}
	if isNull(n) {
		return nil, true
	}
	if n.Kind != yaml.MappingNode {
		r.bad(settingsFileVar, n.Line, key, "must be a mapping")
		return nil, false
	}
	var out []pair
	seen := map[string]bool{}
	ok := true
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if k.Kind == yaml.ScalarNode && k.ShortTag() == "!!merge" {
			r.bad(settingsFileVar, k.Line, key, "merge keys are not supported")
			ok = false
			continue
		}
		if k.Kind != yaml.ScalarNode {
			r.bad(settingsFileVar, k.Line, key, "keys must be plain names")
			ok = false
			continue
		}
		path := k.Value
		if key != "" {
			path = key + "." + k.Value
		}
		if !r.plain(k, path) {
			ok = false
			continue
		}
		if seen[k.Value] {
			r.bad(settingsFileVar, k.Line, path, "duplicate key")
			ok = false
			continue
		}
		seen[k.Value] = true
		out = append(out, pair{k.Value, k.Line, v})
	}
	return out, ok
}

func (r *settingsReader) walkFile(root *yaml.Node, c *directory.Configured) {
	top, _ := r.mapping(root, "")
	for _, p := range top {
		switch p.key {
		case "default":
			c.Default = r.scope(p.val, "default", true)
		case "clients":
			clients, _ := r.mapping(p.val, "clients")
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
	pairs, _ := r.mapping(n, key)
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
		if (f.kind == kOverridable || f.kind == kThemeOverridable) && !isDefault {
			r.bad(settingsFileVar, p.line, path, "only the default has overridable fields")
			continue
		}
		v := p.val
		if !r.plain(v, path) {
			continue
		}
		if isNull(v) {
			r.bad(settingsFileVar, v.Line, path, nullHint)
			continue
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
		case kOverridable, kThemeOverridable:
			listMsg := "must be a list of policy fields, like [require_mfa, allow_signup]"
			if f.kind == kThemeOverridable {
				listMsg = "must be a list of theme fields, like [wordmark, heading]"
			}
			if v.Kind != yaml.SequenceNode {
				msg = listMsg
				break
			}
			var names []string
			okay = true
			for _, item := range v.Content {
				if !r.plain(item, path) {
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
		if !okay {
			if msg != "" {
				r.bad(settingsFileVar, v.Line, path, msg)
			}
			continue
		}
		if r.set(&sc, f.api, f.kind, val, settingsFileVar, v.Line, path) && !isDefault {
			r.lines[path] = p.line
		}
	}
	return sc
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
	case kPasskeyUse:
		v := val.(string)
		if _, ok := directory.ParsePasskeyUse(v); !ok {
			return fail("must be sign-in, second-factor or none")
		}
		k := slices.Index(directory.PasskeyFields[:], api)
		switch k {
		case 0:
			st.Policy.PasskeyKeyUV = &v
		case 1:
			st.Policy.PasskeyKey = &v
		case 2:
			st.Policy.PasskeySyncedUV = &v
		default:
			st.Policy.PasskeySynced = &v
		}
	case kFolder:
		p := val.(string)
		if msg := folderPathProblem(p); msg != "" {
			return fail(msg)
		}
		sc.SignupFolder = p
	case kOverridable:
		var names []string
		for _, n := range val.([]string) {
			api, ok := overridableNames[n]
			switch {
			case ok:
				names = append(names, api)
			case slices.ContainsFunc(settingFields, func(f settingField) bool {
				return f.name == n && f.kind <= kImage
			}):
				return fail(n + " is a theming field; list it in theme_overridable")
			default:
				return fail("unknown policy field " + n)
			}
		}
		var canon []string
		for _, f := range directory.PolicyFields {
			if slices.Contains(names, f) {
				canon = append(canon, f)
			}
		}
		st.Policy.Overridable = strings.Join(canon, " ")
	case kThemeOverridable:
		// Stored negatively, as the column theme_locked (theming-follow-default design.md
		// Decision 4).
		names := val.([]string)
		for _, n := range names {
			if _, ok := overridableNames[n]; ok {
				return fail(n + " is a policy field; list it in overridable")
			}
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

// readVars lays the IDP_SETTING_* variables over the file's default; an empty one is unset.
func (r *settingsReader) readVars(vars map[string]string, c *directory.Configured) {
	if c.Default.Source == nil {
		c.Default.Source = map[string]string{}
	}
	for _, name := range slices.Sorted(maps.Keys(vars)) {
		v := vars[name]
		if v == "" {
			continue
		}
		suffix := strings.ToLower(strings.TrimPrefix(name, settingVarPrefix))
		i := slices.IndexFunc(settingFields, func(f settingField) bool {
			return f.name == suffix && strings.ToUpper(f.name) == strings.TrimPrefix(name, settingVarPrefix)
		})
		if i < 0 {
			r.bad(name, 0, "", "unknown setting")
			continue
		}
		f := settingFields[i]
		var val any = v
		switch f.kind {
		case kBool:
			if v != "true" && v != "false" {
				r.bad(name, 0, "", "must be true or false")
				continue
			}
			val = v == "true"
		case kOverridable, kThemeOverridable:
			var names []string
			empty := false
			for item := range strings.SplitSeq(v, ",") {
				if item = strings.TrimSpace(item); item == "" {
					empty = true
					break
				}
				names = append(names, item)
			}
			if empty {
				kind := "policy"
				if f.kind == kThemeOverridable {
					kind = "theme"
				}
				r.bad(name, 0, "", "must be "+kind+" field names separated by commas, without an empty item")
				continue
			}
			val = names
		}
		r.set(&c.Default, f.api, f.kind, val, name, 0, "")
	}
}

// checkClientLocks refuses a configured client field that the configured overridable list (a
// policy field) or theme_overridable list (a theme field) does not let clients override: the
// configuration contradicts itself.
func (r *settingsReader) checkClientLocks(c *directory.Configured) {
	policyLocks := c.Default.Source["overridable"] != ""
	themeLocks := c.Default.Source["theme_overridable"] != ""
	if !policyLocks && !themeLocks {
		return
	}
	ovr := strings.Fields(c.Default.Settings.Policy.Overridable)
	for _, slug := range slices.Sorted(maps.Keys(c.Clients)) {
		for _, f := range settingFields {
			if c.Clients[slug].Source[f.api] == "" {
				continue
			}
			_, policy := overridableNames[f.name]
			theme := slices.Contains(directory.ThemeFields, f.api)
			switch {
			case policy && policyLocks && !slices.Contains(ovr, f.api):
			case theme && themeLocks && c.Default.Settings.Theme.IsLocked(f.api):
			default:
				continue
			}
			key := "clients." + slug + "." + f.name
			r.bad(settingsFileVar, r.lines[key], key, "the default does not let clients override "+f.name)
		}
	}
}
