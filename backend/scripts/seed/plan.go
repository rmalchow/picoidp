package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// The contents (admin-ux design.md Decision 16). Folders are paths below the root folder ("" is
// the root); dates are fixed, so that reruns agree.

type person struct {
	folder, username, display string
	expires                   string // "" never, else yyyy-mm-dd
}

type membership struct {
	username, until, note string
}

type group struct {
	name, folder, description string
	members                   []membership
}

// ref names an object of the plan: kind "folder" (a path), "user", "group" or "client".
type ref struct{ kind, name string }

func (r ref) String() string {
	if r.kind == "folder" {
		return "folder /" + r.name
	}
	return r.kind + " " + r.name
}

type grant struct {
	principal  ref
	permission access.Permission
	target     ref
	recursive  bool
}

type client struct {
	slug, display string
	principals    []ref
}

var people = []person{
	{"staff/engineering", "alice", "Alice Smith", ""},
	{"staff/engineering", "bob", "Bob Oduya", ""},
	{"staff/engineering", "frank", "Frank Weiss", ""},
	{"staff/engineering", "grace", "Grace Hopper-Li", ""},
	{"staff/engineering", "heidi", "Heidi Kurz", ""},
	{"staff/engineering", "ivan", "Ivan Petrov", ""},
	{"staff/engineering", "judy", "Judy Mbeki", ""},
	{"staff/engineering", "mallory", "Mallory Stein", ""},
	{"staff/sales", "carol", "Carol Diaz", ""},
	{"staff/sales", "dave", "Dave Brenner", ""},
	{"staff/sales", "erin", "Erin Walsh", ""},
	{"staff/sales", "niaj", "Niaj Rahman", ""},
	{"staff/sales", "olivia", "Olivia Grant", ""},
	{"staff/support", "peggy", "Peggy Moss", ""},
	{"staff/support", "rupert", "Rupert Hale", ""},
	{"staff/support", "sybil", "Sybil Varga", ""},
	{"staff/support", "trent", "Trent Okafor", ""},
	{"staff/hr", "uma", "Uma Lindqvist", ""},
	{"staff/hr", "victor", "Victor Chen", ""},
	{"staff/finance", "walter", "Walter Ng", ""},
	{"staff/finance", "xena", "Xena Ruiz", ""},
	{"contractors", "yusuf", "Yusuf Demir", "2027-03-31"},
	{"contractors", "zoe", "Zoe Martin", "2027-06-30"},
	{"contractors", "quentin", "Quentin Blake", ""},
	{"", testAccount, "E2E Admin", ""},
}

// testAccount is the dev stack's full administrator for browser test runs. A seed with
// SEED_PASSWORD (a public demo) leaves it out: there the bootstrap admin is the administrator.
const testAccount = "e2e-admin"

// demo reports whether this seed sets passwords, as for a public demo.
func (s *seeder) demo() bool { return s.pw != nil }

// people is the seeded people this run creates: all of them, without testAccount in a demo.
func (s *seeder) people() []person {
	if !s.demo() {
		return people
	}
	var out []person
	for _, p := range people {
		if p.username != testAccount {
			out = append(out, p)
		}
	}
	return out
}

// everyone in folder, as memberships without expiry.
func everyone(folder string) []membership {
	var out []membership
	for _, p := range people {
		if p.folder == folder {
			out = append(out, membership{username: p.username})
		}
	}
	return out
}

var groups = []group{
	{"engineering", "staff/engineering", "Everyone in engineering", everyone("staff/engineering")},
	{"sales", "staff/sales", "Everyone in sales", everyone("staff/sales")},
	{"support", "staff/support", "Everyone in support", everyone("staff/support")},
	{"hr", "staff/hr", "Everyone in HR", everyone("staff/hr")},
	{"finance", "staff/finance", "Everyone in finance", everyone("staff/finance")},
	{"eng-admins", "staff/engineering", "Engineering administrators", []membership{
		{"bob", "", ""}, {"frank", "", ""}, {"alice", "2027-01-31", "on-call rotation"},
	}},
	{"oncall", "staff", "On-call rotation", []membership{{"alice", "", ""}, {"frank", "", ""}, {"peggy", "", ""}, {"rupert", "", ""}}},
	{"wiki-editors", "staff", "May edit the wiki", []membership{
		{"alice", "", ""}, {"carol", "", ""}, {"uma", "", ""}, {"zoe", "2027-02-28", "wiki migration contract"},
	}},
}

