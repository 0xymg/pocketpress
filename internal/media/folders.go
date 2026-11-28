package media

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/pocketpress/pocketpress/internal/store"
)

var (
	ErrFolderExists   = errors.New("media: folder name already in use")
	ErrFolderNotEmpty = errors.New("media: folder is not empty")
)

type Folder struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ParentID string `json:"parent_id"`
}

type FolderChange struct {
	Name     *string `json:"name"`
	ParentID *string `json:"parent_id"`
}

func (s *Service) ListFolders(ctx context.Context) ([]Folder, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, COALESCE(parent_id, '') FROM media_folders ORDER BY name_key, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	folders := []Folder{}
	for rows.Next() {
		var f Folder
		if err := rows.Scan(&f.ID, &f.Name, &f.ParentID); err != nil {
			return nil, err
		}
		folders = append(folders, f)
	}
	return folders, rows.Err()
}

func findFolder(ctx context.Context, db store.DBTX, id string) (Folder, error) {
	var f Folder
	err := db.QueryRowContext(ctx, `SELECT id, name, COALESCE(parent_id, '') FROM media_folders WHERE id = ?`, id).Scan(&f.ID, &f.Name, &f.ParentID)
	if errors.Is(err, sql.ErrNoRows) {
		return Folder{}, store.ErrNotFound
	}
	return f, err
}

func checkDestination(ctx context.Context, db store.DBTX, id string) error {
	if id == "" {
		return nil
	}
	_, err := findFolder(ctx, db, id)
	return err
}

func (s *Service) CreateFolder(ctx context.Context, name, parentID string) (Folder, error) {
	return s.saveFolder(ctx, "", FolderChange{Name: &name, ParentID: &parentID})
}

func (s *Service) UpdateFolder(ctx context.Context, id string, change FolderChange) (Folder, error) {
	if change.Name == nil && change.ParentID == nil {
		return Folder{}, fieldError("name", "Enter a folder name or choose a destination.")
	}
	return s.saveFolder(ctx, id, change)
}

func (s *Service) saveFolder(ctx context.Context, id string, change FolderChange) (Folder, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Folder{}, err
	}
	defer tx.Rollback()
	var folder Folder
	if id == "" {
		folder.ID, err = store.NewID()
	} else {
		folder, err = findFolder(ctx, tx, id)
	}
	if err != nil {
		return Folder{}, err
	}
	if change.Name != nil {
		folder.Name = strings.TrimSpace(*change.Name)
		if folder.Name == "" || folder.Name == "." || folder.Name == ".." || utf8.RuneCountInString(folder.Name) > 120 ||
			strings.ContainsAny(folder.Name, "/\\") || strings.IndexFunc(folder.Name, unicode.IsControl) >= 0 {
			return Folder{}, fieldError("name", "Use a folder name of 1 to 120 characters without path separators or control characters.")
		}
	}
	if change.ParentID != nil && folder.ParentID != *change.ParentID {
		folder.ParentID = *change.ParentID
		if err := checkDestination(ctx, tx, folder.ParentID); err != nil {
			return Folder{}, err
		}
		if id != "" && folder.ParentID != "" {
			var cycle bool
			err := tx.QueryRowContext(ctx, `WITH RECURSIVE ancestors(id) AS (
				SELECT ? UNION ALL SELECT f.parent_id FROM media_folders f JOIN ancestors a ON f.id = a.id WHERE f.parent_id IS NOT NULL
			) SELECT EXISTS(SELECT 1 FROM ancestors WHERE id = ?)`, folder.ParentID, id).Scan(&cycle)
			if err != nil {
				return Folder{}, err
			}
			if cycle {
				return Folder{}, fieldError("parent_id", "Choose a destination outside this folder and its subfolders.")
			}
		}
	}
	key := strings.ToLower(folder.Name)
	var duplicate bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM media_folders WHERE COALESCE(parent_id, '') = ? AND name_key = ? AND id <> ?)`, folder.ParentID, key, folder.ID).Scan(&duplicate)
	if err != nil {
		return Folder{}, err
	}
	if duplicate {
		return Folder{}, ErrFolderExists
	}
	if id == "" {
		_, err = tx.ExecContext(ctx, `INSERT INTO media_folders (id, name, name_key, parent_id) VALUES (?, ?, ?, NULLIF(?, ''))`, folder.ID, folder.Name, key, folder.ParentID)
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE media_folders SET name = ?, name_key = ?, parent_id = NULLIF(?, '') WHERE id = ?`, folder.Name, key, folder.ParentID, id)
	}
	if err != nil {
		return Folder{}, err
	}
	return folder, tx.Commit()
}

func (s *Service) DeleteFolder(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = findFolder(ctx, tx, id); err != nil {
		return err
	}
	var occupied bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM media WHERE folder_id = ?) OR EXISTS(SELECT 1 FROM media_folders WHERE parent_id = ?)`, id, id).Scan(&occupied)
	if err != nil {
		return err
	}
	if occupied {
		return ErrFolderNotEmpty
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM media_folders WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// MoveMedia changes only the virtual folder. The storage key and public URL stay stable.
func (s *Service) MoveMedia(ctx context.Context, id, folderID string) (store.Media, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return store.Media{}, err
	}
	defer tx.Rollback()
	if err := checkDestination(ctx, tx, folderID); err != nil {
		return store.Media{}, err
	}
	item, err := store.GetMediaByID(ctx, tx, id)
	if err != nil {
		return store.Media{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE media SET folder_id = NULLIF(?, '') WHERE id = ?`, folderID, id); err != nil {
		return store.Media{}, err
	}
	item.FolderID = folderID
	return item, tx.Commit()
}
