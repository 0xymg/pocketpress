package adminapi

import (
	"net/http"

	"github.com/pocketpress/pocketpress/internal/content"
	"github.com/pocketpress/pocketpress/internal/http/middleware"
)

func (h *Handler) previewMarkdownImport(w http.ResponseWriter, r *http.Request) {
	var in content.MarkdownImportInput
	if !h.decodePost(w, r, &in) {
		return
	}
	user, _ := middleware.UserFromContext(r.Context())
	preview, err := h.content.PreviewMarkdownImport(r.Context(), in, user.ID)
	if err != nil {
		h.handleContentError(w, err, "Post not found.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"preview": preview})
}

func (h *Handler) importMarkdown(w http.ResponseWriter, r *http.Request) {
	var in content.MarkdownImportInput
	if !h.decodePost(w, r, &in) {
		return
	}
	user, _ := middleware.UserFromContext(r.Context())
	p, err := h.content.ImportMarkdown(r.Context(), in, user.ID)
	if err != nil {
		h.handleContentError(w, err, "Post not found.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	h.writePostFull(w, http.StatusCreated, p)
}
