package adminapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/pocketpress/pocketpress/internal/http/middleware"
	"github.com/pocketpress/pocketpress/internal/store"
)

type adminLogoDTO struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

type brandingDTO struct {
	Title string        `json:"title"`
	Logo  *adminLogoDTO `json:"logo"`
}

func toBrandingDTO(branding store.AdminBranding) brandingDTO {
	result := brandingDTO{Title: branding.Title}
	if branding.LogoID != "" {
		result.Logo = &adminLogoDTO{
			ID:  branding.LogoID,
			URL: mediaFileURL(branding.LogoID, branding.LogoFilename),
		}
	}
	return result
}

func (h *Handler) setAdminLogo(w http.ResponseWriter, r *http.Request) {
	var req struct {
		LogoID json.RawMessage `json:"logo_id"`
	}
	if !h.decode(w, r, &req) {
		return
	}
	var logoID *string
	if err := json.Unmarshal(req.LogoID, &logoID); err != nil {
		h.validationError(w, map[string]string{"logo_id": "Choose a media image or send null to restore the default logo."})
		return
	}
	var id string
	if logoID != nil {
		id = strings.TrimSpace(*logoID)
		if id == "" {
			h.validationError(w, map[string]string{"logo_id": "Choose a media image or send null to restore the default logo."})
			return
		}
	}
	if err := store.SetAdminLogo(r.Context(), h.db, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			h.validationError(w, map[string]string{"logo_id": "The selected image is no longer in the media library."})
			return
		}
		h.serverError(w, err)
		return
	}
	branding, err := store.GetAdminBranding(r.Context(), h.db)
	if err != nil {
		h.serverError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]brandingDTO{"branding": toBrandingDTO(branding)})
}
