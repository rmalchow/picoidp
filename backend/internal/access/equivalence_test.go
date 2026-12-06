package access

// The equivalence test of object-query (design.md Decision 20): every access question of a
// directory built through the Service write functions, answered by the old decision logic over a
// snapshot (oracle_test.go, snapshot_test.go) and by the production code, must get the same
// answer. Stage 1 (the old schema) compared the oracle with the old production code. Stage 2 (this
// file) compares it with the new code (the access condition of condition.go) and with the EXISTS
// predicate of exists_test.go; the directory, the questions and the comparison stayed.
//
// IDP_EQUIV_SEEDS (comma-separated integers) adds seeds to the fixed one; a failure names its
// seed. The race detector makes it take longer than CI's timeout (it asks millions of questions,
// with no concurrency of its own to check): it is skipped under -race unless IDP_EQUIV_SEEDS is
// set; run it with go test -run TestEquivalence ./internal/access.

import (
	"fmt"
	"log/slog"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// equivSeed is the fixed seed of the generated part.
const equivSeed = 20261206

func equivSeeds(t *testing.T) []uint64 {
	seeds := []uint64{equivSeed}
	for v := range strings.SplitSeq(os.Getenv("IDP_EQUIV_SEEDS"), ",") {
		if v = strings.TrimSpace(v); v == "" {
			continue
		}
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			t.Fatalf("IDP_EQUIV_SEEDS: %q is not a seed", v)
		}
		seeds = append(seeds, n)
	}
	return seeds
}

func TestEquivalence(t *testing.T) {
	if raceOn && os.Getenv("IDP_EQUIV_SEEDS") == "" {
		t.Skip("slow under the race detector; run without -race, or set IDP_EQUIV_SEEDS")
	}
	for _, seed := range equivSeeds(t) {
		t.Run(fmt.Sprint("seed=", seed), func(t *testing.T) {
			dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
				start := time.Now()
				fx := buildEquiv(t, gdb, seed)
				built := time.Since(start)
				compareAll(t, fx)
				t.Logf("seed %d: %d objects, %d entries, %d callers; built in %s, compared in %s",
					seed, len(fx.sn.objects), len(fx.sn.entries), len(fx.callers), built, time.Since(start)-built)
			})
		})
	}
}

// equivFixture is the directory of the test with its services and snapshot.
type equivFixture struct {
	t     *testing.T
	seed  uint64
	gdb   *gorm.DB
	s     *Service
	dir   *directory.Service
	admin directory.Actor
	now   time.Time
	sn    *snapshot
	// callers are every user, plus an id that names nothing; heavy are the callers of the
	// questions asked per (object, object) pair: the hand-built callers, the nobody, and a few
	// generated users.
	callers, heavy []uuid.UUID
	// folders for the Parent and Under listings.
	parents, unders []uuid.UUID
	fails           atomic.Int64
}

// errorf reports a disagreement, naming the seed; it stops reporting after 30.
func (fx *equivFixture) errorf(format string, args ...any) {
	if fx.fails.Add(1) <= 30 {
		fx.t.Errorf("seed %d: "+format, append([]any{fx.seed}, args...)...)
	}
}

// builder creates the directory through the Service write functions.
type builder struct {
	t       *testing.T
	dir     *directory.Service
	s       *Service
	root    directory.Actor
	folders []uuid.UUID // the root included
	users   []uuid.UUID
	groups  []uuid.UUID
	clients []uuid.UUID
	depth   map[uuid.UUID]int
}

func (b *builder) folder(parent uuid.UUID, name string) uuid.UUID {
	b.t.Helper()
	f, err := b.dir.CreateFolder(ctx, b.root, parent, name)
	if err != nil {
		b.t.Fatalf("folder %s: %v", name, err)
	}
	b.folders = append(b.folders, f.ID)
	b.depth[f.ID] = f.Depth()
	return f.ID
}

func (b *builder) user(folder uuid.UUID, name, display string) uuid.UUID {
	b.t.Helper()
	return b.userIn(folder, directory.UserInput{Username: name, Email: name + "@example.org", DisplayName: display, Enabled: true})
}

func (b *builder) userIn(folder uuid.UUID, in directory.UserInput) uuid.UUID {
	b.t.Helper()
	u, err := b.dir.CreateUser(ctx, b.root, folder, in)
	if err != nil {
		b.t.Fatalf("user %s: %v", in.Username, err)
	}
	b.users = append(b.users, u.ID)
	return u.ID
}

