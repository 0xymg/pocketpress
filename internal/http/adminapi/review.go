package adminapi

import (
	"errors"
	"net/http"

	"github.com/pocketpress/pocketpress/internal/agent"
	"github.com/pocketpress/pocketpress/internal/content"
	"github.com/pocketpress/pocketpress/internal/http/middleware"
)

func (h *Handler) registerReview(mux *http.ServeMux, user func(http.HandlerFunc) http.Handler) {
	mux.Handle("GET /api/admin/v1/reviews", user(h.listReviews))
	mux.Handle("GET /api/admin/v1/posts/{id}/review", user(h.getReview))
	mux.Handle("POST /api/admin/v1/posts/{id}/review/submit", user(h.submitReview))
	mux.Handle("POST /api/admin/v1/posts/{id}/review/changes", user(h.requestReviewChanges))
	mux.Handle("POST /api/admin/v1/posts/{id}/review/publish", user(h.publishReview))
	mux.Handle("GET /api/agent/v1/content/{id}/review", h.requireAgent(agent.ReadContent, h.getReview))
	mux.Handle("POST /api/agent/v1/content/{id}/review/submit", h.requireAgent(agent.WriteDrafts, h.submitReview))
}

func (h *Handler) reviewError(w http.ResponseWriter, err error) {
	if errors.Is(err, content.ErrStaleReview) {
		middleware.WriteError(w, http.StatusConflict, "review_changed", "This review has changed. Refresh the queue before making a decision.")
		return
	}
	h.handleContentError(w, err, "Content not found.")
}

func (h *Handler) listReviews(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	items, err := h.content.ListReviews(r.Context())
	if err != nil {
		h.reviewError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"reviews": items})
}

func (h *Handler) getReview(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	review, err := h.content.GetReview(r.Context(), r.PathValue("id"))
	if err != nil {
		h.reviewError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"review": review})
}

func (h *Handler) submitReview(w http.ResponseWriter, r *http.Request) {
	user, _ := middleware.UserFromContext(r.Context())
	review, err := h.content.SubmitReview(r.Context(), r.PathValue("id"), user.Name)
	if err != nil {
		h.reviewError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"review": review})
}

type reviewDecision struct {
	ReviewID string `json:"review_id"`
	Note     string `json:"note"`
}

func (h *Handler) readReviewDecision(w http.ResponseWriter, r *http.Request) (reviewDecision, bool) {
	var decision reviewDecision
	if !h.decode(w, r, &decision) {
		return decision, false
	}
	if decision.ReviewID == "" {
		h.validationError(w, map[string]string{"review_id": "The submission ID is required."})
		return decision, false
	}
	return decision, true
}

func (h *Handler) requestReviewChanges(w http.ResponseWriter, r *http.Request) {
	decision, ok := h.readReviewDecision(w, r)
	if !ok {
		return
	}
	review, err := h.content.RequestReviewChanges(r.Context(), r.PathValue("id"), decision.ReviewID, decision.Note)
	if err != nil {
		h.reviewError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"review": review})
}

func (h *Handler) publishReview(w http.ResponseWriter, r *http.Request) {
	decision, ok := h.readReviewDecision(w, r)
	if !ok {
		return
	}
	user, _ := middleware.UserFromContext(r.Context())
	post, err := h.content.PublishReviewedDraft(r.Context(), r.PathValue("id"), decision.ReviewID, user.ID)
	if err != nil {
		h.reviewError(w, err)
		return
	}
	h.writePostFull(w, http.StatusOK, post)
}
