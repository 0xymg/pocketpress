package content

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/pocketpress/pocketpress/internal/store"
)

func TestImportedAndCopiedDraftsUseCurrentCustomFieldDefaults(t *testing.T) {
	ctx := context.Background()
	env := newServiceEnv(t)
	group := store.CustomFieldGroup{Name: "Presentation", Kind: store.PostKindPost, Fields: []store.CustomField{
		{Key: "headline", Label: "Headline", Type: "text", Default: json.RawMessage(`"Default"`)},
	}}
	group, err := env.svc.SaveCustomFieldGroup(ctx, group)
	if err != nil {
		t.Fatal(err)
	}
	source, err := env.svc.CreatePost(ctx, PostCreateInput{
		Title: "Original", CurrentUserID: env.authorID, CustomFields: CustomFields{"headline": json.RawMessage(`"Original headline"`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	page, err := env.svc.CreatePost(ctx, PostCreateInput{Kind: store.PostKindPage, Title: "Original page", CurrentUserID: env.authorID})
	if err != nil {
		t.Fatal(err)
	}
	group.Fields = append(group.Fields, store.CustomField{Key: "quantity", Label: "Quantity", Type: "number", Default: json.RawMessage(`0`)})
	if _, err := env.svc.SaveCustomFieldGroup(ctx, group); err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.SaveCustomFieldGroup(ctx, store.CustomFieldGroup{Name: "Pages", Kind: store.PostKindPage, Fields: []store.CustomField{
		{Key: "show_menu", Label: "Show menu", Type: "boolean", Default: json.RawMessage(`false`)},
	}}); err != nil {
		t.Fatal(err)
	}

	check := func(id, want string) {
		t.Helper()
		if got := env.row(t, id).CustomFields; got != want {
			t.Fatalf("draft %s custom fields %s, want %s", id, got, want)
		}
		history, err := env.svc.ListPostRevisions(ctx, id)
		if err != nil || len(history) != 1 {
			t.Fatalf("first revision for %s: %v, %v", id, history, err)
		}
		revision, err := env.svc.GetPostRevision(ctx, id, history[0].ID)
		if err != nil || revision.CustomFields != want {
			t.Fatalf("first revision custom fields %s, want %s, error %v", revision.CustomFields, want, err)
		}
	}

	markdown, err := env.svc.ImportMarkdown(ctx, importFixture(), env.authorID)
	if err != nil {
		t.Fatal(err)
	}
	check(markdown.Row.ID, `{"headline":"Default","quantity":0}`)
	batch, err := env.svc.ImportExportDrafts(ctx, []ExportImportPost{bulkPost("imported")}, env.authorID)
	if err != nil || len(batch) != 1 {
		t.Fatalf("imported drafts %v, error %v", batch, err)
	}
	check(batch[0].ID, `{"headline":"Default","quantity":0}`)
	copy, err := env.svc.DuplicatePost(ctx, source.Row.ID, env.authorID)
	if err != nil {
		t.Fatal(err)
	}
	check(copy.Row.ID, `{"headline":"Original headline","quantity":0}`)
	pageCopy, err := env.svc.DuplicatePost(ctx, page.Row.ID, env.authorID)
	if err != nil {
		t.Fatal(err)
	}
	check(pageCopy.Row.ID, `{"show_menu":false}`)
	check(source.Row.ID, `{"headline":"Original headline"}`)
}
