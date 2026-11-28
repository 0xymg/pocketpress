package adminapi

import (
	"errors"
	"net/http"

	"github.com/pocketpress/pocketpress/internal/http/middleware"
	"github.com/pocketpress/pocketpress/internal/media"
)

func (h *Handler) registerMediaFolders(mux *http.ServeMux, user func(http.HandlerFunc) http.Handler) {
	mux.Handle("GET /api/admin/v1/media-folders", user(h.listMediaFolders))
	mux.Handle("POST /api/admin/v1/media-folders", user(h.createMediaFolder))
	mux.Handle("PATCH /api/admin/v1/media-folders/{id}", user(h.updateMediaFolder))
	mux.Handle("DELETE /api/admin/v1/media-folders/{id}", user(h.deleteMediaFolder))
	mux.Handle("PUT /api/admin/v1/media/{id}/folder", user(h.moveMedia))
}

func (h *Handler) mediaFolderError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, media.ErrFolderExists):
		middleware.WriteError(w, http.StatusConflict, "folder_exists", "A folder with that name already exists here.")
	case errors.Is(err, media.ErrFolderNotEmpty):
		middleware.WriteError(w, http.StatusConflict, "folder_not_empty", "Move the files and subfolders out before deleting this folder.")
	default:
		h.handleMediaError(w, err, "Folder or media item not found.")
	}
}

func (h *Handler) listMediaFolders(w http.ResponseWriter, r *http.Request) {
	folders, err := h.media.ListFolders(r.Context())
	if err != nil {
		h.mediaFolderError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"folders": folders})
}

func (h *Handler) createMediaFolder(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string `json:"name"`
		ParentID string `json:"parent_id"`
	}
	if !h.decode(w, r, &req) {
		return
	}
	folder, err := h.media.CreateFolder(r.Context(), req.Name, req.ParentID)
	if err != nil {
		h.mediaFolderError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusCreated, map[string]any{"folder": folder})
}

func (h *Handler) updateMediaFolder(w http.ResponseWriter, r *http.Request) {
	var req media.FolderChange
	if !h.decode(w, r, &req) {
		return
	}
	folder, err := h.media.UpdateFolder(r.Context(), r.PathValue("id"), req)
	if err != nil {
		h.mediaFolderError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"folder": folder})
}

func (h *Handler) deleteMediaFolder(w http.ResponseWriter, r *http.Request) {
	if err := h.media.DeleteFolder(r.Context(), r.PathValue("id")); err != nil {
		h.mediaFolderError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) moveMedia(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FolderID *string `json:"folder_id"`
	}
	if !h.decode(w, r, &req) {
		return
	}
	if req.FolderID == nil {
		h.validationError(w, map[string]string{"folder_id": "Choose a destination folder."})
		return
	}
	item, err := h.media.MoveMedia(r.Context(), r.PathValue("id"), *req.FolderID)
	if err != nil {
		h.mediaFolderError(w, err)
		return
	}
	h.writeMedia(w, http.StatusOK, item)
}
