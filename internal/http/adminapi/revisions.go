package adminapi

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/pocketpress/pocketpress/internal/http/middleware"
)

type revisionSummaryDTO struct {
	ID         string    `json:"id"`
	Title      string    `json:"title"`
	EditorName string    `json:"editor_name"`
	CreatedAt  time.Time `json:"created_at"`
}

type revisionDTO struct {
	ID           string          `json:"id"`
	Title        string          `json:"title"`
	Excerpt      string          `json:"excerpt"`
	ContentJSON  string          `json:"content_json"`
	ContentHTML  string          `json:"content_html"`
	CustomFields json.RawMessage `json:"custom_fields,omitempty"`
}

func (h *Handler) listPostRevisions(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	history, err := h.content.ListPostRevisions(r.Context(), r.PathValue("id"))
	if err != nil {
		h.handleContentError(w, err, "Post not found.")
		return
	}
	revisions := make([]revisionSummaryDTO, 0, len(history))
	for _, revision := range history {
		revisions = append(revisions, revisionSummaryDTO(revision))
	}
	middleware.WriteJSON(w, http.StatusOK, map[string][]revisionSummaryDTO{"revisions": revisions})
}

func (h *Handler) getPostRevision(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	revision, err := h.content.GetPostRevision(r.Context(), r.PathValue("id"), r.PathValue("revisionId"))
	if err != nil {
		h.handleContentError(w, err, "Revision not found.")
		return
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]revisionDTO{
		"revision": {
			ID: revision.ID, Title: revision.Title, Excerpt: revision.Excerpt,
			ContentJSON: revision.ContentJSON, ContentHTML: revision.ContentHTML,
			CustomFields: json.RawMessage(revision.CustomFields),
		},
	})
}
