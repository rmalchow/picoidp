package oidc

import (
	"fmt"
	"time"

	"gitlab.rand0m.me/share/idp/backend/internal/mail"
)

// field is a mail's data field k as text: a string as it is, a time in UTC, "" for none.
func field(m mail.Message, k string) string {
	switch v := m.Data[k].(type) {
	case nil:
		return ""
	case string:
		return v
	case *time.Time:
		if v == nil {
			return ""
		}
		return v.UTC().String()
	default:
		return fmt.Sprint(v)
	}
}

// texts are every data field of a mail as text.
func texts(m mail.Message) []string {
	out := make([]string, 0, len(m.Data))
	for k := range m.Data {
		out = append(out, field(m, k))
	}
	return out
}
