package directory_test

// The performance gate of object-query (design.md Decision 14): a directory of 20,000 users built
// through the Service write functions only, so that the same generator ran on the old schema
// (the baseline numbers in tasks.md 2.1) and runs on the new one, and the listing, checking and
// writing cases timed on it per dialect. Skipped unless IDP_PERF=1:
//
//	IDP_PERF=1 [IDP_PERF_OUT=file.tsv] go test ./internal/directory/ -run Perf -v -timeout 60m
//
// Each case runs once to warm up, then 5 times; the median is reported against its budget. With
// IDP_PERF_OUT, every measurement is appended to that file as
// dialect<TAB>case<TAB>caller<TAB>ms<TAB>budget-ms.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// ---------------------------------------------------------------------------------------------
// The world: the generated directory and the ids the cases need.

// perfCaller is one of the five callers of Decision 14.
type perfCaller struct {
	name string
	id   uuid.UUID
}

type perfWorld struct {
	dir   *directory.Service
	acc   *access.Service
	gdb   *gorm.DB
	admin directory.Actor // the bootstrap administrator, actor of every generated write

	// The five callers: root (recursive admin on / through the admins group), wide (recursive
	// read on the top folder wide, ~6,500 objects), narrow (recursive read on narrowFolder, 100
	// users), group (one non-recursive members entry on bigGroup), many (50 entries through 5
	// groups).
	callers []perfCaller

	big          uuid.UUID // top folder holding 5,000 users and 20 folders
	wide         uuid.UUID // top folder of ~6,500 objects
	narrowFolder uuid.UUID // a folder at depth 5 below the root, 100 users
	dest         uuid.UUID // a top folder to move into
	folderPrinc  uuid.UUID // a top folder holding a recursive write on narrowFolder as principal

	folders []uuid.UUID // every generated folder
	users   []uuid.UUID // the generated users (not the callers)
	groups  []uuid.UUID // the generated groups (not the callers')
	clients []uuid.UUID

	bigGroup  uuid.UUID // the group of 2,000 members
	bigClient uuid.UUID // the client of 2,000 principals
	deepUser  uuid.UUID // a user in narrowFolder
	wideGroup uuid.UUID // a group below wide
	member50  uuid.UUID // a user below wide with 50 memberships
}

// perfWorkers is how many writes the generator runs at once: SQLite serialises writers, the
// servers take a small pool.
func perfWorkers(gdb *gorm.DB) int {
	if gdb.Dialector.Name() == "sqlite" {
		return 1
	}
	return 4
}

// parallel runs fn(i) for i in [0, n) on workers goroutines, retrying a call that failed on a
// lock (deadlock, busy) up to three times; the first other error stops it.
func parallel(n, workers int, fn func(i int) error) error {
	var (
		mu    sync.Mutex
		first error
		next  int
		wg    sync.WaitGroup
	)
	for range workers {
		wg.Go(func() {
			for {
				mu.Lock()
				if first != nil || next >= n {
					mu.Unlock()
					return
				}
				i := next
				next++
				mu.Unlock()
				var err error
				for try := 0; try < 4; try++ {
					if err = fn(i); err == nil || !retryable(err) {
						break
					}
				}
				if err != nil {
					mu.Lock()
					if first == nil {
						first = fmt.Errorf("item %d: %w", i, err)
					}
					mu.Unlock()
					return
				}
			}
		})
	}
	wg.Wait()
	return first
}

func retryable(err error) bool {
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "deadlock") || strings.Contains(s, "locked") || strings.Contains(s, "busy") ||
		strings.Contains(s, "serialize")
}

var (
	perfGiven  = []string{"Alice", "Alan", "Natalie", "Walter", "Sally", "Albert", "Bob", "Carol", "Dave", "Erin", "Frank", "Grace", "Heidi", "Ivan", "Judy", "Mallory", "Oscar", "Peggy", "Rupert", "Sybil", "Trent", "Victor", "Wendy", "Yusuf", "Zoe"}
	perfFamily = []string{"Smith", "Jones", "Miller", "Brown", "Davis", "Garcia", "Wilson", "Moore", "Taylor", "Clark", "Lewis", "Walker", "Hall", "Young", "King", "Wright", "Scott", "Green", "Baker", "Adams"}
	perfUnits  = []string{"sales", "legal", "ops", "dev", "support", "finance", "hr", "analytics", "research", "marketing"}
)

