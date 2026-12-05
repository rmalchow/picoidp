package directory

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
)

// Folder returns one folder.
func (s *Service) Folder(ctx context.Context, id uuid.UUID) (Folder, error) {
	var f Folder
	return f, take(s.db.WithContext(ctx), &f, id)
}

// FolderByPath returns the folder a path from the root names: "/" the root, "/people/signups"
// the folder signups below people below the root, each segment matched by its name_key (as the
// admin app's uniqueness check compares names). ErrNotFound at the first segment that names no
// folder. The path's syntax is the caller's to check.
func (s *Service) FolderByPath(ctx context.Context, path string) (Folder, error) {
	tx := s.db.WithContext(ctx)
	var f Folder
	if err := take(tx, &f, RootID); err != nil {
		return f, err
	}
	for seg := range strings.SplitSeq(strings.Trim(path, "/"), "/") {
		if seg == "" {
			continue
		}
		var next Folder
		err := tx.Where("parent_id = ? AND name_key = ?", f.ID, db.Key(seg)).Take(&next).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return Folder{}, ErrNotFound
		} else if err != nil {
			return Folder{}, err
		}
		f = next
	}
	return f, nil
}

// SubFolders returns the folders directly below folderID, by name.
func (s *Service) SubFolders(ctx context.Context, folderID uuid.UUID) ([]Folder, error) {
	var fs []Folder
	err := s.db.WithContext(ctx).Where("parent_id = ?", folderID).Order("name_key").Find(&fs).Error
	return fs, err
}

// FolderNames returns the names of the folders among ids, by id.
func (s *Service) FolderNames(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	if len(ids) == 0 {
		return out, nil
	}
	var fs []Folder
	if err := s.db.WithContext(ctx).Select("id", "name").Where("id IN ?", ids).Find(&fs).Error; err != nil {
		return nil, err
	}
	for _, f := range fs {
		out[f.ID] = f.Name
	}
	return out, nil
}

// CreateFolder creates a folder named name below parentID.
func (s *Service) CreateFolder(ctx context.Context, actor Actor, parentID uuid.UUID, name string) (Folder, error) {
	var f Folder
	if err := validateName("name", name, true); err != nil {
		return f, err
	}
	err := s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		if err := LockTree(tx); err != nil {
			return err
		}
		var parent Folder
		if err := take(tx, &parent, parentID); err != nil {
			return err
		}
		if parent.Depth() >= MaxDepth {
			return ErrTooDeep
		}
		key := db.Key(name)
		if clash, err := exists(tx, &Folder{}, "parent_id = ? AND name_key = ?", parentID, key); err != nil {
			return err
		} else if clash {
			return &ConflictError{Field: "name"}
		}
		now := s.ts()
		f = Folder{ID: uuid.Must(uuid.NewV7()), ParentID: &parent.ID, Name: name, NameKey: key, CreatedAt: now, UpdatedAt: now}
		f.Path = parent.Path + f.ID.String() + "/"
		if err := tx.Create(&f).Error; err != nil {
			return err
		}
		return s.record(tx, actor, "folder.create", f.ID, KindFolder, nil, map[string]any{
			"name": f.Name, "folder": ref(parent.ID, parent.Name),
		})
	})
	return f, err
}

// UpdateFolder renames a folder. The root cannot be renamed.
func (s *Service) UpdateFolder(ctx context.Context, actor Actor, id uuid.UUID, name string) (Folder, error) {
	var f Folder
	if id == RootID {
		return f, ErrRoot
	}
	if err := validateName("name", name, true); err != nil {
		return f, err
	}
	err := s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		if err := take(tx, &f, id); err != nil {
			return err
		}
		if f.Name == name {
			return nil
		}
		key := db.Key(name)
		if clash, err := exists(tx, &Folder{}, "parent_id = ? AND name_key = ? AND id <> ?", f.ParentID, key, f.ID); err != nil {
			return err
		} else if clash {
			return &ConflictError{Field: "name"}
		}
		old := f.Name
		f.Name, f.NameKey, f.UpdatedAt = name, key, s.ts()
		if err := tx.Model(&Folder{}).Where("id = ?", f.ID).
			Updates(map[string]any{"name": f.Name, "name_key": f.NameKey, "updated_at": f.UpdatedAt}).Error; err != nil {
			return err
		}
		return s.record(tx, actor, "folder.update", f.ID, KindFolder, nil, map[string]any{
			"name": f.Name, "changes": map[string][2]any{"name": {old, name}},
		})
	})
	return f, err
}

