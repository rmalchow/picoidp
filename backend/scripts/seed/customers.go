package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// The customers mode (SEED_MODE=customers): a large directory for trying the admin app and the
// listings at size. A root folder Customers holds one folder per customer (acme-0001, …), each with
// the folders users, groups and clients; the users spread unevenly over the customers (a few big
// ones, many small); about one group per five users, a few big and many small; one or two clients
// per customer admitting some of its groups; and per customer a delegate administrator
// (admin.<customer>) holding write, members and credentials recursively on the customer's folder.
// Names come from a fixed random seed, so every run builds the same directory (ids aside).
//
// It is written through directory's bulk path: multi-row INSERTs in one transaction, audited by
// one folder.create event for Customers whose detail counts the rest. It runs once: a database
// that has a root folder Customers is left as it is.

// customersSeed fixes the names and sizes.
const customersSeed = 20261206

type customersConfig struct {
	customers, users int // users: the customers' people, the delegates not counted
}

// customersConfigOf reads SEED_CUSTOMERS (default 100) and SEED_USERS (default 20,000).
func customersConfigOf(getenv func(string) string) (customersConfig, error) {
	c := customersConfig{customers: 100, users: 20000}
	for name, dst := range map[string]*int{"SEED_CUSTOMERS": &c.customers, "SEED_USERS": &c.users} {
		if v := getenv(name); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 {
				return c, fmt.Errorf("%s must be a positive number", name)
			}
			*dst = n
		}
	}
	if c.users < 5*c.customers {
		return c, fmt.Errorf("SEED_USERS (%d) must be at least 5 per customer (SEED_CUSTOMERS %d)", c.users, c.customers)
	}
	if c.customers > 9999 {
		return c, errors.New("SEED_CUSTOMERS must be at most 9999")
	}
	return c, nil
}

var (
	companies  = []string{"acme", "globex", "initech", "umbrella", "hooli", "soylent", "wonka", "tyrell", "cyberdyne", "stark", "wayne", "oscorp", "aperture", "vandelay", "massive", "dunder"}
	firstNames = []string{"anna", "ben", "clara", "david", "emma", "felix", "greta", "hugo", "ida", "jonas", "karla", "leon", "mia", "noah", "olga", "paul", "quinn", "rosa", "sam", "tara", "uwe", "vera", "will", "xenia", "yann", "zoe", "amir", "bea", "chen", "dana", "eli", "fatima", "gil", "hana", "ivo", "jana", "kemal", "lina", "marco", "nina", "omar", "pia", "rafael", "sara", "tom", "ute", "viktor", "wanda", "yusuf", "zara"}
	lastNames  = []string{"adler", "becker", "costa", "dubois", "eriksen", "fischer", "garcia", "hansen", "ivanova", "jensen", "keller", "lang", "meyer", "novak", "olsen", "peters", "quist", "richter", "schmidt", "tanaka", "ullrich", "vogel", "weber", "xu", "young", "zimmer", "nguyen", "kowalski", "rossi", "silva", "berg", "hoffmann", "khan", "larsen", "moreau", "nakamura", "okafor", "popescu", "rahman", "santos"}
	depts      = []string{"staff", "engineering", "sales", "support", "finance", "hr", "marketing", "operations", "legal", "research", "it", "facilities", "purchasing", "quality", "training"}
)

// customerSizes spreads users over n customers, log-normally (a few big, many small), at least 5
// each, summing to users exactly.
func customerSizes(rng *rand.Rand, n, users int) []int {
	w := make([]float64, n)
	var sum float64
	for i := range w {
		w[i] = math.Exp(rng.NormFloat64())
		sum += w[i]
	}
	sizes := make([]int, n)
	left := users - 5*n
	given := 0
	for i := range sizes {
		sizes[i] = 5 + int(float64(left)*w[i]/sum)
		given += sizes[i]
	}
	for i := 0; given < users; i = (i + 1) % n {
		sizes[i]++
		given++
	}
	return sizes
}

