package metrics

import (
	"bytes"
	"math"
	"slices"
	"strconv"
	"strings"
)

// writer writes the text exposition format 0.0.4: per family one # HELP and one # TYPE line, then
// its series. HELP texts are constants without backslash or newline, so they are not escaped.
type writer struct{ b bytes.Buffer }

type label struct{ name, value string }

func (w *writer) family(name, typ, help string) {
	w.b.WriteString("# HELP " + name + " " + help + "\n# TYPE " + name + " " + typ + "\n")
}

func (w *writer) series(name string, labels []label, value string) {
	w.b.WriteString(name)
	if len(labels) > 0 {
		w.b.WriteByte('{')
		for i, l := range labels {
			if i > 0 {
				w.b.WriteByte(',')
			}
			w.b.WriteString(l.name + `="` + escape(l.value) + `"`)
		}
		w.b.WriteByte('}')
	}
	w.b.WriteString(" " + value + "\n")
}

var escaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)

// escape is a label value as the format demands: backslash, double quote and newline escaped.
func escape(v string) string { return escaper.Replace(v) }

func num(n uint64) string { return strconv.FormatUint(n, 10) }

func float(v float64) string {
	if math.IsInf(v, 1) {
		return "+Inf"
	}
	return strconv.FormatFloat(v, 'g', -1, 64)
}

// counterVec writes a counter family whose series carry the given label names.
func (w *writer) counterVec(name, help string, names []string, c *counters) {
	w.family(name, "counter", help)
	for _, s := range c.sorted() {
		var ls []label
		for i, n := range names {
			ls = append(ls, label{n, s.values[i]})
		}
		w.series(name, ls, num(s.n))
	}
}

// writeHTTP writes the request counter and the duration histogram.
func (r *registry) writeHTTP(w *writer) {
	w.counterVec("picoidp_http_requests_total", "Requests served on IDP_LISTEN_ADDR, by route pattern and status.",
		[]string{"route", "code"}, &r.requests)

	const d = "picoidp_http_request_duration_seconds"
	w.family(d, "histogram", "Time to answer a request on IDP_LISTEN_ADDR, by route pattern.")
	r.durations.mu.Lock()
	routes := make([]string, 0, len(r.durations.m))
	snap := make(map[string]histogram, len(r.durations.m))
	for route, h := range r.durations.m {
		routes = append(routes, route)
		snap[route] = histogram{buckets: append([]uint64(nil), h.buckets...), count: h.count, sum: h.sum}
	}
	r.durations.mu.Unlock()
	slices.Sort(routes)
	for _, route := range routes {
		h := snap[route]
		var cum uint64
		for i, b := range Bounds {
			cum += h.buckets[i]
			w.series(d+"_bucket", []label{{"route", route}, {"le", float(b)}}, num(cum))
		}
		w.series(d+"_bucket", []label{{"route", route}, {"le", "+Inf"}}, num(h.count))
		w.series(d+"_sum", []label{{"route", route}}, float(h.sum))
		w.series(d+"_count", []label{{"route", route}}, num(h.count))
	}
}

// writeOIDC writes the token and refresh-reuse counters.
func (r *registry) writeOIDC(w *writer) {
	w.counterVec("picoidp_tokens_issued_total", "Successful token responses, by grant type.", []string{"grant"}, &r.tokens)
	w.counterVec("picoidp_refresh_reuse_total",
		"Refresh tokens presented after they were already used; each revoked its sign-in.", nil, &r.reuse)
}

// writeMail writes the mail counter.
func (r *registry) writeMail(w *writer) {
	w.counterVec("picoidp_mails_total", "Mails the binary tried to send, by outcome.", []string{"outcome"}, &r.mails)
}