var grants = []grant{
	{ref{"group", "engineering"}, access.Read, ref{"folder", "staff/engineering"}, true},
	{ref{"group", "sales"}, access.Read, ref{"folder", "staff/sales"}, true},
	{ref{"group", "support"}, access.Read, ref{"folder", "staff/support"}, true},
	{ref{"group", "hr"}, access.Read, ref{"folder", "staff/hr"}, true},
	{ref{"group", "finance"}, access.Read, ref{"folder", "staff/finance"}, true},
	{ref{"group", "support"}, access.Credentials, ref{"folder", "staff"}, true},
	{ref{"user", "uma"}, access.Write, ref{"folder", "staff"}, true},
	// uma approves sign-ups (self-signup design.md Decision 18); admin and e2e-admin through admins.
	{ref{"user", "uma"}, access.Write, ref{"folder", "signups"}, true},
	{ref{"user", "ivan"}, access.Members, ref{"group", "engineering"}, false},
	{ref{"user", "ivan"}, access.Members, ref{"group", "eng-admins"}, false},
	{ref{"user", "walter"}, access.Read, ref{"folder", ""}, true},
	{ref{"group", "eng-admins"}, access.Write, ref{"folder", "staff/engineering"}, true},
	{ref{"group", "eng-admins"}, access.Credentials, ref{"folder", "staff/engineering"}, true},
}

var clients = []client{
	{"wiki", "Company Wiki", []ref{{"folder", "staff"}, {"group", "wiki-editors"}}},
	{"crm", "CRM", []ref{{"group", "sales"}, {"group", "finance"}}},
}

// theme is login-theming's worked example (design.md Decision 14): client "" is the default.
type theme struct {
	client                             string
	wordmark, heading, message, accent string
	logo, background                   func() image.Image // nil: none
}

var themes = []theme{
	{"", "ACME", "Sign in to ACME", "Use your company account.", "#0b5cad", func() image.Image { return drawLogo(color.RGBA{11, 92, 173, 255}, 3) }, nil},
	{"crm", "", "Sign in to Sales CRM", "", "#c2410c", func() image.Image { return drawLogo(color.RGBA{194, 65, 12, 255}, 2) }, nil},
	{"wiki", "", "", "", "", nil, drawBackdrop},
}

// policy is sign-in-policy's worked example (design.md Decision 14): the default lets clients
// override every field and sets nothing; crm requires a passkey; wiki opens sign-up into the
// folder signups with approval (self-signup design.md Decision 18). Client "" is the default.
type policy struct {
	client       string
	patch        directory.PolicyPatch
	signupFolder string // a folder path set as signup_folder_id; "" for none
}

var policies = func() []policy {
	on := directory.Change[bool]{Set: true, Value: new(true)}
	return []policy{
		{"", directory.PolicyPatch{Overridable: &directory.PolicyFields}, ""},
		{"crm", directory.PolicyPatch{RequirePasskey: on}, ""},
		{"wiki", directory.PolicyPatch{AllowSignup: on, RequireApproval: on}, "signups"},
	}
}()

// seeder applies the plan, counting what it created and what it found.
type seeder struct {
	ctx               context.Context
	gdb               *gorm.DB
	dir               *directory.Service
	acc               *access.Service
	domain            string
	pw                *password // nil: nobody gets a password
	out               io.Writer
	created, existing int
	folders           map[string]uuid.UUID
	ids               map[ref]uuid.UUID
}

func (s *seeder) made(format string, args ...any) {
	s.created++
	fmt.Fprintf(s.out, "created "+format+"\n", args...)
}

func date(v string) *time.Time {
	if v == "" {
		return nil
	}
	t, err := time.Parse(time.DateOnly, v)
	if err != nil {
		panic(err)
	}
	return &t
}

