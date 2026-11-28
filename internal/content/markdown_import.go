package content

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/pocketpress/pocketpress/internal/markdownimport"
	"github.com/pocketpress/pocketpress/internal/store"
)

type MarkdownImportInput struct {
	Filename    string  `json:"filename"`
	Markdown    string  `json:"markdown"`
	Title       *string `json:"title,omitempty"`
	Slug        *string `json:"slug,omitempty"`
	ContentJSON string  `json:"content_json"`
	ContentHTML string  `json:"content_html"`
}

type ImportTerm struct {
	Name       string `json:"name"`
	Slug       string `json:"slug"`
	ExistingID string `json:"existing_id"`
}

type MarkdownImportPreview struct {
	Title       string            `json:"title"`
	Slug        string            `json:"slug"`
	Excerpt     string            `json:"excerpt"`
	ContentJSON string            `json:"content_json"`
	ContentHTML string            `json:"content_html"`
	Categories  []ImportTerm      `json:"categories"`
	Tags        []ImportTerm      `json:"tags"`
	Warnings    []string          `json:"warnings"`
	Errors      map[string]string `json:"errors"`
}

// PreviewMarkdownImport only reads the database. Even missing taxonomy is
// represented as a plan, never created until explicit confirmation.
func (s *Service) PreviewMarkdownImport(ctx context.Context, in MarkdownImportInput, userID string) (MarkdownImportPreview, error) {
	doc, err := markdownimport.Parse(in.Filename, in.Markdown)
	if err != nil {
		var invalid *markdownimport.Error
		if errors.As(err, &invalid) {
			return MarkdownImportPreview{}, &ValidationError{Fields: map[string]string{invalid.Field: invalid.Message}}
		}
		return MarkdownImportPreview{}, err
	}
	fields := fieldErrors{}
	title := doc.Title
	if in.Title != nil {
		title = strings.TrimSpace(*in.Title)
	}
	if title == "" {
		fields.set("title", "Title is required.")
	} else if runeLen(title) > titleMax {
		fields.set("title", "Title must be at most 200 characters.")
	}
	rawSlug := doc.Slug
	if in.Slug != nil {
		rawSlug = *in.Slug
	}
	slug, err := s.resolveSlug(ctx, &rawSlug, title, "", fields, store.PostSlugExists)
	if err != nil {
		return MarkdownImportPreview{}, err
	}
	validatePostScalars(fields, doc.Excerpt, "", "", "")
	if err := checkAuthor(ctx, s.db, userID, fields); err != nil {
		return MarkdownImportPreview{}, err
	}
	contentJSON, contentHTML, _ := resolveContent(in.ContentJSON, in.ContentHTML, fields)
	if !fields.has("content_json") && !hasEditorDocument(contentJSON, false) {
		fields.set("content_json", "Convert the Markdown into an editor document before importing.")
	}
	if strings.TrimSpace(contentHTML) == "" {
		fields.set("content_html", "The converted Markdown body is empty.")
	}
	categories, err := s.planImportTerms(ctx, doc.Categories, true, fields)
	if err != nil {
		return MarkdownImportPreview{}, err
	}
	tags, err := s.planImportTerms(ctx, doc.Tags, false, fields)
	if err != nil {
		return MarkdownImportPreview{}, err
	}
	return MarkdownImportPreview{
		Title: title, Slug: slug, Excerpt: doc.Excerpt,
		ContentJSON: contentJSON, ContentHTML: contentHTML,
		Categories: categories, Tags: tags, Warnings: doc.Warnings, Errors: map[string]string(fields),
	}, nil
}

func (s *Service) planImportTerms(ctx context.Context, names []string, categories bool, fields fieldErrors) ([]ImportTerm, error) {
	terms := []ImportTerm{}
	seen := map[string]bool{}
	field := "tags"
	if categories {
		field = "categories"
	}
	for _, name := range names {
		slug := Slugify(name)
		if slug == "" || runeLen(name) > categoryNameMax {
			fields.set(field, "Category and tag names must be at most 100 characters and produce a non-empty slug.")
			continue
		}
		if seen[slug] {
			continue
		}
		seen[slug] = true
		term := ImportTerm{Name: name, Slug: slug}
		if categories {
			existing, err := store.GetCategoryBySlug(ctx, s.db, slug)
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				return nil, err
			}
			if err == nil {
				term.ExistingID, term.Name = existing.ID, existing.Name
			}
		} else {
			existing, err := store.GetTagBySlug(ctx, s.db, slug)
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				return nil, err
			}
			if err == nil {
				term.ExistingID, term.Name = existing.ID, existing.Name
			}
		}
		terms = append(terms, term)
	}
	return terms, nil
}

// ImportMarkdown revalidates everything, then atomically creates missing
// taxonomy, a new draft, its links and its first revision. Existing posts
// are never updated and source status/author/date fields are ignored.
func (s *Service) ImportMarkdown(ctx context.Context, in MarkdownImportInput, userID string) (Post, error) {
	preview, err := s.PreviewMarkdownImport(ctx, in, userID)
	if err != nil {
		return Post{}, err
	}
	if len(preview.Errors) > 0 {
		return Post{}, &ValidationError{Fields: preview.Errors}
	}
	var id string
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		exists, err := store.PostSlugExists(ctx, tx, preview.Slug, "")
		if err != nil {
			return err
		}
		if exists {
			return &ValidationError{Fields: map[string]string{"slug": slugConflictMessage}}
		}
		categories, err := importTermIDs(ctx, tx, preview.Categories, true)
		if err != nil {
			return err
		}
		tags, err := importTermIDs(ctx, tx, preview.Tags, false)
		if err != nil {
			return err
		}
		p, err := s.insertPostTx(ctx, tx, store.NewPost{
			Title: preview.Title, Slug: preview.Slug, Excerpt: preview.Excerpt,
			ContentJSON: preview.ContentJSON, ContentHTML: preview.ContentHTML,
			ContentText: HTMLToText(preview.ContentHTML),
			Status:      store.PostStatusDraft, Author: userID,
		}, nil, categories, tags, userID)
		if err != nil {
			return err
		}
		id = p.ID
		return nil
	})
	if err != nil {
		return Post{}, err
	}
	return s.loadPost(ctx, id)
}

func importTermIDs(ctx context.Context, tx *sql.Tx, terms []ImportTerm, categories bool) ([]string, error) {
	ids := make([]string, 0, len(terms))
	for _, term := range terms {
		if categories {
			item, err := store.GetCategoryBySlug(ctx, tx, term.Slug)
			if errors.Is(err, store.ErrNotFound) {
				item, err = store.CreateCategory(ctx, tx, store.NewCategory{Name: term.Name, Slug: term.Slug})
			}
			if err != nil {
				return nil, err
			}
			ids = append(ids, item.ID)
		} else {
			item, err := store.GetTagBySlug(ctx, tx, term.Slug)
			if errors.Is(err, store.ErrNotFound) {
				item, err = store.CreateTag(ctx, tx, store.NewTag{Name: term.Name, Slug: term.Slug})
			}
			if err != nil {
				return nil, err
			}
			ids = append(ids, item.ID)
		}
	}
	return ids, nil
}
