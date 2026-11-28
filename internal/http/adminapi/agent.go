package adminapi

import (
	"errors"
	"net/http"
	"slices"

	"github.com/pocketpress/pocketpress/internal/agent"
	"github.com/pocketpress/pocketpress/internal/content"
	"github.com/pocketpress/pocketpress/internal/http/middleware"
	"github.com/pocketpress/pocketpress/internal/store"
)

func (h *Handler) registerAgent(mux *http.ServeMux) {
	mux.Handle("GET /api/agent/v1/capabilities", h.requireAgent("", h.agentCapabilities))
	mux.Handle("GET /api/agent/v1/content", h.requireAgent(agent.ReadContent, h.listPosts))
	mux.Handle("GET /api/agent/v1/content/{id}", h.requireAgent(agent.ReadContent, h.getPost))
	mux.Handle("GET /api/agent/v1/custom-field-groups", h.requireAgent(agent.ReadContent, h.listCustomFieldGroups))
	mux.Handle("GET /api/agent/v1/categories", h.requireAgent(agent.ReadContent, h.listCategories))
	mux.Handle("GET /api/agent/v1/tags", h.requireAgent(agent.ReadContent, h.listTags))
	mux.Handle("GET /api/agent/v1/media", h.requireAgent(agent.ReadMedia, h.listMedia))
	mux.Handle("POST /api/agent/v1/media", h.requireAgent(agent.WriteMedia, h.uploadMedia))
	mux.Handle("POST /api/agent/v1/content", h.requireAgent(agent.WriteDrafts, h.createPost))
	mux.Handle("PATCH /api/agent/v1/content/{id}", h.requireAgent(agent.WriteDrafts, h.updatePost))
	mux.Handle("POST /api/agent/v1/content/{id}/preview", h.requireAgent(agent.ReadPreview, h.previewToken))
	mux.Handle("POST /api/agent/v1/content/{id}/publish", h.requireAgent(agent.Publish, h.publishPost))
	mux.Handle("POST /api/agent/v1/content/{id}/schedule", h.requireAgent(agent.Publish, h.schedulePost))
}

func (h *Handler) requireAgent(scope string, next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		key, err := agent.ResolveKey(r.Context(), h.db, r.Header.Get("Authorization"))
		if errors.Is(err, store.ErrNotFound) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			middleware.WriteError(w, http.StatusUnauthorized, "unauthorized", "An active agent credential is required.")
			return
		}
		if err != nil {
			h.serverError(w, err)
			return
		}
		if scope != "" && !slices.Contains(key.Scopes, scope) {
			middleware.WriteError(w, http.StatusForbidden, "insufficient_scope", "The agent credential lacks the required permission.")
			return
		}
		ctx := middleware.WithAuthenticatedUser(r.Context(), store.User{ID: key.IssuedBy})
		next(w, r.WithContext(content.WithAgent(ctx, key)))
	})
}

func (h *Handler) agentCapabilities(w http.ResponseWriter, r *http.Request) {
	key, _ := content.AgentFromContext(r.Context())
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"name": key.Name, "scopes": key.Scopes})
}

func (h *Handler) listAgentKeys(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	keys, err := store.ListAgentKeys(r.Context(), h.db)
	if err != nil {
		h.serverError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"keys": keys})
}

func (h *Handler) createAgentKey(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var input store.AgentKey
	if !h.decode(w, r, &input) {
		return
	}
	user, _ := middleware.UserFromContext(r.Context())
	key, token, err := agent.CreateKey(r.Context(), h.db, store.AgentKey{
		Name: input.Name, Scopes: input.Scopes, ExpiresAt: input.ExpiresAt, IssuedBy: user.ID,
	})
	if err != nil {
		h.handleContentError(w, err, "Agent credential not found.")
		return
	}
	middleware.WriteJSON(w, http.StatusCreated, map[string]any{"key": key, "token": token})
}

func (h *Handler) revokeAgentKey(w http.ResponseWriter, r *http.Request) {
	if err := store.RevokeAgentKey(r.Context(), h.db, r.PathValue("id")); err != nil {
		h.handleContentError(w, err, "Agent credential not found.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) agentActivity(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	items, err := store.ListAgentActivity(r.Context(), h.db, r.PathValue("id"))
	if err != nil {
		h.serverError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"activity": items})
}
