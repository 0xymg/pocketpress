package store_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/pocketpress/pocketpress/internal/store"
)

func TestPostSearchBackfillUpdatesDeletesAndBackup(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()
	rollbackThrough(t, st, "0004_post_search")
	const authorID = "legacy-author"
	if _, err := st.DB().ExecContext(ctx, `INSERT INTO users
		(id, email, name, password_hash, role, created_at, updated_at)
		VALUES (?, 'legacy@example.com', 'Legacy', 'test', 'owner',
			'2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`, authorID); err != nil {
		t.Fatal(err)
	}
	for _, legacy := range []struct{ id, title, body string }{
		{"legacy-gap", "First", "Different text"},
		{"legacy-original", "Launch notes", "Café migration"},
	} {
		if _, err := st.DB().ExecContext(ctx, `
			INSERT INTO posts (id, title, slug, content_text, status, author, created_at, updated_at)
			VALUES (?, ?, ?, ?, 'draft', ?, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
			legacy.id, legacy.title, legacy.id, legacy.body, authorID); err != nil {
			t.Fatal(err)
		}
	}
	const gapID, originalID = "legacy-gap", "legacy-original"
	if _, err := store.Up(ctx, st.DB()); err != nil {
		t.Fatal(err)
	}

	assertMatch := func(db store.DBTX, query, want string) {
		t.Helper()
		filter := store.PostFilter{Search: query}
		count, err := store.CountPosts(ctx, db, filter)
		if err != nil {
			t.Fatal(err)
		}
		rows, err := store.ListPosts(ctx, db, filter, store.PostSortTitle, false, 10, 0)
		if err != nil {
			t.Fatal(err)
		}
		if want == "" {
			if count != 0 || len(rows) != 0 {
				t.Fatalf("%q unexpectedly matched %v", query, rows)
			}
		} else if count != 1 || len(rows) != 1 || rows[0].ID != want {
			t.Fatalf("%q: count=%d rows=%v, want %q", query, count, rows, want)
		}
	}
	assertMatch(st.DB(), "CAFE migr", originalID)
	assertMatch(st.DB(), "launch migr", originalID)
	assertMatch(st.DB(), `cafe OR different*`, "")
	assertMatch(st.DB(), `"*" +:`, "")
	if err := store.DeletePost(ctx, st.DB(), gapID); err != nil {
		t.Fatal(err)
	}
	inserted, err := store.CreatePost(ctx, st.DB(), store.NewPost{
		Title: "Last", Slug: "last", ContentText: "Newly inserted", Status: store.PostStatusDraft, Author: authorID,
	})
	if err != nil {
		t.Fatal(err)
	}
	assertMatch(st.DB(), "newly", inserted.ID)
	assertMatch(st.DB(), "different", "")

	dir := t.TempDir()
	if _, err := st.DB().ExecContext(ctx, "VACUUM INTO ?", filepath.Join(dir, store.DBFileName)); err != nil {
		t.Fatal(err)
	}
	restored, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	assertMatch(restored.DB(), "migration", originalID)
	if _, err := restored.DB().ExecContext(ctx, "UPDATE posts SET excerpt = ?, content_text = ? WHERE id = ?", "Exclusive summary", "Replacement", originalID); err != nil {
		t.Fatal(err)
	}
	assertMatch(restored.DB(), "migration", "")
	assertMatch(restored.DB(), "exclusive replacement", originalID)
	if err := store.DeletePost(ctx, restored.DB(), originalID); err != nil {
		t.Fatal(err)
	}
	assertMatch(restored.DB(), "replacement", "")
	assertMatch(restored.DB(), "newly", inserted.ID)
}
