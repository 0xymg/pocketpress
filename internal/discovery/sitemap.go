package discovery

import (
	"encoding/xml"
	"net/url"
	"strings"
	"time"
)

type sitemapDocument struct {
	XMLName xml.Name     `xml:"http://www.sitemaps.org/schemas/sitemap/0.9 urlset"`
	URLs    []sitemapURL `xml:"url"`
}

type sitemapURL struct {
	Location string `xml:"loc"`
	LastMod  string `xml:"lastmod"`
}

func Sitemap(site Site, posts []Post) ([]byte, error) {
	primaryTemplate := site.PostURLTemplate
	if primaryTemplate == "" {
		primaryTemplate = site.PageURLTemplate
	}
	if err := ValidatePostURLTemplate(primaryTemplate); err != nil {
		return nil, err
	}
	if len(posts) > MaxSitemapPosts {
		return nil, ErrSitemapSize
	}
	origin, _ := url.Parse(primaryTemplate)
	positions := make(map[string]int, len(posts))
	sitemap := sitemapDocument{}
	for _, post := range posts {
		template := site.PostURLTemplate
		if post.IsPage {
			template = site.PageURLTemplate
		}
		if template == "" {
			continue
		}
		link, err := PostURL(template, post)
		if err != nil {
			return nil, err
		}
		u, err := url.Parse(link)
		if err != nil {
			return nil, err
		}
		// External canonicals belong to another site's sitemap. Avoid mixing
		// hosts/protocols and emitting duplicate canonical entries.
		if u.Scheme != origin.Scheme || !strings.EqualFold(u.Host, origin.Host) {
			continue
		}
		lastmod := modified(post).Format(time.RFC3339)
		if index, exists := positions[link]; exists {
			if lastmod > sitemap.URLs[index].LastMod {
				sitemap.URLs[index].LastMod = lastmod
			}
			continue
		}
		positions[link] = len(sitemap.URLs)
		sitemap.URLs = append(sitemap.URLs, sitemapURL{
			Location: link, LastMod: lastmod,
		})
	}
	body, err := document(sitemap)
	if len(body) > 50<<20 {
		return nil, ErrSitemapSize
	}
	return body, err
}
