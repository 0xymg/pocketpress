package exportimport

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"net/url"
	"regexp"
	"strings"
)

const (
	contentNamespace = "http://purl.org/rss/1.0/modules/content/"
	wpNamespace      = "https://wordpress.org/export/"
)

type wordpressItem struct {
	Title      string `xml:"title"`
	Link       string `xml:"link"`
	Categories []struct {
		Domain string `xml:"domain,attr"`
		Name   string `xml:",chardata"`
	} `xml:"category"`
	Fields []struct {
		XMLName xml.Name
		Text    string `xml:",chardata"`
	} `xml:",any"`
}

func (item wordpressItem) field(space, local string) string {
	for _, field := range item.Fields {
		actual := strings.Replace(field.XMLName.Space, "http://wordpress.org/", "https://wordpress.org/", 1)
		if field.XMLName.Local == local && (actual == space || (space == wpNamespace && strings.HasPrefix(actual, wpNamespace))) {
			return field.Text
		}
	}
	return ""
}

var (
	paragraphBreak = regexp.MustCompile(`\n[\t ]*\n+`)
	blockHTML      = regexp.MustCompile(`(?i)<(?:!--|p\b|div\b|h[1-6]\b|ul\b|ol\b|li\b|pre\b|blockquote\b|hr\b|table\b|figure\b|section\b)`)
)

func parseWordPress(data []byte, override *url.URL) (Export, error) {
	var wxr struct {
		XMLName xml.Name `xml:"rss"`
		Channel struct {
			Link string `xml:"link"`
			Meta []struct {
				XMLName xml.Name
				Text    string `xml:",chardata"`
			} `xml:",any"`
			Items []wordpressItem `xml:"item"`
		} `xml:"channel"`
	}
	decoder := xml.NewDecoder(bytes.NewReader(data))
	invalid := errors.New("Choose a valid WordPress WXR export (.xml).")
	if err := decoder.Decode(&wxr); err != nil {
		return Export{}, invalid
	}
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Export{}, invalid
		}
		switch value := token.(type) {
		case xml.Comment:
		case xml.CharData:
			if strings.TrimSpace(string(value)) != "" {
				return Export{}, invalid
			}
		default:
			return Export{}, invalid
		}
	}
	base := WebURL(wxr.Channel.Link)
	version := ""
	for _, meta := range wxr.Channel.Meta {
		space := strings.Replace(meta.XMLName.Space, "http://wordpress.org/", "https://wordpress.org/", 1)
		if !strings.HasPrefix(space, wpNamespace) {
			continue
		}
		switch meta.XMLName.Local {
		case "wxr_version":
			version = meta.Text
		case "base_blog_url":
			if u := WebURL(meta.Text); u != nil {
				base = u
			}
		}
	}
	if strings.TrimSpace(version) == "" {
		return Export{}, invalid
	}
	var result Export
	for _, item := range wxr.Channel.Items {
		status := item.field(wpNamespace, "status")
		if item.field(wpNamespace, "post_type") != "post" || status == "trash" || status == "auto-draft" {
			result.Skipped++
			continue
		}
		p := Post{
			Title: item.Title, Slug: item.field(wpNamespace, "post_name"),
			Excerpt: item.field("https://wordpress.org/export/1.2/excerpt/", "encoded"),
			HTML:    item.field(contentNamespace, "encoded"),
		}
		// Older exports may use the standard WXR excerpt namespace.
		for _, field := range item.Fields {
			space := strings.Replace(field.XMLName.Space, "http://wordpress.org/", "https://wordpress.org/", 1)
			if field.XMLName.Local == "encoded" && strings.HasPrefix(space, wpNamespace) && strings.HasSuffix(space, "/excerpt/") {
				p.Excerpt = field.Text
			}
		}
		for _, term := range item.Categories {
			switch term.Domain {
			case "category":
				p.Categories = append(p.Categories, term.Name)
			case "post_tag":
				p.Tags = append(p.Tags, term.Name)
			}
		}
		p.HTML = classicParagraphs(p.HTML)
		itemBase := override
		if itemBase == nil {
			itemBase = WebURL(item.Link)
		}
		if itemBase == nil {
			itemBase = base
		}
		if strings.Contains(p.HTML, "<!-- wp:") {
			p.Warnings = append(p.Warnings, "WordPress blocks are converted from their saved HTML. Dynamic blocks and shortcodes may need editing.")
		}
		p.resolveReferences(itemBase)
		if err := result.add(p); err != nil {
			return Export{}, err
		}
	}
	return result, nil
}

func classicParagraphs(body string) string {
	// Classic editor exports may have no paragraphs. Keep the author's HTML,
	// and only infer breaks when it doesn't already carry block markup.
	if blockHTML.MatchString(body) {
		return body
	}
	body = strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n"))
	if body == "" {
		return ""
	}
	return "<p>" + strings.Join(paragraphBreak.Split(body, -1), "</p>\n<p>") + "</p>"
}
