package markdownimport_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/pocketpress/pocketpress/internal/markdownimport"
)

func TestParseFrontmatterAndBody(t *testing.T) {
	source := "\ufeff---\r\ntitle: Café launch\r\nslug: cafe-launch\r\nexcerpt: A short summary\r\ncategories: [News, Product]\r\ntags: go, release\r\nstatus: published\r\n---\r\n# Article\r\n\r\nHello **world**.\r\n"
	doc, err := markdownimport.Parse("launch.MD", source)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Title != "Café launch" || doc.Slug != "cafe-launch" || doc.Excerpt != "A short summary" || len(doc.Categories) != 2 || len(doc.Tags) != 2 {
		t.Fatalf("metadata: %+v", doc)
	}
	if doc.Body != "# Article\n\nHello **world**.\n" || len(doc.Warnings) != 1 || !strings.Contains(doc.Warnings[0], "status") {
		t.Fatalf("body/warnings: %+v", doc)
	}
}

func TestTitleFallbackAndLiteralCode(t *testing.T) {
	doc, err := markdownimport.Parse("/folder/my_article.md", "```md\n# Not the title\n```\n\n# Actual title ##\n\nBody")
	if err != nil || doc.Title != "Actual title" {
		t.Fatalf("heading title=%q error=%v", doc.Title, err)
	}
	doc, err = markdownimport.Parse("C:\\files\\my-article.markdown", "Plain paragraph\n\n---\nStill body")
	if err != nil || doc.Title != "my article" || !strings.Contains(doc.Body, "---") {
		t.Fatalf("filename fallback: %+v error=%v", doc, err)
	}
	doc, err = markdownimport.Parse("csharp.md", "# C#\n\nBody")
	if err != nil || doc.Title != "C#" {
		t.Fatalf("title suffix was lost: %+v error=%v", doc, err)
	}
}

func TestInvalidFilesAndMetadata(t *testing.T) {
	for _, tc := range []struct{ name, file, source, field string }{
		{"extension", "a.pdf", "Body", "filename"},
		{"empty", "a.md", "   ", "markdown"},
		{"binary", "a.md", "a\x00b", "markdown"},
		{"UTF8", "a.md", string([]byte{0xff}), "markdown"},
		{"unterminated", "a.md", "---\ntitle: x\nBody", "markdown"},
		{"bad YAML", "a.md", "---\ntitle: [\n---\nBody", "markdown"},
		{"non mapping", "a.md", "---\n- title\n---\nBody", "markdown"},
		{"duplicate", "a.md", "---\ntitle: One\ntitle: Two\n---\nBody", "markdown"},
		{"typed title", "a.md", "---\ntitle: 123\n---\nBody", "title"},
		{"typed tag", "a.md", "---\ntags: [true]\n---\nBody", "tags"},
		{"anchor", "a.md", "---\ntitle: &x A\nslug: *x\n---\nBody", "markdown"},
		{"metadata only", "a.md", "---\ntitle: A\n---\n", "markdown"},
		{"size", "a.md", strings.Repeat("x", markdownimport.MaxFileBytes+1), "markdown"},
		{"frontmatter size", "a.md", "---\ntitle: " + strings.Repeat("x", 65536) + "\n---\nBody", "markdown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := markdownimport.Parse(tc.file, tc.source)
			var invalid *markdownimport.Error
			if !errors.As(err, &invalid) || invalid.Field != tc.field {
				t.Fatalf("error=%v, want field %s", err, tc.field)
			}
		})
	}
}

func TestWarningsAndEmptyLists(t *testing.T) {
	doc, err := markdownimport.Parse("a.md", "---\ncategories: null\ntags: []\n---\n![Local image](./image.png)")
	if err != nil || doc.Categories == nil || doc.Tags == nil || len(doc.Warnings) != 1 {
		t.Fatalf("doc=%+v error=%v", doc, err)
	}
}
