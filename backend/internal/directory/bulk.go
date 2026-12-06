package directory

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
)

// Bulk collects new folders, users, groups and clients, memberships and admissions, which
// Service.WriteBulk writes in multi-row INSERTs inside one transaction: the dev seed's customers
// mode, tens of thousands of objects in seconds. Each object is validated as its Create function
// validates it and gets its id (UUIDv7) and full path here, in Go; uniqueness is left to the
// database's unique indexes (a clash fails the whole write). The first invalid input is kept and
// returned by WriteBulk before anything is written.
type Bulk struct {
	now      time.Time
	hash     *string
	err      error
	objects  []objectRow
	folders  []folderRow
	users    []bulkUserRow
	groups   []groupRow
	clients  []clientRow
	members  []Membership
	admitted []ClientPrincipal
}

// bulkUserRow is a users row with its password hash, which only the bulk path writes.
type bulkUserRow struct {
	ID              uuid.UUID  `gorm:"column:id;primaryKey"`
	GivenName       string     `gorm:"column:given_name"`
	FamilyName      string     `gorm:"column:family_name"`
	PasswordHash    *string    `gorm:"column:password_hash"`
	CodeWindowUntil *time.Time `gorm:"column:code_window_until"`
}

func (bulkUserRow) TableName() string { return "users" }

// NewBulk starts a batch created at now. passwordHash, when set, is every user's password hash
// (one hash, computed once by the caller) and marks every user's email verified, as the seed's
// SEED_PASSWORD does; nil leaves the users without a password and unverified, open to sign-in
// codes for CodeWindow like CreateUser's.
func NewBulk(now time.Time, passwordHash *string) *Bulk {
	return &Bulk{now: db.UTC(now), hash: passwordHash}
}

func (b *Bulk) fail(err error) bool {
	if err != nil && b.err == nil {
		b.err = err
	}
	return err != nil
}

// Folder adds a folder named name in parent (an existing folder or one of the batch).
func (b *Bulk) Folder(parent Folder, name string) Folder {
	f, err := newFolder(parent, name)
	if b.fail(err) {
		return f
	}
	f.CreatedAt, f.UpdatedAt = b.now, b.now
	b.objects = append(b.objects, folderObject(&f))
	b.folders = append(b.folders, folderRow{ID: f.ID})
	return f
}

// User adds a user in folder, approved at creation.
func (b *Bulk) User(folder Folder, in UserInput) User {
	u, err := newUser(uuid.Must(uuid.NewV7()), folder.ID, in)
	if b.fail(err) {
		return u
	}
	u.Path = LeafPath(folder.Path, u.ID)
	u.CreatedAt, u.UpdatedAt, u.ApprovedAt = b.now, b.now, &b.now
	u.EmailVerified = b.hash != nil
	if b.hash == nil {
		window := b.now.Add(CodeWindow)
		u.CodeWindowUntil = &window
	}
	b.objects = append(b.objects, userObject(&u))
	b.users = append(b.users, bulkUserRow{ID: u.ID, GivenName: u.GivenName, FamilyName: u.FamilyName,
		PasswordHash: b.hash, CodeWindowUntil: u.CodeWindowUntil})
	return u
}

// Group adds a group in folder.
func (b *Bulk) Group(folder Folder, name, description string) Group {
	g, err := newGroup(uuid.Must(uuid.NewV7()), folder.ID, name, description)
	if b.fail(err) {
		return g
	}
	g.Path, g.CreatedAt, g.UpdatedAt = LeafPath(folder.Path, g.ID), b.now, b.now
	b.objects = append(b.objects, groupObject(&g))
	b.groups = append(b.groups, groupRow{ID: g.ID})
	return g
}

// Client adds a client in folder. A confidential client gets a secret that is never shown (only
// its hash is stored), as the seed's clients do; rotating it gives one.
func (b *Bulk) Client(folder Folder, in ClientInput) Client {
	c, _, err := newClient(uuid.Must(uuid.NewV7()), folder.ID, in)
	if b.fail(err) {
		return c
	}
	c.Path, c.CreatedAt, c.UpdatedAt = LeafPath(folder.Path, c.ID), b.now, b.now
	b.objects = append(b.objects, clientObject(&c))
	b.clients = append(b.clients, clientKind(&c))
	return c
}

