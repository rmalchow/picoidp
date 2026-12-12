package metrics

import (
	"database/sql"
	"net/http"
	"runtime"
	rm "runtime/metrics"

	"gitlab.rand0m.me/share/idp/backend/internal/stats"
)

// Sources are what the handler reads at scrape time besides the package's counters. A nil DB or
// SignIns leaves its families out.
type Sources struct {
	Version string         // the release, for picoidp_build_info
	DB      *sql.DB        // picoidp_db_connections
	SignIns *stats.Counter // picoidp_signin_events_total: the statistics' own counter (Decision 7)
}

// ContentType is the text exposition format's media type.
const ContentType = "text/plain; version=0.0.4; charset=utf-8"

// Handler answers a scrape with every family, in a fixed order.
func Handler(src Sources) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		var out writer
		write(&out, std, src)
		w.Header().Set("Content-Type", ContentType)
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(out.b.Bytes())
	})
}

func write(w *writer, r *registry, src Sources) {
	w.family("picoidp_build_info", "gauge", "The PicoIDP release this process runs; always 1.")
	w.series("picoidp_build_info", []label{{"version", src.Version}}, "1")
	w.family("go_info", "gauge", "The Go version the binary was built with; always 1.")
	w.series("go_info", []label{{"version", runtime.Version()}}, "1")

	r.writeHTTP(w)

	if src.SignIns != nil {
		const n = "picoidp_signin_events_total"
		w.family(n, "counter", "Sign-in events since start, the series of the sign-in statistics.")
		for _, t := range src.SignIns.Totals() {
			w.series(n, []label{{"step", t.Metric}, {"outcome", t.Action}}, num(t.Count))
		}
	}

	r.writeOIDC(w)

	if src.DB != nil {
		const n = "picoidp_db_connections"
		st := src.DB.Stats()
		w.family(n, "gauge", "Database connections of this process, by state.")
		w.series(n, []label{{"state", "idle"}}, num(uint64(st.Idle)))
		w.series(n, []label{{"state", "in_use"}}, num(uint64(st.InUse)))
	}

	r.writeMail(w)
	writeRuntime(w)
}

// runtimeMetrics are the Go runtime figures exported (Decision 12): name, type, help, source.
var runtimeMetrics = []struct{ name, typ, help, source string }{
	{"go_goroutines", "gauge", "Goroutines that currently exist.", "/sched/goroutines:goroutines"},
	{"go_memstats_heap_alloc_bytes", "gauge", "Bytes of live and not yet freed heap objects.", "/memory/classes/heap/objects:bytes"},
	{"go_memstats_sys_bytes", "gauge", "Bytes of memory obtained from the operating system.", "/memory/classes/total:bytes"},
	{"go_gc_cycles_total", "counter", "Completed garbage collection cycles.", "/gc/cycles/total:gc-cycles"},
}

func writeRuntime(w *writer) {
	samples := make([]rm.Sample, len(runtimeMetrics))
	for i, m := range runtimeMetrics {
		samples[i].Name = m.source
	}
	rm.Read(samples)
	for i, m := range runtimeMetrics {
		var v string
		switch samples[i].Value.Kind() {
		case rm.KindUint64:
			v = num(samples[i].Value.Uint64())
		case rm.KindFloat64:
			v = float(samples[i].Value.Float64())
		default:
			continue // not supported by this runtime
		}
		w.family(m.name, m.typ, m.help)
		w.series(m.name, nil, v)
	}
	w.family("process_start_time_seconds", "gauge", "Start time of the process since the Unix epoch, in seconds.")
	w.series("process_start_time_seconds", nil, float(float64(started.UnixNano())/1e9))
}
