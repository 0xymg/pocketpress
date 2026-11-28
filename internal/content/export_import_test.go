package content

import (
	"context"
	"errors"
	"testing"

	"github.com/pocketpress/pocketpress/internal/store"
)

func bulkPost(slug string) ExportImportPost {
	return ExportImportPost{
		Title: slug, Slug: slug, Categories: []string{"News"}, Tags: []string{"Release"},
		ContentHTML: "<p>Editable</p>", ContentJSON: `{"root":{"type":"root","children":[{"type":"paragraph","children":[]}]}}`,
	}
}

func TestExportBatchRejectsDuplicateNormalizedSlugs(t *testing.T) {
	env := newServiceEnv(t)
	ctx := context.Background()
	_, err := env.svc.ImportExportDrafts(ctx, []ExportImportPost{bulkPost("Café Today"), bulkPost("cafe-today")}, env.authorID)
	var invalid *ValidationError
	if !errors.As(err, &invalid) || invalid.Fields["0.slug"] == "" || invalid.Fields["1.slug"] == "" {
		t.Fatalf("duplicate errors: %v", err)
	}
	if count, err := store.CountPosts(ctx, env.db, store.PostFilter{}); err != nil || count != 0 {
		t.Fatalf("duplicate committed posts: count=%d error=%v", count, err)
	}
}

func TestExportBatchRollsBackAfterSecondPostFails(t *testing.T) {
	env := newServiceEnv(t)
	ctx := context.Background()
	if _, err := env.db.ExecContext(ctx, `CREATE TRIGGER reject_second_import BEFORE INSERT ON post_revisions
		WHEN NEW.title = 'second' BEGIN SELECT RAISE(ABORT, 'simulated revision failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.ImportExportDrafts(ctx, []ExportImportPost{bulkPost("first"), bulkPost("second")}, env.authorID); err == nil {
		t.Fatal("expected rollback")
	}
	for _, table := range []string{"posts", "categories", "tags", "post_revisions"} {
		var count int
		if err := env.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table).Scan(&count); err != nil || count != 0 {
			t.Fatalf("%s rows=%d error=%v", table, count, err)
		}
	}
}
