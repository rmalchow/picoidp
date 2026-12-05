package web

import (
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"sync"
)

// clientIP finds a request's client address (design.md Decision 8).
type clientIP struct {
	trusted []netip.Prefix
	log     *slog.Logger
	warn    sync.Once
}

func (c *clientIP) isTrusted(a netip.Addr) bool {
	for _, p := range c.trusted {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// of returns the peer, or behind a trusted proxy the rightmost X-Forwarded-For entry that is
// not itself trusted (never reading past an unparsable entry), else the rightmost entry.
func (c *clientIP) of(r *http.Request) netip.Addr {
	ap, err := netip.ParseAddrPort(r.RemoteAddr)
	peer := ap.Addr().Unmap()
	if err != nil {
		peer, _ = netip.ParseAddr(r.RemoteAddr)
		peer = peer.Unmap()
	}
	xff := r.Header.Values("X-Forwarded-For")
	if len(c.trusted) == 0 {
		if len(xff) > 0 {
			c.warn.Do(func() {
				c.log.WarnContext(r.Context(), "request carries X-Forwarded-For but IDP_TRUSTED_PROXIES is empty; client addresses are the proxy's", "peer", peer.String())
			})
		}
		return peer
	}
	if !c.isTrusted(peer) {
		return peer
	}
	var entries []string
	for _, v := range xff {
		entries = append(entries, strings.Split(v, ",")...)
	}
	var rightmost netip.Addr
	for i := len(entries) - 1; i >= 0; i-- {
		a, err := netip.ParseAddr(strings.TrimSpace(entries[i]))
		if err != nil {
			break
		}
		a = a.Unmap()
		if i == len(entries)-1 {
			rightmost = a
		}
		if !c.isTrusted(a) {
			return a
		}
	}
	if rightmost.IsValid() {
		return rightmost
	}
	return peer
}
