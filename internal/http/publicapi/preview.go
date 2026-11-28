package publicapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/pocketpress/pocketpress/internal/apikey"
	"github.com/pocketpress/pocketpress/internal/content"
	"github.com/pocketpress/pocketpress/internal/http/middleware"
	"github.com/pocketpress/pocketpress/internal/preview"
	"github.com/pocketpress/pocketpress/internal/store"
)

// previewPost handles GET /api/v1/preview/posts/{slug}?token=... — the
// authorized draft-preview endpoint. It verifies the token, loads the post by
// slug regardless of status, and confirms the token was minted for that exact
// post before serving it with the same public serializer as the published
// detail endpoint. Responses are never cached.
//
// Failure modes, checked in this order:
//   - missing/invalid/expired token  -> 401 invalid_preview_token
//   - no post with that slug         -> 404 post_not_found
//   - token bound to a different post -> 401 invalid_preview_token
func (h *Handler) previewPost(w http.ResponseWriter, r *http.Request, pageOnly bool) {
	w.Header().Set("Cache-Control", "no-store")
	token := r.URL.Query().Get("token")
	if token == "" {
		_, presented, err := h.authenticateAPIKey(r.Context(), r, apikey.ScopePreviewRead)
		if err != nil {
			h.writeAPIKeyAuthError(w, err)
			return
		}
		if !presented {
			h.invalidPreviewToken(w)
			return
		}
		p, err := h.content.GetPostBySlugForPreview(r.Context(), r.PathValue("slug"))
		if errors.Is(err, store.ErrNotFound) || (err == nil && (p.Row.Kind == store.PostKindPage) != pageOnly) {
			if pageOnly {
				h.writeError(w, http.StatusNotFound, "page_not_found", "The requested page was not found.")
			} else {
				h.postNotFound(w)
			}
			return
		}
		if err != nil {
			h.serverError(w, err)
			return
		}
		data, err := h.expandSingleFormEmbed(r.Context(), toPostDTO(p))
		if err != nil {
			h.serverError(w, err)
			return
		}
		h.writeData(w, r, http.StatusOK, "no-store", data)
		return
	}

	target, err := h.preview.VerifyTarget(token, time.Now().UTC())
	if err != nil {
		// preview.ErrInvalidToken (or any verify failure) is an authorization
		// failure, not a server error.
		if errors.Is(err, preview.ErrInvalidToken) {
			h.invalidPreviewToken(w)
			return
		}
		h.serverError(w, err)
		return
	}

	var p content.Post
	if target.WorkingDraftID != "" {
		var draft content.WorkingDraft
		draft, err = h.content.GetWorkingDraft(r.Context(), target.PostID)
		if err == nil {
			if draft.ID != target.WorkingDraftID {
				h.invalidPreviewToken(w)
				return
			}
			p = draft.Post
			if p.Row.Slug != r.PathValue("slug") || (p.Row.Kind == store.PostKindPage) != pageOnly {
				err = store.ErrNotFound
			}
		}
	} else {
		p, err = h.content.GetPostBySlugForPreview(r.Context(), r.PathValue("slug"))
	}
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			if pageOnly {
				h.writeError(w, http.StatusNotFound, "page_not_found", "The requested page was not found.")
			} else {
				h.postNotFound(w)
			}
			return
		}
		h.serverError(w, err)
		return
	}

	if pageOnly && p.Row.Kind != store.PostKindPage {
		h.writeError(w, http.StatusNotFound, "page_not_found", "The requested page was not found.")
		return
	}

	// A token is bound to one post id; a token for another post must never
	// retrieve this one.
	if p.Row.ID != target.PostID {
		h.invalidPreviewToken(w)
		return
	}

	w.Header().Set("X-Content-Type-Options", "nosniff")
	data, err := h.expandSingleFormEmbed(r.Context(), toPostDTO(p))
	if err != nil {
		h.serverError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"data": data})
}

func (h *Handler) invalidPreviewToken(w http.ResponseWriter) {
	h.writeError(w, http.StatusUnauthorized, "invalid_preview_token", "The preview token is missing, invalid or expired.")
}
