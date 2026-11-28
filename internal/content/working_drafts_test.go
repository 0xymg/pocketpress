package content

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/pocketpress/pocketpress/internal/store"
)

func TestWorkingDraftPreservesLiveEntryUntilPromotion(t *testing.T) {
	for _, kind := range []string{store.PostKindPost, store.PostKindPage} {
		t.Run(kind, func(t *testing.T) {
			ctx, e := t.Context(), newServiceEnv(t)
			entry, err := e.svc.CreatePost(ctx, PostCreateInput{Kind: kind, Title: "Live version", CurrentUserID: e.authorID})
			if err != nil {
				t.Fatal(err)
			}
			id := entry.Row.ID
			if _, err := e.svc.SaveWorkingDraft(ctx, id, PostUpdateInput{CurrentUserID: e.authorID}); err == nil {
				t.Fatal("working draft allowed for unpublished entry")
			}
			live, err := e.svc.PublishPost(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			_, err = e.svc.SaveCustomFieldGroup(ctx, store.CustomFieldGroup{Kind: kind, Name: "Campaign", Fields: []store.CustomField{
				{Key: "hero", Label: "Hero image", Type: "media", Required: true},
			}})
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"cover", "open-graph", "hero"} {
				_, err := store.CreateMedia(ctx, e.db, store.NewMedia{ID: name, FileKey: name + ".png", OriginalName: name + ".png", Mime: "image/png", Storage: "local"})
				if err != nil {
					t.Fatal(err)
				}
			}
			title, slug, excerpt, html, document := "Revised version", "new-slug", "New excerpt", "<p>Edited body</p>", `{"test":true}`
			seo, desc, canonical, cover, og := "SEO title", "Description", "https://example.test/new", "cover", "open-graph"
			patch := PostUpdateInput{Title: &title, Slug: &slug, Excerpt: &excerpt, ContentHTML: &html, ContentJSON: &document,
				SEOTitle: &seo, SEODescription: &desc, CanonicalURL: &canonical, CoverImage: &cover, OGImage: &og, CurrentUserID: e.authorID}
			if kind == store.PostKindPost {
				category, err := e.svc.CreateCategory(ctx, CategoryInput{Name: "Campaign"})
				if err != nil {
					t.Fatal(err)
				}
				tag, err := e.svc.CreateTag(ctx, TagInput{Name: "Update"})
				if err != nil {
					t.Fatal(err)
				}
				cats, tags, featured := []string{category.ID}, []string{tag.ID}, true
				patch.CategoryIDs, patch.TagIDs, patch.Featured = &cats, &tags, &featured
			}
			draft, err := e.svc.SaveWorkingDraft(ctx, id, patch, "")
			if err != nil {
				t.Fatal(err)
			}
			if err := e.svc.DiscardWorkingDraft(ctx, id, "outdated"); !errors.Is(err, ErrWorkingDraftConflict) {
				t.Fatalf("stale discard = %v", err)
			}
			if _, err := e.svc.SaveWorkingDraft(ctx, id, patch, ""); !errors.Is(err, ErrWorkingDraftConflict) {
				t.Fatalf("duplicate create = %v", err)
			}
			when := time.Now().Add(time.Hour)
			if _, err := e.svc.ScheduleWorkingDraft(ctx, id, when); err == nil {
				t.Fatal("scheduled without required hero")
			}
			if _, err := e.svc.PublishWorkingDraft(ctx, id, e.authorID); err == nil {
				t.Fatal("published without required hero")
			}
			firstVersion := draft.UpdatedAt.Format(time.RFC3339Nano)
			draft, err = e.svc.SaveWorkingDraft(ctx, id, PostUpdateInput{CustomFields: CustomFields{"hero": json.RawMessage(`"hero"`)}, CurrentUserID: e.authorID}, firstVersion)
			if err != nil {
				t.Fatal(err)
			}
			for _, mediaID := range []string{cover, og, "hero"} {
				used, err := store.MediaInUse(ctx, e.db, mediaID)
				if err != nil || !used {
					t.Fatalf("draft %s media usage = %t, %v", mediaID, used, err)
				}
			}
			reloaded, err := NewService(e.db, nil).GetWorkingDraft(ctx, id)
			if err != nil || reloaded.ID != draft.ID || reloaded.Post.Row.ContentJSON != document || reloaded.Post.PublicCustomFields["hero"] == nil || reloaded.Post.PublicCustomFields["hero"].(*store.Media).ID != "hero" {
				t.Fatalf("restored draft: %+v, %v", reloaded, err)
			}
			public, err := e.svc.GetPublicContentBySlug(ctx, "live-version", kind)
			if err != nil || public.Row.Title != "Live version" || public.Row.CoverImage != "" || len(e.events.updated) != 0 {
				t.Fatalf("live content changed while drafting: %+v, %v", public, err)
			}
			if _, err := e.svc.GetPublicContentBySlug(ctx, slug, kind); !errors.Is(err, store.ErrNotFound) {
				t.Fatalf("draft slug visible: %v", err)
			}
			if _, err := e.svc.ScheduleWorkingDraft(ctx, id, when, firstVersion); !errors.Is(err, ErrWorkingDraftConflict) {
				t.Fatalf("stale schedule = %v", err)
			}
			scheduled, err := e.svc.ScheduleWorkingDraft(ctx, id, when, draft.UpdatedAt.Format(time.RFC3339Nano))
			if err != nil || scheduled.ScheduledFor == nil || !scheduled.ScheduledFor.Equal(when) {
				t.Fatalf("schedule: %+v, %v", scheduled, err)
			}
			// Advancing the worker clock leaves the real wall clock untouched.
			early, err := e.svc.PromoteScheduledPosts(ctx, when.Add(-time.Nanosecond))
			if err != nil || len(early) != 0 {
				t.Fatalf("early worker: %v %v", early, err)
			}
			promoted, err := e.svc.PromoteScheduledPosts(ctx, when)
			if err != nil || len(promoted) != 1 {
				t.Fatalf("promotion: %v %v", promoted, err)
			}
			p := promoted[0]
			if p.Row.ID != id || p.Row.Slug != slug || p.Row.Title != title || p.Row.Excerpt != excerpt || p.Row.ContentText != "Edited body" ||
				p.Row.SEODescription != desc || p.Row.SEOTitle != seo || p.Row.CanonicalURL != canonical || p.CoverImage.ID != cover || p.OGImage.ID != og ||
				!p.Row.PublishedAt.Equal(*live.Row.PublishedAt) || len(e.events.updated) != 1 || len(e.events.published) != 1 {
				t.Fatalf("promoted entry: %+v", p)
			}
			if kind == store.PostKindPost && (len(p.Categories) != 1 || len(p.Tags) != 1 || !p.Row.Featured) {
				t.Fatalf("post metadata: %+v", p)
			}
			if _, err := e.svc.GetWorkingDraft(ctx, id); !errors.Is(err, store.ErrNotFound) {
				t.Fatalf("promoted draft retained: %v", err)
			}
			if again, err := e.svc.PromoteScheduledPosts(ctx, when); err != nil || len(again) != 0 {
				t.Fatalf("second worker: %v %v", again, err)
			}
		})
	}
}

