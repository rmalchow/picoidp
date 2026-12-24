package directory

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
)

// Folder returns one folder.
func (s *Service) Folder(ctx context.Context, id uuid.UUID) (Folder, error) {
	return loadFolder(s.db.WithContext(ctx), id)
}

// FolderByPath returns the folder a path from the root names: "/" the root, "/people/signups"
// the folder signups below people below the root, each segment matched by its name_key (as the
// admin app's uniqueness check compares names). ErrNotFound at the first segment that names no
// folder. The path's syntax is the caller's to check.
func (s *Service) FolderByPath(ctx context.Context, path string) (Folder, error) {
	tx := s.db.WithContext(ctx)
	f, err := loadFolder(tx, RootID)
	if err != nil {
		return f, err
	}
	for seg := range strings.SplitSeq(strings.Trim(path, "/"), "/") {
		if seg == "" {
			continue
		}
		if f, err = SubFolder(tx, f.ID, seg); err != nil {
			return Folder{}, err
		}
	}
	return f, nil
}

// SubFolder returns the folder named name (by its key) directly in parentID; ErrNotFound if none.
func SubFolder(tx *gorm.DB, parentID uuid.UUID, name string) (Folder, error) {
	return one(loadFolders(objects(tx).Where("o.parent_id = ? AND o.kind = ? AND o.name_key = ?", parentID, KindFolderN, db.Key(name))))
}

func folderNames(tx *gorm.DB, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	for chunk := range slices.Chunk(ids, idChunk) {
		var rows []objectRow
		if err := tx.Select("id", "name").Where("id IN ? AND kind = ?", chunk, KindFolderN).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			out[r.ID] = r.Name
		}
	}
	return out, nil
}

// PathNames is PathNames on the service's database.
func (s *Service) PathNames(ctx context.Context, paths []string) (map[uuid.UUID]string, error) {
	return PathNames(s.db.WithContext(ctx), paths)
}

// PathNames names the folders of the given paths (every segment but each path's last), by id,
// in one read per 500 folders: the folder lines of listed objects.
func PathNames(tx *gorm.DB, paths []string) (map[uuid.UUID]string, error) {
	seen := map[uuid.UUID]bool{}
	var ids []uuid.UUID
	for _, p := range paths {
		pids, err := FolderIDs(p)
		if err != nil {
			return nil, err
		}
		for _, id := range pids {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	return folderNames(tx, ids)
}

// NamedPath names, with PathNames' names, the folders between the root and the object at path:
// "/staff/engineering" for an object in engineering below staff below the root, "" for one in the
// root (and for the root).
func NamedPath(names map[uuid.UUID]string, path string) (string, error) {
	ids, err := FolderIDs(path)
	if err != nil || len(ids) == 0 {
		return "", err
	}
	var b strings.Builder
	for _, id := range ids[1:] {
		b.WriteString("/" + names[id])
	}
	return b.String(), nil
}

// newFolder builds a new folder named name in parent, validated, without times.
func newFolder(parent Folder, name, description string) (Folder, error) {
	if err := validateName(name, true); err != nil {
		return Folder{}, err
	}
	if err := validateLong("description", description); err != nil {
		return Folder{}, err
	}
	if parent.Depth() >= MaxDepth {
		return Folder{}, ErrTooDeep
	}
	f := Folder{ID: uuid.Must(uuid.NewV7()), ParentID: &parent.ID, Name: name, NameKey: db.Key(name),
		Description: description, DescriptionKey: db.Key(description)}
	f.Path = LeafPath(parent.Path, f.ID)
	return f, nil
}

// CreateFolder creates a folder named name below parentID, without a description.
func (s *Service) CreateFolder(ctx context.Context, actor Actor, parentID uuid.UUID, name string) (Folder, error) {
	return s.CreateFolderWithDescription(ctx, actor, parentID, name, "")
}

// CreateFolderWithDescription creates a folder named name, with description, below parentID.
func (s *Service) CreateFolderWithDescription(ctx context.Context, actor Actor, parentID uuid.UUID, name, description string) (Folder, error) {
	var f Folder
	err := s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		if err := LockTree(tx); err != nil {
			return err
		}
		parent, err := loadFolder(tx, parentID)
		if err != nil {
			return err
		}
		if f, err = newFolder(parent, name, description); err != nil {
			return err
		}
		if err := taken(tx, "name", KindFolderN, &parentID, f.NameKey, f.ID); err != nil {
			return err
		}
		f.CreatedAt = s.ts()
		f.UpdatedAt = f.CreatedAt
		if err := insert(tx, folderObject(&f), &folderRow{ID: f.ID}); err != nil {
			return err
		}
		return s.record(tx, actor, "folder.create", f.ID, KindFolder, nil, map[string]any{
			"name": f.Name, "description": f.Description, "folder": ref(parent.ID, parent.Name),
		})
	})
	return f, err
}

