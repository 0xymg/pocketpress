package publicapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/pocketpress/pocketpress/internal/store"
)

func (h *Handler) slugRedirect(w http.ResponseWriter, r *http.Request, kind string) {
	slug := r.PathValue("slug")
	target, err := store.ResolveSlugRedirect(r.Context(), h.db, kind, slug, time.Now())
	// A move, unpublish or reassignment immediately changes the lookup.
	w.Header().Set("Cache-Control", "no-store")
	if errors.Is(err, store.ErrNotFound) {
		h.writeError(w, http.StatusNotFound, "redirect_not_found", "No redirect exists for this slug.")
		return
	}
	if err != nil {
		h.serverError(w, err)
		return
	}
	h.writeData(w, r, http.StatusOK, "no-store", map[string]any{
		"from_slug": slug, "to_slug": target, "status": http.StatusMovedPermanently,
	})
}
