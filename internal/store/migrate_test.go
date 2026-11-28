package store_test

import (
	"context"
	"slices"
	"testing"

	"github.com/pocketpress/pocketpress/internal/store"
)

var migrationOrder = []string{
	"0001_init", "0002_media", "0003_discovery", "0003_fts", "0004_post_search", "0004_webhook_filters", "0005_author_profiles",
	"0005_webhook_filters", "0006_admin_branding", "0006_localization", "0007_draft_review", "0007_pages", "0008_page_discovery", "0008_post_templates",
	"0009_custom_fields", "0009_post_metadata", "0010_agent_credentials", "0011_working_drafts",
	"0012_editorial_reviews", "0013_slug_redirects", "0014_user_invitations", "0015_media_folders", "0016_forms",
	"0017_form_captcha_redemptions", "0018_custom_field_groups_both", "0019_post_noindex",
	"0020_setup_storage",
}

// TestUpAppliesInitMigrationAndIsIdempotent confirms Up applies every
// embedded migration in order on a fresh
// database, and that calling Up again applies nothing.
func TestUpAppliesInitMigrationAndIsIdempotent(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	defer st.Close()

	ctx := context.Background()

	applied, err := store.Up(ctx, st.DB())
	if err != nil {
		t.Fatalf("store.Up() error = %v", err)
	}
	if !slices.Equal(applied, migrationOrder) {
		t.Fatalf("store.Up() applied = %v, want %v", applied, migrationOrder)
	}

	assertTableExists(t, st, "posts")
	assertTableExists(t, st, "media")

	appliedAgain, err := store.Up(ctx, st.DB())
	if err != nil {
		t.Fatalf("store.Up() (second call) error = %v", err)
	}
	if len(appliedAgain) != 0 {
		t.Fatalf("store.Up() (second call) applied = %v, want none", appliedAgain)
	}
}

// TestUpDownUpCycle confirms Down reverts exactly one migration at a time —
// the most recently applied one first — undoing only the schema that
// migration created, and that Up can then be run again cleanly.
func TestUpDownUpCycle(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	defer st.Close()

	ctx := context.Background()

	if _, err := store.Up(ctx, st.DB()); err != nil {
		t.Fatalf("store.Up() error = %v", err)
	}
	assertTableExists(t, st, "posts")
	assertTableExists(t, st, "media")

	for _, version := range slices.Backward(migrationOrder) {
		reverted, err := store.Down(ctx, st.DB())
		if err != nil || reverted != version {
			t.Fatalf("rollback %s: reverted=%q error=%v", version, reverted, err)
		}
		switch version {
		case "0017_form_captcha_redemptions":
			assertTableMissing(t, st, "form_captcha_redemptions")
			assertTableExists(t, st, "form_submissions")
		case "0016_forms":
			assertTableMissing(t, st, "forms")
			assertTableMissing(t, st, "form_submissions")
		case "0015_media_folders":
			assertTableMissing(t, st, "media_folders")
		case "0014_user_invitations":
			assertTableMissing(t, st, "user_invitations")
		case "0013_slug_redirects":
			assertTableMissing(t, st, "slug_redirects")
		case "0012_editorial_reviews":
			assertTableMissing(t, st, "editorial_reviews")
		case "0011_working_drafts":
			assertTableMissing(t, st, "working_drafts")
		case "0005_webhook_filters":
			assertTableExists(t, st, "webhooks")
		case "0004_post_search":
			assertTableMissing(t, st, "posts_fts")
			assertTableExists(t, st, "posts")
		case "0003_discovery":
			assertTableExists(t, st, "media")
			assertTableExists(t, st, "posts")
		case "0002_media":
			assertTableMissing(t, st, "media")
			assertTableExists(t, st, "posts")
		case "0001_init":
			assertTableMissing(t, st, "posts")
		}
	}

	// Down with nothing left applied is a no-op, not an error.
	revertedAgain, err := store.Down(ctx, st.DB())
	if err != nil {
		t.Fatalf("store.Down() (third call) error = %v", err)
	}
	if revertedAgain != "" {
		t.Fatalf("store.Down() (third call) reverted = %q, want \"\"", revertedAgain)
	}

	appliedAgain, err := store.Up(ctx, st.DB())
	if err != nil {
		t.Fatalf("store.Up() (after down) error = %v", err)
	}
	if !slices.Equal(appliedAgain, migrationOrder) {
		t.Fatalf("store.Up() after down applied = %v, want %v", appliedAgain, migrationOrder)
	}
	assertTableExists(t, st, "posts")
	assertTableExists(t, st, "media")
}

