package adminapi

import (
	"errors"
	"net/http"

	"github.com/pocketpress/pocketpress/internal/captcha"
	"github.com/pocketpress/pocketpress/internal/forms"
	"github.com/pocketpress/pocketpress/internal/http/middleware"
	"github.com/pocketpress/pocketpress/internal/store"
)

func (h *Handler) registerForms(mux *http.ServeMux, user func(http.HandlerFunc) http.Handler) {
	const path = "/api/admin/v1/forms"
	crossOrigin := http.NewCrossOriginProtection()
	crossOrigin.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		middleware.WriteError(w, http.StatusForbidden, "forbidden", "Cross-origin form management request denied.")
	}))
	mux.Handle("GET "+path, user(h.listForms))
	mux.Handle("GET "+path+"/captcha-providers", user(h.formCaptchaProviders))
	mux.Handle("POST "+path, crossOrigin.Handler(user(h.createForm)))
	mux.Handle("GET "+path+"/{id}", user(h.getForm))
	mux.Handle("PUT "+path+"/{id}", crossOrigin.Handler(user(h.updateForm)))
	mux.Handle("DELETE "+path+"/{id}", crossOrigin.Handler(user(h.deleteForm)))
	mux.Handle("POST "+path+"/{id}/publish", crossOrigin.Handler(user(h.publishForm)))
	mux.Handle("POST "+path+"/{id}/unpublish", crossOrigin.Handler(user(h.unpublishForm)))
	mux.Handle("GET "+path+"/{id}/submissions", user(h.listFormSubmissions))
	mux.Handle("DELETE "+path+"/{id}/submissions/{submissionID}", crossOrigin.Handler(user(h.deleteFormSubmission)))
}

func (h *Handler) formError(w http.ResponseWriter, err error) {
	var invalid *forms.ValidationError
	switch {
	case errors.As(err, &invalid):
		h.validationError(w, invalid.Fields)
	case errors.Is(err, store.ErrNotFound):
		middleware.WriteError(w, http.StatusNotFound, "form_not_found", "Form not found.")
	case errors.Is(err, forms.ErrSlugTaken):
		middleware.WriteError(w, http.StatusConflict, "slug_taken", "A form already uses this slug.")
	case errors.Is(err, forms.ErrHasSubmissions):
		middleware.WriteError(w, http.StatusConflict, "form_has_submissions", "This form has submissions. Unpublish it to stop collecting responses.")
	default:
		h.serverError(w, err)
	}
}

func (h *Handler) listForms(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	items, err := h.forms.List(r.Context())
	if err != nil {
		h.formError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"forms": items})
}

func (h *Handler) writeForm(w http.ResponseWriter, status int, f forms.Form, err error) {
	w.Header().Set("Cache-Control", "no-store")
	if err != nil {
		h.formError(w, err)
		return
	}
	middleware.WriteJSON(w, status, map[string]any{"form": f})
}

func (h *Handler) getForm(w http.ResponseWriter, r *http.Request) {
	f, err := h.forms.Get(r.Context(), r.PathValue("id"))
	h.writeForm(w, http.StatusOK, f, err)
}

func (h *Handler) createForm(w http.ResponseWriter, r *http.Request) {
	var input forms.Input
	if !middleware.ReadJSON(w, r, &input, maxBodyBytes) {
		return
	}
	f, err := h.forms.Create(r.Context(), input)
	h.writeForm(w, http.StatusCreated, f, err)
}

func (h *Handler) updateForm(w http.ResponseWriter, r *http.Request) {
	var input forms.Input
	if !middleware.ReadJSON(w, r, &input, maxBodyBytes) {
		return
	}
	f, err := h.forms.Update(r.Context(), r.PathValue("id"), input)
	h.writeForm(w, http.StatusOK, f, err)
}

func (h *Handler) publishForm(w http.ResponseWriter, r *http.Request) {
	f, err := h.forms.Publish(r.Context(), r.PathValue("id"), func(provider string) bool { return h.captcha.SiteKey(provider) != "" })
	h.writeForm(w, http.StatusOK, f, err)
}

func (h *Handler) unpublishForm(w http.ResponseWriter, r *http.Request) {
	f, err := h.forms.Unpublish(r.Context(), r.PathValue("id"))
	h.writeForm(w, http.StatusOK, f, err)
}

func (h *Handler) deleteForm(w http.ResponseWriter, r *http.Request) {
	if err := h.forms.Delete(r.Context(), r.PathValue("id")); err != nil {
		h.formError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listFormSubmissions(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	page := parsePositiveInt(q.Get("page"), 1)
	perPage := min(parsePositiveInt(q.Get("per_page"), defaultPerPage), maxPerPage)
	result, err := h.forms.ListSubmissions(r.Context(), r.PathValue("id"), page, perPage)
	if err != nil {
		h.formError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) deleteFormSubmission(w http.ResponseWriter, r *http.Request) {
	err := h.forms.DeleteSubmission(r.Context(), r.PathValue("id"), r.PathValue("submissionID"))
	if errors.Is(err, store.ErrNotFound) {
		middleware.WriteError(w, http.StatusNotFound, "submission_not_found", "Submission not found.")
		return
	}
	if err != nil {
		h.serverError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) SetFormCaptcha(v *captcha.Verifier) { h.captcha = v }

func (h *Handler) formCaptchaProviders(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"providers": h.captcha.Providers()})
}
