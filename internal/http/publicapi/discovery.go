package publicapi

import (
	"errors"
	"net/http"

	"github.com/pocketpress/pocketpress/internal/discovery"
	"github.com/pocketpress/pocketpress/internal/store"
)

func (h *Handler) rssFeed(w http.ResponseWriter, r *http.Request) {
	h.discoveryDocument(w, r, "application/rss+xml; charset=utf-8", discovery.RSS, false)
}

func (h *Handler) atomFeed(w http.ResponseWriter, r *http.Request) {
	h.discoveryDocument(w, r, "application/atom+xml; charset=utf-8", discovery.Atom, false)
}

func (h *Handler) sitemap(w http.ResponseWriter, r *http.Request) {
	settings, err := store.GetSettings(r.Context(), h.db)
	if err == nil && settings.PostURLTemplate == "" && settings.PageURLTemplate == "" {
		h.legacySitemap(w, r)
		return
	}
	h.discoveryDocument(w, r, "application/xml; charset=utf-8", discovery.Sitemap, true)
}

func (h *Handler) discoveryDocument(w http.ResponseWriter, r *http.Request, contentType string,
	render func(discovery.Site, []discovery.Post) ([]byte, error), sitemap bool) {
	s, err := store.GetSettings(r.Context(), h.db)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if s.PostURLTemplate == "" && (!sitemap || s.PageURLTemplate == "") {
		w.Header().Set("Cache-Control", "no-store")
		h.writeError(w, http.StatusConflict, "post_url_template_required", "Configure the post URL template in General settings first.")
		return
	}
	limit := min(parsePositiveInt(r.URL.Query().Get("limit"), defaultPerPage), maxPerPage)
	if sitemap {
		limit = discovery.MaxSitemapPosts + 1
	}
	rows, err := h.content.ListPublications(r.Context(), limit, s.PostURLTemplate != "", sitemap && s.PageURLTemplate != "", sitemap)
	if err != nil {
		h.serverError(w, err)
		return
	}
	posts := make([]discovery.Post, 0, len(rows))
	for _, row := range rows {
		posts = append(posts, discovery.Post{
			IsPage: row.Kind == store.PostKindPage, ID: row.ID, Title: row.Title, Slug: row.Slug, Excerpt: row.Excerpt,
			CanonicalURL: row.CanonicalURL, Author: row.Author,
			PublishedAt: row.PublishedAt, UpdatedAt: row.UpdatedAt,
		})
	}
	body, err := render(discovery.Site{
		Name: s.SiteName, URL: s.SiteURL, Locale: s.Locale, PostURLTemplate: s.PostURLTemplate, PageURLTemplate: s.PageURLTemplate,
	}, posts)
	if errors.Is(err, discovery.ErrSitemapSize) {
		w.Header().Set("Cache-Control", "no-store")
		h.writeError(w, http.StatusUnprocessableEntity, "sitemap_too_large", "The sitemap exceeds the 50,000 entry or 50 MiB limit.")
		return
	}
	if err != nil {
		h.serverError(w, err)
		return
	}
	writeDiscoveryXML(w, r, contentType, body)
}
