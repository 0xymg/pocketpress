package adminapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/pocketpress/pocketpress/internal/auth"
	"github.com/pocketpress/pocketpress/internal/http/middleware"
	"github.com/pocketpress/pocketpress/internal/store"
)

func (h *Handler) updateMe(w http.ResponseWriter, r *http.Request) {
	var req struct {
		profilePatchBody
		Email           *string `json:"email"`
		NewPassword     *string `json:"new_password"`
		CurrentPassword string  `json:"current_password"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil || decoder.Decode(new(any)) != io.EOF {
		middleware.WriteError(w, http.StatusBadRequest, "bad_request", "Invalid account update.")
		return
	}
	fields := validateProfilePatch(req.profilePatchBody)
	if req.NewPassword == nil {
		req.NewPassword = req.Password
	}
	if req.Email != nil {
		*req.Email = strings.TrimSpace(*req.Email)
		if !isValidEmail(*req.Email) {
			fields["email"] = "Enter a valid email address."
		}
	}
	if req.Name != nil {
		*req.Name = strings.TrimSpace(*req.Name)
		if *req.Name == "" {
			fields["name"] = "Name cannot be empty."
		}
	}
	if req.NewPassword != nil && utf8.RuneCountInString(*req.NewPassword) < minPasswordLen {
		fields["new_password"] = "Password must be at least 10 characters."
	}
	if req.Email == nil && req.Name == nil && req.NewPassword == nil && req.Slug == nil && req.Bio == nil && req.Website == nil && req.Location == nil && req.Avatar == nil {
		middleware.WriteError(w, http.StatusBadRequest, "bad_request", "Provide a name, email or new password.")
		return
	}
	if len(fields) > 0 {
		h.validationError(w, fields)
		return
	}
	cookie, err := r.Cookie(middleware.SessionCookieName)
	if err != nil {
		middleware.WriteError(w, http.StatusUnauthorized, "unauthorized", "Authentication required.")
		return
	}
	in := auth.AccountUpdate{
		Name: req.Name, Slug: req.Slug, Bio: req.Bio, Website: req.Website, Location: req.Location, Avatar: req.Avatar, Email: req.Email, NewPassword: req.NewPassword, CurrentPassword: req.CurrentPassword,
	}
	before, _ := middleware.UserFromContext(r.Context())
	reauth := in.ChangesCredentials(before)
	if reauth && req.CurrentPassword != "" && !h.accountAttempts.AllowRequest(w, before.ID) {
		return
	}
	user, err := h.svc.UpdateAccount(r.Context(), before, cookie.Value, in)
	switch {
	case errors.Is(err, auth.ErrInvalidCredentials):
		h.validationError(w, map[string]string{"current_password": "Enter your current password."})
	case errors.Is(err, auth.ErrSlugTaken):
		h.validationError(w, map[string]string{"slug": "This author slug is already in use."})
	case errors.Is(err, auth.ErrEmailTaken):
		h.validationError(w, map[string]string{"email": "This email is already in use."})
	case errors.Is(err, store.ErrNotFound):
		middleware.WriteError(w, http.StatusUnauthorized, "unauthorized", "Authentication required.")
	case err != nil:
		h.serverError(w, err)
	default:
		if reauth {
			h.accountAttempts.Reset(before.ID)
		}
		w.Header().Set("Cache-Control", "no-store")
		h.writeUser(w, http.StatusOK, user)
	}
}