// apply runs the plan as the system and returns how many objects, memberships, entries and
// admissions it created and how many it found existing. It requires the bootstrap's group admins.
// With pw, the seeded people and the admins' direct members get the password (password.go),
// which is checked against every one of them before anything is written.
func apply(ctx context.Context, gdb *gorm.DB, dir *directory.Service, acc *access.Service, domain string, pw *password, out io.Writer) (int, int, error) {
	s := &seeder{ctx: ctx, gdb: gdb, dir: dir, acc: acc, domain: domain, pw: pw, out: out,
		folders: map[string]uuid.UUID{"": directory.RootID}, ids: map[ref]uuid.UUID{}}
	admins, err := s.group("admins")
	if errors.Is(err, directory.ErrNotFound) {
		return 0, 0, errors.New("start the idp first (no group admins)")
	} else if err != nil {
		return 0, 0, err
	}
	if pw != nil {
		members, err := s.adminMembers(admins)
		if err != nil {
			return 0, 0, err
		}
		if err := s.checkPasswords(members); err != nil {
			return 0, 0, err
		}
	}
	for _, p := range people {
		if _, err := s.folder(p.folder); err != nil {
			return s.created, s.existing, fmt.Errorf("folder %s: %w", p.folder, err)
		}
	}
	// The sign-up folder, empty: sign-ups for wiki land here.
	if _, err := s.folder("signups"); err != nil {
		return s.created, s.existing, fmt.Errorf("folder signups: %w", err)
	}
	for _, p := range s.people() {
		if err := s.person(p); err != nil {
			return s.created, s.existing, fmt.Errorf("user %s: %w", p.username, err)
		}
	}
	for _, g := range groups {
		if err := s.ensureGroup(g); err != nil {
			return s.created, s.existing, fmt.Errorf("group %s: %w", g.name, err)
		}
	}
	if !s.demo() {
		if err := s.member(admins, "admins", membership{username: testAccount}); err != nil {
			return s.created, s.existing, err
		}
	}
	for _, g := range grants {
		if err := s.grant(g); err != nil {
			return s.created, s.existing, fmt.Errorf("grant %s to %s: %w", g.permission, g.principal.name, err)
		}
	}
	for _, c := range clients {
		if err := s.client(c); err != nil {
			return s.created, s.existing, fmt.Errorf("client %s: %w", c.slug, err)
		}
	}
	for _, th := range themes {
		if err := s.theme(th); err != nil {
			return s.created, s.existing, fmt.Errorf("theme %q: %w", th.client, err)
		}
	}
	for _, p := range policies {
		if err := s.policy(p); err != nil {
			return s.created, s.existing, fmt.Errorf("policy %q: %w", p.client, err)
		}
	}
	if pw != nil {
		var us []directory.User
		for _, p := range s.people() {
			u, err := dir.UserByLogin(ctx, p.username)
			if err != nil {
				return s.created, s.existing, fmt.Errorf("user %s: %w", p.username, err)
			}
			us = append(us, u)
		}
		members, err := s.adminMembers(admins)
		if err != nil {
			return s.created, s.existing, err
		}
		done := map[uuid.UUID]bool{}
		for _, u := range append(us, members...) {
			if done[u.ID] {
				continue
			}
			done[u.ID] = true
			if err := s.setPassword(u); err != nil {
				return s.created, s.existing, fmt.Errorf("password for %s: %w", u.Username, err)
			}
		}
	}
	return s.created, s.existing, nil
}

// folder returns the folder at path below the root, creating what is missing.
func (s *seeder) folder(path string) (uuid.UUID, error) {
	if id, ok := s.folders[path]; ok {
		return id, nil
	}
	parentPath, name := "", path
	if i := strings.LastIndex(path, "/"); i >= 0 {
		parentPath, name = path[:i], path[i+1:]
	}
	parent, err := s.folder(parentPath)
	if err != nil {
		return uuid.Nil, err
	}
	children, err := s.dir.SubFolders(s.ctx, parent)
	if err != nil {
		return uuid.Nil, err
	}
	i := slices.IndexFunc(children, func(f directory.Folder) bool { return f.NameKey == db.Key(name) })
	var id uuid.UUID
	if i >= 0 {
		id = children[i].ID
		s.existing++
	} else {
		f, err := s.dir.CreateFolder(s.ctx, directory.System, parent, name)
		if err != nil {
			return uuid.Nil, err
		}
		id = f.ID
		s.made("folder %s", path)
	}
	s.folders[path] = id
	return id, nil
}

func (s *seeder) person(p person) error {
	u, err := s.dir.UserByLogin(s.ctx, p.username)
	switch {
	case err == nil:
		s.existing++
	case errors.Is(err, directory.ErrNotFound):
		folder, err := s.folder(p.folder)
		if err != nil {
			return err
		}
		given, family, _ := strings.Cut(p.display, " ")
		u, err = s.dir.CreateUser(s.ctx, directory.System, folder, directory.UserInput{
			Username: p.username, Email: p.username + "@" + s.domain, DisplayName: p.display,
			GivenName: given, FamilyName: family, Enabled: true, ExpiresAt: date(p.expires),
		})
		if err != nil {
			return err
		}
		s.made("user %s in /%s", p.username, p.folder)
	default:
		return err
	}
	s.ids[ref{"user", p.username}] = u.ID
	return nil
}

