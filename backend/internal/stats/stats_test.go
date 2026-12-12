package stats

import (
	"context"
	"log/slog"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
)

func newAt(gdb *gorm.DB, at *time.Time) *Counter {
	c := New(gdb, slog.New(slog.DiscardHandler))
	c.now = func() time.Time { return *at }
	return c
}

func series(t *testing.T, r Result, metric, action string) []int64 {
	t.Helper()
	for _, s := range r.Series {
		if s.Metric == metric && s.Action == action {
			return s.Values
		}
	}
	t.Fatalf("no series %s/%s", metric, action)
	return nil
}

func sum(v []int64) (n int64) {
	for _, x := range v {
		n += x
	}
	return n
}

// TestInstancesAddUp: two counters on one database (two instances) add to the same rows, also
// when they flush at the same moment with overlapping keys.
func TestInstancesAddUp(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		ctx := context.Background()
		at := time.Date(2026, 12, 5, 14, 20, 0, 0, time.UTC)
		a, b := newAt(gdb, &at), newAt(gdb, &at)
		a.Add("signin", "success")
		b.Add("signin", "success")
		if err := a.Flush(ctx); err != nil {
			t.Fatal(err)
		}
		if err := b.Flush(ctx); err != nil {
			t.Fatal(err)
		}
		// Concurrently, many keys each, in both instances.
		for range 20 {
			for _, s := range All {
				a.Add(s.Metric, s.Action)
				b.Add(s.Metric, s.Action)
			}
		}
		var wg sync.WaitGroup
		for _, c := range []*Counter{a, b} {
			wg.Go(func() {
				// A MariaDB gap-lock deadlock on a new row fails one flush; its counts stay pending
				// and the next flush stores them (design Decision 5).
				for range 5 {
					if c.Flush(ctx) == nil {
						return
					}
				}
				t.Error("flush failed five times")
			})
		}
		wg.Wait()
		r, err := a.Read(ctx, at, at, Hour)
		if err != nil {
			t.Fatal(err)
		}
		if v := series(t, r, "signin", "success"); len(v) != 1 || v[0] != 42 {
			t.Errorf("signin/success = %v, want [42]", v)
		}
		if v := series(t, r, "password", "throttled"); v[0] != 40 {
			t.Errorf("password/throttled = %v, want [40]", v)
		}
	})
}

// TestSameHourAcrossFlushes: counts of one hour flushed twice add up, also when the clock reads
// the time in another zone (on SQLite the hour is text; only UTC keeps it one row).
func TestSameHourAcrossFlushes(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip("no time zone data:", err)
	}
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		ctx := context.Background()
		at := time.Date(2026, 12, 5, 14, 5, 0, 0, time.UTC)
		c := newAt(gdb, &at)
		c.Add("password", "failure")
		if err := c.Flush(ctx); err != nil {
			t.Fatal(err)
		}
		at = time.Date(2026, 12, 5, 15, 59, 59, 0, berlin) // 14:59:59 UTC
		c.Add("password", "failure")
		c.Add("password", "failure")
		if err := c.Flush(ctx); err != nil {
			t.Fatal(err)
		}
		var rows []eventCount
		if err := gdb.Find(&rows).Error; err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 || rows[0].Count != 3 || !rows[0].Hour.Equal(time.Date(2026, 12, 5, 14, 0, 0, 0, time.UTC)) {
			t.Errorf("rows = %+v, want one of 3 at 14:00 UTC", rows)
		}
	})
}

// TestFailedFlushRetried: a flush that fails keeps its counts, merged with later ones.
func TestFailedFlushRetried(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		at := time.Date(2026, 12, 5, 14, 0, 0, 0, time.UTC)
		c := newAt(gdb, &at)
		c.Add("signin", "success")
		gone, cancel := context.WithCancel(context.Background())
		cancel()
		if err := c.Flush(gone); err == nil {
			t.Fatal("flush on a cancelled context succeeded")
		}
		c.Add("signin", "success")
		ctx := context.Background()
		if err := c.Flush(ctx); err != nil {
			t.Fatal(err)
		}
		r, err := c.Read(ctx, at, at, Hour)
		if err != nil {
			t.Fatal(err)
		}
		if v := series(t, r, "signin", "success"); v[0] != 2 {
			t.Errorf("signin/success = %v, want [2]", v)
		}
	})
}

// TestPurge deletes the hours before the cut-off only.
func TestPurge(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		ctx := context.Background()
		var at time.Time
		c := newAt(gdb, &at)
		for _, h := range []time.Time{
			time.Date(2025, 11, 4, 10, 0, 0, 0, time.UTC),
			time.Date(2025, 11, 5, 9, 0, 0, 0, time.UTC),
			time.Date(2025, 11, 5, 10, 0, 0, 0, time.UTC),
		} {
			at = h
			c.Add("signin", "success")
		}
		if err := c.Flush(ctx); err != nil {
			t.Fatal(err)
		}
		now := time.Date(2026, 12, 5, 10, 30, 0, 0, time.UTC)
		n, err := c.Purge(ctx, now.AddDate(0, -Retention, 0))
		if err != nil || n != 2 {
			t.Fatalf("purged %d, %v; want 2", n, err)
		}
		var left []eventCount
		if err := gdb.Find(&left).Error; err != nil {
			t.Fatal(err)
		}
		if len(left) != 1 || !left[0].Hour.Equal(time.Date(2025, 11, 5, 10, 0, 0, 0, time.UTC)) {
			t.Errorf("left %+v", left)
		}
	})
}

