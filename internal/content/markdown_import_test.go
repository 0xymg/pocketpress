package content

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/pocketpress/pocketpress/internal/store"
)

func importFixture() MarkdownImportInput {
	return MarkdownImportInput{
		Filename:    "release.md",
		Markdown:    "---\ntitle: Imported release\nslug: imported-release\nexcerpt: A summary\ncategories: [News]\ntags: [Go, go]\nstatus: published\nauthor: someone-else\n---\n# Body\n\nHello",
		ContentJSON: `{"root":{"type":"root","children":[]}}`,
		ContentHTML: `<h1>Body</h1><p>Hello<script>alert(1)</script><a href="javascript:alert(1)">world</a></p>`,
	}
}

func TestMarkdownPreviewIsReadOnlyAndImportIsDraft(t *testing.T) {
	env := newServiceEnv(t)
	ctx := context.Background()
	existing, err := env.svc.CreateCategory(ctx, CategoryInput{Name: "News"})
	if err != nil {
		t.Fatal(err)
	}
	in := importFixture()
	preview, err := env.svc.PreviewMarkdownImport(ctx, in, env.authorID)
	if err != nil || len(preview.Errors) != 0 {
		t.Fatalf("preview=%+v error=%v", preview, err)
	}
	if preview.Categories[0].ExistingID != existing.ID || len(preview.Tags) != 1 || preview.Tags[0].ExistingID != "" {
		t.Fatalf("taxonomy plan=%+v", preview)
	}
	if strings.Contains(preview.ContentHTML, "script") || strings.Contains(preview.ContentHTML, "javascript:") {
		t.Fatalf("unsafe preview HTML: %s", preview.ContentHTML)
	}
	tags, _ := store.ListTags(ctx, env.db)
	posts, _ := store.CountPosts(ctx, env.db, store.PostFilter{})
	if len(tags) != 0 || posts != 0 {
		t.Fatal("preview wrote data")
	}
	p, err := env.svc.ImportMarkdown(ctx, in, env.authorID)
	if err != nil {
		t.Fatal(err)
	}
	if p.Row.Status != store.PostStatusDraft || p.Row.PublishedAt != nil || p.Row.ScheduledFor != nil || p.Row.Author != env.authorID || p.Row.Title != preview.Title {
		t.Fatalf("unexpected imported post: %+v", p.Row)
	}
	if len(p.Categories) != 1 || p.Categories[0].ID != existing.ID || len(p.Tags) != 1 {
		t.Fatalf("taxonomy missing: %+v", p)
	}
	var revisions int
	if err := env.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM post_revisions WHERE post_id = ?", p.Row.ID).Scan(&revisions); err != nil || revisions != 1 {
		t.Fatalf("revisions=%d error=%v", revisions, err)
	}
	if len(env.events.published) != 0 {
		t.Fatal("import fired a publication event")
	}
	if _, err := env.svc.ImportMarkdown(ctx, in, env.authorID); err == nil {
		t.Fatal("duplicate import overwrote or duplicated a post")
	}
	posts, _ = store.CountPosts(ctx, env.db, store.PostFilter{})
	if posts != 1 {
		t.Fatalf("post count=%d, want 1", posts)
	}
}

func TestMarkdownSlugConflictCanBeCorrected(t *testing.T) {
	env := newServiceEnv(t)
	ctx := context.Background()
	old := env.newPost(t, "Imported release")
	in := importFixture()
	preview, err := env.svc.PreviewMarkdownImport(ctx, in, env.authorID)
	if err != nil || preview.Errors["slug"] == "" {
		t.Fatalf("conflict preview=%+v error=%v", preview, err)
	}
	if _, err := env.svc.ImportMarkdown(ctx, in, env.authorID); err == nil {
		t.Fatal("conflict accepted")
	}
	newSlug := "another-release"
	in.Slug = &newSlug
	p, err := env.svc.ImportMarkdown(ctx, in, env.authorID)
	if err != nil || p.Row.Slug != newSlug {
		t.Fatalf("corrected import=%+v error=%v", p, err)
	}
	if env.row(t, old).Title != "Imported release" {
		t.Fatal("existing post was changed")
	}
}

func TestMarkdownImportRollsBackTaxonomyAndPostOnFailure(t *testing.T) {
	env := newServiceEnv(t)
	ctx := context.Background()
	_, err := env.db.ExecContext(ctx, `CREATE TRIGGER reject_import_revision BEFORE INSERT ON post_revisions
		BEGIN SELECT RAISE(ABORT, 'simulated revision failure'); END`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.ImportMarkdown(ctx, importFixture(), env.authorID); err == nil {
		t.Fatal("expected failed transaction")
	}
	for _, table := range []string{"posts", "categories", "tags", "post_revisions"} {
		var count int
		if err := env.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table).Scan(&count); err != nil || count != 0 {
			t.Fatalf("%s left rows=%d error=%v", table, count, err)
		}
	}
}

func TestMarkdownImportRejectsInvalidMetadataAndDocument(t *testing.T) {
	env := newServiceEnv(t)
	in := importFixture()
	in.ContentJSON = "{}"
	_, err := env.svc.ImportMarkdown(context.Background(), in, env.authorID)
	var validation *ValidationError
	if !errors.As(err, &validation) || validation.Fields["content_json"] == "" {
		t.Fatalf("bad editor state error=%v", err)
	}
	in = importFixture()
	in.Markdown = "---\ntitle: [bad]\n---\nBody"
	_, err = env.svc.ImportMarkdown(context.Background(), in, env.authorID)
	if !errors.As(err, &validation) || validation.Fields["title"] == "" {
		t.Fatalf("bad metadata error=%v", err)
	}
}
