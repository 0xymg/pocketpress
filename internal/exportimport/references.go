package exportimport

import (
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

// normalizeReferences rewrites only link and image references. Tokenizing
// (rather than parsing a tree) preserves source markup for the HTML sanitizer.
func normalizeReferences(source string, base *url.URL, warnings *[]string) (string, bool) {
	var out limitedHTML
	missingBase := false
	z := html.NewTokenizer(strings.NewReader(source))
	for kind := z.Next(); kind != html.ErrorToken && !out.exceeded; kind = z.Next() {
		if kind == html.StartTagToken || kind == html.SelfClosingTagToken {
			t := z.Token()
			if t.Data == "a" || t.Data == "img" {
				for i, attr := range t.Attr {
					if (t.Data == "a" && attr.Key != "href") || (t.Data == "img" && attr.Key != "src") {
						continue
					}
					raw := strings.TrimSpace(attr.Val)
					raw = strings.TrimPrefix(raw, "__GHOST_URL__")
					ref, err := url.Parse(raw)
					if err != nil || raw == "" {
						continue
					}
					if base != nil && !ref.IsAbs() && !strings.HasPrefix(raw, "#") {
						t.Attr[i].Val = base.ResolveReference(ref).String()
					} else if !ref.IsAbs() && ref.Host == "" && !strings.HasPrefix(raw, "#") {
						t.Attr[i].Val = raw
						missingBase = true
					}
				}
				out.WriteString(t.String())
				continue
			}
		}
		out.Write(z.Raw())
	}
	if missingBase {
		*warnings = append(*warnings, "Relative links or images need the original site URL to resolve on the new site.")
	}
	if out.exceeded {
		return "", true
	}
	return out.String(), false
}
