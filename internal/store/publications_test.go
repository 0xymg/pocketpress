package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/pocketpress/pocketpress/internal/store"
)

func TestPublicationsVisibilityOrderingAndLimit(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()
	author := createTestUser(t, st)
	now := time.Now().UTC().Truncate(time.Second)
	for _, tc := range []struct {
		slug   string
		status string
		at     *time.Time
	}{
		{"older", store.PostStatusPublished, &now},
		{"newer", store.PostStatusPublished, &now},
		{"draft", store.PostStatusDraft, &now},
		{"scheduled", store.PostStatusScheduled, &now},
		{"archived", store.PostStatusArchived, &now},
		{"undated", store.PostStatusPublished, nil},
		{"future", store.PostStatusPublished, publicationTime(now.Add(time.Hour))},
	} {
		p, err := store.CreatePost(ctx, st.DB(), store.NewPost{
			Title: tc.slug, Slug: tc.slug, Status: store.PostStatusDraft, Author: author.ID,
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := store.SetPostStatus(ctx, st.DB(), p.ID, tc.status, tc.at, nil); err != nil {
			t.Fatal(err)
		}
	}
	posts, err := store.ListPublications(ctx, st.DB(), now, 100, true, false, false)
	if err != nil || len(posts) != 2 || posts[0].Slug != "newer" || posts[1].Slug != "older" || posts[0].Author != author.Name {
		t.Fatalf("public publications=%+v error=%v", posts, err)
	}
	posts, err = store.ListPublications(ctx, st.DB(), now, 1, true, false, false)
	if err != nil || len(posts) != 1 || posts[0].Slug != "newer" {
		t.Fatalf("limited publications=%+v error=%v", posts, err)
	}
}

func publicationTime(at time.Time) *time.Time { return &at }
