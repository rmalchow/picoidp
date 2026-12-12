// Package metrics keeps the process's counters and answers GET /metrics on the metrics listener
// (IDP_METRICS_ADDR) in the Prometheus text exposition format 0.0.4, written by hand: no client
// library (metrics design.md Decision 3). Label values come only from the code (fixed lists,
// registered routing patterns, statuses the code wrote), never from a request (Decision 13).
package metrics

import (
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Unmatched is the route of a request no routing pattern matched.
const Unmatched = "unmatched"

// Bounds are the upper bounds, in seconds, of the request-duration histogram's buckets
// (Prometheus' defaults; Decision 15). The +Inf bucket is implied.
var Bounds = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

// Grants are the grant types counted by TokenIssued, exposed at zero from the start.
// The device grant is named by its URN, as at the token endpoint (device-code design.md Decision 11).
var Grants = []string{"authorization_code", "client_credentials", "refresh_token", "urn:ietf:params:oauth:grant-type:device_code"}

// started is when the process started, for process_start_time_seconds.
var started = time.Now()

// counters is a counter vector: label values joined by sep → count.
type counters struct {
	mu sync.Mutex
	m  map[string]uint64
}

const sep = "\x00"

func (c *counters) add(values ...string) {
	k := strings.Join(values, sep)
	c.mu.Lock()
	c.m[k]++
	c.mu.Unlock()
}

// sorted returns the vector's series, sorted by label values.
func (c *counters) sorted() []series {
	c.mu.Lock()
	out := make([]series, 0, len(c.m))
	for k, n := range c.m {
		out = append(out, series{strings.Split(k, sep), n})
	}
	c.mu.Unlock()
	slices.SortFunc(out, func(a, b series) int { return slices.Compare(a.values, b.values) })
	return out
}

type series struct {
	values []string
	n      uint64
}

// histogram is one route's request durations: counts per bucket (not cumulative), count, sum.
type histogram struct {
	buckets []uint64
	count   uint64
	sum     float64
}

type histograms struct {
	mu sync.Mutex
	m  map[string]*histogram
}

func (h *histograms) observe(route string, seconds float64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	x := h.m[route]
	if x == nil {
		x = &histogram{buckets: make([]uint64, len(Bounds))}
		h.m[route] = x
	}
	if i, _ := slices.BinarySearch(Bounds, seconds); i < len(Bounds) {
		x.buckets[i]++
	}
	x.count++
	x.sum += seconds
}

// registry is the set of counters a process keeps; std is the process's one.
type registry struct {
	requests  counters // route, code
	durations histograms
	tokens    counters // grant
	reuse     counters // no labels
	mails     counters // outcome
}

func newRegistry() *registry {
	r := &registry{
		requests:  counters{m: map[string]uint64{}},
		durations: histograms{m: map[string]*histogram{}},
		tokens:    counters{m: map[string]uint64{}},
		reuse:     counters{m: map[string]uint64{"": 0}},
		mails:     counters{m: map[string]uint64{"failed": 0, "sent": 0}},
	}
	for _, g := range Grants {
		r.tokens.m[g] = 0
	}
	return r
}

var std = newRegistry()

func (r *registry) observeRequest(route string, code int, d time.Duration) {
	if route == "" {
		route = Unmatched
	}
	r.requests.add(route, strconv.Itoa(code))
	r.durations.observe(route, d.Seconds())
}

// ObserveRequest counts one request on IDP_LISTEN_ADDR: route is the routing pattern that matched
// it ("" for none), code the status, d the time it took.
func ObserveRequest(route string, code int, d time.Duration) { std.observeRequest(route, code, d) }

// TokenIssued counts one successful token response of grant type grant.
func TokenIssued(grant string) { std.tokens.add(grant) }

// RefreshReuse counts one refresh token refused because it was already used.
func RefreshReuse() { std.reuse.add("") }

// Mail counts one mail the binary tried to send: sent when err is nil, failed otherwise.
func Mail(err error) {
	if err != nil {
		std.mails.add("failed")
		return
	}
	std.mails.add("sent")
}
