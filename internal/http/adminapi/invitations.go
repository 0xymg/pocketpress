package adminapi

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pocketpress/pocketpress/internal/auth"
	"github.com/pocketpress/pocketpress/internal/http/middleware"
	"github.com/pocketpress/pocketpress/internal/invitemail"
	"github.com/pocketpress/pocketpress/internal/store"
)

// SetInvitationDelivery receives operator configuration. Neither copyable
// links nor email links derive their destination from request headers.
func (h *Handler) SetInvitationDelivery(publicURL string, mailer invitemail.Mailer) {
	h.publicURL = publicURL
	h.invitationMailer = mailer
}

func (h *Handler) registerInvitations(mux *http.ServeMux, owner func(http.HandlerFunc) http.Handler) {
	const invitations = "/api/admin/v1/invitations"
	protect := http.NewCrossOriginProtection()
	protect.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		middleware.WriteError(w, http.StatusForbidden, "forbidden", "Cross-origin invitation request denied.")
	}))
	mux.Handle("GET "+invitations, owner(h.listInvitations))
	mux.Handle("POST "+invitations, protect.Handler(owner(h.createInvitation)))
	mux.Handle("POST "+invitations+"/{id}/reissue", protect.Handler(owner(h.reissueInvitation)))
	mux.Handle("DELETE "+invitations+"/{id}", protect.Handler(owner(h.revokeInvitation)))
	mux.Handle("POST "+invitations+"/lookup", protect.Handler(http.HandlerFunc(h.lookupInvitation)))
	mux.Handle("POST "+invitations+"/accept", protect.Handler(http.HandlerFunc(h.acceptInvitation)))
}

type invitationDTO struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

func toInvitationDTO(i store.Invitation) invitationDTO {
	return invitationDTO{ID: i.ID, Email: i.Email, Role: i.Role, Status: i.Status, CreatedAt: i.CreatedAt, ExpiresAt: i.ExpiresAt}
}

func (h *Handler) listInvitations(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListInvitations(r.Context())
	if err != nil {
		h.serverError(w, err)
		return
	}
	rows := make([]invitationDTO, 0, len(items))
	for _, item := range items {
		rows = append(rows, toInvitationDTO(item))
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"invitations": rows, "smtp_configured": h.invitationMailer != nil})
}

func (h *Handler) readInvitationBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	m, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || m != "application/json" {
		middleware.WriteError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Use application/json for this request.")
		return false
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	d.DisallowUnknownFields()
	if d.Decode(dst) != nil || d.Decode(new(any)) != io.EOF {
		middleware.WriteError(w, http.StatusBadRequest, "bad_request", "Invalid invitation request.")
		return false
	}
	return true
}

func (h *Handler) createInvitation(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if !h.readInvitationBody(w, r, &input) {
		return
	}
	input.Email = strings.TrimSpace(input.Email)
	fields := map[string]string{}
	if !isValidEmail(input.Email) {
		fields["email"] = "Enter a valid email address."
	}
	if !isValidRole(input.Role) {
		fields["role"] = "Choose owner or editor."
	}
	if len(fields) > 0 {
		h.validationError(w, fields)
		return
	}
	user, _ := middleware.UserFromContext(r.Context())
	invite, token, err := h.svc.CreateInvitation(r.Context(), input.Email, input.Role, user.ID)
	if err != nil {
		h.invitationError(w, err, false)
		return
	}
	h.writeIssuedInvitation(w, r, http.StatusCreated, invite, token)
}

func (h *Handler) reissueInvitation(w http.ResponseWriter, r *http.Request) {
	user, _ := middleware.UserFromContext(r.Context())
	invite, token, err := h.svc.RegenerateInvitation(r.Context(), r.PathValue("id"), user.ID)
	if err != nil {
		h.invitationError(w, err, false)
		return
	}
	h.writeIssuedInvitation(w, r, http.StatusOK, invite, token)
}

func (h *Handler) writeIssuedInvitation(w http.ResponseWriter, r *http.Request, status int, invite store.Invitation, token string) {
	path := "/invite#token=" + url.QueryEscape(token)
	link := path
	if h.publicURL != "" {
		if absolute, err := invitemail.InviteURL(h.publicURL, path); err == nil {
			link = absolute
		}
	}
	delivery := "manual"
	if h.invitationMailer != nil {
		if err := h.invitationMailer.SendInvitation(r.Context(), invite.Email, path); err != nil {
			delivery = "failed"
			h.logger.Warn("invitation email delivery failed", "invitation_id", invite.ID)
		} else {
			delivery = "sent"
		}
	}
	middleware.WriteJSON(w, status, map[string]any{"invitation": toInvitationDTO(invite), "invite_url": link, "delivery": delivery})
}

func (h *Handler) revokeInvitation(w http.ResponseWriter, r *http.Request) {
	user, _ := middleware.UserFromContext(r.Context())
	if err := h.svc.RevokeInvitation(r.Context(), r.PathValue("id"), user.ID); err != nil {
		h.invitationError(w, err, false)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) lookupInvitation(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Token string `json:"token"`
	}
	if !h.readInvitationBody(w, r, &input) {
		return
	}
	invite, err := h.svc.InvitationByToken(r.Context(), input.Token)
	if err != nil {
		h.invitationError(w, err, true)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"invitation": map[string]any{
		"email": invite.Email, "role": invite.Role, "expires_at": invite.ExpiresAt,
	}})
}

func (h *Handler) acceptInvitation(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Token    string `json:"token"`
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if !h.readInvitationBody(w, r, &input) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	fields := map[string]string{}
	if input.Name == "" {
		fields["name"] = "Enter your name."
	}
	if utf8.RuneCountInString(input.Password) < minPasswordLen {
		fields["password"] = "Password must be at least 10 characters."
	}
	if len(fields) > 0 {
		h.validationError(w, fields)
		return
	}
	user, session, err := h.svc.AcceptInvitation(r.Context(), input.Token, input.Name, input.Password)
	if err != nil {
		h.invitationError(w, err, true)
		return
	}
	h.setSessionCookie(w, session)
	h.writeUser(w, http.StatusCreated, user)
}

func (h *Handler) invitationError(w http.ResponseWriter, err error, tokenExchange bool) {
	switch {
	case errors.Is(err, auth.ErrInvitationPending):
		middleware.WriteError(w, http.StatusConflict, "invitation_pending", "This address has an outstanding invitation.")
	case errors.Is(err, auth.ErrEmailTaken):
		middleware.WriteError(w, http.StatusConflict, "email_taken", "An account already uses this email address.")
	case errors.Is(err, store.ErrNotFound):
		if tokenExchange {
			middleware.WriteError(w, http.StatusNotFound, "invalid_invitation", "This invitation is no longer available.")
		} else {
			middleware.WriteError(w, http.StatusNotFound, "not_found", "Invitation not found.")
		}
	default:
		h.serverError(w, err)
	}
}