// TestRead: hourly and daily buckets, UTC day boundaries, zero fill.
func TestRead(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		ctx := context.Background()
		var at time.Time
		c := newAt(gdb, &at)
		add := func(ts time.Time, n int) {
			at = ts
			for range n {
				c.Add("password", "failure")
			}
		}
		add(time.Date(2026, 12, 4, 16, 10, 0, 0, time.UTC), 1)  // first hour of the 24 hours
		add(time.Date(2026, 12, 4, 23, 59, 0, 0, time.UTC), 2)  // last hour of 4 December
		add(time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC), 3)    // first of 5 December
		add(time.Date(2026, 12, 5, 16, 15, 0, 0, time.UTC), 4)  // the current hour
		add(time.Date(2026, 12, 4, 15, 59, 59, 0, time.UTC), 9) // before the period
		if err := c.Flush(ctx); err != nil {
			t.Fatal(err)
		}
		now := time.Date(2026, 12, 5, 16, 20, 0, 0, time.UTC)
		r, err := c.Read(ctx, now.Add(-24*time.Hour), now, Hour)
		if err != nil {
			t.Fatal(err)
		}
		if !r.From.Equal(time.Date(2026, 12, 4, 16, 0, 0, 0, time.UTC)) || !r.To.Equal(time.Date(2026, 12, 5, 17, 0, 0, 0, time.UTC)) {
			t.Errorf("period %s – %s", r.From, r.To)
		}
		if len(r.Series) != len(All) {
			t.Errorf("%d series, want %d", len(r.Series), len(All))
		}
		v := series(t, r, "password", "failure")
		if len(v) != 25 || v[0] != 1 || v[7] != 2 || v[8] != 3 || v[24] != 4 || sum(v) != 10 {
			t.Errorf("hourly = %v", v)
		}
		if z := series(t, r, "signin", "success"); len(z) != 25 || sum(z) != 0 {
			t.Errorf("zero series = %v", z)
		}
		r, err = c.Read(ctx, time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 4, 23, 59, 59, 0, time.UTC), Day)
		if err != nil {
			t.Fatal(err)
		}
		v = series(t, r, "password", "failure")
		if len(v) != 30 || v[29] != 12 || sum(v) != 12 {
			t.Errorf("daily = %v", v)
		}
		r, err = c.Read(ctx, time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC), time.Date(2026, 12, 5, 1, 0, 0, 0, time.UTC), Day)
		if err != nil {
			t.Fatal(err)
		}
		if v = series(t, r, "password", "failure"); len(v) != 2 || v[0] != 12 || v[1] != 7 {
			t.Errorf("UTC days = %v, want [12 7]", v)
		}
	})
}

// TestTotals: the running totals of the metrics rise at Add and are untouched by flushing, a
// failed flush and the purge; a pair outside All still appears; a nil Counter gives zeros.
func TestTotals(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		at := time.Date(2026, 12, 5, 14, 0, 0, 0, time.UTC)
		c := newAt(gdb, &at)
		total := func(metric, action string) uint64 {
			for _, x := range c.Totals() {
				if x.Metric == metric && x.Action == action {
					return x.Count
				}
			}
			t.Fatalf("no total %s/%s", metric, action)
			return 0
		}
		c.Add("password", "failure")
		c.Add("password", "failure")
		if n := total("password", "failure"); n != 2 {
			t.Fatalf("after Add: %d", n)
		}
		gone, cancel := context.WithCancel(context.Background())
		cancel()
		_ = c.Flush(gone)
		ctx := context.Background()
		if err := c.Flush(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := c.Purge(ctx, at.AddDate(1, 0, 0)); err != nil {
			t.Fatal(err)
		}
		if n := total("password", "failure"); n != 2 {
			t.Errorf("after flush and purge: %d", n)
		}
		c.Add("zz_new_step", "success")
		got := c.Totals()
		if len(got) != len(All)+1 || got[len(All)].Series != (Series{"zz_new_step", "success"}) || got[len(All)].Count != 1 {
			t.Errorf("pair outside All: %v", got[len(All):])
		}
		for i, s := range All {
			if got[i].Series != s {
				t.Fatalf("Totals()[%d] = %v, want %v", i, got[i].Series, s)
			}
		}
	})
	var none *Counter
	for _, x := range none.Totals() {
		if x.Count != 0 {
			t.Errorf("nil counter: %v", x)
		}
	}
	if len(none.Totals()) != len(All) {
		t.Error("nil counter lacks series")
	}
}
