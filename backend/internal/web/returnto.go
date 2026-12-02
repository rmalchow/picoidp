package web

import (
	"net/http"
	"net/url"
	"strings"
)

const defaultReturn = "/profile/"

// safeReturn accepts v as a return target only when it is a path on the idp's own origin
// (design.md Decision 6); anything else becomes /profile/.
func safeReturn(v string) string {
	if !strings.HasPrefix(v, "/") || strings.HasPrefix(v, "//") || unsafePath(v) {
		return defaultReturn
	}
	u, err := url.Parse(v)
	// u.Path is percent-decoded: %5C counts as a backslash.
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || unsafePath(u.Path) {
		return defaultReturn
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
