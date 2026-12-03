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

// Group returns one group.
func (s *Service) Group(ctx context.Context, id uuid.UUID) (Group, error) {
	var g Group
	return g, take(s.db.WithContext(ctx), &g, id)
}

func validateGroup(g *Group) error {
	if err := validateName("name", g.Name, false); err != nil {
		return err
	}
	return validateLong("description", g.Description)
}

func groupConflict(tx *gorm.DB, g *Group) error {
	if found, err := exists(tx, &Group{}, "name_key = ? AND id <> ?", g.NameKey, g.ID); err != nil {
		return err
	} else if found {
		return &ConflictError{Field: "name"}
	}
	return nil
}

// CreateGroup creates a group in folderID. Group names are unique across the directory.
func (s *Service) CreateGroup(ctx context.Context, actor Actor, folderID uuid.UUID, name, description string) (Group, error) {
	g := Group{ID: uuid.Must(uuid.NewV7()), FolderID: folderID, Name: name, NameKey: db.Key(name), Description: description, DescriptionKey: db.Key(description)}
	if err := validateGroup(&g); err != nil {
		return Group{}, err
	}
	err := s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		var f Folder
		if err := take(tx, &f, folderID); err != nil {
			return err
		}
		return s.insertGroup(tx, actor, &g, f)
	})
	if err != nil {
		return Group{}, err
	}
	return g, nil
}

func (s *Service) insertGroup(tx *gorm.DB, actor Actor, g *Group, f Folder) error {
	if err := groupConflict(tx, g); err != nil {
		return err
	}
	g.CreatedAt = s.ts()
	g.UpdatedAt = g.CreatedAt
	if err := tx.Create(g).Error; err != nil {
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
		if err := take(tx, &g, id); err != nil {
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
		if err := groupConflict(tx, &g); err != nil {
			return err
		}
		g.UpdatedAt = s.ts()
		if err := tx.Model(&Group{}).Where("id = ?", g.ID).Updates(map[string]any{
			"name": g.Name, "name_key": g.NameKey, "description": g.Description, "description_key": g.DescriptionKey, "updated_at": g.UpdatedAt,
		}).Error; err != nil {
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
		var g Group
		if err := take(tx, &g, id); err != nil {
			return err
		}
		var n int64
		if err := tx.Model(&Membership{}).Where("group_id = ?", id).Count(&n).Error; err != nil {
			return err
		}
		if err := s.unadmit(tx, actor, g.ID, KindGroup, g.Name); err != nil {
			return err
		}
		if err := tx.Delete(&Group{}, "id = ?", id).Error; err != nil {
			return err
		}
		d := map[string]any{
			"name": g.Name, "description": g.Description, "folder_id": g.FolderID, "memberships_removed": n,
		}
		if err := s.deleted(tx, id, d); err != nil {
			return err
		}
		return s.record(tx, actor, "group.delete", g.ID, KindGroup, nil, d)
	})
}