// Member adds user to group, without expiry.
func (b *Bulk) Member(group Group, user User) {
	b.members = append(b.members, Membership{ID: uuid.Must(uuid.NewV7()), GroupID: group.ID, MemberUserID: user.ID,
		CreatedAt: b.now, UpdatedAt: b.now})
}

// Admit adds a group to a client's list of principals. It takes a Group, not an id, so that the
// batch cannot admit a client (the only kind that is never a principal).
func (b *Bulk) Admit(client Client, group Group) {
	b.admitted = append(b.admitted, ClientPrincipal{ClientID: client.ID, PrincipalID: group.ID, CreatedAt: b.now})
}

// BulkCounts are the numbers of rows of a batch, as the summary event records them.
type BulkCounts struct {
	Folders, Users, Groups, Clients, Memberships, Admissions int
}

// Counts returns the batch's numbers.
func (b *Bulk) Counts() BulkCounts {
	return BulkCounts{len(b.folders), len(b.users), len(b.groups), len(b.clients), len(b.members), len(b.admitted)}
}

// bulkRows is the most rows of one INSERT: 500 common rows of 19 columns are 9,500 parameters,
// below every dialect's limit (SQLite 32,766, PostgreSQL and MariaDB 65,535).
const bulkRows = 500

// WriteBulk writes the batch in one transaction, common rows before kind rows, then the
// memberships and admissions, then then (more rows of other packages, e.g. ACL entries; nil for
// none). The whole batch is audited by one event, action on target, its detail the counts plus
// detail: per-object events are not written. A clash with an existing name fails it all.
func (s *Service) WriteBulk(ctx context.Context, actor Actor, b *Bulk, action string, target uuid.UUID, kind string,
	detail map[string]any, then func(tx *gorm.DB) error) error {
	if b.err != nil {
		return b.err
	}
	return s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		// Folders first, level by level, each level's common rows before its kind rows: a common
		// row's parent_id references folders (the kind table), a kind row's id the common row.
		levels := map[int][]objectRow{}
		var depths []int
		var others []objectRow
		for _, o := range b.objects {
			if o.Kind != KindFolderN {
				others = append(others, o)
				continue
			}
			d := strings.Count(o.Path, "/")
			if _, ok := levels[d]; !ok {
				depths = append(depths, d)
			}
			levels[d] = append(levels[d], o)
		}
		slices.Sort(depths)
		for _, d := range depths {
			kinds := make([]folderRow, len(levels[d]))
			for i, o := range levels[d] {
				kinds[i] = folderRow{ID: o.ID}
			}
			if err := insertRows(tx, levels[d]); err != nil {
				return err
			}
			if err := insertRows(tx, kinds); err != nil {
				return err
			}
		}
		for _, step := range []func() error{
			func() error { return insertRows(tx, others) },
			func() error { return insertRows(tx, b.users) },
			func() error { return insertRows(tx, b.groups) },
			func() error { return insertRows(tx, b.clients) },
			func() error { return insertRows(tx, b.members) },
			func() error { return insertRows(tx, b.admitted) },
		} {
			if err := step(); err != nil {
				return err
			}
		}
		if then != nil {
			if err := then(tx); err != nil {
				return err
			}
		}
		c := b.Counts()
		d := map[string]any{"folders": c.Folders, "users": c.Users, "groups": c.Groups, "clients": c.Clients,
			"memberships": c.Memberships, "admissions": c.Admissions}
		for k, v := range detail {
			d[k] = v
		}
		return s.record(tx, actor, action, target, kind, nil, d)
	})
}

// insertRows writes rows in multi-row INSERTs of bulkRows.
func insertRows[T any](tx *gorm.DB, rows []T) error {
	if len(rows) == 0 {
		return nil
	}
	return tx.CreateInBatches(rows, bulkRows).Error
}