func TestWorkingDraftHandlesCompetingEdits(t *testing.T) {
	ctx, e := t.Context(), newServiceEnv(t)
	id := e.newPost(t, "Published")
	if _, err := e.svc.PublishPost(ctx, id); err != nil {
		t.Fatal(err)
	}
	title := "Pending"
	patch := PostUpdateInput{Title: &title, CurrentUserID: e.authorID}
	first, err := e.svc.SaveWorkingDraft(ctx, id, patch)
	if err != nil {
		t.Fatal(err)
	}
	when := time.Now().Add(time.Hour)
	scheduled, err := e.svc.ScheduleWorkingDraft(ctx, id, when)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.PublishWorkingDraft(ctx, id, e.authorID, first.UpdatedAt.Format(time.RFC3339Nano)); !errors.Is(err, ErrWorkingDraftConflict) {
		t.Fatalf("stale publish = %v", err)
	}
	saved, err := e.svc.SaveWorkingDraft(ctx, id, patch, scheduled.UpdatedAt.Format(time.RFC3339Nano))
	if err != nil || saved.ScheduledFor != nil {
		t.Fatalf("edit must unschedule: %+v %v", saved, err)
	}
	if promoted, err := e.svc.PromoteScheduledPosts(ctx, when); err != nil || len(promoted) != 0 {
		t.Fatalf("superseded schedule fired: %v %v", promoted, err)
	}
	otherTitle := "Integration edit"
	if _, err := e.svc.UpdatePost(ctx, id, PostUpdateInput{Title: &otherTitle, CurrentUserID: e.authorID}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.PublishWorkingDraft(ctx, id, e.authorID); err == nil {
		t.Fatal("overwrote competing live update")
	}
	if _, err := e.svc.GetWorkingDraft(ctx, id); err != nil {
		t.Fatal("conflicting draft lost", err)
	}
	if live, err := e.svc.GetPost(ctx, id); err != nil || live.Row.Title != otherTitle {
		t.Fatalf("live update lost: %v %v", live, err)
	}
	if err := e.svc.DiscardWorkingDraft(ctx, id, saved.UpdatedAt.Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	replacement, err := e.svc.SaveWorkingDraft(ctx, id, patch, "")
	if err != nil || replacement.ID == first.ID {
		t.Fatalf("new draft generation: %v %v", replacement.ID, err)
	}
	if _, err := e.svc.PublishWorkingDraft(ctx, id, e.authorID); err != nil {
		t.Fatal(err)
	}
}

func TestWorkingDraftRevalidatesSlugBeforePublishing(t *testing.T) {
	ctx, e := t.Context(), newServiceEnv(t)
	id := e.newPost(t, "Original")
	if _, err := e.svc.PublishPost(ctx, id); err != nil {
		t.Fatal(err)
	}
	slug := "reserved-after-save"
	if _, err := e.svc.SaveWorkingDraft(ctx, id, PostUpdateInput{Slug: &slug, CurrentUserID: e.authorID}); err != nil {
		t.Fatal(err)
	}
	e.newPost(t, "Reserved after save")
	if _, err := e.svc.PublishWorkingDraft(ctx, id, e.authorID); err == nil {
		t.Fatal("slug conflict did not abort publication")
	}
	if e.row(t, id).Slug != "original" {
		t.Fatal("live slug changed")
	}
	if _, err := e.svc.GetWorkingDraft(ctx, id); err != nil {
		t.Fatalf("lost draft after rejected publication: %v", err)
	}
}
