package http

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/pocketpress/pocketpress/internal/content"
	"github.com/pocketpress/pocketpress/internal/store"
)

const exportReviewURL = "/api/admin/v1/posts/import/export/preview?format=ghost"
const exportImportURL = "/api/admin/v1/posts/import/export"

func TestBlogExportReviewAndDraftBatch(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	env.createPost(t, map[string]any{"title": "Existing post"})
	req, err := http.NewRequest(http.MethodPost, env.srv.URL+exportReviewURL, strings.NewReader(`{"data":{"posts":[
		{"title":"Existing post","html":"<h2>Body</h2><script>discard this</script>","custom_excerpt":"<p>Summary</p>"},
		{"title":"Second post","html":"<p>Hello</p>","status":"published"},
		{"title":"Page item","type":"page"}
	]}}`))
	if err != nil {
		t.Fatal(err)
	}
	anonymous, err := http.DefaultClient.Do(req.Clone(context.Background()))
	if err != nil {
		t.Fatal(err)
	}
	readJSON(t, anonymous)
	if anonymous.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous review: %d", anonymous.StatusCode)
	}
	anonymous = env.doWith(t, &http.Client{}, http.MethodPost, exportImportURL, map[string]any{})
	readJSON(t, anonymous)
	if anonymous.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous confirmation: %d", anonymous.StatusCode)
	}
	req.Body, err = req.GetBody()
	if err != nil {
		t.Fatal(err)
	}
	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_, review := readJSON(t, resp)
	if resp.StatusCode != http.StatusOK || review["skipped"] != float64(1) || resp.Header.Get("Cache-Control") != "no-store" || strings.Contains(resp.Header.Get("Content-Type"), "html") {
		t.Fatalf("review status=%d body=%v", resp.StatusCode, review)
	}
	list := review["posts"].([]any)
	first := list[0].(map[string]any)
	if len(list) != 2 || first["slug_taken"] != true || first["excerpt"] != "Summary" || strings.Contains(first["content_html"].(string), "discard this") {
		t.Fatalf("review posts=%v", list)
	}
	ctx := context.Background()
	before, err := store.CountPosts(ctx, env.db, store.PostFilter{})
	if err != nil || before != 1 {
		t.Fatalf("preview wrote data: count=%d error=%v", before, err)
	}

	post := func(title, slug string) content.ExportImportPost {
		return content.ExportImportPost{Title: title, Slug: slug, Tags: []string{"Release"}, Categories: []string{"News"},
			ContentHTML: "<p>Ready to edit</p>", ContentJSON: `{"root":{"type":"root","children":[{"type":"paragraph","children":[]}]}}`}
	}
	selected := []content.ExportImportPost{post("First import", "existing-post"), post("Second import", "second-import")}
	resp = env.do(t, http.MethodPost, exportImportURL, map[string]any{"posts": selected})
	_, result := readJSON(t, resp)
	if resp.StatusCode != http.StatusBadRequest || validationDetails(t, result)["0.slug"] == nil {
		t.Fatalf("conflict status=%d body=%v", resp.StatusCode, result)
	}
	after, err := store.CountPosts(ctx, env.db, store.PostFilter{})
	if err != nil || after != before {
		t.Fatalf("conflict wrote data: count=%d error=%v", after, err)
	}

	selected[0].Slug = "first-import"
	resp = env.do(t, http.MethodPost, exportImportURL, map[string]any{"posts": selected})
	_, result = readJSON(t, resp)
	if resp.StatusCode != http.StatusCreated || len(result["posts"].([]any)) != 2 {
		t.Fatalf("confirmation status=%d body=%v", resp.StatusCode, result)
	}
	for _, expected := range selected {
		saved, err := store.GetPostBySlug(ctx, env.db, expected.Slug)
		if err != nil || saved.Status != store.PostStatusDraft || saved.PublishedAt != nil {
			t.Fatalf("draft=%+v error=%v", saved, err)
		}
		tags, err := store.GetPostTags(ctx, env.db, saved.ID)
		if err != nil || len(tags) != 1 || tags[0].Slug != "release" {
			t.Fatalf("tags=%+v error=%v", tags, err)
		}
	}
	tags, err := store.ListTags(ctx, env.db)
	if err != nil || len(tags) != 1 {
		t.Fatalf("terms were duplicated: %+v, %v", tags, err)
	}
}