// buildPerfWorld generates the directory of Decision 14 through the Service write functions:
// 200 folders up to depth 5 below the root, 20,000 users (5,000 in one folder), 500 groups with
// 30,000 memberships (one group of 2,000), 200 clients with 1,000 principals plus one client
// with 2,000, and 2,000 ACL entries. Deterministic but for ids and times.
func buildPerfWorld(t *testing.T, gdb *gorm.DB) *perfWorld {
	t.Helper()
	ctx := context.Background()
	rng := rand.New(rand.NewPCG(14, 2026))
	dir := directory.New(gdb, slog.New(slog.DiscardHandler))
	w := &perfWorld{dir: dir, acc: access.New(gdb, dir), gdb: gdb}
	admins, err := dir.Bootstrap(ctx, "admin", "admin@example.org")
	if err != nil {
		t.Fatal(err)
	}
	adm, err := dir.UserByLogin(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	w.admin = directory.Actor{ID: adm.ID, Name: adm.Username}
	_ = admins
	workers := perfWorkers(gdb)
	fatal := func(what string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	}
	start := time.Now()

	// Folders: 10 top folders; 20 below big; 40 below wide; a chain of 4 below narrowTop ending
	// in narrowFolder (depth 5 below the root); 125 more below the other top folders, up to
	// depth 5. 200 in all, callers included.
	depth := map[uuid.UUID]int{directory.RootID: 0}
	folder := func(parent uuid.UUID, name string) uuid.UUID {
		t.Helper()
		f, err := dir.CreateFolder(ctx, w.admin, parent, name)
		fatal("folder", err)
		depth[f.ID] = depth[parent] + 1
		w.folders = append(w.folders, f.ID)
		return f.ID
	}
	var top []uuid.UUID
	for i := range 10 {
		top = append(top, folder(directory.RootID, fmt.Sprintf("%s-%02d", perfUnits[i], i)))
	}
	w.big, w.wide, w.dest, w.folderPrinc = top[0], top[1], top[5], top[3]
	narrowTop, callersFolder := top[2], top[9]
	var bigSub []uuid.UUID
	for i := range 20 {
		bigSub = append(bigSub, folder(w.big, fmt.Sprintf("%s-b%02d", perfUnits[i%10], i)))
	}
	_ = bigSub
	wideFolders := []uuid.UUID{w.wide}
	for i := range 40 {
		var parent uuid.UUID
		for {
			parent = wideFolders[rng.IntN(len(wideFolders))]
			if depth[parent] < 5 {
				break
			}
		}
		wideFolders = append(wideFolders, folder(parent, fmt.Sprintf("%s-w%02d", perfUnits[rng.IntN(10)], i)))
	}
	p := narrowTop
	for i := range 4 {
		p = folder(p, fmt.Sprintf("deep-%d", i))
	}
	w.narrowFolder = p
	otherFolders := []uuid.UUID{top[2], top[3], top[4], top[5], top[6], top[7], top[8]}
	for i := range 125 {
		var parent uuid.UUID
		for {
			parent = otherFolders[rng.IntN(len(otherFolders))]
			if depth[parent] < 5 {
				break
			}
		}
		otherFolders = append(otherFolders, folder(parent, fmt.Sprintf("%s-o%03d", perfUnits[rng.IntN(10)], i)))
	}
	t.Logf("folders: %d in %v", len(w.folders), time.Since(start).Round(time.Millisecond))

	// Users: 5,000 in big, 6,300 below wide, 100 in narrowFolder, the rest below the other top
	// folders; usernames u00000…, display names "Given Family" (Smith one in 20), 2% disabled.
	type userSpec struct {
		folder uuid.UUID
		in     directory.UserInput
	}
	const nUsers = 20000 - 1 - 4 // the bootstrap administrator and four callers are users too
	specs := make([]userSpec, nUsers)
	for i := range specs {
		var f uuid.UUID
		switch {
		case i < 5000:
			f = w.big
		case i < 11300:
			f = wideFolders[rng.IntN(len(wideFolders))]
		case i < 11400:
			f = w.narrowFolder
		default:
			f = otherFolders[rng.IntN(len(otherFolders))]
		}
		name := fmt.Sprintf("u%05d", i)
		given, family := perfGiven[rng.IntN(len(perfGiven))], perfFamily[rng.IntN(len(perfFamily))]
		if rng.IntN(20) == 0 {
			family = "Smith"
		}
		specs[i] = userSpec{f, directory.UserInput{
			Username: name, Email: name + "@example.org", DisplayName: given + " " + family,
			GivenName: given, FamilyName: family, Enabled: rng.IntN(50) != 0,
		}}
	}
	w.users = make([]uuid.UUID, nUsers)
	t0 := time.Now()
	fatal("users", parallel(nUsers, workers, func(i int) error {
		u, err := dir.CreateUser(ctx, w.admin, specs[i].folder, specs[i].in)
		w.users[i] = u.ID
		return err
	}))
	w.deepUser = w.users[11350]
	w.member50 = w.users[5001] // below wide
	t.Logf("users: %d in %v", nUsers, time.Since(t0).Round(time.Millisecond))

	// Callers, in their own folder: no generated membership, principal or folder entry reaches them.
	callerUser := func(name string) uuid.UUID {
		u, err := dir.CreateUser(ctx, w.admin, callersFolder, directory.UserInput{Username: name, Email: name + "@example.org", Enabled: true})
		fatal("caller", err)
		return u.ID
	}
	wideCaller, narrowCaller, groupCaller, manyCaller := callerUser("wide-caller"), callerUser("narrow-caller"), callerUser("group-caller"), callerUser("many-caller")
	w.callers = []perfCaller{{"root", w.admin.ID}, {"wide", wideCaller}, {"narrow", narrowCaller}, {"group", groupCaller}, {"many", manyCaller}}

	// Groups: 494 generated (100 below wide) and 5 of the many-entries caller; with admins, 500.
	t0 = time.Now()
	const nGroups = 494
	type groupSpec struct {
		folder            uuid.UUID
		name, description string
	}
	gspecs := make([]groupSpec, nGroups)
	for i := range gspecs {
		f := otherFolders[rng.IntN(len(otherFolders))]
		if i < 100 {
			f = wideFolders[rng.IntN(len(wideFolders))]
		}
		unit := perfUnits[rng.IntN(10)]
		gspecs[i] = groupSpec{f, fmt.Sprintf("%s-%03d", unit, i), "Members of the " + unit + " unit"}
	}
	gspecs[200].folder = top[4] // the big group
	w.groups = make([]uuid.UUID, nGroups)
	fatal("groups", parallel(nGroups, workers, func(i int) error {
		g, err := dir.CreateGroup(ctx, w.admin, gspecs[i].folder, gspecs[i].name, gspecs[i].description)
		w.groups[i] = g.ID
		return err
	}))
	w.wideGroup, w.bigGroup = w.groups[50], w.groups[200]
	var manyGroups []uuid.UUID
	for i := range 5 {
		g, err := dir.CreateGroup(ctx, w.admin, callersFolder, fmt.Sprintf("callers-%d", i), "")
		fatal("caller group", err)
		manyGroups = append(manyGroups, g.ID)
		fatal("caller membership", dir.AddMember(ctx, w.admin, g.ID, manyCaller, nil, ""))
	}
	t.Logf("groups: %d in %v", nGroups+5, time.Since(t0).Round(time.Millisecond))

	// Clients: 200, 50 below wide.
	t0 = time.Now()
	const nClients = 200
	cfolders := make([]uuid.UUID, nClients)
	for i := range cfolders {
		if i < 50 {
			cfolders[i] = wideFolders[rng.IntN(len(wideFolders))]
		} else {
			cfolders[i] = otherFolders[rng.IntN(len(otherFolders))]
		}
	}
	cfolders[150] = top[4] // the big client
	w.clients = make([]uuid.UUID, nClients)
	fatal("clients", parallel(nClients, workers, func(i int) error {
		unit := perfUnits[i%10]
		c, _, err := dir.CreateClient(ctx, w.admin, cfolders[i], directory.ClientInput{
			Slug: fmt.Sprintf("app-%03d", i), Name: fmt.Sprintf("%s portal %03d", strings.ToUpper(unit[:1])+unit[1:], i),
			RedirectURIs: []string{fmt.Sprintf("https://app-%03d.example.org/callback", i)},
			GrantTypes:   []string{directory.GrantAuthorizationCode}, LaunchURL: fmt.Sprintf("https://app-%03d.example.org/", i),
		})
		w.clients[i] = c.ID
		return err
	}))
	w.bigClient = w.clients[150]
	t.Logf("clients: %d in %v", nClients, time.Since(t0).Round(time.Millisecond))

	// Memberships: 2,000 in the big group, 50 for member50, the rest skewed over the other
	// groups (a few big, many small); one in ten expires within a year.
	t0 = time.Now()
	type pair struct{ g, u uuid.UUID }
	seen := map[pair]bool{}
	var ms []pair
	addPair := func(g, u uuid.UUID) {
		if !seen[pair{g, u}] {
			seen[pair{g, u}] = true
			ms = append(ms, pair{g, u})
		}
	}
	for _, i := range rng.Perm(nUsers)[:2000] {
		addPair(w.bigGroup, w.users[i])
	}
	for _, i := range rng.Perm(nGroups)[:51] {
		if w.groups[i] != w.bigGroup && len(ms) < 2050 {
			addPair(w.groups[i], w.member50)
		}
	}
	others := slices.DeleteFunc(slices.Clone(w.groups), func(id uuid.UUID) bool { return id == w.bigGroup })
	for len(ms) < 30000 {
		r := rng.Float64()
		addPair(others[int(float64(len(others))*r*r*r)], w.users[rng.IntN(nUsers)])
	}
	expiry := make([]*time.Time, len(ms))
	for i := range expiry {
		if rng.IntN(10) == 0 {
			e := time.Now().Add(time.Duration(30+rng.IntN(335)) * 24 * time.Hour)
			expiry[i] = &e
		}
	}
	fatal("memberships", parallel(len(ms), workers, func(i int) error {
		return dir.AddMember(ctx, w.admin, ms[i].g, ms[i].u, expiry[i], "")
	}))
	t.Logf("memberships: %d in %v", len(ms), time.Since(t0).Round(time.Millisecond))

	// Principals: 2,000 on the big client (users, groups, folders), 1,000 over the others.
	t0 = time.Now()
	type admission struct{ c, p uuid.UUID }
	seenA := map[admission]bool{}
	var as []admission
	pick := func() uuid.UUID {
		switch r := rng.IntN(100); {
		case r < 85:
			return w.users[rng.IntN(nUsers)]
		case r < 97:
			return w.groups[rng.IntN(nGroups)]
		default:
			return w.folders[rng.IntN(len(w.folders))]
		}
	}
	for len(as) < 2000 {
		a := admission{w.bigClient, pick()}
		if !seenA[a] {
			seenA[a] = true
			as = append(as, a)
		}
	}
	for len(as) < 3000 {
		c := w.clients[rng.IntN(nClients)]
		if c == w.bigClient {
			continue
		}
		a := admission{c, pick()}
		if !seenA[a] {
			seenA[a] = true
			as = append(as, a)
		}
	}
	fatal("principals", parallel(len(as), workers, func(i int) error {
		return dir.AddClientPrincipal(ctx, w.admin, as[i].c, as[i].p)
	}))
	t.Logf("principals: %d in %v", len(as), time.Since(t0).Round(time.Millisecond))

	// ACL entries: the callers' (1 + 1 + 1 + 50; the root's comes from the bootstrap), a folder
	// principal's recursive write on narrowFolder, and random ones up to 2,000. Random
	// principals are generated users and groups and folders other than the root and the
	// callers' folder, so that no random entry reaches a caller.
	t0 = time.Now()
	type entry struct {
		target, principal uuid.UUID
		p                 access.Permission
		inherit           bool
	}
	isFolder := map[uuid.UUID]bool{}
	for _, f := range w.folders {
		isFolder[f] = true
	}
	perms := []access.Permission{access.Read, access.Write, access.Members, access.Create, access.Delete, access.Credentials, access.ACL, access.Admin}
	randomTarget := func() uuid.UUID {
		switch r := rng.IntN(100); {
		case r < 40:
			return w.folders[rng.IntN(len(w.folders))]
		case r < 70:
			return w.users[rng.IntN(nUsers)]
		case r < 90:
			return w.groups[rng.IntN(nGroups)]
		default:
			return w.clients[rng.IntN(nClients)]
		}
	}
	es := []entry{
		{w.wide, wideCaller, access.Read, true},
		{w.narrowFolder, narrowCaller, access.Read, true},
		{w.bigGroup, groupCaller, access.Members, false},
		{w.narrowFolder, w.folderPrinc, access.Write, true},
	}
	seenE := map[[3]any]bool{}
	for _, e := range es {
		seenE[[3]any{e.target, e.principal, e.p}] = true
	}
	for len(es) < 4+50 {
		tg := randomTarget()
		e := entry{tg, manyGroups[len(es)%5], perms[rng.IntN(len(perms))], isFolder[tg] && rng.IntN(2) == 0}
		if k := [3]any{e.target, e.principal, e.p}; !seenE[k] {
			seenE[k] = true
			es = append(es, e)
		}
	}
	for len(es) < 2000-1 {
		var pr uuid.UUID
		switch r := rng.IntN(100); {
		case r < 50:
			pr = w.groups[rng.IntN(nGroups)]
		case r < 85:
			pr = w.users[rng.IntN(nUsers)]
		default:
			pr = w.folders[rng.IntN(len(w.folders))]
			if pr == callersFolder {
				continue
			}
		}
		tg := randomTarget()
		e := entry{tg, pr, perms[rng.IntN(len(perms))], isFolder[tg] && rng.IntN(2) == 0}
		if k := [3]any{e.target, e.principal, e.p}; !seenE[k] {
			seenE[k] = true
			es = append(es, e)
		}
	}
	fatal("entries", parallel(len(es), workers, func(i int) error {
		_, err := w.acc.GrantAsSystem(ctx, es[i].target, es[i].principal, es[i].p, es[i].inherit)
		return err
	}))
	t.Logf("entries: %d in %v", len(es)+1, time.Since(t0).Round(time.Millisecond))
	t.Logf("generated in %v", time.Since(start).Round(time.Millisecond))
	// A server database has its statistics: PostgreSQL's autovacuum and InnoDB's persistent
	// statistics refresh them after a bulk load like this one, so the measurement does too.
	// SQLite gathers none unless told; the binary never runs ANALYZE, so neither does this.
	switch gdb.Dialector.Name() {
	case "postgres":
		fatal("analyze", gdb.Exec("ANALYZE").Error)
	case "mysql":
		fatal("analyze", gdb.Exec("ANALYZE TABLE directory_objects, memberships, acl_entries, users, user_groups, clients, client_principals").Error)
	}
	return w
}

// ---------------------------------------------------------------------------------------------
// Measuring.

type perfResult struct {
	name, caller string
	ms           float64
	budget       time.Duration
}

type perfRecorder struct {
	dialect string
	results []perfResult
}

// perfRuns is how many timed runs a case gets after its warm-up.
const perfRuns = 5

func median(ds []time.Duration) time.Duration {
	s := slices.Clone(ds)
	slices.Sort(s)
	return s[len(s)/2]
}

func (r *perfRecorder) add(name, caller string, d, budget time.Duration) {
	r.results = append(r.results, perfResult{name, caller, float64(d.Microseconds()) / 1000, budget})
}

// time runs fn once to warm up and perfRuns times measured, recording the median.
func (r *perfRecorder) time(t *testing.T, name, caller string, budget time.Duration, fn func() error) {
	t.Helper()
	if err := fn(); err != nil {
		t.Fatalf("%s (%s): %v", name, caller, err)
	}
	ds := make([]time.Duration, perfRuns)
	for i := range ds {
		t0 := time.Now()
		if err := fn(); err != nil {
			t.Fatalf("%s (%s): %v", name, caller, err)
		}
		ds[i] = time.Since(t0)
	}
	r.add(name, caller, median(ds), budget)
}

func (r *perfRecorder) report(t *testing.T) {
	t.Helper()
	var b strings.Builder
	fmt.Fprintf(&b, "\n%-48s %-8s %10s %8s\n", "case ("+r.dialect+")", "caller", "ms", "budget")
	var tsv strings.Builder
	for _, x := range r.results {
		over := ""
		if x.ms > float64(x.budget.Microseconds())/1000 {
			over = "  OVER"
		}
		fmt.Fprintf(&b, "%-48s %-8s %10.2f %8s%s\n", x.name, x.caller, x.ms, x.budget, over)
		fmt.Fprintf(&tsv, "%s\t%s\t%s\t%.2f\t%d\n", r.dialect, x.name, x.caller, x.ms, x.budget.Milliseconds())
	}
	t.Log(b.String())
	if out := os.Getenv("IDP_PERF_OUT"); out != "" {
		f, err := os.OpenFile(out, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.WriteString(tsv.String()); err != nil {
			t.Fatal(err)
		}
	}
}

// perfCase is one timed call: name, the caller it runs for ("" for none), budget, the call.
type perfCase struct {
	name, caller string
	budget       time.Duration
	run          func() error
}

const (
	budgetCheck = 5 * time.Millisecond
	budgetPage  = 20 * time.Millisecond
	budgetCount = 50 * time.Millisecond
	budgetWrite = 20 * time.Millisecond
	budgetMove  = time.Second
)

func TestPerf(t *testing.T) {
	if os.Getenv("IDP_PERF") != "1" {
		t.Skip("IDP_PERF=1 runs the performance gate")
	}
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		t0 := time.Now()
		w := buildPerfWorld(t, gdb)
		t.Logf("%s: world built in %v", gdb.Dialector.Name(), time.Since(t0).Round(time.Second))
		rec := &perfRecorder{dialect: gdb.Dialector.Name()}
		for _, c := range append(commonCases(t, w), listingCases(t, w)...) {
			rec.time(t, c.name, c.caller, c.budget, c.run)
		}
		userWrites(t, w, rec)
		folderMove(t, w, rec)
		rec.report(t)
	})
}