func TestWebhookFiltersMigrationPreservesExistingDeliveries(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	db := st.DB()
	if _, err := store.Up(ctx, db); err != nil {
		t.Fatal(err)
	}
	rollbackThrough(t, st, "0005_webhook_filters")
	const timestamp = "2026-11-20T12:00:00Z"
	if _, err := db.ExecContext(ctx, `
		INSERT INTO webhooks (id, name, url, secret_encrypted, events, created_at, updated_at)
		VALUES ('legacy', 'Legacy', 'https://example.com/webhook', 'ciphertext', '["post.updated"]', ?, ?)`, timestamp, timestamp); err != nil {
		t.Fatal(err)
	}
	delivery, err := store.CreateDelivery(ctx, db, store.NewDelivery{
		WebhookID: "legacy", Event: "post.updated", EventID: "evt_legacy", Payload: "{}", Status: store.DeliveryStatusPending,
	})
	if err != nil {
		t.Fatal(err)
	}
	wantUpgrade := migrationOrder[slices.Index(migrationOrder, "0005_webhook_filters"):]
	if applied, err := store.Up(ctx, db); err != nil || !slices.Equal(applied, wantUpgrade) {
		t.Fatalf("upgrade = %v, error = %v", applied, err)
	}
	wh, err := store.GetWebhookByID(ctx, db, "legacy")
	if err != nil || len(wh.Filters.CategoryIDs) != 0 || len(wh.Filters.TagIDs) != 0 ||
		!wh.Active || !slices.Equal(wh.Events, []string{"post.updated"}) || wh.SecretEncrypted != "ciphertext" {
		t.Fatalf("legacy webhook filters or subscription changed: %v", err)
	}
	if got, err := store.GetDeliveryByID(ctx, db, delivery.ID); err != nil || got.EventID != delivery.EventID {
		t.Fatalf("legacy delivery missing after upgrade: %v", err)
	}
}

func rollbackThrough(t *testing.T, st *store.Store, target string) {
	t.Helper()
	for {
		version, err := store.Down(context.Background(), st.DB())
		if err != nil || version == "" {
			t.Fatalf("could not roll back through %s: reverted=%q error=%v", target, version, err)
		}
		if version == target {
			return
		}
	}
}

func assertTableExists(t *testing.T, st *store.Store, name string) {
	t.Helper()

	var got string
	err := st.DB().QueryRow(
		`SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?`, name,
	).Scan(&got)
	if err != nil {
		t.Fatalf("expected table %q to exist: %v", name, err)
	}
}

func assertTableMissing(t *testing.T, st *store.Store, name string) {
	t.Helper()

	var count int
	err := st.DB().QueryRow(
		`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, name,
	).Scan(&count)
	if err != nil {
		t.Fatalf("query sqlite_master for %q: %v", name, err)
	}
	if count != 0 {
		t.Fatalf("expected table %q to not exist, found %d", name, count)
	}
}

func TestMediaFolderMigrationPreservesExistingAssets(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	db := st.DB()
	ctx := t.Context()
	upgrade := func() {
		t.Helper()
		if _, err := store.Up(ctx, db); err != nil {
			t.Fatal(err)
		}
	}
	upgrade()
	rollbackThrough(t, st, "0015_media_folders")
	if _, err := db.ExecContext(ctx, `INSERT INTO media (id, file_key, original_name, mime, size, alt, created_at)
		VALUES ('asset', '2026/01/asset.jpg', 'hero.jpg', 'image/jpeg', 123, 'Team photo', '2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	checkRoot := func() {
		t.Helper()
		items, err := store.ListMedia(ctx, db, store.MediaFilter{FolderID: new("")}, 10, 0)
		if err != nil || len(items) != 1 || items[0].ID != "asset" || items[0].FolderID != "" ||
			items[0].FileKey != "2026/01/asset.jpg" || items[0].Alt != "Team photo" {
			t.Fatalf("root assets after upgrade: %+v, error=%v", items, err)
		}
	}
	upgrade()
	checkRoot()
	if _, err := db.ExecContext(ctx, `INSERT INTO media_folders (id, name, name_key, parent_id) VALUES
		('one', 'Campaigns', 'campaigns', NULL), ('two', 'Archive', 'archive', NULL),
		('child1', 'Banners', 'banners', 'one'), ('child2', 'Banners', 'banners', 'two');
		UPDATE media SET folder_id = 'child1' WHERE id = 'asset';`); err != nil {
		t.Fatal(err)
	}
	rollbackThrough(t, st, "0015_media_folders")
	upgrade()
	checkRoot()
}

func TestCustomFieldScopeMigrationPreservesGroups(t *testing.T) {
	ctx := t.Context()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	db := st.DB()
	if _, err := store.Up(ctx, db); err != nil {
		t.Fatal(err)
	}
	rollbackThrough(t, st, "0018_custom_field_groups_both")
	if _, err := db.ExecContext(ctx, `INSERT INTO custom_field_groups (id, name, kind, fields)
		VALUES ('legacy', 'Legacy', 'page', '[{"key":"headline","label":"Headline","type":"text"}]')`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Up(ctx, db); err != nil {
		t.Fatal(err)
	}
	groups, err := store.ListCustomFieldGroups(ctx, db, "page")
	if err != nil || len(groups) != 1 || groups[0].ID != "legacy" || groups[0].Fields[0].Key != "headline" {
		t.Fatalf("legacy groups: %+v, error=%v", groups, err)
	}
	group := groups[0]
	group.Kind = store.CustomFieldGroupKindBoth
	if _, err := store.SaveCustomFieldGroup(ctx, db, group); err != nil {
		t.Fatal(err)
	}
	rollbackThrough(t, st, "0019_post_noindex")
	if _, err := store.Down(ctx, db); err == nil {
		t.Fatal("downgrade should not discard a shared group")
	}
	groups, err = store.ListCustomFieldGroups(ctx, db, "post")
	if err != nil || len(groups) != 1 || groups[0].Kind != store.CustomFieldGroupKindBoth {
		t.Fatalf("shared group after rejected downgrade: %+v, error=%v", groups, err)
	}
}