// seedCustomers builds the customers directory; the number of objects created (0 when Customers
// exists already).
func seedCustomers(ctx context.Context, gdb *gorm.DB, dir *directory.Service, cfg customersConfig, domain string,
	pw *password, out io.Writer) (int, error) {
	if _, err := directory.SubFolder(gdb.WithContext(ctx), directory.RootID, "Customers"); err == nil {
		fmt.Fprintln(out, "the folder Customers exists: nothing done (it is seeded once)")
		return 0, nil
	} else if !errors.Is(err, directory.ErrNotFound) {
		return 0, err
	}
	root, err := dir.Folder(ctx, directory.RootID)
	if err != nil {
		return 0, err
	}
	var hash *string
	if pw != nil {
		if len(pw.own) > 0 {
			return 0, errors.New("SEED_PASSWORD_<USERNAME> is not supported with SEED_MODE=customers")
		}
		// One hash for everyone: hashing 20,000 times would take minutes.
		h, err := pw.hasher.Hash(ctx, pw.value)
		if err != nil {
			return 0, err
		}
		hash = &h
	}
	rng := rand.New(rand.NewPCG(customersSeed, uint64(cfg.customers)))
	now := time.Now()
	b := directory.NewBulk(now, hash)
	top := b.Folder(root, "Customers")
	sizes := customerSizes(rng, cfg.customers, cfg.users)
	taken := map[string]bool{}
	var entries []access.Entry
	for i, n := range sizes {
		name := fmt.Sprintf("%s-%04d", companies[i%len(companies)], i+1)
		mail := name + "." + domain
		cf := b.Folder(top, name)
		usersF, groupsF, clientsF := b.Folder(cf, "users"), b.Folder(cf, "groups"), b.Folder(cf, "clients")
		people := make([]directory.User, 0, n)
		for range n {
			first, last := firstNames[rng.IntN(len(firstNames))], lastNames[rng.IntN(len(lastNames))]
			username := ""
			for username == "" || taken[username] {
				username = fmt.Sprintf("%s.%s%03d", first, last, rng.IntN(1000))
			}
			taken[username] = true
			u := directory.UserInput{Username: username, Email: username + "@" + mail, Enabled: true,
				DisplayName: title(first) + " " + title(last), GivenName: title(first), FamilyName: title(last)}
			if err := checkCustomerPassword(pw, u); err != nil {
				return 0, err
			}
			people = append(people, b.User(usersF, u))
		}
		delegate := directory.UserInput{Username: "admin." + name, Email: "admin@" + mail, Enabled: true,
			DisplayName: "Administrator of " + name}
		if err := checkCustomerPassword(pw, delegate); err != nil {
			return 0, err
		}
		admin := b.User(usersF, delegate)
		for _, p := range []access.Permission{access.Write, access.Members, access.Credentials} {
			entries = append(entries, access.Entry{ID: uuid.Must(uuid.NewV7()), TargetID: cf.ID, Inherit: true,
				PrincipalID: admin.ID, Permission: p, CreatedAt: now.UTC(), UpdatedAt: now.UTC()})
		}
		// Group k (from 1) holds about 60% of the people / k: one big, a long tail of small ones.
		groups := make([]directory.Group, max(1, n/5))
		for k := range groups {
			dept := fmt.Sprintf("team-%02d", k+1)
			if k < len(depts) {
				dept = depts[k]
			}
			groups[k] = b.Group(groupsF, name+"-"+dept, title(dept)+" at "+name)
			size := min(n, max(2, int(math.Round(float64(n)*0.6/float64(k+1)))))
			for _, j := range rng.Perm(n)[:size] {
				b.Member(groups[k], people[j])
			}
		}
		for c, app := range []string{"portal", "crm"}[:1+rng.IntN(2)] {
			slug := name + "-" + app
			base := "https://" + slug + "." + domain
			cl := b.Client(clientsF, directory.ClientInput{
				Slug: slug, Name: title(name) + " " + strings.ToUpper(app[:1]) + app[1:], Confidential: true,
				RedirectURIs: []string{base + "/oidc/callback"}, LaunchURL: base + "/",
				GrantTypes: []string{directory.GrantAuthorizationCode, directory.GrantRefreshToken},
			})
			// The first client admits the biggest group; each also admits up to two others.
			admitted := []int{}
			if c == 0 {
				admitted = append(admitted, 0)
			}
			for range rng.IntN(3) {
				if k := rng.IntN(len(groups)); !slices.Contains(admitted, k) {
					admitted = append(admitted, k)
				}
			}
			if len(admitted) == 0 {
				admitted = append(admitted, rng.IntN(len(groups)))
			}
			for _, k := range admitted {
				b.Admit(cl, groups[k])
			}
		}
	}
	c := b.Counts()
	err = dir.WriteBulk(ctx, directory.System, b, "folder.create", top.ID, directory.KindFolder,
		map[string]any{"name": top.Name, "folder": map[string]any{"id": root.ID, "name": root.Name},
			"via": "seed", "acl_entries": len(entries)},
		func(tx *gorm.DB) error { return tx.CreateInBatches(entries, 500).Error })
	if err != nil {
		return 0, err
	}
	fmt.Fprintf(out, "customers: %d folders, %d users, %d groups, %d clients, %d memberships, %d admissions, %d entries in %s\n",
		c.Folders, c.Users, c.Groups, c.Clients, c.Memberships, c.Admissions, len(entries), time.Since(now).Round(time.Millisecond))
	return c.Folders + c.Users + c.Groups + c.Clients + c.Memberships + c.Admissions + len(entries), nil
}

// checkCustomerPassword applies the idp's rule for a new password to one customer user.
func checkCustomerPassword(pw *password, u directory.UserInput) error {
	if pw == nil {
		return nil
	}
	if err := auth.CheckNew(pw.value, u.Username, u.Email); err != nil {
		return fmt.Errorf("SEED_PASSWORD, for user %s: %w", u.Username, err)
	}
	return nil
}

func title(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

// seedMode is SEED_MODE: "" (the sample directory) or "customers".
func seedMode() (string, error) {
	switch m := os.Getenv("SEED_MODE"); m {
	case "", "sample":
		return "", nil
	case "customers":
		return m, nil
	default:
		return "", fmt.Errorf("SEED_MODE must be sample or customers (is %q)", m)
	}
}
