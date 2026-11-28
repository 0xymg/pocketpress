package publicapi

import (
	"context"
	"html"
	"net/url"
	"regexp"
	"strings"

	xhtml "golang.org/x/net/html"
)

var formShortcode = regexp.MustCompile(`^\[form[ \t]+slug="([a-z0-9]+(?:-[a-z0-9]+)*)"[ \t]*\]$`)

type formEmbed struct {
	from, to int
	slug     string
}

// Find whole shortcode paragraphs or standalone top-level text in already
// sanitized HTML. Keep byte ranges so unrelated markup survives verbatim.
func findFormEmbeds(source string) []formEmbed {
	if !strings.Contains(source, "[form") {
		return nil
	}
	tokens := xhtml.NewTokenizer(strings.NewReader(source))
	var found []formEmbed
	var pending formEmbed
	var depth, literalDepth, offset int
	lastWasParagraph := false
	for {
		kind := tokens.Next()
		if kind == xhtml.ErrorToken {
			return found
		}
		start := offset
		offset += len(tokens.Raw())
		switch kind {
		case xhtml.StartTagToken, xhtml.EndTagToken:
			name, _ := tokens.TagName()
			tag := string(name)
			if kind == xhtml.EndTagToken && tag == "p" && pending.slug != "" {
				found = append(found, formEmbed{from: pending.from, to: offset, slug: pending.slug})
			}
			pending = formEmbed{}
			lastWasParagraph = kind == xhtml.StartTagToken && tag == "p"
			switch tag {
			case "br", "hr", "img":
				continue
			}
			delta := 1
			if kind == xhtml.EndTagToken {
				delta = -1
			}
			depth = max(0, depth+delta)
			switch tag {
			case "a", "pre", "code":
				literalDepth = max(0, literalDepth+delta)
			}
			if lastWasParagraph {
				pending.from = start
			}
		case xhtml.TextToken:
			if literalDepth == 0 && (depth == 0 || lastWasParagraph) {
				match := formShortcode.FindStringSubmatch(strings.TrimSpace(string(tokens.Text())))
				if match != nil && len(match[1]) <= 100 {
					if lastWasParagraph {
						pending.slug = match[1]
					} else {
						found = append(found, formEmbed{from: start, to: offset, slug: match[1]})
					}
				}
			}
			lastWasParagraph = false
		default:
			lastWasParagraph = false
			pending = formEmbed{}
		}
	}
}

func formBase(publicURL string) string {
	base, err := url.Parse(publicURL)
	if err != nil || base.Hostname() == "" || base.User != nil || (base.Scheme != "https" && base.Scheme != "http") ||
		base.RawQuery != "" || base.Fragment != "" || base.ForceQuery {
		return "/f/"
	}
	return base.JoinPath("f").String() + "/"
}

func hostedFormHTML(base, slug, title string) string {
	return `<iframe src="` + html.EscapeString(base+slug) + `" title="` + html.EscapeString(title) +
		`" loading="lazy" width="100%" height="620" style="border:0"></iframe>`
}

// expandFormEmbeds operates on response DTOs, never on stored editor HTML.
// One query supplies the titles for a whole page, including taxonomy lists.
func (h *Handler) expandFormEmbeds(ctx context.Context, posts []postDTO) (bool, error) {
	byPost := make([][]formEmbed, len(posts))
	unique := map[string]bool{}
	var slugs []string
	for i := range posts {
		byPost[i] = findFormEmbeds(posts[i].ContentHTML)
		for _, e := range byPost[i] {
			if !unique[e.slug] {
				unique[e.slug] = true
				slugs = append(slugs, e.slug)
			}
		}
	}
	if len(slugs) == 0 {
		return false, nil
	}
	titles, err := h.forms.PublishedEmbedTitles(ctx, slugs)
	if err != nil {
		return false, err
	}
	for i, refs := range byPost {
		if len(refs) == 0 {
			continue
		}
		body := posts[i].ContentHTML
		var out strings.Builder
		last := 0
		for _, embed := range refs {
			out.WriteString(body[last:embed.from])
			if title, found := titles[embed.slug]; found {
				out.WriteString(hostedFormHTML(h.formBase, embed.slug, title))
			}
			last = embed.to
		}
		out.WriteString(body[last:])
		posts[i].ContentHTML = out.String()
	}
	return true, nil
}

func (h *Handler) expandSingleFormEmbed(ctx context.Context, data postDTO) (postDTO, error) {
	posts := []postDTO{data}
	_, err := h.expandFormEmbeds(ctx, posts)
	return posts[0], err
}
