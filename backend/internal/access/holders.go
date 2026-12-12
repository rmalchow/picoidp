package access

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// Holders returns the active users holding p on objectID: the reverse of Can, for every
// permission but read, whose upward and member forms come from no entry (its callers ask for
// write and members only; self-signup design.md Decision 10, member-reads-group). The applicable entries
// implying p are expanded to users: a user principal is itself; a group, its members whose
// membership has not expired; a folder, the users below it and the unexpired members of the
// groups below it. Distinct, in no particular order.
func (s *Service) Holders(ctx context.Context, p Permission, objectID uuid.UUID) ([]uuid.UUID, error) {
	entries, err := s.Entries(ctx, objectID)
	if err != nil {
		return nil, err
	}
	var users, groups, folders []uuid.UUID
	for _, e := range entries {
		if !closure(e.Permission).Has(p) {
			continue
		}
		switch e.PrincipalKind {
		case directory.KindUser:
			users = append(users, e.PrincipalID)
		case directory.KindGroup:
			groups = append(groups, e.PrincipalID)
		case directory.KindFolder:
			folders = append(folders, e.PrincipalID)
		}
	}
	tx := s.db.WithContext(ctx)
	var paths []string
	if len(folders) > 0 {
		if err := tx.Table("directory_objects").Where("id IN ? AND kind = ?", folders, directory.KindFolderN).
			Pluck("path", &paths).Error; err != nil {
			return nil, err
		}
	}
	// below is "the row at alias x lies in one of the folders", with its arguments.
	below := func(x string) (string, []any) {
		var parts []string
		var args []any
		for _, f := range paths {
			parts = append(parts, "("+x+".path >= ? AND "+x+".path < ?)")
			args = append(args, f, directory.PathEnd(f))
		}
		return "(" + strings.Join(parts, " OR ") + ")", args
	}
	// Each statement keeps only the active users. The kind is a row filter there ("+ 0"): the
	// planner must reach the rows through the id, the path or the membership, never through an
	// index on (kind, …) that walks every user.
	state, stateArgs := directory.ActiveUser("o", s.now())
	active, activeArgs := "o.kind + 0 = ? AND "+state, append([]any{directory.KindUserN}, stateArgs...)
	cur, curArgs := directory.CurrentMembership("m", s.now())
	members := func() *gorm.DB {
		return tx.Table("memberships m").Joins("JOIN directory_objects o ON o.id = m.member_user_id").Where(cur, curArgs...)
	}
	var queries []*gorm.DB
	if len(users) > 0 {
		queries = append(queries, tx.Table("directory_objects o").Where("o.id IN ?", users))
	}
	if len(paths) > 0 {
		users, usersArgs := below("o")
		groups, groupsArgs := below("g")
		queries = append(queries, tx.Table("directory_objects o").Where(users, usersArgs...),
			members().Joins("JOIN directory_objects g ON g.id = m.group_id").
				Where("g.kind = ? AND "+groups, append([]any{directory.KindGroupN}, groupsArgs...)...))
	}
	if len(groups) > 0 {
		queries = append(queries, members().Where("m.group_id IN ?", groups))
	}
	seen := map[uuid.UUID]bool{}
	out := []uuid.UUID{}
	for _, q := range queries {
		var ids []uuid.UUID
		if err := q.Where(active, activeArgs...).Pluck("o.id", &ids).Error; err != nil {
			return nil, err
		}
		for _, id := range ids {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	return out, nil
}

// RequestDeciders returns the active users who may decide userID's membership request about
// groupID: the holders of members on the group who hold read on the user (membership-requests
// design.md Decision 4).
func (s *Service) RequestDeciders(ctx context.Context, groupID, userID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := s.Holders(ctx, Members, groupID)
	if err != nil {
		return nil, err
	}
	out := ids[:0]
	for _, id := range ids {
		ok, err := s.Can(ctx, id, Read, userID)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, id)
		}
	}
	return out, nil
}
