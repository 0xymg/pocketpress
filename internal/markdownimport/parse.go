// Package markdownimport reads bounded Markdown files and their YAML metadata.
// Rich-text conversion happens in the admin app using its existing Lexical
// transformers; the content service validates and sanitizes the result.
package markdownimport

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

const (
	MaxFileBytes        = 1 << 20
	maxFrontmatterBytes = 64 << 10
)

var headingSuffix = regexp.MustCompile(`[ \t]+#+[ \t]*$`)

type Error struct {
	Field   string
	Message string
}

func (e *Error) Error() string { return e.Message }

type Document struct {
	Title      string
	Slug       string
	Excerpt    string
	Categories []string
	Tags       []string
	Body       string
	Warnings   []string
}

func invalid(field, message string) error { return &Error{Field: field, Message: message} }

func Parse(filename, source string) (Document, error) {
	name := filename[strings.LastIndexAny(filename, "/\\")+1:]
	lower := strings.ToLower(name)
	if !strings.HasSuffix(lower, ".md") && !strings.HasSuffix(lower, ".markdown") {
		return Document{}, invalid("filename", "Choose a .md or .markdown file.")
	}
	if len(source) > MaxFileBytes {
		return Document{}, invalid("markdown", "Markdown files must be at most 1 MiB.")
	}
	if !utf8.ValidString(source) || strings.ContainsRune(source, 0) {
		return Document{}, invalid("markdown", "Markdown must be UTF-8 text without null bytes.")
	}
	source = strings.ReplaceAll(strings.TrimPrefix(source, "\ufeff"), "\r\n", "\n")
	doc := Document{Body: source, Categories: []string{}, Tags: []string{}, Warnings: []string{}}
	lines := strings.Split(source, "\n")
	if strings.TrimSpace(lines[0]) == "---" {
		end := -1
		for i := 1; i < len(lines); i++ {
			if line := strings.TrimSpace(lines[i]); line == "---" || line == "..." {
				end = i
				break
			}
		}
		if end < 0 {
			return Document{}, invalid("markdown", "YAML frontmatter is missing its closing delimiter.")
		}
		frontmatter := strings.Join(lines[1:end], "\n")
		if len(frontmatter) > maxFrontmatterBytes {
			return Document{}, invalid("markdown", "YAML frontmatter must be at most 64 KiB.")
		}
		if err := readMetadata(frontmatter, &doc); err != nil {
			return Document{}, err
		}
		doc.Body = strings.Join(lines[end+1:], "\n")
	}
	if strings.TrimSpace(doc.Body) == "" {
		return Document{}, invalid("markdown", "The Markdown body is empty.")
	}
	if doc.Title == "" {
		doc.Title = firstHeading(doc.Body)
	}
	if doc.Title == "" {
		base := name[:strings.LastIndexByte(name, '.')]
		doc.Title = strings.TrimSpace(strings.NewReplacer("-", " ", "_", " ").Replace(base))
	}
	if strings.Contains(doc.Body, "![") {
		doc.Warnings = append(doc.Warnings, "Image URLs are references only. Local image files are not uploaded; upload them separately in Media.")
	}
	return doc, nil
}

func readMetadata(source string, doc *Document) error {
	if strings.TrimSpace(source) == "" {
		return nil
	}
	var root yaml.Node
	if err := yaml.Unmarshal([]byte(source), &root); err != nil {
		return invalid("markdown", "YAML frontmatter is not valid.")
	}
	count := 0
	if err := checkNodes(&root, 0, &count); err != nil {
		return invalid("markdown", err.Error())
	}
	if len(root.Content) != 1 || root.Content[0].Kind != yaml.MappingNode {
		return invalid("markdown", "YAML frontmatter must be a mapping of field names to values.")
	}
	seen := map[string]bool{}
	fields := root.Content[0].Content
	for i := 0; i < len(fields); i += 2 {
		key, value := fields[i], fields[i+1]
		if key.Kind != yaml.ScalarNode || key.Tag != "!!str" || seen[key.Value] {
			return invalid("markdown", "YAML frontmatter contains invalid or duplicate field names.")
		}
		seen[key.Value] = true
		var err error
		switch key.Value {
		case "title":
			doc.Title, err = stringValue(value)
		case "slug":
			doc.Slug, err = stringValue(value)
		case "excerpt":
			doc.Excerpt, err = stringValue(value)
		case "categories":
			doc.Categories, err = terms(value)
		case "tags":
			doc.Tags, err = terms(value)
		default:
			doc.Warnings = append(doc.Warnings, "Ignored frontmatter field: "+key.Value+". Imports always create a new draft owned by the signed-in user.")
		}
		if err != nil {
			return invalid(key.Value, err.Error())
		}
	}
	return nil
}

func checkNodes(node *yaml.Node, depth int, count *int) error {
	*count = *count + 1
	if depth > 8 || *count > 512 {
		return errors.New("YAML frontmatter is too complex.")
	}
	if node.Kind == yaml.AliasNode || node.Anchor != "" {
		return errors.New("YAML anchors and aliases are not supported.")
	}
	for _, child := range node.Content {
		if err := checkNodes(child, depth+1, count); err != nil {
			return err
		}
	}
	return nil
}

func stringValue(node *yaml.Node) (string, error) {
	if node.Tag == "!!null" {
		return "", nil
	}
	if node.Kind != yaml.ScalarNode || node.Tag != "!!str" {
		return "", errors.New("This frontmatter field must be a string.")
	}
	return strings.TrimSpace(node.Value), nil
}

func terms(node *yaml.Node) ([]string, error) {
	values := []string{}
	if node.Kind == yaml.SequenceNode {
		for _, child := range node.Content {
			value, err := stringValue(child)
			if err != nil {
				return nil, errors.New("Categories and tags must contain only strings.")
			}
			values = append(values, value)
		}
	} else {
		value, err := stringValue(node)
		if err != nil {
			return nil, errors.New("Use a string list or comma-separated string for categories and tags.")
		}
		values = strings.Split(value, ",")
	}
	if len(values) > 50 {
		return nil, errors.New("At most 50 categories or tags may be imported.")
	}
	clean := []string{}
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			clean = append(clean, value)
		}
	}
	return clean, nil
}

func firstHeading(body string) string {
	fence := ""
	fenceLength := 0
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			marker := trimmed[:1]
			length := len(trimmed) - len(strings.TrimLeft(trimmed, marker))
			if fence == "" {
				fence = marker
				fenceLength = length
			} else if fence == marker && length >= fenceLength && strings.TrimSpace(trimmed[length:]) == "" {
				fence = ""
			}
			continue
		}
		if fence == "" && strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(headingSuffix.ReplaceAllString(line[2:], ""))
		}
	}
	return ""
}
