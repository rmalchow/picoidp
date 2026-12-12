// Package metricstest reads the metrics endpoint in tests of the packages that count.
package metricstest

import (
	"net/http/httptest"
	"strconv"
	"strings"

	"gitlab.rand0m.me/share/idp/backend/internal/metrics"
)

// Scrape returns the package counters' exposition (no sources).
func Scrape() string {
	w := httptest.NewRecorder()
	metrics.Handler(metrics.Sources{}).ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	return w.Body.String()
}

// Value is the value of the series line of out that starts with series ("name{labels}"); 0 when
// there is none.
func Value(out, series string) float64 {
	for _, line := range strings.Split(out, "\n") {
		if v, ok := strings.CutPrefix(line, series+" "); ok {
			f, _ := strconv.ParseFloat(v, 64)
			return f
		}
	}
	return 0
}
