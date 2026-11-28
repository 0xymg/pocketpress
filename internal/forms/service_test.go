package forms

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/pocketpress/pocketpress/internal/store"
)

func testService(t *testing.T) *Service {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if _, err := store.Up(t.Context(), st.DB()); err != nil {
		t.Fatal(err)
	}
	return NewService(st.DB())
}

func contactDefinition() Definition {
	return Definition{Name: "Contact sales", Fields: []Field{
		{Key: "email", Label: "Work email", Type: "email", Required: true},
		{Key: "seats", Label: "Seats", Type: "number"},
		{Key: "plan", Label: "Plan", Type: "select", Options: []string{"Indie", "Studio"}},
		{Key: "consent", Label: "I agree", Type: "checkbox", Required: true},
		{Key: "notes", Label: "Notes", Type: "textarea"},
		{Key: "name", Label: "Contact name", Type: "text"},
	}}
}

func answers(t *testing.T, data string) map[string]json.RawMessage {
	t.Helper()
	var out map[string]json.RawMessage
	if err := json.Unmarshal([]byte(data), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func assertField(t *testing.T, err error, key string) {
	t.Helper()
	var v *ValidationError
	if !errors.As(err, &v) || v.Fields[key] == "" {
		t.Fatalf("expected validation for %q, got %+v", key, err)
	}
}

func TestFormLifecycleAndResponseSnapshots(t *testing.T) {
	s, ctx := testService(t), t.Context()
	form, err := s.Create(ctx, Input{Name: "İletişim"})
	if err != nil || form.Draft.Slug != "iletisim" || form.Draft.Fields == nil || form.Draft.SubmitLabel != "Submit" || form.Published != nil {
		t.Fatalf("initial draft: %+v, %v", form, err)
	}
	if _, err := s.GetPublic(ctx, "iletisim"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("draft visible: %v", err)
	}
	if _, err := s.Submit(ctx, "iletisim", nil); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("draft accepts: %v", err)
	}
	_, err = s.Publish(ctx, form.ID)
	assertField(t, err, "fields")
	if _, err := s.Create(ctx, Input{Name: "iletisim"}); !errors.Is(err, ErrSlugTaken) {
		t.Fatalf("duplicate slug not rejected: %v", err)
	}
	in := contactDefinition()
	in.Slug = "contact-us"
	in.SubmitLabel = "Get in touch"
	if _, err = s.Update(ctx, form.ID, in); err != nil {
		t.Fatal(err)
	}
	other, err := s.Create(ctx, Input{Name: "Contact us two", Slug: "iletisim"})
	if err != nil {
		t.Fatalf("old unpublished slug still reserved: %v", err)
	}
	if err := s.Delete(ctx, other.ID); err != nil {
		t.Fatal(err)
	}
	first, err := s.Publish(ctx, form.ID)
	if err != nil || first.PublishedAt == nil || !first.SlugLocked || first.Published.SubmitLabel != "Get in touch" {
		t.Fatalf("publication = %+v %v", first, err)
	}
	in.Fields[0].Label = "Personal email"
	in.SuccessMessage = "Saved v2"
	updated, err := s.Update(ctx, form.ID, in)
	if err != nil || updated.Published.Fields[0].Label != "Work email" || updated.Draft.Fields[0].Label != "Personal email" {
		t.Fatalf("isolation: %+v %v", updated, err)
	}
	public, err := s.GetPublic(ctx, in.Slug)
	if err != nil || public.Fields[0].Label != "Work email" || public.SuccessMessage == "Saved v2" {
		t.Fatalf("public draft leak: %+v %v", public, err)
	}
	firstSubmission, err := s.Submit(ctx, in.Slug, answers(t, `{"email":" team@example.com ","seats":0,"plan":"Studio","consent":true,"notes":" ","name":null}`))
	if err != nil || string(firstSubmission.Values["seats"]) != "0" || string(firstSubmission.Values["email"]) != `"team@example.com"` || len(firstSubmission.Values) != 4 {
		t.Fatalf("normalized submission %+v %v", firstSubmission, err)
	}
	if _, err := s.Publish(ctx, form.ID); err != nil {
		t.Fatal(err)
	}
	secondSubmission, err := s.Submit(ctx, in.Slug, answers(t, `{"email":"new@example.com","consent":true}`))
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.ListSubmissions(ctx, form.ID, 1, 1)
	if err != nil || len(r.Submissions) != 1 || r.TotalItems != 2 || r.Submissions[0].ID != secondSubmission.ID || r.Submissions[0].Schema.Fields[0].Label != "Personal email" || r.Submissions[0].Schema.SuccessMessage != "Saved v2" {
		t.Fatalf("page 1 %+v %v", r, err)
	}
	r, err = s.ListSubmissions(ctx, form.ID, 2, 1)
	if err != nil || len(r.Submissions) != 1 || !reflect.DeepEqual(r.Submissions[0], firstSubmission) {
		t.Fatalf("historic schema changed %+v %+v %v", r, firstSubmission, err)
	}
	offline, err := s.Unpublish(ctx, form.ID)
	if err != nil || offline.Published != nil || offline.PublishedAt != nil || !offline.SlugLocked {
		t.Fatalf("unpublish: %+v %v", offline, err)
	}
	if _, err := s.GetPublic(ctx, in.Slug); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("offline visible: %v", err)
	}
	if _, err := s.Submit(ctx, in.Slug, nil); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("offline accepted a submission: %v", err)
	}
	in.Slug = "new-slug"
	_, err = s.Update(ctx, form.ID, in)
	assertField(t, err, "slug")
	if err := s.Delete(ctx, form.ID); !errors.Is(err, ErrHasSubmissions) {
		t.Fatalf("deleted responses: %v", err)
	}
	list, err := s.List(ctx)
	if err != nil || len(list) != 1 || list[0].SubmissionCount != 2 || list[0].Draft.Slug != "contact-us" {
		t.Fatalf("list: %+v %v", list, err)
	}
}