// group finds a group by its exact name anywhere (group names are unique); ErrNotFound if none.
func (s *seeder) group(name string) (uuid.UUID, error) {
	page, err := s.dir.Find(s.ctx, directory.FindQuery{Kind: directory.KindGroup, Q: name, Everywhere: true, Limit: 200})
	if err != nil {
		return uuid.Nil, err
	}
	for _, it := range page.Items {
		if g := it.Row.(directory.Group); g.NameKey == db.Key(name) {
			return g.ID, nil
		}
	}
	return uuid.Nil, directory.ErrNotFound
}

func (s *seeder) ensureGroup(g group) error {
	id, err := s.group(g.name)
	switch {
	case err == nil:
		s.existing++
	case errors.Is(err, directory.ErrNotFound):
		folder, err := s.folder(g.folder)
		if err != nil {
			return err
		}
		created, err := s.dir.CreateGroup(s.ctx, directory.System, folder, g.name, g.description)
		if err != nil {
			return err
		}
		id = created.ID
		s.made("group %s in /%s", g.name, g.folder)
	default:
		return err
	}
	s.ids[ref{"group", g.name}] = id
	for _, m := range g.members {
		if err := s.member(id, g.name, m); err != nil {
			return err
		}
	}
	return nil
}

// member adds a user to a group unless a membership exists (expired or not): adding again would
// renew it, replacing expiry and note, and record an event.
func (s *seeder) member(groupID uuid.UUID, groupName string, m membership) error {
	userID, ok := s.ids[ref{"user", m.username}]
	if !ok {
		return fmt.Errorf("no user %s", m.username)
	}
	var n int64
	if err := s.gdb.WithContext(s.ctx).Model(&directory.Membership{}).
		Where("group_id = ? AND member_user_id = ?", groupID, userID).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		s.existing++
		return nil
	}
	if err := s.dir.AddMember(s.ctx, directory.System, groupID, userID, date(m.until), m.note); err != nil {
		return err
	}
	s.made("membership %s in %s", m.username, groupName)
	return nil
}

// id resolves a plan reference to an object created or found before.
func (s *seeder) id(r ref) (uuid.UUID, error) {
	if r.kind == "folder" {
		return s.folder(r.name)
	}
	if id, ok := s.ids[r]; ok {
		return id, nil
	}
	return uuid.Nil, fmt.Errorf("no %s %s", r.kind, r.name)
}

func (s *seeder) grant(g grant) error {
	principal, err := s.id(g.principal)
	if err != nil {
		return err
	}
	target, err := s.id(g.target)
	if err != nil {
		return err
	}
	var n int64
	if err := s.gdb.WithContext(s.ctx).Model(&access.Entry{}).
		Where("target_id = ? AND principal_id = ? AND permission = ? AND inherit = ?", target, principal, g.permission, g.recursive).
		Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		s.existing++
		return nil
	}
	if _, err := s.acc.GrantAsSystem(s.ctx, target, principal, g.permission, g.recursive); err != nil {
		return err
	}
	below := ""
	if g.recursive {
		below = " (and below)"
	}
	s.made("entry %s%s on %s to %s", g.permission, below, g.target, g.principal)
	return nil
}

func (s *seeder) client(c client) error {
	cl, err := s.dir.ClientBySlug(s.ctx, c.slug)
	switch {
	case err == nil:
		s.existing++
	case errors.Is(err, directory.ErrNotFound):
		base := "https://" + c.slug + "." + s.domain
		cl, _, err = s.dir.CreateClient(s.ctx, directory.System, directory.RootID, directory.ClientInput{
			Slug: c.slug, Name: c.display, Confidential: true,
			RedirectURIs: []string{base + "/oidc/callback"}, LaunchURL: base + "/",
			GrantTypes: []string{directory.GrantAuthorizationCode, directory.GrantRefreshToken},
		})
		if err != nil {
			return err
		}
		s.made("client %s", c.slug) // its secret is never shown: the dev stack has no such app
	default:
		return err
	}
	have, err := s.dir.ClientPrincipals(s.ctx, cl.ID)
	if err != nil {
		return err
	}
	for _, r := range c.principals {
		id, err := s.id(r)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(have, func(o directory.Object) bool { return o.ID == id }) {
			s.existing++
			continue
		}
		if err := s.dir.AddClientPrincipal(s.ctx, directory.System, cl.ID, id); err != nil {
			return err
		}
		s.made("admission of %s to %s", r, c.slug)
	}
	return nil
}

