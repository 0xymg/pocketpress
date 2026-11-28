package exportimport

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/url"
	"strings"
)

type ghostData struct {
	Posts []struct {
		ID                              json.RawMessage
		Title, Slug, HTML, Type, Status string
		Excerpt                         string `json:"custom_excerpt"`
		FeatureImage                    string `json:"feature_image"`
		FeatureAlt                      string `json:"feature_image_alt"`
		Lexical                         json.RawMessage
		Mobiledoc                       json.RawMessage
	}
	Tags []struct {
		ID               json.RawMessage
		Name, Visibility string
	}
	PostsTags []struct {
		PostID json.RawMessage `json:"post_id"`
		TagID  json.RawMessage `json:"tag_id"`
	} `json:"posts_tags"`
	Settings []struct{ Key, Value string }
}

func parseGhost(data []byte, override *url.URL) (Export, error) {
	type database struct{ Data *ghostData }
	var wrapper struct {
		database
		DB []database `json:"db"`
	}
	invalid := errors.New("Choose a valid Ghost content export (.json).")
	if err := json.Unmarshal(data, &wrapper); err != nil {
		return Export{}, invalid
	}
	db := wrapper.Data
	if db == nil && len(wrapper.DB) == 1 {
		db = wrapper.DB[0].Data
	}
	if db == nil || db.Posts == nil {
		return Export{}, invalid
	}
	base := override
	if base == nil {
		for _, setting := range db.Settings {
			if setting.Key == "url" || setting.Key == "site_url" {
				if base = WebURL(setting.Value); base != nil {
					break
				}
			}
		}
	}
	tagNames := make(map[string]string, len(db.Tags))
	for _, tag := range db.Tags {
		if id := ghostID(tag.ID); id != "" && tag.Visibility != "internal" && !strings.HasPrefix(tag.Name, "#") {
			tagNames[id] = tag.Name
		}
	}
	postTags := make(map[string][]string)
	for _, link := range db.PostsTags {
		postID := ghostID(link.PostID)
		if name := tagNames[ghostID(link.TagID)]; postID != "" && name != "" {
			postTags[postID] = append(postTags[postID], name)
		}
	}
	var result Export
	for _, source := range db.Posts {
		if (source.Type != "" && source.Type != "post") || source.Status == "deleted" {
			result.Skipped++
			continue
		}
		p := Post{Title: source.Title, Slug: source.Slug, Excerpt: source.Excerpt, HTML: source.HTML, Tags: postTags[ghostID(source.ID)]}
		if strings.TrimSpace(p.HTML) == "" {
			p.HTML, p.BodyTooLarge = ghostLexicalHTML(source.Lexical, &p.Warnings)
			if !p.BodyTooLarge && strings.TrimSpace(p.HTML) == "" {
				p.HTML, p.BodyTooLarge = ghostMobiledocHTML(source.Mobiledoc, &p.Warnings)
			}
		}
		if strings.TrimSpace(p.HTML) != "" && source.FeatureImage != "" {
			p.HTML = imageHTML(source.FeatureImage, source.FeatureAlt) + p.HTML
		}
		p.resolveReferences(base)
		if err := result.add(p); err != nil {
			return Export{}, err
		}
	}
	return result, nil
}

func ghostID(raw json.RawMessage) string {
	var value string
	if json.Unmarshal(raw, &value) == nil {
		return value
	}
	var number json.Number
	if json.Unmarshal(raw, &number) == nil {
		return number.String()
	}
	return ""
}

type ghostNode struct {
	Type, Text, Tag, URL, Src, Alt, HTML, Markdown, Code, ListType string
	Format                                                         int
	Children                                                       []ghostNode
}

func ghostLexicalHTML(raw json.RawMessage, warnings *[]string) (string, bool) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return "", false
	}
	if raw[0] == '"' {
		var encoded string
		if json.Unmarshal(raw, &encoded) != nil {
			return "", false
		}
		raw = []byte(encoded)
	}
	var document struct{ Root ghostNode }
	if json.Unmarshal(raw, &document) != nil || document.Root.Type != "root" {
		*warnings = append(*warnings, "The Ghost editor document could not be read.")
		return "", false
	}
	var out limitedHTML
	missing := false
	renderGhostNode(&out, document.Root, 0, &missing)
	if missing {
		*warnings = append(*warnings, "Some Ghost cards or formatting need review in the editor.")
	}
	return out.String(), out.exceeded
}

func renderGhostNode(out *limitedHTML, n ghostNode, depth int, missing *bool) {
	if out.exceeded {
		return
	}
	if depth > 100 {
		*missing = true
		return
	}
	children := func() {
		for _, child := range n.Children {
			renderGhostNode(out, child, depth+1, missing)
		}
	}
	wrap := func(tag string) { fmt.Fprintf(out, "<%s>", tag); children(); fmt.Fprintf(out, "</%s>", tag) }
	switch n.Type {
	case "root":
		children()
	case "paragraph", "extended-paragraph":
		wrap("p")
	case "heading", "extended-heading":
		switch n.Tag {
		case "h1", "h2", "h3", "h4", "h5", "h6":
			wrap(n.Tag)
		default:
			wrap("h2")
		}
	case "quote", "extended-quote":
		wrap("blockquote")
	case "list":
		if n.ListType == "number" || n.Tag == "ol" {
			wrap("ol")
		} else {
			wrap("ul")
		}
	case "listitem":
		wrap("li")
	case "linebreak":
		out.WriteString("<br>")
	case "horizontalrule":
		out.WriteString("<hr>")
	case "text", "extended-text", "code-highlight":
		value := html.EscapeString(n.Text)
		for i, tag := range []string{"strong", "em", "s", "u", "code", "sub", "sup"} {
			if n.Format&(1<<i) != 0 {
				value = "<" + tag + ">" + value + "</" + tag + ">"
			}
		}
		out.WriteString(value)
	case "link", "autolink":
		fmt.Fprintf(out, `<a href="%s">`, html.EscapeString(n.URL))
		children()
		out.WriteString("</a>")
	case "image":
		if n.Src != "" {
			out.WriteString(imageHTML(n.Src, n.Alt))
		}
	case "html":
		out.WriteString(n.HTML)
	case "code", "codeblock":
		out.WriteString("<pre><code>")
		if n.Code != "" {
			out.WriteString(html.EscapeString(n.Code))
		} else {
			children()
		}
		out.WriteString("</code></pre>")
	case "markdown":
		*missing = true
		fmt.Fprintf(out, "<pre>%s</pre>", html.EscapeString(n.Markdown))
	default:
		*missing = true
		children()
	}
}
