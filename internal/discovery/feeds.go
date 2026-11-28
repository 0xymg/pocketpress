package discovery

import (
	"encoding/xml"
	"html"
	"time"
)

type rssDocument struct {
	XMLName xml.Name   `xml:"rss"`
	Version string     `xml:"version,attr"`
	Channel rssChannel `xml:"channel"`
}

type rssChannel struct {
	Title         string    `xml:"title"`
	Link          string    `xml:"link"`
	Description   string    `xml:"description"`
	Language      string    `xml:"language,omitempty"`
	LastBuildDate string    `xml:"lastBuildDate,omitempty"`
	Items         []rssItem `xml:"item"`
}

type rssItem struct {
	Title       string  `xml:"title"`
	Link        string  `xml:"link"`
	Description string  `xml:"description"`
	GUID        rssGUID `xml:"guid"`
	PubDate     string  `xml:"pubDate"`
	Creator     string  `xml:"http://purl.org/dc/elements/1.1/ creator,omitempty"`
}

type rssGUID struct {
	IsPermaLink bool   `xml:"isPermaLink,attr"`
	Value       string `xml:",chardata"`
}

func RSS(site Site, posts []Post) ([]byte, error) {
	if err := ValidatePostURLTemplate(site.PostURLTemplate); err != nil {
		return nil, err
	}
	channel := rssChannel{
		Title: site.Name, Link: site.URL, Description: "Latest posts from " + site.Name,
		Language: site.Locale,
	}
	if len(posts) > 0 {
		channel.LastBuildDate = latest(posts).Format(time.RFC1123Z)
	}
	for _, post := range posts {
		link, err := PostURL(site.PostURLTemplate, post)
		if err != nil {
			return nil, err
		}
		channel.Items = append(channel.Items, rssItem{
			Title: post.Title, Link: link, Description: html.EscapeString(post.Excerpt),
			GUID:    rssGUID{Value: "urn:uuid:" + post.ID},
			PubDate: post.PublishedAt.UTC().Format(time.RFC1123Z), Creator: post.Author,
		})
	}
	return document(rssDocument{Version: "2.0", Channel: channel})
}

type atomDocument struct {
	XMLName xml.Name    `xml:"http://www.w3.org/2005/Atom feed"`
	ID      string      `xml:"id"`
	Title   string      `xml:"title"`
	Updated string      `xml:"updated"`
	Author  atomAuthor  `xml:"author"`
	Link    atomLink    `xml:"link"`
	Entries []atomEntry `xml:"entry"`
}

type atomAuthor struct {
	Name string `xml:"name"`
}

type atomLink struct {
	Rel  string `xml:"rel,attr"`
	Href string `xml:"href,attr"`
}

type atomText struct {
	Type  string `xml:"type,attr"`
	Value string `xml:",chardata"`
}

type atomEntry struct {
	ID        string     `xml:"id"`
	Title     string     `xml:"title"`
	Link      atomLink   `xml:"link"`
	Published string     `xml:"published"`
	Updated   string     `xml:"updated"`
	Summary   atomText   `xml:"summary"`
	Author    atomAuthor `xml:"author"`
}

func Atom(site Site, posts []Post) ([]byte, error) {
	if err := ValidatePostURLTemplate(site.PostURLTemplate); err != nil {
		return nil, err
	}
	feed := atomDocument{
		ID: site.URL, Title: site.Name, Updated: latest(posts).Format(time.RFC3339),
		Author: atomAuthor{Name: site.Name}, Link: atomLink{Rel: "alternate", Href: site.URL},
	}
	for _, post := range posts {
		link, err := PostURL(site.PostURLTemplate, post)
		if err != nil {
			return nil, err
		}
		feed.Entries = append(feed.Entries, atomEntry{
			ID: "urn:uuid:" + post.ID, Title: post.Title,
			Link:      atomLink{Rel: "alternate", Href: link},
			Published: post.PublishedAt.UTC().Format(time.RFC3339),
			Updated:   modified(post).Format(time.RFC3339),
			Summary:   atomText{Type: "text", Value: post.Excerpt},
			Author:    atomAuthor{Name: post.Author},
		})
	}
	return document(feed)
}
