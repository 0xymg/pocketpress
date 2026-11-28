package adminapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/pocketpress/pocketpress/internal/content"
	"github.com/pocketpress/pocketpress/internal/exportimport"
	"github.com/pocketpress/pocketpress/internal/http/middleware"
)

const (
	ExportPreviewPath = "/api/admin/v1/posts/import/export/preview"
	ExportImportPath  = "/api/admin/v1/posts/import/export"
	ExportBodyLimit   = exportimport.MaxFileBytes
)

func (h *Handler) previewExportImport(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, ExportBodyLimit))
	if err != nil {
		writeExportReadError(w, err)
		return
	}
	query := r.URL.Query()
	preview, err := h.content.PreviewExportImport(r.Context(), query.Get("format"), body, query.Get("source_url"))
	if err != nil {
		h.handleContentError(w, err, "Post not found.")
		return
	}
	middleware.WriteJSON(w, http.StatusOK, preview)
}

func (h *Handler) importExportDrafts(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var in struct {
		Posts []content.ExportImportPost `json:"posts"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, ExportBodyLimit))
	if err := decoder.Decode(&in); err != nil {
		writeExportReadError(w, err)
		return
	}
	if err := decoder.Decode(new(json.RawMessage)); !errors.Is(err, io.EOF) {
		writeExportReadError(w, err)
		return
	}
	user, _ := middleware.UserFromContext(r.Context())
	posts, err := h.content.ImportExportDrafts(r.Context(), in.Posts, user.ID)
	if err != nil {
		h.handleContentError(w, err, "Post not found.")
		return
	}
	middleware.WriteJSON(w, http.StatusCreated, map[string]any{"posts": posts})
}

func writeExportReadError(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		middleware.WriteError(w, http.StatusRequestEntityTooLarge, "import_too_large", "This request exceeds 16 MiB. Use a smaller file or select fewer posts.")
		return
	}
	middleware.WriteError(w, http.StatusBadRequest, "bad_request", "The import request could not be read.")
}
