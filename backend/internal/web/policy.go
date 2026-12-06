package web

import (
	"net/url"
	"slices"
	"strings"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// needOf is what a return target asks of a sign-in (sign-in-methods design.md Decision 3): an
// authorization request the sign-in setting, with mfa when its acr_values names it; anything else
// nothing (NeedNone). The admin app is entered by the built-in admin client's authorization
// request, in both layouts (admin-session design.md), never by a path of its own.
func needOf(ret string) directory.Need {
	if authorizeClient(ret) == "" {
		return directory.NeedNone
	}
	if u, err := url.Parse(ret); err == nil && slices.Contains(strings.Fields(u.Query().Get("acr_values")), "mfa") {
		return directory.NeedMFA
	}
	return directory.NeedSetting
}
