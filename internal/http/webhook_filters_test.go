package http

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/pocketpress/pocketpress/internal/store"
)

func TestWebhookFiltersMatchTaxonomyBeforeAndAfterPostEdits(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	oldCat := env.createCategory(t, "Changelog")
	newCat := env.createCategory(t, "News")
	unusedCat := env.createCategory(t, "Other")
	oldTag := env.createTag(t, "Worklyn")
	newTag := env.createTag(t, "PocketPress")
	unusedTag := env.createTag(t, "Internal")
	create := func(name string, categories, tags []string, events ...string) string {
		id, _ := env.createWebhookViaAPI(t, map[string]any{
			"name": name, "url": "https://example.com/webhook", "events": events,
			"category_ids": categories, "tag_ids": tags,
		})
		return id
	}
	const (
		published   = "post.published"
		updated     = "post.updated"
		unpublished = "post.unpublished"
		deleted     = "post.deleted"
	)
	events := []string{published, updated, unpublished, deleted}
	old := create("Old audience", []string{unusedCat, oldCat}, []string{unusedTag, oldTag}, events...)
	new := create("New audience", []string{newCat}, []string{newTag}, events...)
	mixed := create("Never matches both groups", []string{oldCat}, []string{newTag}, events...)
	legacy := create("Unfiltered", nil, nil, events...)
	matchedBoth := create("Tags only", nil, []string{oldTag, newTag}, events...)
	publishOnly := create("Publish only", []string{newCat}, nil, published)

	post := env.createPost(t, map[string]any{
		"title": "Release", "categories": []string{oldCat}, "tags": []string{oldTag},
	})
	id := post["id"].(string)
	patch := func(body map[string]any) {
		t.Helper()
		res := env.do(t, http.MethodPatch, "/api/admin/v1/posts/"+id, body)
		raw, _ := readJSON(t, res)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("post update status = %d, body = %s", res.StatusCode, raw)
		}
	}
	assertEvents := func(webhookID string, want ...string) {
		t.Helper()
		rows, err := store.ListDeliveriesForWebhook(context.Background(), env.db, webhookID, 20, 0)
		if err != nil {
			t.Fatal(err)
		}
		got := make([]string, 0, len(rows))
		for _, row := range rows {
			got = append(got, row.Event)
		}
		// Delivery history is newest first.
		slices.Reverse(got)
		if !slices.Equal(got, want) {
			t.Errorf("webhook %s deliveries = %v, want %v", webhookID, got, want)
		}
	}

	patch(map[string]any{"title": "Draft release"})
	assertEvents(legacy)
	env.mustAction(t, id, "publish", nil)
	assertEvents(old, published)
	assertEvents(new)
	patch(map[string]any{"categories": []string{newCat}, "tags": []string{newTag}})
	assertEvents(old, published, updated)
	assertEvents(new, updated)
	assertEvents(matchedBoth, published, updated)
	assertEvents(mixed)
	assertEvents(publishOnly)
	patch(map[string]any{"title": "Live release"})
	env.mustAction(t, id, "archive", nil)
	env.mustAction(t, id, "publish", nil)
	res := env.do(t, http.MethodDelete, "/api/admin/v1/posts/"+id, nil)
	defer res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete status = %d", res.StatusCode)
	}
	assertEvents(old, published, updated)
	assertEvents(new, updated, updated, unpublished, published, deleted)
	assertEvents(legacy, published, updated, updated, unpublished, published, deleted)
	assertEvents(matchedBoth, published, updated, updated, unpublished, published, deleted)
	assertEvents(mixed)
	assertEvents(publishOnly, published)
}

func TestWebhookFilterValidationAndPartialUpdates(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	category := env.createCategory(t, "News")
	tag := env.createTag(t, "Release")
	body := map[string]any{
		"name": "Filtered", "url": "https://example.com/webhook", "events": []string{"post.published"},
		"category_ids": []string{"unknown"}, "tag_ids": []string{category},
	}
	res := env.do(t, http.MethodPost, "/api/admin/v1/webhooks", body)
	_, payload := readJSON(t, res)
	if res.StatusCode != http.StatusBadRequest || errorCode(t, payload) != "validation_failed" {
		t.Fatalf("invalid filters status = %d, payload = %v", res.StatusCode, payload)
	}
	details := payload["error"].(map[string]any)["details"].(map[string]any)
	if details["category_ids"] == nil || details["tag_ids"] == nil {
		t.Fatalf("missing field validation details: %v", details)
	}
	body["category_ids"] = []string{category, category}
	body["tag_ids"] = []string{tag}
	id, _ := env.createWebhookViaAPI(t, body)
	path := "/api/admin/v1/webhooks/" + id
	patch := func(body map[string]any, categoryIDs, tagIDs []string) {
		t.Helper()
		res := env.do(t, http.MethodPatch, path, body)
		_, payload := readJSON(t, res)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("patch status = %d, payload = %v", res.StatusCode, payload)
		}
		wh := payload["webhook"].(map[string]any)
		for field, want := range map[string][]string{"category_ids": categoryIDs, "tag_ids": tagIDs} {
			values, ok := wh[field].([]any)
			if !ok || len(values) != len(want) {
				t.Fatalf("%s = %v, want %v", field, wh[field], want)
			}
			for i, value := range want {
				if values[i] != value {
					t.Errorf("%s = %v, want %v", field, values, want)
				}
			}
		}
	}
	patch(map[string]any{"active": false}, []string{category}, []string{tag})
	res = env.do(t, http.MethodDelete, "/api/admin/v1/categories/"+category, nil)
	res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete category status = %d", res.StatusCode)
	}
	patch(map[string]any{"name": "Renamed", "category_ids": []string{category}}, []string{category}, []string{tag})
	patch(map[string]any{"category_ids": []string{}}, nil, []string{tag})
	res = env.do(t, http.MethodPost, path+"/test", nil)
	_, payload = readJSON(t, res)
	if res.StatusCode != http.StatusAccepted {
		t.Fatalf("filtered, paused webhook test status = %d, payload = %v", res.StatusCode, payload)
	}
}
