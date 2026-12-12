// Package stats counts sign-in events per UTC hour, step (metric) and outcome (action) in the
// table event_counts (openspec/specs/statistics; sign-in-statistics design.md Decisions 5–7).
// Counts are gathered in memory and added to the database every minute; adding, never setting,
// lets every instance sharing the database contribute to the same rows.
package stats

import (
	"cmp"
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Series names one counted step and outcome.
type Series struct {
	Metric string `json:"metric"`
	Action string `json:"action"`
}

// All is the fixed list of counted series, in the order the API returns them.
var All = []Series{
	{"signin", "success"},
	{"password", "success"}, {"password", "failure"}, {"password", "throttled"},
	{"passkey", "success"}, {"passkey", "failure"}, {"passkey", "throttled"},
	{"second_factor", "success"}, {"second_factor", "failure"}, {"second_factor", "throttled"},
	{"code", "success"}, {"code", "failure"}, {"code", "throttled"},
	{"password_reset", "requested"}, {"password_reset", "throttled"},
	{"signup", "throttled"},
	{"resume", "success"}, {"resume", "failure"}, {"resume", "throttled"}, // a remembered sign-in resumed, or its signature refused (remember-me)
	{"resume", "mismatch"}, // a resume ended by the device or network check (known-browser)
}

// Bucket is the size of a returned value: an hour or a UTC day.
type Bucket string

const (
	Hour Bucket = "hour"
	Day  Bucket = "day"
)

func (b Bucket) size() time.Duration {
	if b == Day {
		return 24 * time.Hour
	}
	return time.Hour
}

// Retention is how long counts are kept: hours that began more than 13 months ago are purged.
const Retention = 13 // months

// The longest periods Read is asked for (the API's limits, design Decision 7): 8 days in hourly
// buckets, 400 days in daily ones.
const (
	MaxHourly = 8 * 24 * time.Hour
	MaxDaily  = 400 * 24 * time.Hour
)

// eventCount is one row of event_counts.
type eventCount struct {
	Hour   time.Time `gorm:"column:hour;primaryKey"`
	Metric string    `gorm:"column:metric;primaryKey"`
	Action string    `gorm:"column:action;primaryKey"`
	Count  int64     `gorm:"column:count"`
}

func (eventCount) TableName() string { return "event_counts" }

type key struct {
	hour           time.Time
	metric, action string
}

// Counter gathers counts in memory until Flush adds them to the database. A nil Counter counts
// nothing.
type Counter struct {
	db  *gorm.DB
	log *slog.Logger
	now func() time.Time

	mu      sync.Mutex
	pending map[key]int64
	// totals counts every event since start, for the metrics endpoint (metrics design.md
	// Decision 7): raised with pending, never flushed or purged.
	totals map[Series]uint64
}

// New returns a counter writing to gdb.
func New(gdb *gorm.DB, log *slog.Logger) *Counter {
	return &Counter{db: gdb, log: log, now: time.Now, pending: map[key]int64{}, totals: map[Series]uint64{}}
}

// hourOf is the start of t's UTC hour. Always UTC: SQLite compares the stored text, so the same
// instant in another zone would be another row.
func hourOf(t time.Time) time.Time { return t.UTC().Truncate(time.Hour) }

// Add counts one event of metric and action in the current hour.
func (c *Counter) Add(metric, action string) {
	if c == nil {
		return
	}
	k := key{hourOf(c.now()), metric, action}
	c.mu.Lock()
	c.pending[k]++
	c.totals[Series{metric, action}]++
	c.mu.Unlock()
}

// Flush adds the pending counts to the database in one transaction. On failure it logs
// "statistics not stored", keeps the counts for the next flush and returns the error.
func (c *Counter) Flush(ctx context.Context) error {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	batch := c.pending
	c.pending = map[key]int64{}
	c.mu.Unlock()
	if len(batch) == 0 {
		return nil
	}
	// One fixed order, so that two instances flushing at once lock rows in the same order and
	// cannot deadlock each other.
	keys := make([]key, 0, len(batch))
	for k := range batch {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b key) int {
		return cmp.Or(a.hour.Compare(b.hour), cmp.Compare(a.metric, b.metric), cmp.Compare(a.action, b.action))
	})
	err := c.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, k := range keys {
			n := batch[k]
			err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "hour"}, {Name: "metric"}, {Name: "action"}},
				DoUpdates: clause.Assignments(map[string]any{"count": gorm.Expr("event_counts.count + ?", n)}),
			}).Create(&eventCount{Hour: k.hour, Metric: k.metric, Action: k.action, Count: n}).Error
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		c.mu.Lock()
		for k, n := range batch {
			c.pending[k] += n
		}
		c.mu.Unlock()
		c.log.Error("statistics not stored", "error", err)
	}
	return err
}

