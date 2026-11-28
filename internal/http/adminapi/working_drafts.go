package adminapi

import (
	"net/http"
	"time"

	"github.com/pocketpress/pocketpress/internal/agent"
	"github.com/pocketpress/pocketpress/internal/content"
	"github.com/pocketpress/pocketpress/internal/http/middleware"
)

func (h *Handler) registerWorkingDrafts(mux *http.ServeMux, user func(http.HandlerFunc) http.Handler) {
	const adminPath = "/api/admin/v1/posts/{id}/working-draft"
	const agentPath = "/api/agent/v1/content/{id}/working-draft"
	mux.Handle("GET "+adminPath, user(h.getWorkingDraft))
	mux.Handle("PATCH "+adminPath, user(h.saveWorkingDraft))
	mux.Handle("DELETE "+adminPath, user(h.discardWorkingDraft))
	mux.Handle("POST "+adminPath+"/schedule", user(h.scheduleWorkingDraft))
	mux.Handle("POST "+adminPath+"/publish", user(h.publishWorkingDraft))
	mux.Handle("POST "+adminPath+"/preview-token", user(h.previewWorkingDraft))

	mux.Handle("GET "+agentPath, h.requireAgent(agent.ReadContent, h.getWorkingDraft))
	mux.Handle("PATCH "+agentPath, h.requireAgent(agent.WriteDrafts, h.saveWorkingDraft))
	mux.Handle("POST "+agentPath+"/schedule", h.requireAgent(agent.Publish, h.scheduleWorkingDraft))
	mux.Handle("POST "+agentPath+"/publish", h.requireAgent(agent.Publish, h.publishWorkingDraft))
	mux.Handle("POST "+agentPath+"/preview", h.requireAgent(agent.ReadPreview, h.previewWorkingDraft))
}

func writeWorkingDraft(w http.ResponseWriter, d content.WorkingDraft) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("ETag", `"`+d.UpdatedAt.UTC().Format(time.RFC3339Nano)+`"`)
	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"post": toPostFullDTO(d.Post),
		"working_draft": map[string]any{
			"id": d.ID, "updated_at": d.UpdatedAt.UTC(), "scheduled_for": d.ScheduledFor,
		},
	})
}

// draftPrecondition accepts the strong timestamp ETag returned by GET/PATCH.
// If-None-Match: * means this save may create the initial draft only.
func draftPrecondition(w http.ResponseWriter, r *http.Request) ([]string, bool) {
	match, none := r.Header.Get("If-Match"), r.Header.Get("If-None-Match")
	if match == "" && none == "" {
		return nil, true
	}
	if match == "" && none == "*" && r.Method == http.MethodPatch {
		return []string{""}, true
	}
	if none == "" && len(match) > 2 && match[0] == '"' && match[len(match)-1] == '"' {
		raw := match[1 : len(match)-1]
		if ts, err := time.Parse(time.RFC3339Nano, raw); err == nil && ts.UTC().Format(time.RFC3339Nano) == raw {
			return []string{raw}, true
		}
	}
	middleware.WriteError(w, http.StatusBadRequest, "invalid_precondition", "Provide the working draft ETag in If-Match, or If-None-Match: * when creating it.")
	return nil, false
}

func (h *Handler) getWorkingDraft(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	d, err := h.content.GetWorkingDraft(r.Context(), r.PathValue("id"))
	if err != nil {
		h.handleContentError(w, err, "Working draft not found.")
		return
	}
	writeWorkingDraft(w, d)
}

func (h *Handler) saveWorkingDraft(w http.ResponseWriter, r *http.Request) {
	condition, ok := draftPrecondition(w, r)
	if !ok {
		return
	}
	in, ok := h.readPostUpdate(w, r)
	if !ok {
		return
	}
	if in.Status != nil {
		h.validationError(w, map[string]string{"status": "Use a publishing action to change status."})
		return
	}
	d, err := h.content.SaveWorkingDraft(r.Context(), r.PathValue("id"), in, condition...)
	if err != nil {
		h.handleContentError(w, err, "Entry not found.")
		return
	}
	writeWorkingDraft(w, d)
}

func (h *Handler) scheduleWorkingDraft(w http.ResponseWriter, r *http.Request) {
	condition, ok := draftPrecondition(w, r)
	if !ok {
		return
	}
	when, ok := h.readScheduleTime(w, r)
	if !ok {
		return
	}
	d, err := h.content.ScheduleWorkingDraft(r.Context(), r.PathValue("id"), when, condition...)
	if err != nil {
		h.handleContentError(w, err, "Working draft not found.")
		return
	}
	writeWorkingDraft(w, d)
}

func (h *Handler) publishWorkingDraft(w http.ResponseWriter, r *http.Request) {
	condition, ok := draftPrecondition(w, r)
	if !ok {
		return
	}
	user, _ := middleware.UserFromContext(r.Context())
	p, err := h.content.PublishWorkingDraft(r.Context(), r.PathValue("id"), user.ID, condition...)
	if err != nil {
		h.handleContentError(w, err, "Working draft not found.")
		return
	}
	h.writePostFull(w, http.StatusOK, p)
}

func (h *Handler) discardWorkingDraft(w http.ResponseWriter, r *http.Request) {
	condition, ok := draftPrecondition(w, r)
	if !ok {
		return
	}
	if err := h.content.DiscardWorkingDraft(r.Context(), r.PathValue("id"), condition...); err != nil {
		h.handleContentError(w, err, "Working draft not found.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) previewWorkingDraft(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	d, err := h.content.GetWorkingDraft(r.Context(), r.PathValue("id"))
	if err != nil {
		h.handleContentError(w, err, "Working draft not found.")
		return
	}
	h.writePreviewToken(w, r, d.Post, d.ID)
}
