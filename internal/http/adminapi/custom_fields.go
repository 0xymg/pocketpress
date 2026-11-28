package adminapi

import (
	"net/http"

	"github.com/pocketpress/pocketpress/internal/http/middleware"
	"github.com/pocketpress/pocketpress/internal/store"
)

func (h *Handler) listCustomFieldGroups(w http.ResponseWriter, r *http.Request) {
	groups, err := h.content.ListCustomFieldGroups(r.Context(), r.URL.Query().Get("kind"))
	if err != nil {
		h.handleContentError(w, err, "Field group not found.")
		return
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"groups": groups})
}

func (h *Handler) saveCustomFieldGroup(w http.ResponseWriter, r *http.Request) {
	var group store.CustomFieldGroup
	if !h.decode(w, r, &group) {
		return
	}
	group.ID = r.PathValue("id")
	saved, err := h.content.SaveCustomFieldGroup(r.Context(), group)
	if err != nil {
		h.handleContentError(w, err, "Field group not found.")
		return
	}
	status := http.StatusOK
	if group.ID == "" {
		status = http.StatusCreated
	}
	middleware.WriteJSON(w, status, map[string]any{"group": saved})
}