// Run flushes every interval until ctx is done. The last flush is the caller's, after the
// requests that count have ended.
func (c *Counter) Run(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			_ = c.Flush(ctx)
		}
	}
}

// Total is one series' count since the process started.
type Total struct {
	Series
	Count uint64
}

// Totals returns the counts since start of every series of All, in its order and zero included,
// then of any other pair Add received, sorted. A nil Counter gives zeros.
func (c *Counter) Totals() []Total {
	out := make([]Total, 0, len(All))
	if c == nil {
		for _, s := range All {
			out = append(out, Total{Series: s})
		}
		return out
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	known := make(map[Series]bool, len(All))
	for _, s := range All {
		known[s] = true
		out = append(out, Total{s, c.totals[s]})
	}
	var extra []Total
	for s, n := range c.totals {
		if !known[s] {
			extra = append(extra, Total{s, n})
		}
	}
	slices.SortFunc(extra, func(a, b Total) int {
		return cmp.Or(cmp.Compare(a.Metric, b.Metric), cmp.Compare(a.Action, b.Action))
	})
	return append(out, extra...)
}

// Purge deletes the counts of hours that began before before and returns their number.
func (c *Counter) Purge(ctx context.Context, before time.Time) (int64, error) {
	if c == nil {
		return 0, nil
	}
	res := c.db.WithContext(ctx).Where("hour < ?", hourOf(before)).Delete(&eventCount{})
	return res.RowsAffected, res.Error
}

// Values is one series' sums, one per bucket.
type Values struct {
	Series
	Values []int64 `json:"values"`
}

// Result is the counts of a period.
type Result struct {
	Bucket Bucket    `json:"bucket"`
	From   time.Time `json:"from"`
	To     time.Time `json:"to"`
	Series []Values  `json:"series"`
}

// Period is the period Read covers: from the start of the bucket holding from to the end of the
// bucket holding to, in UTC.
func Period(from, to time.Time, bucket Bucket) (start, end time.Time) {
	start, end = from.UTC().Truncate(bucket.size()), to.UTC().Truncate(bucket.size())
	return start, end.Add(bucket.size())
}

// Read sums the stored hourly counts of the period (Period) into buckets: every series of All,
// zero where nothing was counted. Counts not yet flushed are not included; a nil Counter reads
// zeros.
func (c *Counter) Read(ctx context.Context, from, to time.Time, bucket Bucket) (Result, error) {
	start, end := Period(from, to, bucket)
	size := bucket.size()
	n := int(end.Sub(start) / size)
	res := Result{Bucket: bucket, From: start, To: end, Series: make([]Values, len(All))}
	index := map[Series]int{}
	for i, s := range All {
		res.Series[i] = Values{Series: s, Values: make([]int64, n)}
		index[s] = i
	}
	var rows []eventCount
	if c == nil {
		return res, nil
	}
	if err := c.db.WithContext(ctx).Where("hour >= ? AND hour < ?", start, end).Find(&rows).Error; err != nil {
		return Result{}, err
	}
	for _, r := range rows {
		i, ok := index[Series{r.Metric, r.Action}]
		b := int(r.Hour.UTC().Sub(start) / size)
		if ok && b >= 0 && b < n {
			res.Series[i].Values[b] += r.Count
		}
	}
	return res, nil
}