func TestFormValidationUsesPublishedTypes(t *testing.T) {
	s, ctx := testService(t), t.Context()
	f, err := s.Create(ctx, contactDefinition())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Publish(ctx, f.ID); err != nil {
		t.Fatal(err)
	}
	slug := f.Draft.Slug
	for _, tc := range []struct{ value, key string }{
		{`{"consent":true}`, "email"},
		{`{"email":"Name <a@example.com>","consent":true}`, "email"},
		{`{"email":"a@example.com","consent":false}`, "consent"},
		{`{"email":"a@example.com","consent":"yes"}`, "consent"},
		{`{"email":"a@example.com","consent":true,"plan":"Other"}`, "plan"},
		{`{"email":"a@example.com","consent":true,"seats":"12"}`, "seats"},
		{`{"email":"a@example.com","consent":true,"seats":1e1000}`, "seats"},
		{`{"email":"a@example.com","consent":true,"more":"extra"}`, "more"},
		{`{"email":"a@example.com","consent":true,"name":[]}`, "name"},
		{`{"email":"a@example.com","consent":true,"name":"` + strings.Repeat("ü", 501) + `"}`, "name"},
		{`{"email":"a@example.com","consent":true,"notes":"` + strings.Repeat("a", 5001) + `"}`, "notes"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			_, err := s.Submit(ctx, slug, answers(t, tc.value))
			assertField(t, err, "values."+tc.key)
		})
	}
	_, err = s.Submit(ctx, slug, answers(t, `{"notes":"`+strings.Repeat("x", maxValuesSize)+`"}`))
	assertField(t, err, "values")
	page, err := s.ListSubmissions(ctx, f.ID, 1, 999)
	if err != nil || page.TotalItems != 0 || page.PerPage != 100 || page.Submissions == nil {
		t.Fatalf("bad submissions persisted %+v %v", page, err)
	}
	if _, err := s.ListSubmissions(ctx, "unknown", 1, 20); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("unknown form list: %v", err)
	}
}

func TestFormDraftAllowsIncompleteFields(t *testing.T) {
	s, ctx := testService(t), t.Context()
	in := Input{Name: "Incomplete", Fields: []Field{{Type: "select"}}}
	f, err := s.Create(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Publish(ctx, f.ID)
	for _, key := range []string{"key", "label", "options"} {
		assertField(t, err, "fields.0."+key)
	}
	for _, tc := range []struct {
		fields []Field
		key    string
	}{
		{[]Field{{Type: "other"}}, "fields.0.type"},
		{[]Field{{Key: "bad.key", Type: "text"}}, "fields.0.key"},
		{[]Field{{Key: "email", Type: "text"}, {Key: "email", Type: "text"}}, "fields.1.key"},
		{[]Field{{Type: "select", Options: []string{"Green", " Green "}}}, "fields.0.options"},
		{make([]Field, maxFields+1), "fields"},
	} {
		in.Fields = tc.fields
		_, err := s.Update(ctx, f.ID, in)
		assertField(t, err, tc.key)
	}
	if err := s.Delete(ctx, f.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, f.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("delete failed %v", err)
	}
}

func TestFormSubmissionAndUnpublishRace(t *testing.T) {
	s, ctx := testService(t), context.Background()
	f, err := s.Create(ctx, Input{Name: "Poll", Fields: []Field{{Type: "checkbox", Key: "agree", Label: "Agree"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Publish(ctx, f.ID); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	unpublished := make(chan error, 1)
	wg.Add(1)
	go func() { defer wg.Done(); _, err := s.Unpublish(ctx, f.ID); unpublished <- err }()
	const n = 8
	results := make(chan error, n)
	for range n {
		wg.Add(1)
		go func() { defer wg.Done(); _, err := s.Submit(ctx, "poll", nil); results <- err }()
	}
	wg.Wait()
	if err := <-unpublished; err != nil {
		t.Fatal(err)
	}
	close(results)
	written := 0
	for err := range results {
		if err == nil {
			written++
		} else if !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("unexpected result: %v", err)
		}
	}
	page, err := s.ListSubmissions(ctx, f.ID, 1, 100)
	if err != nil || page.TotalItems != written {
		t.Fatalf("partial race result: %+v %v", page, err)
	}
	if _, err := s.Submit(ctx, "poll", nil); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("offline form accepted after worker finished: %v", err)
	}
}

func TestDeleteSubmissionScopedToForm(t *testing.T) {
	s, ctx := testService(t), t.Context()
	d := Input{Name: "Waitlist", Fields: []Field{{Key: "email", Label: "Email", Type: "email"}}}
	first, err := s.Create(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	d.Name = "Other"
	second, err := s.Create(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Publish(ctx, first.ID); err != nil {
		t.Fatal(err)
	}
	sub, err := s.Submit(ctx, first.Draft.Slug, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteSubmission(ctx, second.ID, sub.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("removed another form's submission: %v", err)
	}
	if err := s.Delete(ctx, first.ID); !errors.Is(err, ErrHasSubmissions) {
		t.Fatalf("nonempty delete after wrong form ID: %v", err)
	}
	if err := s.DeleteSubmission(ctx, first.ID, sub.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteSubmission(ctx, first.ID, sub.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("deleted twice: %v", err)
	}
	if err := s.Delete(ctx, first.ID); err != nil {
		t.Fatalf("could not delete empty form: %v", err)
	}
}
