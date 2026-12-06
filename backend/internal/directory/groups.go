package directory

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
)

// GroupPatch changes the non-nil fields.
type GroupPatch struct {
	Name        *string
	Description *string
}

func validateGroup(g *Group) error {
	if err := validateName("name", g.Name, false); err != nil {
		return err
	}
	return validateLong("description", g.Description)
}

// newGroup builds a new group in folderID, validated, without times and path.
func newGroup(id, folderID uuid.UUID, name, description string) (Group, error) {
	g := Group{ID: id, FolderID: folderID, Name: name, NameKey: db.Key(name), Description: description, DescriptionKey: db.Key(description)}
	return g, validateGroup(&g)
}

// CreateGroup creates a group in folderID. Group names are unique across the directory.
func (s *Service) CreateGroup(ctx context.Context, actor Actor, folderID uuid.UUID, name, description string) (Group, error) {
	g, err := newGroup(uuid.Must(uuid.NewV7()), folderID, name, description)
	if err != nil {
		return Group{}, err
	}
	err = s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		f, err := loadFolder(tx, folderID)
		if err != nil {
			return err
		}
		return s.createGroup(tx, actor, &g, f)
	})
	if err != nil {
		return Group{}, err
	}
	return g, nil
}

func (s *Service) createGroup(tx *gorm.DB, actor Actor, g *Group, f Folder) error {
	if err := taken(tx, "name", KindGroupN, nil, g.NameKey, g.ID); err != nil {
		return err
	}
	g.CreatedAt = s.ts()
	g.UpdatedAt = g.CreatedAt
	g.Path = LeafPath(f.Path, g.ID)
	if err := insert(tx, groupObject(g), &groupRow{ID: g.ID}); err != nil {
		return err
	}
	return s.record(tx, actor, "group.create", g.ID, KindGroup, nil, map[string]any{
		"name": g.Name, "description": g.Description, "folder": ref(f.ID, f.Name),
	})
}

// UpdateGroup applies p.
func (s *Service) UpdateGroup(ctx context.Context, actor Actor, id uuid.UUID, p GroupPatch) (Group, error) {
	var g Group
	err := s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		var err error
		if g, err = loadGroup(tx, id); err != nil {
			return err
		}
		changes := map[string][2]any{}
		if p.Name != nil && *p.Name != g.Name {
			changes["name"] = [2]any{g.Name, *p.Name}
			g.Name = *p.Name
		}
		if p.Description != nil && *p.Description != g.Description {
			changes["description"] = [2]any{g.Description, *p.Description}
			g.Description = *p.Description
		}
		if len(changes) == 0 {
			return nil
		}
		if err := validateGroup(&g); err != nil {
			return err
		}
		g.NameKey, g.DescriptionKey = db.Key(g.Name), db.Key(g.Description)
		if err := taken(tx, "name", KindGroupN, nil, g.NameKey, g.ID); err != nil {
			return err
		}
		g.UpdatedAt = s.ts()
		if err := updateObject(tx, g.ID, map[string]any{
			"name": g.Name, "name_key": g.NameKey, "description": g.Description, "description_key": g.DescriptionKey, "updated_at": g.UpdatedAt,
		}); err != nil {
			return err
		}
		return s.record(tx, actor, "group.update", g.ID, KindGroup, nil, map[string]any{
			"name": g.Name, "changes": changes,
		})
	})
	if err != nil {
		return Group{}, err
	}
	return g, nil
}

// DeleteGroup deletes a group and, through the foreign keys, its memberships.
func (s *Service) DeleteGroup(ctx context.Context, actor Actor, id uuid.UUID) error {
	return s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		// The tree lock, so that no grant naming the group commits after its entries are gone.
		if err := LockTree(tx); err != nil {
			return err
		}
		r, err := lockAs(tx, id, KindGroupN)
		if err != nil {
			return err
		}
		var n int64
		if err := tx.Model(&Membership{}).Where("group_id = ?", id).Count(&n).Error; err != nil {
			return err
		}
		g := r.group()
		return s.remove(tx, actor, r.object(), map[string]any{
			"name": g.Name, "description": g.Description, "folder_id": g.FolderID, "memberships_removed": n,
		})
	})
}
