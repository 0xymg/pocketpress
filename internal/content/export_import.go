package content

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/pocketpress/pocketpress/internal/exportimport"
	"github.com/pocketpress/pocketpress/internal/store"
)

const MaxExportBatch = 100

type ExportImportPost struct {
	Title       string   `json:"title"`
	Slug        string   `json:"slug"`
	Excerpt     string   `json:"excerpt"`
	Categories  []string `json:"categories"`
	Tags        []string `json:"tags"`
	ContentHTML string   `json:"content_html"`
	ContentJSON string   `json:"content_json,omitempty"`
}

type ExportImportPreviewPost struct {
	ExportImportPost
	SlugTaken   bool     `json:"slug_taken"`
	Warnings    []string `json:"warnings"`
	Unavailable string   `json:"unavailable,omitempty"`
}

type ExportImportPreview struct {
	Posts   []ExportImportPreviewPost `json:"posts"`
	Skipped int                       `json:"skipped"`
}

type ImportedDraft struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Slug  string `json:"slug"`
}

func (s *Service) PreviewExportImport(ctx context.Context, format string, data []byte, sourceURL string) (ExportImportPreview, error) {
	var source *url.URL
	if strings.TrimSpace(sourceURL) != "" {
		source = exportimport.WebURL(sourceURL)
		if source == nil {
			return ExportImportPreview{}, &ValidationError{Fields: map[string]string{"source_url": "Enter a complete HTTP or HTTPS URL."}}
		}
	}
	export, err := exportimport.Parse(format, data, source)
	if err != nil {
		return ExportImportPreview{}, &ValidationError{Fields: map[string]string{"file": err.Error()}}
	}
	result := ExportImportPreview{Posts: make([]ExportImportPreviewPost, 0, len(export.Posts)), Skipped: export.Skipped}
	taken := map[string]bool{}
	for _, post := range export.Posts {
		title := strings.TrimSpace(post.Title)
		slug := exportSlug(post.Slug, title)
		preview := ExportImportPreviewPost{
			ExportImportPost: ExportImportPost{
				Title: title, Slug: slug, Excerpt: truncateExportExcerpt(HTMLToText(Sanitize(post.Excerpt))),
				Categories: append([]string{}, post.Categories...), Tags: append([]string{}, post.Tags...),
			},
			Warnings: append([]string{}, post.Warnings...),
		}
		if post.BodyTooLarge || len(post.HTML) > contentHTMLMax {
			preview.Unavailable = "The post body exceeds 2 MiB."
		} else {
			preview.ContentHTML = strings.TrimSpace(Sanitize(post.HTML))
			if preview.ContentHTML == "" {
				preview.Unavailable = "This post has no supported content."
			}
		}
		if slug != "" {
			exists, cached := taken[slug]
			if !cached {
				exists, err = store.PostSlugExists(ctx, s.db, slug, "")
				if err != nil {
					return ExportImportPreview{}, err
				}
				taken[slug] = exists
			}
			preview.SlugTaken = exists
		}
		result.Posts = append(result.Posts, preview)
	}
	return result, nil
}

func truncateExportExcerpt(excerpt string) string {
	if runeLen(excerpt) <= excerptMax {
		return excerpt
	}
	return strings.TrimSpace(string([]rune(excerpt)[:excerptMax]))
}

func exportSlug(provided, title string) string {
	if strings.TrimSpace(provided) == "" {
		provided = title
	}
	// WordPress may store non-ASCII slugs as percent-encoded UTF-8.
	if decoded, err := url.PathUnescape(provided); err == nil {
		provided = decoded
	}
	return Slugify(provided)
}

type preparedExportPost struct {
	row              store.NewPost
	categories, tags []ImportTerm
}

func (s *Service) ImportExportDrafts(ctx context.Context, input []ExportImportPost, userID string) ([]ImportedDraft, error) {
	fields := fieldErrors{}
	if len(input) == 0 || len(input) > MaxExportBatch {
		fields.set("posts", fmt.Sprintf("Select between 1 and %d posts per import.", MaxExportBatch))
		return nil, fields.orNil()
	}
	if err := checkAuthor(ctx, s.db, userID, fields); err != nil {
		return nil, err
	}
	prepared := make([]preparedExportPost, 0, len(input))
	slugs := map[string]int{}
	for i, post := range input {
		postFields := fieldErrors{}
		title := strings.TrimSpace(post.Title)
		switch {
		case title == "":
			postFields.set("title", "Title is required.")
		case runeLen(title) > titleMax:
			postFields.set("title", "Title must be at most 200 characters.")
		}
		slug := exportSlug(post.Slug, title)
		if slug == "" {
			postFields.set("slug", slugEmptyMessage)
		} else if first, exists := slugs[slug]; exists {
			const message = "Another selected post uses this slug."
			fields.set(exportField(first, "slug"), message)
			postFields.set("slug", message)
		} else {
			slugs[slug] = i
		}
		excerpt := strings.TrimSpace(post.Excerpt)
		validatePostScalars(postFields, excerpt, "", "", "")
		doc, html, plain := resolveContent(post.ContentJSON, post.ContentHTML, postFields)
		if !postFields.has("content_json") && !hasEditorDocument(doc, true) {
			postFields.set("content_json", "Convert this post into an editor document before importing.")
		}
		if strings.TrimSpace(html) == "" {
			postFields.set("content_html", "The converted post body is empty.")
		}
		categories := exportTerms(post.Categories, "categories", postFields)
		tags := exportTerms(post.Tags, "tags", postFields)
		for field, message := range postFields {
			fields.set(exportField(i, field), message)
		}
		prepared = append(prepared, preparedExportPost{
			row:        store.NewPost{Title: title, Slug: slug, Excerpt: excerpt, ContentJSON: doc, ContentHTML: html, ContentText: plain, Status: store.PostStatusDraft, Author: userID},
			categories: categories, tags: tags,
		})
	}
	if err := fields.orNil(); err != nil {
		return nil, err
	}
	drafts := make([]ImportedDraft, 0, len(prepared))
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		for i, p := range prepared {
			taken, err := store.PostSlugExists(ctx, tx, p.row.Slug, "")
			if err != nil {
				return err
			}
			if taken {
				fields.set(exportField(i, "slug"), slugConflictMessage)
			}
		}
		if err := fields.orNil(); err != nil {
			return err
		}
		for _, p := range prepared {
			categories, err := importTermIDs(ctx, tx, p.categories, true)
			if err != nil {
				return err
			}
			tags, err := importTermIDs(ctx, tx, p.tags, false)
			if err != nil {
				return err
			}
			post, err := s.insertPostTx(ctx, tx, p.row, nil, categories, tags, userID)
			if err != nil {
				return err
			}
			drafts = append(drafts, ImportedDraft{ID: post.ID, Title: post.Title, Slug: post.Slug})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return drafts, nil
}

func exportField(index int, field string) string { return strconv.Itoa(index) + "." + field }

func exportTerms(names []string, field string, fields fieldErrors) []ImportTerm {
	if len(names) > 100 {
		fields.set(field, "At most 100 terms of each kind may be imported per post.")
		return nil
	}
	terms := make([]ImportTerm, 0, len(names))
	seen := map[string]bool{}
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		slug := Slugify(name)
		if slug == "" || runeLen(name) > categoryNameMax {
			fields.set(field, "Names must be at most 100 characters and produce a non-empty slug.")
			continue
		}
		if !seen[slug] {
			seen[slug] = true
			terms = append(terms, ImportTerm{Name: name, Slug: slug})
		}
	}
	return terms
}