// ---------------------------------------------------------------------------------------------
// Cases every schema answers through the same calls.

func commonCases(t *testing.T, w *perfWorld) []perfCase {
	t.Helper()
	ctx := context.Background()
	var cs []perfCase
	add := func(name, caller string, budget time.Duration, run func() error) {
		cs = append(cs, perfCase{name, caller, budget, run})
	}
	// Checks, each caller, on a deep user, a group, a deep folder.
	for _, c := range w.callers {
		for _, tg := range []struct {
			name string
			id   uuid.UUID
		}{{"deep user", w.deepUser}, {"group", w.wideGroup}, {"deep folder", w.narrowFolder}} {
			add("Can read "+tg.name, c.name, budgetCheck, func() error {
				_, err := w.acc.Can(ctx, c.id, access.Read, tg.id)
				return err
			})
			add("CanRecursively read "+tg.name, c.name, budgetCheck, func() error {
				_, err := w.acc.CanRecursively(ctx, c.id, access.Read, tg.id)
				return err
			})
		}
	}
	add("Locate deep user", "", budgetCheck, func() error { _, err := w.dir.Locate(ctx, w.deepUser); return err })
	add("Item (single load) deep user", "", budgetCheck, func() error { _, err := w.dir.Item(ctx, w.deepUser); return err })
	add("Item (single load) client", "", budgetCheck, func() error { _, err := w.dir.Item(ctx, w.bigClient); return err })

	// Effective on a page of 50 users of big and the folders above them.
	page, err := w.dir.Find(ctx, directory.ObjectQuery{Kinds: []string{directory.KindUser}, Parent: &w.big, Allowed: directory.Unrestricted(), Users: directory.UsersAll, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	seen := map[string]bool{}
	for _, it := range page.Items {
		for _, p := range append(directory.Ancestors(it.Path), it.Path) {
			if !seen[p] {
				seen[p] = true
				paths = append(paths, p)
			}
		}
	}
	for _, c := range w.callers {
		add("Effective 50 objects + folders above", c.name, budgetPage, func() error {
			_, err := w.acc.Effective(ctx, c.id, paths)
			return err
		})
	}

	// Entries and Holders.
	add("Entries deep user", "", budgetPage, func() error { _, err := w.acc.Entries(ctx, w.deepUser); return err })
	add("Entries deep folder", "", budgetPage, func() error { _, err := w.acc.Entries(ctx, w.narrowFolder); return err })
	add("Holders read deep user", "", budgetPage, func() error { _, err := w.acc.Holders(ctx, access.Read, w.deepUser); return err })
	add("Holders write deep user (folder principal)", "", budgetPage, func() error {
		_, err := w.acc.Holders(ctx, access.Write, w.deepUser)
		return err
	})
	return cs
}

// ---------------------------------------------------------------------------------------------
// Listings, as the handlers run them: the caller's Grants read first (one statement), the
// condition rendered in Go (scoped for a parent listing), then one Find, or a mapping listing.
// Case names follow the baseline's where the question is the same (Children → parent=, Search →
// ranked Find, MemberPage/MembershipPage → MembershipRows, ClientPrincipals → ClientPrincipalRows).

func listingCases(t *testing.T, w *perfWorld) []perfCase {
	t.Helper()
	ctx := context.Background()
	var cs []perfCase
	add := func(name, caller string, budget time.Duration, run func() error) {
		cs = append(cs, perfCase{name, caller, budget, run})
	}
	grants := func(id uuid.UUID) access.Grants {
		t.Helper()
		g, err := w.acc.Grants(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	find := func(q directory.ObjectQuery) directory.Page {
		t.Helper()
		p, err := w.dir.Find(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	scopeOf := func(id uuid.UUID) string {
		o, err := w.dir.Locate(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return o.Path
	}
	// listing times Grants + the condition + Find, scoped to scope when it is set.
	listing := func(name string, c perfCaller, budget time.Duration, q directory.ObjectQuery, scope string) {
		add(name, c.name, budget, func() error {
			g, err := w.acc.Grants(ctx, c.id)
			if err != nil {
				return err
			}
			q.Allowed = g.Scoped(access.Read, false, scope)
			_, err = w.dir.Find(ctx, q)
			return err
		})
	}
	// paged adds first page, count and (when there is a second page) cursor of q.
	paged := func(label string, c perfCaller, q directory.ObjectQuery, scope string) {
		q.Limit = 50
		listing(label+", first page", c, budgetPage, q, scope)
		cq := q
		cq.Limit = 0
		listing(label+", count", c, budgetCount, cq, scope)
		pq := q
		pq.Allowed = grants(c.id).Scoped(access.Read, false, scope)
		if next := find(pq).Next; next != nil {
			nq := q
			nq.After = next
			listing(label+", cursor", c, budgetPage, nq, scope)
		}
	}
	bigPath := scopeOf(w.big)
	for _, c := range w.callers {
		add("Grants + condition read", c.name, budgetCheck, func() error {
			g, err := w.acc.Grants(ctx, c.id)
			_ = g.Condition(access.Read, false)
			return err
		})

		// parent=big across kinds, every user state (the folder page), scoped condition.
		paged("Children big folder", c, directory.ObjectQuery{Parent: &w.big, Users: directory.UsersAll}, bigPath)

		// kind=user, active users: first page, a cursor deep in the list, count.
		uq := directory.ObjectQuery{Kinds: []string{directory.KindUser}, Users: directory.UsersActive, Limit: 50}
		listing("Find kind=user, first page", c, budgetPage, uq, "")
		cq := uq
		cq.Limit = 0
		listing("Find kind=user, count", c, budgetCount, cq, "")
		dq := uq
		dq.Allowed = grants(c.id).Condition(access.Read, false)
		dq.Limit = 0
		if total := find(dq).Total; total > 1 {
			dq.Limit = int(min(total/2, 10000))
			if mid := find(dq).Next; mid != nil {
				nq := uq
				nq.After = mid
				listing("Find kind=user, deep cursor", c, budgetPage, nq, "")
			}
		}
	}

	// Ranked: across kinds (Search today) and kind=user, every user state; root and wide.
	for _, c := range w.callers[:2] {
		for _, q := range []string{"al", "u05", "smith"} {
			paged("Search q="+q+" across kinds", c, directory.ObjectQuery{Q: q, Users: directory.UsersAll}, "")
			paged("Find kind=user q="+q, c, directory.ObjectQuery{Kinds: []string{directory.KindUser}, Q: q, Users: directory.UsersAll}, "")
		}
		// The relation filters of the search.
		paged("member_of big group", c, directory.ObjectQuery{MemberOf: &w.bigGroup, Users: directory.UsersAll}, "")
		paged("member member50", c, directory.ObjectQuery{Member: &w.member50}, "")
		paged("principal_of big client", c, directory.ObjectQuery{PrincipalOf: &w.bigClient, Users: directory.UsersAll}, "")
	}

	// Mapping listings: members, memberships, client principals; with and without q.
	for _, c := range w.callers[:2] {
		type rel struct {
			name string
			rows func(directory.MappingQuery) (*uuid.UUID, error)
		}
		for _, rl := range []rel{
			{"MemberPage big group", func(q directory.MappingQuery) (*uuid.UUID, error) {
				q.Group = &w.bigGroup
				r, err := w.dir.MembershipRows(ctx, q)
				return r.Next, err
			}},
			{"MembershipPage member50", func(q directory.MappingQuery) (*uuid.UUID, error) {
				q.User = &w.member50
				r, err := w.dir.MembershipRows(ctx, q)
				return r.Next, err
			}},
			{"ClientPrincipalRows big client", func(q directory.MappingQuery) (*uuid.UUID, error) {
				r, err := w.dir.ClientPrincipalRows(ctx, w.bigClient, q)
				return r.Next, err
			}},
		} {
			for _, q := range []string{"", "al"} {
				label := rl.name
				if q != "" {
					label += " q=" + q
				}
				run := func(mq directory.MappingQuery) func() error {
					return func() error {
						if mq.Q != "" {
							cond, err := w.acc.Allowed(ctx, c.id, access.Read, false)
							if err != nil {
								return err
							}
							mq.Read = cond
						}
						_, err := rl.rows(mq)
						return err
					}
				}
				add(label+", first page", c.name, budgetPage, run(directory.MappingQuery{Q: q, Limit: 50}))
				add(label+", count", c.name, budgetCount, run(directory.MappingQuery{Q: q}))
				first := directory.MappingQuery{Q: q, Limit: 50}
				if q != "" {
					first.Read = grants(c.id).Condition(access.Read, false)
				}
				next, err := rl.rows(first)
				if err != nil {
					t.Fatal(err)
				}
				if next != nil {
					add(label+", cursor", c.name, budgetPage, run(directory.MappingQuery{Q: q, After: next, Limit: 50}))
				}
			}
		}
	}
	return cs
}

// ---------------------------------------------------------------------------------------------
// Writes.

// userWrites times create, rename, move and delete of a user that, before the rename, gets 50
// memberships, 5 entries (3 as principal, 2 as target) and 3 admissions; one warm-up round.
func userWrites(t *testing.T, w *perfWorld, rec *perfRecorder) {
	t.Helper()
	ctx := context.Background()
	var create, rename, move, del []time.Duration
	for i := range perfRuns + 1 {
		name := fmt.Sprintf("perf-user-%d", i)
		t0 := time.Now()
		u, err := w.dir.CreateUser(ctx, w.admin, w.wide, directory.UserInput{Username: name, Email: name + "@example.org", Enabled: true})
		d0 := time.Since(t0)
		if err != nil {
			t.Fatal(err)
		}
		for _, g := range w.groups[300:350] {
			if err := w.dir.AddMember(ctx, w.admin, g, u.ID, nil, ""); err != nil {
				t.Fatal(err)
			}
		}
		for j, tg := range w.users[12000:12003] {
			if _, err := w.acc.GrantAsSystem(ctx, tg, u.ID, access.Read, false); err != nil {
				t.Fatal(err, j)
			}
		}
		for _, pr := range w.groups[400:402] {
			if _, err := w.acc.GrantAsSystem(ctx, u.ID, pr, access.Write, false); err != nil {
				t.Fatal(err)
			}
		}
		for _, c := range w.clients[60:63] {
			if err := w.dir.AddClientPrincipal(ctx, w.admin, c, u.ID); err != nil {
				t.Fatal(err)
			}
		}
		newName := name + "-renamed"
		t0 = time.Now()
		_, err = w.dir.UpdateUser(ctx, w.admin, u.ID, directory.UserPatch{Username: &newName})
		d1 := time.Since(t0)
		if err != nil {
			t.Fatal(err)
		}
		t0 = time.Now()
		err = w.dir.Move(ctx, w.admin, u.ID, w.dest)
		d2 := time.Since(t0)
		if err != nil {
			t.Fatal(err)
		}
		t0 = time.Now()
		err = w.dir.DeleteUser(ctx, w.admin, u.ID)
		d3 := time.Since(t0)
		if err != nil {
			t.Fatal(err)
		}
		if i > 0 {
			create, rename, move, del = append(create, d0), append(rename, d1), append(move, d2), append(del, d3)
		}
	}
	rec.add("create user", "", median(create), budgetWrite)
	rec.add("rename user (50 memberships, 5 entries, 3 adm.)", "", median(rename), budgetWrite)
	rec.add("move user (50 memberships, 5 entries, 3 adm.)", "", median(move), budgetWrite)
	rec.add("delete user (50 memberships, 5 entries, 3 adm.)", "", median(del), budgetWrite)
}

// folderMove times moving big (5,000 users, 20 folders) into dest and back, one warm-up round
// trip; the median over both directions.
func folderMove(t *testing.T, w *perfWorld, rec *perfRecorder) {
	t.Helper()
	ctx := context.Background()
	var ds []time.Duration
	for i := range perfRuns + 1 {
		for _, to := range []uuid.UUID{w.dest, directory.RootID} {
			t0 := time.Now()
			err := w.dir.Move(ctx, w.admin, w.big, to)
			d := time.Since(t0)
			if err != nil {
				t.Fatal(errors.Join(fmt.Errorf("move big"), err))
			}
			if i > 0 {
				ds = append(ds, d)
			}
		}
	}
	rec.add("move folder (5,000 users, 20 folders)", "", median(ds), budgetMove)
}