func (b *builder) group(folder uuid.UUID, name, desc string) uuid.UUID {
	b.t.Helper()
	g, err := b.dir.CreateGroup(ctx, b.root, folder, name, desc)
	if err != nil {
		b.t.Fatalf("group %s: %v", name, err)
	}
	b.groups = append(b.groups, g.ID)
	return g.ID
}

func (b *builder) client(folder uuid.UUID, slug, name string) uuid.UUID {
	b.t.Helper()
	c, _, err := b.dir.CreateClient(ctx, b.root, folder, directory.ClientInput{
		Slug: slug, Name: name, RedirectURIs: []string{"https://" + slug + ".example.org/cb"},
		GrantTypes: []string{directory.GrantAuthorizationCode},
	})
	if err != nil {
		b.t.Fatalf("client %s: %v", slug, err)
	}
	b.clients = append(b.clients, c.ID)
	return c.ID
}

func (b *builder) member(group, user uuid.UUID, expires *time.Time) {
	b.t.Helper()
	if err := b.dir.AddMember(ctx, b.root, group, user, expires, ""); err != nil {
		b.t.Fatalf("member: %v", err)
	}
}

func (b *builder) grant(target, principal uuid.UUID, p Permission, inherit bool) {
	b.t.Helper()
	if _, err := b.s.GrantAsSystem(ctx, target, principal, p, inherit); err != nil {
		b.t.Fatalf("grant %s: %v", p, err)
	}
}

func (b *builder) move(id, to uuid.UUID) error { return b.dir.Move(ctx, b.root, id, to) }

