package forms

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/pocketpress/pocketpress/internal/store"
)

func ptr[T any](v T) *T { return &v }

func advancedDefinition() Definition {
	return Definition{Name: "Team event", Steps: []Step{{ID: "details", Title: "Your team", Description: "Team details"}, {ID: "event", Title: "The event"}},
		Fields: []Field{
			{StepID: "details", Key: "team", Label: "Team", Type: "text", Width: "half", HelpText: "Short team name", Placeholder: "Company", Required: true, MinLength: ptr(2), MaxLength: ptr(4)},
			{StepID: "details", Key: "site", Label: "Website", Type: "url", Width: "half"},
			{StepID: "details", Key: "phone", Label: "Phone", Type: "tel", NewRow: true, Width: "third"},
			{StepID: "event", Key: "day", Label: "Date", Type: "date", Required: true},
			{StepID: "event", Key: "size", Label: "Size", Type: "number", Min: ptr(0.0), Max: ptr(10.5)},
			{StepID: "event", Key: "attend", Label: "Attend?", Type: "radio", Required: true, Options: []string{"Yes", "No"}},
		}}
}

func TestAdvancedFormHistoricSnapshot(t *testing.T) {
	s, ctx := testService(t), t.Context()
	in := advancedDefinition()
	f, err := s.Create(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Publish(ctx, f.ID)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := s.GetPublic(ctx, "team-event")
	if err != nil || !reflect.DeepEqual(pub.Fields, in.Fields) || !reflect.DeepEqual(pub.Steps, in.Steps) {
		t.Fatalf("public metadata lost: %+v %v", pub, err)
	}
	values := answers(t, `{"team":"🦊🪶","site":"https://company.example/path?q=a","phone":"+49 (0)89 123 ext.4","day":"2024-02-29","size":10.5,"attend":"Yes"}`)
	_, err = s.Submit(ctx, pub.Slug, values)
	if err != nil {
		t.Fatal(err)
	}
	in.Steps[0].Description = "New description"
	in.Fields[0].Width = "full"
	in.Fields[0].MaxLength = ptr(3)
	if _, err := s.Update(ctx, f.ID, in); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Publish(ctx, f.ID); err != nil {
		t.Fatal(err)
	}
	list, err := s.ListSubmissions(ctx, f.ID, 1, 10)
	if err != nil || len(list.Submissions) != 1 || !reflect.DeepEqual(list.Submissions[0].Schema, pub) {
		t.Fatalf("historic snapshot = %+v %v", list, err)
	}
}

func TestAdvancedFormDefinitionsAndSteps(t *testing.T) {
	for _, tc := range []struct {
		name, key string
		mutate    func(*Definition)
	}{
		{"duplicate step", "steps.1.id", func(d *Definition) { d.Steps[1].ID = d.Steps[0].ID }},
		{"bad step id", "steps.0.id", func(d *Definition) { d.Steps[0].ID = "page-1" }},
		{"too many steps", "steps", func(d *Definition) { d.Steps = make([]Step, maxSteps+1) }},
		{"unknown step", "fields.0.step_id", func(d *Definition) { d.Fields[0].StepID = "elsewhere" }},
		{"unassigned field", "fields.0.step_id", func(d *Definition) { d.Fields[0].StepID = "" }},
		{"dangling step", "fields.0.step_id", func(d *Definition) { d.Steps = nil }},
		{"bad width", "fields.0.width", func(d *Definition) { d.Fields[0].Width = "quarter" }},
		{"bounds on text", "fields.0.min", func(d *Definition) { d.Fields[0].Min = ptr(0.0) }},
		{"length on number", "fields.4.max_length", func(d *Definition) { d.Fields[4].MaxLength = ptr(5) }},
		{"bad lengths", "fields.0.min_length", func(d *Definition) { d.Fields[0].MinLength = ptr(-2) }},
		{"length inversion", "fields.0.max_length", func(d *Definition) { d.Fields[0].MaxLength = ptr(1) }},
		{"bound inversion", "fields.4.max", func(d *Definition) { d.Fields[4].Max = ptr(-1.0) }},
		{"nonfinite bound", "fields.4.min", func(d *Definition) { d.Fields[4].Min = ptr(math.Inf(-1)) }},
		{"placeholder", "fields.0.placeholder", func(d *Definition) { d.Fields[0].Placeholder = strings.Repeat("x", 201) }},
		{"help", "fields.0.help_text", func(d *Definition) { d.Fields[0].HelpText = strings.Repeat("x", 501) }},
		{"radio options", "fields.5.options", func(d *Definition) { d.Fields[5].Options = []string{"A", "A"} }},
		{"provider", "captcha_provider", func(d *Definition) { d.CaptchaProvider = "other" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := advancedDefinition()
			tc.mutate(&d)
			_, err := normalizeDefinition(d, "", false)
			assertField(t, err, tc.key)
		})
	}
	d := advancedDefinition()
	d.Steps = append(d.Steps, Step{ID: "pending"})
	if _, err := normalizeDefinition(d, "", false); err != nil {
		t.Fatal(err)
	}
	_, err := normalizeDefinition(d, "", true)
	assertField(t, err, "steps.2.title")
	assertField(t, err, "steps.2.fields")
}

func TestAdvancedFormPublicValues(t *testing.T) {
	s, ctx := testService(t), t.Context()
	form, err := s.Create(ctx, advancedDefinition())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Publish(ctx, form.ID); err != nil {
		t.Fatal(err)
	}
	valid := answers(t, `{"team":"😀😀","day":"2024-02-29","attend":"No","size":0}`)
	for _, tc := range []struct{ key, raw string }{
		{"team", `"😀"`}, {"team", `"😀😀😀😀😀"`}, {"day", `"2025-02-29"`}, {"day", `"0000-01-01"`}, {"day", `"2024-2-29"`},
		{"site", `"/relative"`}, {"site", `"mailto:here@example.com"`}, {"site", `"https://"`}, {"phone", `42`}, {"phone", `"` + strings.Repeat("+", 65) + `"`},
		{"size", `-1`}, {"size", `11`}, {"attend", `"Maybe"`}, {"attend", `["Yes"]`},
	} {
		v := make(map[string]json.RawMessage, len(valid)+1)
		for k, x := range valid {
			v[k] = x
		}
		v[tc.key] = json.RawMessage(tc.raw)
		_, err := s.Submit(ctx, form.Draft.Slug, v)
		assertField(t, err, "values."+tc.key)
	}
}

func TestExistingFormSnapshotsWithoutAdvancedFields(t *testing.T) {
	s, ctx := testService(t), t.Context()
	const legacy = `{"name":"Legacy","slug":"legacy","fields":[{"key":"name","label":"Name","type":"text","required":true}],"submit_label":"Submit","success_message":"Thanks"}`
	const when = "2026-01-01T00:00:00.000000000Z"
	if _, err := s.db.ExecContext(ctx, `INSERT INTO forms(id,slug,slug_locked,draft_schema,published_schema,created_at,updated_at,published_at) VALUES('f','legacy',1,?,?,?,?,?)`, legacy, legacy, when, when, when); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO form_submissions(id,form_id,schema_snapshot,field_values,created_at) VALUES('s','f',?,'{"name":"Existing"}',?)`, legacy, when); err != nil {
		t.Fatal(err)
	}
	d, err := s.GetPublic(ctx, "legacy")
	if err != nil || len(d.Steps) != 0 || d.Fields[0].Width != "" || d.Fields[0].MinLength != nil {
		t.Fatalf("legacy definition failed: %+v %v", d, err)
	}
	ret, err := s.Submit(ctx, "legacy", answers(t, `{"name":"Current"}`))
	if err != nil || string(ret.Values["name"]) != "\"Current\"" {
		t.Fatalf("legacy public submit: %+v %v", ret, err)
	}
	entries, err := s.ListSubmissions(ctx, "f", 1, 10)
	if err != nil || len(entries.Submissions) != 2 || !reflect.DeepEqual(entries.Submissions[1].Schema, d) {
		t.Fatalf("legacy read: %+v %v", entries, err)
	}
}

func TestVerifiedSubmissionChecksCurrentProviderAndOneUse(t *testing.T) {
	s, ctx := testService(t), t.Context()
	d := contactDefinition()
	d.CaptchaProvider = "hcaptcha"
	f, err := s.Create(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Publish(ctx, f.ID, func(id string) bool { return id == "turnstile" })
	assertField(t, err, "captcha_provider")
	enabled := func(string) bool { return true }
	if _, err = s.Publish(ctx, f.ID, enabled); err != nil {
		t.Fatal(err)
	}
	values := answers(t, `{"email":"a@example.com","consent":true}`)
	if _, err := s.Submit(ctx, f.Draft.Slug, values); !errors.Is(err, ErrCaptchaChanged) {
		t.Fatalf("missing provider: %v", err)
	}
	if _, err := s.SubmitVerified(ctx, f.Draft.Slug, values, "turnstile", ""); !errors.Is(err, ErrCaptchaChanged) {
		t.Fatalf("mismatched provider: %v", err)
	}
	digest := sha256.Sum256([]byte("provider-bound synthetic digest"))
	proof := hex.EncodeToString(digest[:])
	if _, err := s.SubmitVerified(ctx, f.Draft.Slug, nil, "hcaptcha", proof); err == nil {
		t.Fatal("accepted invalid values")
	}
	results := make(chan error, 2)
	for range 2 {
		go func() { _, err := s.SubmitVerified(ctx, f.Draft.Slug, values, "hcaptcha", proof); results <- err }()
	}
	a, b := <-results, <-results
	if !(a == nil && errors.Is(b, ErrCaptchaReplay) || b == nil && errors.Is(a, ErrCaptchaReplay)) {
		t.Fatalf("single-use check: %v, %v", a, b)
	}
	d.CaptchaProvider = ""
	if _, err := s.Update(ctx, f.ID, d); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Publish(ctx, f.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SubmitVerified(ctx, f.Draft.Slug, values, "hcaptcha", proof); !errors.Is(err, ErrCaptchaChanged) {
		t.Fatalf("switched off: %v", err)
	}
	if _, err := s.Submit(ctx, f.Draft.Slug, values); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetPublic(ctx, "other"); !errors.Is(err, store.ErrNotFound) {
		t.Fatal(err)
	}
}