// DeleteFolder deletes an empty folder. The root cannot be deleted.
func (s *Service) DeleteFolder(ctx context.Context, actor Actor, id uuid.UUID) error {
	if id == RootID {
		return ErrRoot
	}
	return s.write(ctx, actor, ErrNotEmpty, func(tx *gorm.DB) error {
		if err := LockTree(tx); err != nil {
			return err
		}
		var f Folder
		if err := take(tx, &f, id); err != nil {
			return err
		}
		for _, c := range []struct {
			model any
			q     string
		}{{&Folder{}, "parent_id = ?"}, {&User{}, "folder_id = ?"}, {&Group{}, "folder_id = ?"}, {&Client{}, "folder_id = ?"}} {
			if found, err := exists(tx, c.model, c.q, id); err != nil {
				return err
			} else if found {
				return ErrNotEmpty
			}
		}
		if err := s.unadmit(tx, actor, f.ID, KindFolder, f.Name); err != nil {
			return err
		}
		if err := tx.Delete(&Folder{}, "id = ?", id).Error; err != nil {
			return err
		}
		d := map[string]any{"name": f.Name, "path": f.Path, "parent_id": f.ParentID}
		if err := s.deleted(tx, id, d); err != nil {
			return err
		}
		return s.record(tx, actor, "folder.delete", f.ID, KindFolder, nil, d)
	})
}

// Move puts a folder, user, group or client into folderID. A folder takes its subtree along. A move to
// the current folder changes nothing.
func (s *Service) Move(ctx context.Context, actor Actor, id, folderID uuid.UUID) error {
	if id == RootID {
		return ErrRoot
	}
	return s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		// The lock first, whatever the kind (design.md Decision 3).
		if err := LockTree(tx); err != nil {
			return err
		}
		k, err := kind(tx, id)
		if err != nil {
			return err
		}
		var to Folder
		if err := take(tx, &to, folderID); err != nil {
			return err
		}
		switch k {
		case KindUser:
			var u User
			if err := take(tx, &u, id); err != nil {
				return err
			}
			return s.moveLeaf(tx, actor, &User{}, KindUser, id, u.Username, u.FolderID, to)
		case KindGroup:
			var g Group
			if err := take(tx, &g, id); err != nil {
				return err
			}
			return s.moveLeaf(tx, actor, &Group{}, KindGroup, id, g.Name, g.FolderID, to)
		case KindClient:
			var c Client
			if err := takeClient(tx, &c, id); err != nil {
				return err
			}
			return s.moveLeaf(tx, actor, &Client{}, KindClient, id, c.Slug, c.FolderID, to)
		}
		return s.moveFolder(tx, actor, id, to)
	})
}

// moveLeaf moves a user, group or client: only folder_id changes.
func (s *Service) moveLeaf(tx *gorm.DB, actor Actor, model any, kind string, id uuid.UUID, name string, fromID uuid.UUID, to Folder) error {
	if fromID == to.ID {
		return nil
	}
	var from Folder
	if err := take(tx, &from, fromID); err != nil {
		return err
	}
	if err := tx.Model(model).Where("id = ?", id).
		Updates(map[string]any{"folder_id": to.ID, "updated_at": s.ts()}).Error; err != nil {
		return err
	}
	if err := s.moved(tx, LeafPath(from.Path, id), LeafPath(to.Path, id)); err != nil {
		return err
	}
	return s.record(tx, actor, kind+".move", id, kind, nil, map[string]any{
		"name": name, "from": ref(from.ID, from.Name), "to": ref(to.ID, to.Name),
	})
}

// moveFolder re-parents a folder and rewrites its subtree's paths.
func (s *Service) moveFolder(tx *gorm.DB, actor Actor, id uuid.UUID, to Folder) error {
	var f Folder
	if err := take(tx, &f, id); err != nil {
		return err
	}
	if *f.ParentID == to.ID {
		return nil
	}
	if strings.HasPrefix(to.Path, f.Path) {
		return ErrCycle
	}
	var subtree []Folder
	if err := tx.Where("path LIKE ?", f.Path+"%").Find(&subtree).Error; err != nil {
		return err
	}
	height := 0
	for _, c := range subtree {
		height = max(height, c.Depth()-f.Depth()+1)
	}
	if to.Depth()+height > MaxDepth {
		return ErrTooDeep
	}
	if clash, err := exists(tx, &Folder{}, "parent_id = ? AND name_key = ? AND id <> ?", to.ID, f.NameKey, f.ID); err != nil {
		return err
	} else if clash {
		return &ConflictError{Field: "name"}
	}
	var from Folder
	if err := take(tx, &from, *f.ParentID); err != nil {
		return err
	}
	now := s.ts()
	newPrefix := to.Path + f.ID.String() + "/"
	for _, c := range subtree {
		upd := map[string]any{"path": newPrefix + c.Path[len(f.Path):], "updated_at": now}
		if c.ID == f.ID {
			upd["parent_id"] = to.ID
		}
		if err := tx.Model(&Folder{}).Where("id = ?", c.ID).Updates(upd).Error; err != nil {
			return err
		}
	}
	if err := s.moved(tx, f.Path, newPrefix); err != nil {
		return err
	}
	return s.record(tx, actor, "folder.move", f.ID, KindFolder, nil, map[string]any{
		"name": f.Name, "from": ref(from.ID, from.Name), "to": ref(to.ID, to.Name),
	})
}