// buildEquiv builds the fixed prefix and the generated part of seed (Decision 20.1), moves some
// objects after the grants, and loads the snapshot.
func buildEquiv(t *testing.T, gdb *gorm.DB, seed uint64) *equivFixture {
	t.Helper()
	dir := directory.New(gdb, slog.New(slog.DiscardHandler))
	s := New(gdb, dir)
	b := &builder{t: t, dir: dir, s: s, depth: map[uuid.UUID]int{directory.RootID: 1}}
	admins, err := dir.Bootstrap(ctx, "admin", "admin@example.org")
	if err != nil {
		t.Fatal(err)
	}
	admin, err := dir.UserByLogin(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	b.root = directory.Actor{ID: admin.ID, Name: admin.Username}
	b.folders, b.users, b.groups = []uuid.UUID{directory.RootID}, []uuid.UUID{admin.ID}, []uuid.UUID{admins}
	R := directory.RootID
	day := 24 * time.Hour
	yesterday, nextMonth := time.Now().Add(-day), time.Now().Add(30*day)

	// The fixed prefix.
	S := b.folder(R, "staff")
	E := b.folder(S, "eng")
	X1 := b.folder(E, "x1")
	X2 := b.folder(X1, "x2")
	X3 := b.folder(X2, "x3")
	A := b.folder(R, "apps")
	T := b.folder(A, "tools")
	C := b.folder(R, "contractors")
	M := b.folder(S, "movable")
	M1 := b.folder(M, "m1")

	leafroot := b.user(R, "leafroot", "Leaf Root")
	alice := b.user(E, "alice", "Alice Smith")
	bob := b.user(E, "bob", "Bob Jones")
	zoe := b.user(C, "zoe", "Zoe Alder")
	dora := b.user(S, "dora", "Dora Smith")
	rooter := b.user(C, "rooter", "Root Reader")
	rootnr := b.user(A, "rootnr", "Root Writer")
	same := b.user(T, "same", "Same Folder")
	nested := b.user(C, "nested", "Nested Ranges")
	leafer := b.user(C, "leafer", "Leaf Writer")
	deep := b.user(R, "deep", "Deep Down")
	lone := b.user(C, "lone", "Lone Wolf")
	exp := b.user(C, "exp", "Expired Member")
	mover := b.user(M1, "mover", "Mover Moved")
	mu := b.user(M, "mu", "Mu Member")

	wikied := b.group(S, "wiki-editors", "edit the wiki")
	deepgrp := b.group(X3, "deepgrp", "far below")
	oldgrp := b.group(C, "oldgrp", "expired admins")
	rootgrp := b.group(R, "rootgrp", "in the root")
	mgrp := b.group(M, "mgrp", "moves along")

	wiki := b.client(A, "wiki", "Team wiki")
	crm := b.client(A, "crm", "Alpha CRM")

	b.member(wikied, zoe, nil)
	b.member(wikied, alice, &nextMonth)
	b.member(wikied, exp, nil)
	b.member(oldgrp, exp, &yesterday) // expired, in a group holding entries
	b.member(rootgrp, deep, nil)
	b.member(mgrp, mu, nil)
	b.member(deepgrp, bob, nil)

	b.grant(T, R, Members, false)           // the root folder as principal
	b.grant(C, R, Write, false)             //
	b.grant(R, rooter, Read, true)          // recursive on the root: the short-cut
	b.grant(R, rootnr, Write, false)        // non-recursive on the root
	b.grant(S, same, Read, true)            // recursive and non-recursive on one folder
	b.grant(S, same, Admin, false)          //
	b.grant(S, nested, Read, true)          // nested ranges, same permission
	b.grant(E, nested, Read, true)          //
	b.grant(E, nested, Write, true)         // a range of another permission inside
	b.grant(X1, nested, Create, true)       // and one more inside that
	b.grant(X2, nested, Write, true)        // same permission inside a write range
	b.grant(alice, nested, Read, false)     // an id inside a range, same permission
	b.grant(alice, nested, Delete, false)   // and a different one
	b.grant(leafroot, leafer, Write, false) // a leaf in the root folder
	b.grant(deepgrp, deep, Members, false)  // upward read through five levels
	b.grant(A, oldgrp, Admin, true)         // held by a group with an expired membership
	b.grant(A, S, Read, true)               // a folder principal above a group's folder (zoe via wiki-editors)
	b.grant(wiki, S, Credentials, false)    //
	b.grant(wiki, zoe, Credentials, false)  // entries on clients
	b.grant(crm, wikied, Write, false)      //
	b.grant(crm, rootgrp, Admin, false)     //
	b.grant(mover, dora, Write, false)      // an entry on a user that moves
	b.grant(M, dora, Admin, true)           // on a folder that moves
	b.grant(M1, mgrp, Read, true)           //
	b.grant(T, dora, Create, false)         //
	b.grant(bob, alice, Members, false)     // a user as principal
	_ = lone                                // in no group, no entry of its own

	// The generated part.
	r := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	pick := func(ids []uuid.UUID) uuid.UUID { return ids[r.IntN(len(ids))] }
	gen := []uuid.UUID{R}
	for i := range 15 {
		var parent uuid.UUID
		for {
			parent = pick(gen)
			if b.depth[parent] < 4 {
				break
			}
		}
		gen = append(gen, b.folder(parent, fmt.Sprintf("g%02d", i)))
	}
	displays := []string{"Alice Smith", "Al Jones", "Bob Smith", "Carol King", "Dan Alder", "Eve Walsh"}
	var genUsers []uuid.UUID
	for i := range 20 {
		name := fmt.Sprintf("u%02d", i)
		in := directory.UserInput{Username: name, Email: name + "@example.org", DisplayName: displays[r.IntN(len(displays))], Enabled: i != 0}
		folder := pick(b.folders)
		switch i {
		case 1: // awaiting approval: only a sign-up makes one
			id := uuid.Must(uuid.NewV7())
			if _, err := dir.SignUpUser(ctx, id, folder, in, true, nil); err != nil {
				t.Fatal(err)
			}
			b.users = append(b.users, id)
			genUsers = append(genUsers, id)
			continue
		case 2: // expired
			in.ExpiresAt = &yesterday
		}
		genUsers = append(genUsers, b.userIn(folder, in))
	}
	descs := []string{"alpha team", "Smith family", "ops", ""}
	var genGroups []uuid.UUID
	for i := range 6 {
		genGroups = append(genGroups, b.group(pick(b.folders), fmt.Sprintf("gg%d", i), descs[r.IntN(len(descs))]))
	}
	pairs := map[[2]uuid.UUID]bool{}
	for len(pairs) < 25 {
		g, u := pick(genGroups), pick(b.users)
		if pairs[[2]uuid.UUID{g, u}] {
			continue
		}
		pairs[[2]uuid.UUID{g, u}] = true
		var exp *time.Time
		switch {
		case len(pairs) <= 2:
			exp = &yesterday
		case r.IntN(3) == 0:
			exp = &nextMonth
		}
		b.member(g, u, exp)
	}
	for i := range 4 {
		b.client(pick(b.folders), fmt.Sprintf("gc%d", i), fmt.Sprintf("Gen Client %d", i))
	}
	var targets []uuid.UUID
	targets = append(append(append(append(targets, b.folders...), b.users...), b.groups...), b.clients...)
	var principals []uuid.UUID
	principals = append(append(append(principals, b.folders...), b.users...), b.groups...)
	isFolder := func(id uuid.UUID) bool { return slices.Contains(b.folders, id) }
	for range 40 {
		target := pick(targets)
		b.grant(target, pick(principals), all[r.IntN(len(all))], isFolder(target) && r.IntN(2) == 0)
	}

	// Moves after the grants: a folder with entries and leaves below it, a user with an entry
	// on it, and generated ones.
	if err := b.move(M, A); err != nil {
		t.Fatal(err)
	}
	if err := b.move(mover, T); err != nil {
		t.Fatal(err)
	}
	moved := 0
	for _, f := range gen[1:] {
		if moved == 2 {
			break
		}
		if err := b.move(f, pick(b.folders)); err == nil {
			moved++
		}
	}
	for range 3 {
		_ = b.move(pick(genUsers), pick(b.folders)) // a move to its own folder changes nothing
	}

	fx := &equivFixture{t: t, seed: seed, gdb: gdb, s: s, dir: dir, admin: b.root, now: time.Now()}
	if fx.sn, err = loadSnapshot(gdb); err != nil {
		t.Fatal(err)
	}
	for _, o := range fx.sn.objects {
		if o.Kind == directory.KindUser {
			fx.callers = append(fx.callers, o.ID)
		}
	}
	nobody := uuid.Must(uuid.NewV7())
	fx.callers = append(fx.callers, nobody)
	fx.heavy = []uuid.UUID{admin.ID, rooter, rootnr, same, nested, leafer, deep, lone, exp, zoe, dora, mu, alice, nobody}
	fx.heavy = append(fx.heavy, genUsers[:5]...)
	fx.parents = []uuid.UUID{R, S, A, M, gen[len(gen)-1]}
	fx.unders = []uuid.UUID{R, S, A, gen[1]}
	return fx
}

// checkInvariants asserts what the access rules rely on and the schema does not say (Decision
// 20.2).
func checkInvariants(fx *equivFixture) {
	sn := fx.sn
	for _, e := range sn.entries {
		target, ok := sn.byID[e.TargetID]
		if !ok {
			fx.errorf("entry %s: target %s does not exist", e.ID, e.TargetID)
			continue
		}
		if e.Inherit && target.Kind != directory.KindFolder {
			fx.errorf("entry %s: recursive on a %s", e.ID, target.Kind)
		}
		if e.TargetPath != target.Path {
			fx.errorf("entry %s: target path %s, the target's is %s", e.ID, e.TargetPath, target.Path)
		}
		principal, ok := sn.byID[e.PrincipalID]
		switch {
		case !ok:
			fx.errorf("entry %s: principal %s does not exist", e.ID, e.PrincipalID)
		case principal.Kind == directory.KindClient:
			fx.errorf("entry %s: a client as principal", e.ID)
		case principal.Kind != e.PrincipalKind:
			fx.errorf("entry %s: principal kind %s, the principal is a %s", e.ID, e.PrincipalKind, principal.Kind)
		}
	}
	for _, o := range sn.objects {
		if o.ID == directory.RootID {
			if o.Path != "/"+o.ID.String()+"/" {
				fx.errorf("root path %s", o.Path)
			}
			continue
		}
		parent, ok := sn.byID[o.Parent]
		if !ok || parent.Kind != directory.KindFolder {
			fx.errorf("%s %s: no parent folder", o.Kind, o.Name)
			continue
		}
		if o.Path != directory.LeafPath(parent.Path, o.ID) {
			fx.errorf("%s %s: path %s, parent's %s", o.Kind, o.Name, o.Path, parent.Path)
		}
	}
}

// appliedKey is an applied entry as compared: its id and whether it is inherited.
type appliedKey struct {
	ID        uuid.UUID
	Inherited bool
}

// answerer answers the questions of the comparison. The oracle is the old code on the snapshot;
// production is the code under test. Stage 2 adds the EXISTS predicate.
type answerer interface {
	name() string
	expand(user uuid.UUID) []uuid.UUID
	roots(user uuid.UUID) []uuid.UUID
	can(user uuid.UUID, p Permission, id uuid.UUID) bool
	canRecursively(user uuid.UUID, p Permission, id uuid.UUID) bool
	effective(user uuid.UUID, paths []string) map[string]Set
	// mayWrite is the granting rule's first check on an existing target, inside the write's
	// transaction (uncached principals); readPrincipal its second, read on the principal.
	mayWrite(user uuid.UUID, p Permission, target uuid.UUID, recursive bool) bool
	readPrincipal(user, principal uuid.UUID) bool
	canMove(user, object, dest uuid.UUID) bool
	entries(id uuid.UUID) []appliedKey
	holders(p Permission, id uuid.UUID) []uuid.UUID
	list(user uuid.UUID, p Permission, q listQuery) []uuid.UUID
}

// oracle answers with oracle_test.go on the snapshot, on oldExpand's principal sets.
type oracle struct {
	sn  *snapshot
	now time.Time
	ps  map[uuid.UUID][]uuid.UUID
	mu  sync.Mutex
}

func newOracle(sn *snapshot, now time.Time) *oracle {
	return &oracle{sn: sn, now: now, ps: map[uuid.UUID][]uuid.UUID{}}
}

func (o *oracle) name() string { return "old code" }

func (o *oracle) principals(user uuid.UUID) []uuid.UUID {
	o.mu.Lock()
	defer o.mu.Unlock()
	p, ok := o.ps[user]
	if !ok {
		p = oldExpand(o.sn, user, o.now)
		o.ps[user] = p
	}
	return p
}

func (o *oracle) expand(user uuid.UUID) []uuid.UUID { return o.principals(user) }
func (o *oracle) roots(user uuid.UUID) []uuid.UUID  { return oldRoots(o.sn, o.principals(user)) }
func (o *oracle) can(user uuid.UUID, p Permission, id uuid.UUID) bool {
	return oldCan(o.sn, o.principals(user), p, id)
}
func (o *oracle) canRecursively(user uuid.UUID, p Permission, id uuid.UUID) bool {
	return oldCanRecursively(o.sn, o.principals(user), p, id)
}
func (o *oracle) effective(user uuid.UUID, paths []string) map[string]Set {
	return oldEffective(o.sn, o.principals(user), paths)
}
func (o *oracle) mayWrite(user uuid.UUID, p Permission, target uuid.UUID, recursive bool) bool {
	return oldMayWrite(o.sn, o.principals(user), p, o.sn.byID[target].Path, recursive)
}
func (o *oracle) readPrincipal(user, principal uuid.UUID) bool {
	return oldHolds(o.sn, o.principals(user), Read, o.sn.byID[principal].Path, false)
}
func (o *oracle) canMove(user, object, dest uuid.UUID) bool {
	return oldCanMove(o.sn, o.principals(user), object, dest)
}
func (o *oracle) entries(id uuid.UUID) []appliedKey {
	es, _ := oldEntries(o.sn, id)
	out := []appliedKey{}
	for _, e := range es {
		out = append(out, appliedKey{e.Entry.ID, e.Inherited})
	}
	return out
}
func (o *oracle) holders(p Permission, id uuid.UUID) []uuid.UUID {
	h, _ := oldHolders(o.sn, p, id, o.now)
	return h
}
func (o *oracle) list(user uuid.UUID, p Permission, q listQuery) []uuid.UUID {
	return oldList(o.sn, o.principals(user), p, q, o.now)
}

// production answers with today's code. Stage 2 points these calls at the new code.
type production struct {
	fx *equivFixture
	ps map[uuid.UUID][]uuid.UUID // uncached principal sets, as the granting rule reads them
	mu sync.Mutex
}

func (pr *production) name() string { return "production" }

func (pr *production) fail(what string, err error) {
	pr.fx.errorf("production %s: %v", what, err)
}

func (pr *production) expand(user uuid.UUID) []uuid.UUID {
	pr.mu.Lock()
	defer pr.mu.Unlock()
	p, ok := pr.ps[user]
	if !ok {
		var err error
		if p, err = expand(pr.fx.gdb, user, pr.fx.now); err != nil {
			pr.fail("expand", err)
		}
		pr.ps[user] = p
	}
	return p
}

func (pr *production) roots(user uuid.UUID) []uuid.UUID {
	out, err := pr.fx.s.Roots(ctx, user)
	if err != nil {
		pr.fail("Roots", err)
	}
	return out
}

func (pr *production) can(user uuid.UUID, p Permission, id uuid.UUID) bool {
	ok, err := pr.fx.s.Can(ctx, user, p, id)
	if err != nil {
		pr.fail("Can", err)
	}
	return ok
}

func (pr *production) canRecursively(user uuid.UUID, p Permission, id uuid.UUID) bool {
	ok, err := pr.fx.s.CanRecursively(ctx, user, p, id)
	if err != nil {
		pr.fail("CanRecursively", err)
	}
	return ok
}

func (pr *production) effective(user uuid.UUID, paths []string) map[string]Set {
	out, err := pr.fx.s.Effective(ctx, user, paths)
	if err != nil {
		pr.fail("Effective", err)
	}
	return out
}

func (pr *production) path(id uuid.UUID) string {
	o, err := directory.Locate(pr.fx.gdb, id)
	if err != nil {
		pr.fail("Locate", err)
	}
	return o.Path
}

// grants are the user's grants as the granting rule reads them: uncached, in the "transaction".
func (pr *production) grants(user uuid.UUID) Grants {
	g, err := pr.fx.s.txGrants(pr.fx.gdb, user)
	if err != nil {
		pr.fail("txGrants", err)
	}
	return g
}

func (pr *production) mayWrite(user uuid.UUID, p Permission, target uuid.UUID, recursive bool) bool {
	ok, err := pr.fx.s.mayWrite(pr.fx.gdb, pr.grants(user), p, target, recursive)
	if err != nil {
		pr.fail("mayWrite", err)
	}
	return ok
}

func (pr *production) readPrincipal(user, principal uuid.UUID) bool {
	ok, err := pr.fx.s.holds(pr.fx.gdb, pr.grants(user).Condition(Read, false), principal)
	if err != nil {
		pr.fail("holds", err)
	}
	return ok
}

func (pr *production) canMove(user, object, dest uuid.UUID) bool {
	ok, err := pr.fx.s.CanMove(ctx, user, object, dest)
	if err != nil {
		pr.fail("CanMove", err)
	}
	return ok
}

func (pr *production) entries(id uuid.UUID) []appliedKey {
	es, err := pr.fx.s.Entries(ctx, id)
	if err != nil {
		pr.fail("Entries", err)
	}
	out := []appliedKey{}
	for _, e := range es {
		out = append(out, appliedKey{e.ID, e.Inherited})
	}
	return out
}

func (pr *production) holders(p Permission, id uuid.UUID) []uuid.UUID {
	out, err := pr.fx.s.Holders(ctx, p, id)
	if err != nil {
		pr.fail("Holders", err)
	}
	return out
}

// objectQuery is q as a directory.ObjectQuery under allowed, every match on one page.
func objectQuery(q listQuery, allowed *directory.Condition, path func(uuid.UUID) string) directory.ObjectQuery {
	oq := directory.ObjectQuery{Kinds: q.Kinds, IDs: q.IDs, Q: q.Q, Parent: q.Parent, Allowed: allowed, Limit: 10000}
	switch {
	case q.Awaiting:
		oq.Users = directory.UsersAwaiting
	case q.Inactive:
		oq.Users = directory.UsersAll
	default:
		oq.Users = directory.UsersActive
	}
	if q.Under != nil {
		oq.Under = path(*q.Under)
	}
	return oq
}

// find runs oq and returns its ids, checking the total.
func findIDs(fx *equivFixture, what string, oq directory.ObjectQuery) []uuid.UUID {
	page, err := fx.dir.Find(ctx, oq)
	if err != nil {
		fx.errorf("%s Find: %v", what, err)
		return nil
	}
	if int(page.Total) != len(page.Items) {
		fx.errorf("%s Find: total %d, %d items", what, page.Total, len(page.Items))
	}
	out := []uuid.UUID{}
	for _, it := range page.Items {
		out = append(out, it.ID)
	}
	return out
}

// list is the search's set: Find under the caller's condition, every filter in one query. A
// Parent or Under listing is also run with the condition scoped to that folder (Decision 11),
// which must give the same set.
func (pr *production) list(user uuid.UUID, p Permission, q listQuery) []uuid.UUID {
	g, err := pr.fx.s.Grants(ctx, user)
	if err != nil {
		pr.fail("Grants", err)
		return nil
	}
	out := findIDs(pr.fx, "production", objectQuery(q, g.Condition(p, false), pr.path))
	scope := ""
	switch {
	case q.Parent != nil:
		scope = pr.path(*q.Parent)
	case q.Under != nil:
		scope = pr.path(*q.Under)
	}
	if scope != "" {
		scoped := findIDs(pr.fx, "production scoped", objectQuery(q, g.Scoped(p, false, scope), pr.path))
		if !slices.Equal(idSet(scoped), idSet(out)) {
			pr.fx.errorf("listing %+v for %s: scoped %d objects, unscoped %d", q, p, len(scoped), len(out))
		}
	}
	return out
}

// parallel runs fn for every index below n on four goroutines (the test pool's connections).
func parallel(n int, fn func(i int)) {
	var wg sync.WaitGroup
	next := atomic.Int64{}
	for range 4 {
		wg.Go(func() {
			for {
				i := int(next.Add(1)) - 1
				if i >= n {
					return
				}
				fn(i)
			}
		})
	}
	wg.Wait()
}

func idSet(ids []uuid.UUID) []uuid.UUID {
	out := slices.Clone(ids)
	slices.SortFunc(out, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	return slices.Compact(out)
}

func keySet(ks []appliedKey) []appliedKey {
	out := slices.Clone(ks)
	slices.SortFunc(out, func(a, b appliedKey) int { return slices.Compare(a.ID[:], b.ID[:]) })
	return out
}

// compareAll asks every question of Decision 20.5 of the oracle and of production.
func compareAll(t *testing.T, fx *equivFixture) {
	checkInvariants(fx)
	old := newOracle(fx.sn, fx.now)
	prod := &production{fx: fx, ps: map[uuid.UUID][]uuid.UUID{}}
	others := []answerer{prod, &existsOracle{fx: fx, prod: prod}}
	sn := fx.sn
	name := func(id uuid.UUID) string {
		if o, ok := sn.byID[id]; ok {
			return o.Kind + " " + o.Name
		}
		return id.String()
	}
	names := func(ids []uuid.UUID) []string {
		out := make([]string, len(ids))
		for i, id := range ids {
			out[i] = name(id)
		}
		return out
	}
	var objects, folders, principals []uuid.UUID
	var paths []string
	for _, o := range sn.objects {
		objects = append(objects, o.ID)
		paths = append(paths, o.Path)
		if o.Kind == directory.KindFolder {
			folders = append(folders, o.ID)
		}
		if o.Kind != directory.KindClient {
			principals = append(principals, o.ID)
		}
	}
	objects = append(objects, uuid.Must(uuid.NewV7()), directory.AdminClientID) // names nothing; not an object

	// The principal set first: a wrong one would feed every answer alike.
	parallel(len(fx.callers), func(i int) {
		u := fx.callers[i]
		want := idSet(old.expand(u))
		for _, a := range others {
			if got := idSet(a.expand(u)); !slices.Equal(got, want) {
				fx.errorf("expand(%s): %s %v, old %v", name(u), a.name(), names(got), names(want))
			}
			if got, want := a.roots(u), old.roots(u); !slices.Equal(got, want) {
				fx.errorf("Roots(%s): %s %v, old %v", name(u), a.name(), names(got), names(want))
			}
			if got, want := a.effective(u, paths), old.effective(u, paths); !maps(got, want) {
				fx.errorf("Effective(%s): %s and old differ", name(u), a.name())
			}
		}
	})
	if t.Failed() {
		return
	}

	// Can and CanRecursively: every caller × permission × object.
	var granted, listed atomic.Int64
	type cpo struct {
		u  uuid.UUID
		p  Permission
		id uuid.UUID
	}
	var qs []cpo
	for _, u := range fx.callers {
		for _, p := range all {
			for _, id := range objects {
				qs = append(qs, cpo{u, p, id})
			}
		}
	}
	parallel(len(qs), func(i int) {
		q := qs[i]
		want, wantRec := old.can(q.u, q.p, q.id), old.canRecursively(q.u, q.p, q.id)
		if want {
			granted.Add(1)
		}
		for _, a := range others {
			if got := a.can(q.u, q.p, q.id); got != want {
				fx.errorf("Can(%s, %s, %s): %s %v, old %v", name(q.u), q.p, name(q.id), a.name(), got, want)
			}
			if got := a.canRecursively(q.u, q.p, q.id); got != wantRec {
				fx.errorf("CanRecursively(%s, %s, %s): %s %v, old %v", name(q.u), q.p, name(q.id), a.name(), got, wantRec)
			}
		}
	})

	// The granting rule: every target × permission × recursive flag, and read on every possible
	// principal, for the heavy callers.
	type grantQ struct {
		u, id uuid.UUID
		p     Permission
		rec   bool
	}
	var gqs []grantQ
	for _, u := range fx.heavy {
		for _, o := range sn.objects {
			for _, p := range all {
				gqs = append(gqs, grantQ{u, o.ID, p, false}, grantQ{u, o.ID, p, true})
			}
		}
	}
	parallel(len(gqs), func(i int) {
		q := gqs[i]
		want := old.mayWrite(q.u, q.p, q.id, q.rec)
		for _, a := range others {
			if got := a.mayWrite(q.u, q.p, q.id, q.rec); got != want {
				fx.errorf("mayWrite(%s, %s, %s, recursive %v): %s %v, old %v", name(q.u), q.p, name(q.id), q.rec, a.name(), got, want)
			}
		}
	})
	type pair struct{ u, id uuid.UUID }
	var rqs []pair
	for _, u := range fx.callers {
		for _, id := range principals {
			rqs = append(rqs, pair{u, id})
		}
	}
	parallel(len(rqs), func(i int) {
		q := rqs[i]
		want := old.readPrincipal(q.u, q.id)
		for _, a := range others {
			if got := a.readPrincipal(q.u, q.id); got != want {
				fx.errorf("read on principal (%s, %s): %s %v, old %v", name(q.u), name(q.id), a.name(), got, want)
			}
		}
	})

	// CanMove: every (object, folder) pair, for the heavy callers.
	type moveQ struct{ u, id, dest uuid.UUID }
	var mqs []moveQ
	for _, u := range fx.heavy {
		for _, id := range objects {
			for _, dest := range folders {
				mqs = append(mqs, moveQ{u, id, dest})
			}
		}
	}
	parallel(len(mqs), func(i int) {
		q := mqs[i]
		want := old.canMove(q.u, q.id, q.dest)
		for _, a := range others {
			if got := a.canMove(q.u, q.id, q.dest); got != want {
				fx.errorf("CanMove(%s, %s, %s): %s %v, old %v", name(q.u), name(q.id), name(q.dest), a.name(), got, want)
			}
		}
	})

	// Entries for every object; Holders for every object and permission.
	parallel(len(sn.objects), func(i int) {
		id := sn.objects[i].ID
		want := keySet(old.entries(id))
		for _, a := range others {
			if got := keySet(a.entries(id)); !slices.Equal(got, want) {
				fx.errorf("Entries(%s): %s %v, old %v", name(id), a.name(), got, want)
			}
			for _, p := range all {
				if got, want := idSet(a.holders(p, id)), idSet(old.holders(p, id)); !slices.Equal(got, want) {
					fx.errorf("Holders(%s, %s): %s %d users, old %d", p, name(id), a.name(), len(got), len(want))
				}
			}
		}
	})

	// The search's set: every caller × permission, the access filter alone and combined.
	var ids []uuid.UUID
	for i, id := range objects {
		if i%3 == 0 {
			ids = append(ids, id)
		}
	}
	lqs := []listQuery{
		{Inactive: true},
		{Kinds: []string{directory.KindUser}},                 // active users only
		{Kinds: []string{directory.KindUser}, Awaiting: true}, //
		{Kinds: []string{directory.KindUser, directory.KindGroup}, Inactive: true, Q: "al"},
		{IDs: ids, Inactive: true},
		{IDs: ids, Kinds: []string{directory.KindUser, directory.KindFolder}, Inactive: true},
		{Q: "u0", Inactive: true},
		{Q: "smith", Inactive: true},
		{Q: "al", Inactive: true},
	}
	for _, k := range allKinds {
		lqs = append(lqs, listQuery{Kinds: []string{k}, Inactive: true})
	}
	for _, f := range fx.parents {
		lqs = append(lqs, listQuery{Parent: &f, Inactive: true}, listQuery{Parent: &f, Q: "a", Inactive: true})
	}
	for _, f := range fx.unders {
		lqs = append(lqs, listQuery{Under: &f, Inactive: true}, listQuery{Under: &f, Kinds: []string{directory.KindUser}})
	}
	type listQ struct {
		u uuid.UUID
		p Permission
		q listQuery
	}
	var lq []listQ
	for _, u := range fx.callers {
		for _, p := range all {
			for _, q := range lqs {
				lq = append(lq, listQ{u, p, q})
			}
		}
	}
	parallel(len(lq), func(i int) {
		q := lq[i]
		want := idSet(old.list(q.u, q.p, q.q))
		if len(want) > 0 {
			listed.Add(1)
		}
		for _, a := range others {
			if got := idSet(a.list(q.u, q.p, q.q)); !slices.Equal(got, want) {
				fx.errorf("listing(%s, %s, %+v): %s %d objects, old %d", name(q.u), q.p, q.q, a.name(), len(got), len(want))
			}
		}
	})
	t.Logf("Can: %d of %d granted; listings: %d of %d not empty; CanMove %d, mayWrite %d questions",
		granted.Load(), len(qs), listed.Load(), len(lq), len(mqs), len(gqs))
}

// maps reports whether two Effective answers are equal.
func maps(a, b map[string]Set) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}
