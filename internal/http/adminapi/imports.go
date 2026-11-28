package adminapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"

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
	// Markdown previews submit one reviewed document. Existing clients may
	// post an array of documents or multipart files to this same endpoint.
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		h.importMarkdownBatch(w, r)
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxImportBodyBytes))
	var shape struct {
		Documents json.RawMessage `json:"documents"`
	}
	if err != nil || json.Unmarshal(raw, &shape) != nil {
		middleware.WriteError(w, http.StatusBadRequest, "bad_request", "Request body is not valid JSON.")
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	if shape.Documents != nil {
		h.importMarkdownBatch(w, r)
		return
	}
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