// theme sets a theme that does not exist yet; one that has anything stored is left as it is.
func (s *seeder) theme(th theme) error {
	id, name := directory.DefaultSettingsID, "default"
	if th.client != "" {
		cl, err := s.dir.ClientBySlug(s.ctx, th.client)
		if err != nil {
			return err
		}
		id, name = cl.ID, th.client
	}
	st, err := s.dir.Settings(s.ctx, id)
	if err != nil {
		return err
	}
	if !st.Theme.IsZero() {
		s.existing++
		return nil
	}
	if _, err := s.dir.UpdateTheme(s.ctx, directory.System, id, directory.ThemePatch{
		Wordmark: &th.wordmark, Heading: &th.heading, Message: &th.message, Accent: &th.accent,
	}); err != nil {
		return err
	}
	for which, draw := range map[string]func() image.Image{"logo": th.logo, "background": th.background} {
		if draw == nil {
			continue
		}
		var b bytes.Buffer
		if err := png.Encode(&b, draw()); err != nil {
			return err
		}
		normalize := directory.NormalizeLogo
		if which == "background" {
			normalize = directory.NormalizeBackground
		}
		img, err := normalize(s.ctx, b.Bytes())
		if err != nil {
			return err
		}
		if _, err := s.dir.SetThemeImage(s.ctx, directory.System, id, which, &img); err != nil {
			return err
		}
	}
	s.made("theme %s", name)
	return nil
}

// policy sets a sign-in policy that does not exist yet; one that has anything stored is left as
// it is.
func (s *seeder) policy(p policy) error {
	id, name := directory.DefaultSettingsID, "default"
	if p.client != "" {
		cl, err := s.dir.ClientBySlug(s.ctx, p.client)
		if err != nil {
			return err
		}
		id, name = cl.ID, p.client
	}
	st, err := s.dir.Settings(s.ctx, id)
	if err != nil {
		return err
	}
	if !st.Policy.IsZero() {
		s.existing++
		return nil
	}
	patch := p.patch
	if p.signupFolder != "" {
		f, err := s.folder(p.signupFolder)
		if err != nil {
			return err
		}
		patch.SignupFolderID = directory.Change[uuid.UUID]{Set: true, Value: &f}
	}
	_, _, err = s.dir.UpdatePolicy(s.ctx, directory.System, id, patch)
	var locked *directory.LockedError
	if errors.As(err, &locked) {
		// A default stored before this seed knew the field: left as it is, and so is the client.
		fmt.Fprintf(s.out, "skipped sign-in policy %s: %s is locked by the stored default\n", name, locked.Field)
		s.existing++
		return nil
	} else if err != nil {
		return err
	}
	s.made("sign-in policy %s", name)
	return nil
}

// drawLogo is a 480×120 logo: a rounded square in c with a white ring, and bars standing in for
// a name, on transparent ground.
func drawLogo(c color.RGBA, bars int) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, 480, 120))
	for y := range 120 {
		for x := range 120 {
			dx, dy := float64(x)-59.5, float64(y)-59.5
			ax, ay := math.Abs(dx), math.Abs(dy)
			if ax > 48 || ay > 48 || (ax > 36 && ay > 36 && math.Hypot(ax-36, ay-36) > 12) {
				continue // outside the rounded square
			}
			img.Set(x, y, c)
			if r := math.Hypot(dx, dy); r > 18 && r < 30 {
				img.Set(x, y, color.White)
			}
		}
	}
	for i := range bars {
		draw.Draw(img, image.Rect(150, 22+i*30, 460-i*70, 40+i*30), image.NewUniform(c), image.Point{}, draw.Src)
	}
	return img
}

// drawBackdrop is a 1600×1000 diagonal gradient from teal to violet with a few soft circles.
func drawBackdrop() image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 1600, 1000))
	for y := range 1000 {
		for x := range 1600 {
			t := (float64(x)/1600 + float64(y)/1000) / 2
			r, g, b := 20+t*90, 140-t*80, 150+t*60
			for _, o := range [][3]float64{{300, 250, 220}, {1250, 700, 300}, {900, 150, 160}} {
				if d := math.Hypot(float64(x)-o[0], float64(y)-o[1]); d < o[2] {
					k := 0.18 * (1 - d/o[2])
					r, g, b = r+(255-r)*k, g+(255-g)*k, b+(255-b)*k
				}
			}
			img.Set(x, y, color.RGBA{uint8(r), uint8(g), uint8(b), 255})
		}
	}
	return img
}
