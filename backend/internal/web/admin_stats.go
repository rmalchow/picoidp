package web

import (
	"net/http"
	"time"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/stats"
)

// statistics is GET /api/statistics (sign-in-statistics design.md Decision 7): the sign-in
// counts of a period in hourly or daily (UTC) buckets, for instance administrators (admin held
// recursively on the root folder) only.
func (h *handler) statistics(w http.ResponseWriter, r *http.Request, a adm) {
	ctx, q := r.Context(), r.URL.Query()
	if ok, err := h.access.CanRecursively(ctx, a.id(), access.Admin, directory.RootID); err != nil {
		h.adminFail(w, r, err)
		return
	} else if !ok {
		forbidden(w)
		return
	}
	bucket, limit := stats.Hour, stats.MaxHourly
	switch q.Get("bucket") {
	case "", "hour":
	case "day":
		bucket, limit = stats.Day, stats.MaxDaily
	default:
		badParam(w, "bucket")
		return
	}
	to := time.Now()
	if v := q.Get("to"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			badParam(w, "to")
			return
		}
		to = t
	}
	from := to.Add(-24 * time.Hour)
	if v := q.Get("from"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			badParam(w, "from")
			return
		}
		from = t
	}
	if from.After(to) || to.Sub(from) > limit {
		badParam(w, "from")
		return
	}
	res, err := h.auth.Stats.Read(ctx, from, to, bucket)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