// FolderPatch applies to a folder: each field that is set changes it. The root folder cannot be
// renamed, moved or deleted, but it takes a description.
type FolderPatch struct {
	Name        *string
	Description *string
}

// UpdateFolder applies p to the folder id.
func (s *Service) UpdateFolder(ctx context.Context, actor Actor, id uuid.UUID, p FolderPatch) (Folder, error) {
	var f Folder
	if id == RootID && p.Name != nil {
		return f, ErrRoot
	}
	if p.Name != nil {
		if err := validateName(*p.Name, true); err != nil {
			return f, err
		}
	}
	err := s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		var err error
		if f, err = loadFolder(tx, id); err != nil {
			return err
		}
		changes := map[string][2]any{}
		setChange(changes, "name", &f.Name, p.Name)
		setChange(changes, "description", &f.Description, p.Description)
		if len(changes) == 0 {
			return nil
		}
		if err := validateLong("description", f.Description); err != nil {
			return err
		}
		f.NameKey, f.DescriptionKey = db.Key(f.Name), db.Key(f.Description)
		if _, renamed := changes["name"]; renamed {
			if err := taken(tx, "name", KindFolderN, f.ParentID, f.NameKey, f.ID); err != nil {
				return err
			}
		}
		f.UpdatedAt = s.ts()
		if err := updateObject(tx, f.ID, map[string]any{
			"name": f.Name, "name_key": f.NameKey, "description": f.Description, "description_key": f.DescriptionKey, "updated_at": f.UpdatedAt,
		}); err != nil {
			return err
		}
		return s.record(tx, actor, "folder.update", f.ID, KindFolder, nil, map[string]any{
			"name": f.Name, "changes": changes,
		})
	})
	if err != nil {
		return Folder{}, err
	}
	return f, nil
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
		r, err := lockAs(tx, id, KindFolderN)
		if err != nil {
			return err
		}
		// The parent key refuses it too; the check gives the error before anything is recorded.
		if found, err := exists(tx, &objectRow{}, "parent_id = ?", id); err != nil {
			return err
		} else if found {
			return ErrNotEmpty
		}
		return s.remove(tx, actor, r.object(), map[string]any{"name": r.Name, "path": r.Path, "parent_id": r.ParentID})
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
		o, err := Locate(tx, id)
		if err != nil {
			return err
		}
		to, err := loadFolder(tx, folderID)
		if err != nil || o.ParentID == to.ID {
			return err
		}
		if o.Kind == KindFolder {
			if err := s.fitsIn(tx, o, to); err != nil {
				return err
			}
		}
		from, err := loadFolder(tx, o.ParentID)
		if err != nil {
			return err
		}
		if err := updateObject(tx, o.ID, map[string]any{"parent_id": to.ID, "updated_at": s.ts()}); err != nil {
			return err
		}
		// The paths at and below o's (for a leaf its own alone: paths are unique) in one statement
		// (object-query design.md Decision 2). The old prefix starts with the root's id, which
		// occurs nowhere else in a path: REPLACE rewrites the prefix only, in all three dialects.
		if err := tx.Exec("UPDATE directory_objects SET path = REPLACE(path, ?, ?) WHERE path >= ? AND path < ?",
			o.Path, LeafPath(to.Path, o.ID), o.Path, PathEnd(o.Path)).Error; err != nil {
			return err
		}
		return s.record(tx, actor, o.Kind+".move", o.ID, o.Kind, nil, map[string]any{
			"name": o.Name, "from": ref(from.ID, from.Name), "to": ref(to.ID, to.Name),
		})
	})
}

// fitsIn refuses to move the folder o into to when to lies below o, when the subtree would sit
// too deep, or when to holds a folder of o's name.
func (s *Service) fitsIn(tx *gorm.DB, o Object, to Folder) error {
	if strings.HasPrefix(to.Path, o.Path) {
		return ErrCycle
	}
	var deepest []string
	if err := tx.Model(&objectRow{}).Where("path >= ? AND path < ? AND kind = ?", o.Path, PathEnd(o.Path), KindFolderN).
		Order("LENGTH(path) DESC").Limit(1).Pluck("path", &deepest).Error; err != nil {
		return err
	}
	height := len(deepest[0])/pathSegment - len(o.Path)/pathSegment + 1
	if to.Depth()+height > MaxDepth {
		return ErrTooDeep
	}
	return taken(tx, "name", KindFolderN, &to.ID, db.Key(o.Name), o.ID)
}
