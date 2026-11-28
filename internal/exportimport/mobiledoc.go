package exportimport

import (
	"encoding/json"
	"fmt"
	"html"
)

// Older Ghost exports sometimes store only a Mobiledoc body. Decode its
// common text, lists and cards into HTML for the same sanitizer as other posts.
func ghostMobiledocHTML(raw json.RawMessage, warnings *[]string) (string, bool) {
	if len(raw) == 0 || string(raw) == "null" || string(raw) == `""` {
		return "", false
	}
	if raw[0] == '"' {
		var encoded string
		if json.Unmarshal(raw, &encoded) != nil {
			return "", false
		}
		raw = []byte(encoded)
	}
	var doc struct {
		Sections [][]json.RawMessage
		Markups  [][]json.RawMessage
		Cards    [][]json.RawMessage
	}
	if json.Unmarshal(raw, &doc) != nil || doc.Sections == nil {
		*warnings = append(*warnings, "The legacy Ghost editor document could not be read.")
		return "", false
	}
	var out limitedHTML
	unsupported := false
	for _, section := range doc.Sections {
		if out.exceeded {
			break
		}
		if len(section) < 2 {
			continue
		}
		switch getInt(section[0]) {
		case 1:
			if len(section) < 3 {
				continue
			}
			tag := getString(section[1])
			switch tag {
			case "p", "h1", "h2", "h3", "h4", "h5", "h6", "blockquote", "pre":
			default:
				tag = "p"
			}
			fmt.Fprintf(&out, "<%s>", tag)
			mobileMarkers(&out, section[2], doc.Markups)
			fmt.Fprintf(&out, "</%s>", tag)
		case 2:
			out.WriteString(imageHTML(getString(section[1]), ""))
		case 3:
			if len(section) < 3 {
				continue
			}
			tag := "ul"
			if getString(section[1]) == "ol" {
				tag = "ol"
			}
			var items []json.RawMessage
			if json.Unmarshal(section[2], &items) != nil {
				continue
			}
			fmt.Fprintf(&out, "<%s>", tag)
			for _, item := range items {
				out.WriteString("<li>")
				mobileMarkers(&out, item, doc.Markups)
				out.WriteString("</li>")
			}
			fmt.Fprintf(&out, "</%s>", tag)
		case 10:
			index := getInt(section[1])
			if index < 0 || index >= len(doc.Cards) || len(doc.Cards[index]) < 2 {
				continue
			}
			card := doc.Cards[index]
			var fields struct{ Src, Alt, HTML, Markdown, Code string }
			if json.Unmarshal(card[1], &fields) != nil {
				continue
			}
			switch getString(card[0]) {
			case "image":
				out.WriteString(imageHTML(fields.Src, fields.Alt))
			case "html":
				out.WriteString(fields.HTML)
			case "hr":
				out.WriteString("<hr>")
			case "code":
				fmt.Fprintf(&out, "<pre><code>%s</code></pre>", html.EscapeString(fields.Code))
			case "markdown":
				unsupported = true
				fmt.Fprintf(&out, "<pre>%s</pre>", html.EscapeString(fields.Markdown))
			default:
				unsupported = true
			}
		default:
			unsupported = true
		}
	}
	if unsupported {
		*warnings = append(*warnings, "Some legacy Ghost cards or formatting need review in the editor.")
	}
	return out.String(), out.exceeded
}

func mobileMarkers(out *limitedHTML, raw json.RawMessage, markups [][]json.RawMessage) {
	var markers [][]json.RawMessage
	if json.Unmarshal(raw, &markers) != nil {
		return
	}
	var stack []string
	for _, marker := range markers {
		if out.exceeded {
			return
		}
		if len(marker) < 4 || getInt(marker[0]) != 0 {
			continue
		}
		var opening []int
		_ = json.Unmarshal(marker[1], &opening)
		for _, index := range opening {
			if out.exceeded {
				return
			}
			tag := ""
			if index >= 0 && index < len(markups) && len(markups[index]) > 0 {
				markup := markups[index]
				tag = getString(markup[0])
				switch tag {
				case "strong", "b", "em", "i", "u", "s", "code":
					fmt.Fprintf(out, "<%s>", tag)
				case "a":
					var attrs []string
					if len(markup) > 1 {
						_ = json.Unmarshal(markup[1], &attrs)
					}
					href := ""
					for i := 0; i+1 < len(attrs); i += 2 {
						if attrs[i] == "href" {
							href = attrs[i+1]
						}
					}
					fmt.Fprintf(out, "<a href=\"%s\">", html.EscapeString(href))
				default:
					tag = ""
				}
			}
			stack = append(stack, tag)
		}
		out.WriteString(html.EscapeString(getString(marker[3])))
		for range min(getInt(marker[2]), len(stack)) {
			if tag := stack[len(stack)-1]; tag != "" {
				fmt.Fprintf(out, "</%s>", tag)
			}
			stack = stack[:len(stack)-1]
		}
	}
	for i := len(stack) - 1; i >= 0; i-- {
		if stack[i] != "" {
			fmt.Fprintf(out, "</%s>", stack[i])
		}
	}
}

func getString(raw json.RawMessage) string {
	var result string
	_ = json.Unmarshal(raw, &result)
	return result
}

func getInt(raw json.RawMessage) int {
	result := -1
	_ = json.Unmarshal(raw, &result)
	return result
}
