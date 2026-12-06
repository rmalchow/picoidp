package web

import (
	"net/http"
	"net/url"
	"strings"
)

const defaultReturn = "/profile/"

// maxReturn bounds a return target anywhere; the sign-in flow, whose cookie must stay under the
// 4 KB a browser keeps, bounds it tighter (auth.MaxFlowReturn) and refuses a longer one.
const maxReturn = 2048

// safeReturn accepts v as a return target only when it is a path on the idp's own origin
// (design.md Decision 6); anything else becomes /profile/.
func safeReturn(v string) string { return safeReturnOr(v, defaultReturn) }

// safeReturnOr is safeReturn with another default.
func safeReturnOr(v, def string) string {
	if len(v) > maxReturn || !strings.HasPrefix(v, "/") || strings.HasPrefix(v, "//") || unsafePath(v) {
		return def
	}
	u, err := url.Parse(v)
	// u.Path is percent-decoded: %5C counts as a backslash.
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || unsafePath(u.Path) {
		return def
	}
	return v
}

// unsafePath reports a backslash, a control character or a dot segment.
func unsafePath(p string) bool {
	if strings.ContainsFunc(p, func(r rune) bool { return r == '\\' || r < 0x20 || r == 0x7f }) {
		return true
	}
	path, _, _ := strings.Cut(p, "?")
	for seg := range strings.SplitSeq(path, "/") {
		if seg == "." || seg == ".." {
			return true
		}
	}
	return false
}

// redirect answers 303 to a path. Location is set directly: http.Redirect would clean the path,
// turning an accepted value into a different one.
func redirect(w http.ResponseWriter, target string) {
	w.Header().Set("Location", target)
	w.WriteHeader(http.StatusSeeOther)
}
