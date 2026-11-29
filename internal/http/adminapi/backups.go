package adminapi

import (
	"crypto/rand"
	"errors"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pocketpress/pocketpress/internal/backup"
	"github.com/pocketpress/pocketpress/internal/http/middleware"
	"github.com/pocketpress/pocketpress/internal/store"
)

type backupArchive struct {
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"created_at"`
}

func (h *Handler) listBackups(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	databaseDriver := store.Dialect(h.db)
	archives := make([]backupArchive, 0)
	if h.backupDataDir != "" {
		entries, err := backup.List(h.backupDataDir)
		if err != nil {
			h.serverError(w, err)
			return
		}
		for _, entry := range entries {
			archives = append(archives, backupArchive{entry.Name, entry.Size, entry.CreatedAt})
		}
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"archives": archives, "can_create": h.backupDataDir != "" && databaseDriver == store.SQLite,
	})
}

func (h *Handler) createBackup(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if h.backupDataDir == "" || store.Dialect(h.db) != store.SQLite {
		middleware.WriteError(w, http.StatusConflict, "backup_unavailable", "ZIP backup creation is available for SQLite installations.")
		return
	}
	var request struct{}
	if !h.decode(w, r, &request) {
		return
	}
	if !h.backupInProgress.TryLock() {
		middleware.WriteError(w, http.StatusConflict, "backup_in_progress", "A backup is already being created.")
		return
	}
	defer h.backupInProgress.Unlock()
	storageDriver, err := store.GetSetupStorageDriver(r.Context(), h.db)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if storageDriver == "" {
		storageDriver, _ = h.media.SetupStorageOptions()
	}
	created := time.Now().UTC().Truncate(time.Second)
	name := "pocketpress-backup-" + created.Format("20060102-150405") + "-" + rand.Text() + ".zip"
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(10 * time.Minute))
	result, err := backup.Create(r.Context(), backup.CreateOptions{
		DataDir: h.backupDataDir, Out: filepath.Join(h.backupDataDir, backup.BackupsDirName, name),
		Version: h.backupVersion, StorageDriver: storageDriver,
	})
	if err != nil {
		h.serverError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusCreated, backupArchive{name, result.Size, created})
}

func (h *Handler) downloadBackup(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	name := r.PathValue("name")
	if h.backupDataDir == "" || !filepath.IsLocal(name) || strings.ContainsAny(name, `/\`) || filepath.Ext(name) != ".zip" {
		middleware.WriteError(w, http.StatusNotFound, "backup_not_found", "Backup archive not found.")
		return
	}
	root, err := os.OpenRoot(filepath.Join(h.backupDataDir, backup.BackupsDirName))
	if errors.Is(err, os.ErrNotExist) {
		middleware.WriteError(w, http.StatusNotFound, "backup_not_found", "Backup archive not found.")
		return
	}
	if err != nil {
		h.serverError(w, err)
		return
	}
	defer root.Close()
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		middleware.WriteError(w, http.StatusNotFound, "backup_not_found", "Backup archive not found.")
		return
	}
	file, err := root.Open(name)
	if errors.Is(err, os.ErrNotExist) {
		middleware.WriteError(w, http.StatusNotFound, "backup_not_found", "Backup archive not found.")
		return
	}
	if err != nil {
		h.serverError(w, err)
		return
	}
	defer file.Close()
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("Content-Type", "application/zip")
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(10 * time.Minute))
	http.ServeContent(w, r, name, info.ModTime(), file)
}
