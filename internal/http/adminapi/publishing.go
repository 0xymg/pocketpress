package adminapi

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/pocketpress/pocketpress/internal/content"
	"github.com/pocketpress/pocketpress/internal/http/middleware"
	"github.com/pocketpress/pocketpress/internal/store"
)

// publishPost (POST /posts/{id}/publish) transitions a post to published.
func (h *Handler) publishPost(w http.ResponseWriter, r *http.Request) {
	p, err := h.content.PublishPost(r.Context(), r.PathValue("id"))
	if err != nil {
		h.handleContentError(w, err, "Post not found.")
		return
	}
	h.writePostFull(w, http.StatusOK, p)
}

// unpublishPost (POST /posts/{id}/unpublish) moves a post back to draft.
func (h *Handler) unpublishPost(w http.ResponseWriter, r *http.Request) {
	p, err := h.content.UnpublishPost(r.Context(), r.PathValue("id"))
	if err != nil {
		h.handleContentError(w, err, "Post not found.")
		return
	}
	h.writePostFull(w, http.StatusOK, p)
}

// schedulePost (POST /posts/{id}/schedule) schedules a post for a future
// publish time. The body is {"scheduled_for":"<RFC3339>"}; an absent or
// unparseable value is a validation error on scheduled_for, and the service
// rejects a non-future time the same way.
func (h *Handler) schedulePost(w http.ResponseWriter, r *http.Request) {
	when, ok := h.readScheduleTime(w, r)
	if !ok {
		return
	}
	p, err := h.content.SchedulePost(r.Context(), r.PathValue("id"), when)
	if err != nil {
		h.handleContentError(w, err, "Post not found.")
		return
	}
	h.writePostFull(w, http.StatusOK, p)
}

func (h *Handler) readScheduleTime(w http.ResponseWriter, r *http.Request) (time.Time, bool) {
	var req struct {
		ScheduledFor string `json:"scheduled_for"`
	}
	if !h.decode(w, r, &req) {
		return time.Time{}, false
	}

	when, err := time.Parse(time.RFC3339, strings.TrimSpace(req.ScheduledFor))
	if err != nil {
		h.validationError(w, map[string]string{"scheduled_for": "Scheduled time must be an RFC3339 timestamp."})
		return time.Time{}, false
	}

	return when, true
}

// archivePost (POST /posts/{id}/archive) archives a post.
func (h *Handler) archivePost(w http.ResponseWriter, r *http.Request) {
	p, err := h.content.ArchivePost(r.Context(), r.PathValue("id"))
	if err != nil {
		h.handleContentError(w, err, "Post not found.")
		return
	}
	h.writePostFull(w, http.StatusOK, p)
}

// previewTokenDTO is the frozen preview-token response: the raw token, its
// expiry, and a ready-to-open preview URL (or null when no template is set).
type previewTokenDTO struct {
	Token          string    `json:"token"`
	ExpiresAt      time.Time `json:"expires_at"`
	PreviewURL     *string   `json:"preview_url"`
	PreviewAPIPath string    `json:"preview_api_path,omitempty"`
}

// previewToken (POST /posts/{id}/preview-token) mints a short-lived,
// post-scoped preview token and, when settings.preview_url_template is set,
// the resolved preview URL to open it with.
func (h *Handler) previewToken(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	p, err := h.content.GetPost(r.Context(), r.PathValue("id"))
	if err != nil {
		h.handleContentError(w, err, "Post not found.")
		return
	}

	h.writePreviewToken(w, r, p, "")
}

func (h *Handler) writePreviewToken(w http.ResponseWriter, r *http.Request, p content.Post, draftID string) {
	var token string
	var expiresAt time.Time
	now := time.Now().UTC()
	if draftID == "" {
		token, expiresAt = h.preview.Mint(p.Row.ID, now)
	} else {
		token, expiresAt = h.preview.MintWorkingDraft(p.Row.ID, draftID, now)
	}

	previewURL, err := h.previewURL(r, token, p.Row.Slug, p.Row.Kind)
	if err != nil {
		h.serverError(w, err)
		return
	}

	result := previewTokenDTO{Token: token, ExpiresAt: expiresAt, PreviewURL: previewURL}
	if _, isAgent := content.AgentFromContext(r.Context()); isAgent || draftID != "" {
		result.PreviewAPIPath = "/api/v1/preview/" + previewCollection(p.Row.Kind) + "/" +
			url.PathEscape(p.Row.Slug) + "?token=" + url.QueryEscape(token)
	}
	middleware.WriteJSON(w, http.StatusOK, result)
}

// previewURL builds the preview URL from settings.preview_url_template,
// substituting the URL-escaped token for {token} and the slug for {slug}. It
// returns nil (JSON null) when the template is empty or unset.
func (h *Handler) previewURL(r *http.Request, token, slug, kind string) (*string, error) {
	s, err := store.GetSettings(r.Context(), h.db)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(s.PreviewURLTemplate) == "" {
		return nil, nil
	}
	built := strings.ReplaceAll(s.PreviewURLTemplate, "{token}", url.QueryEscape(token))
	built = strings.NewReplacer("{slug}", slug, "{collection}", previewCollection(kind)).Replace(built)
	return &built, nil
}

func previewCollection(kind string) string {
	if kind == store.PostKindPage {
		return "pages"
	}
	return "posts"
}
