package content

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/pocketpress/pocketpress/internal/store"
)

// A WorkingDraft belongs to one published entry. ID distinguishes the current
// draft from a discarded/published draft of the same entry (including for signed previews).
type WorkingDraft struct {
	ID           string
	Post         Post
	UpdatedAt    time.Time
	ScheduledFor *time.Time
}

var ErrWorkingDraftConflict = errors.New("the working draft changed; reload before continuing")

type draftSnapshot struct {
	Row        store.Post
	Categories []string
	Tags       []string
}

type savedWorkingDraft struct {
	ID           string
	Snapshot     draftSnapshot
	BaseHash     []byte
	EditorID     string
	UpdatedAt    time.Time
	ScheduledFor *time.Time
}

func readWorkingDraft(ctx context.Context, db store.DBTX, id string) (savedWorkingDraft, error) {
	var d savedWorkingDraft
	var data []byte
	var updated string
	var scheduled sql.NullString
	err := db.QueryRowContext(ctx, `SELECT id, snapshot, base_hash, editor_id, updated_at, scheduled_for
		FROM working_drafts WHERE post_id = ?`, id).Scan(&d.ID, &data, &d.BaseHash, &d.EditorID, &updated, &scheduled)
	if errors.Is(err, sql.ErrNoRows) {
		return d, store.ErrNotFound
	}
	if err != nil {
		return d, err
	}
	if err = json.Unmarshal(data, &d.Snapshot); err != nil {
		return d, err
	}
	d.UpdatedAt, err = time.Parse(time.RFC3339Nano, updated)
	if err != nil {
		return d, err
	}
	if scheduled.Valid {
		when, err := time.Parse(time.RFC3339Nano, scheduled.String)
		if err != nil {
			return d, err
		}
		d.ScheduledFor = &when
	}
	return d, nil
}

// A version of "" means the caller observed no draft. Omitting the condition
// allows partial field updates to merge with the current version in the transaction.
func (d savedWorkingDraft) checkVersion(expected []string) error {
	if len(expected) == 0 {
		return nil
	}
	version := ""
	if d.ID != "" {
		version = d.UpdatedAt.Format(time.RFC3339Nano)
	}
	if expected[0] != version {
		return ErrWorkingDraftConflict
	}
	return nil
}

func currentSnapshot(ctx context.Context, db store.DBTX, id string) (draftSnapshot, *PostTaxonomy, error) {
	var snap draftSnapshot
	row, err := store.GetPostByID(ctx, db, id)
	if err != nil {
		return snap, nil, err
	}
	if row.Status != store.PostStatusPublished {
		return snap, nil, &ValidationError{Fields: map[string]string{"status": "A working draft requires a published entry."}}
	}
	cats, err := store.GetPostCategories(ctx, db, id)
	if err != nil {
		return snap, nil, err
	}
	tags, err := store.GetPostTags(ctx, db, id)
	if err != nil {
		return snap, nil, err
	}
	return draftSnapshot{Row: row, Categories: categoryIDs(cats), Tags: tagIDs(tags)}, &PostTaxonomy{Slug: row.Slug, Categories: cats, Tags: tags}, nil
}

func (snap draftSnapshot) fingerprint() ([]byte, error) {
	// Only content differences matter. A no-op write or renaming a category
	// (and thereby changing its sort order) does not invalidate pending edits.
	snap.Row.UpdatedAt = time.Time{}
	// Defaults supplied by the merged schema are equivalent to absent legacy fields.
	if snap.Row.Locale == "en" {
		snap.Row.Locale = ""
	}
	if snap.Row.Metadata == "{}" {
		snap.Row.Metadata = ""
	}
	if snap.Row.ReviewStatus == store.ReviewStatusNone {
		snap.Row.ReviewStatus = ""
	}
	snap.Categories = slices.Clone(snap.Categories)
	snap.Tags = slices.Clone(snap.Tags)
	slices.Sort(snap.Categories)
	slices.Sort(snap.Tags)
	data, err := json.Marshal(snap)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	return sum[:], nil
}

func draftTerms[T any](ctx context.Context, db store.DBTX, ids []string, get func(context.Context, store.DBTX, string) (T, error)) ([]T, error) {
	terms := make([]T, 0, len(ids))
	for _, id := range ids {
		term, err := get(ctx, db, id)
		if errors.Is(err, store.ErrNotFound) {
			continue
		} // Removed terms can be corrected when editing.
		if err != nil {
			return nil, err
		}
		terms = append(terms, term)
	}
	return terms, nil
}

func (d savedWorkingDraft) hydrate(ctx context.Context, db store.DBTX) (WorkingDraft, error) {
	snap := d.Snapshot
	cats, err := draftTerms(ctx, db, snap.Categories, store.GetCategoryByID)
	if err != nil {
		return WorkingDraft{}, err
	}
	tags, err := draftTerms(ctx, db, snap.Tags, store.GetTagByID)
	if err != nil {
		return WorkingDraft{}, err
	}
	snap.Row.Status = store.PostStatusDraft
	snap.Row.UpdatedAt = d.UpdatedAt
	snap.Row.ScheduledFor = d.ScheduledFor
	if d.ScheduledFor != nil {
		snap.Row.Status = store.PostStatusScheduled
	}
	post, err := hydratePostRelations(ctx, db, snap.Row, cats, tags, nil)
	return WorkingDraft{ID: d.ID, Post: post, UpdatedAt: d.UpdatedAt, ScheduledFor: d.ScheduledFor}, err
}

func (s *Service) GetWorkingDraft(ctx context.Context, id string) (WorkingDraft, error) {
	d, err := readWorkingDraft(ctx, s.db, id)
	if err != nil {
		return WorkingDraft{}, err
	}
	return d.hydrate(ctx, s.db)
}

func (snap *draftSnapshot) apply(update store.PostUpdate, in PostUpdateInput) {
	row := &snap.Row
	row.Title, row.Slug, row.Excerpt = update.Title, update.Slug, update.Excerpt
	row.ContentJSON, row.ContentHTML, row.ContentText = update.ContentJSON, update.ContentHTML, update.ContentText
	row.Author, row.Featured = update.Author, update.Featured
	row.SEOTitle, row.SEODescription, row.CanonicalURL = update.SEOTitle, update.SEODescription, update.CanonicalURL
	row.NoIndex = update.NoIndex
	row.Locale, row.TranslationGroup, row.Metadata = update.Locale, update.TranslationGroup, update.Metadata
	row.CoverImage, row.OGImage, row.CustomFields = update.CoverImage, update.OGImage, update.CustomFields
	if in.CategoryIDs != nil {
		snap.Categories = uniqueDraftIDs(*in.CategoryIDs)
	}
	if in.TagIDs != nil {
		snap.Tags = uniqueDraftIDs(*in.TagIDs)
	}
}

func uniqueDraftIDs(ids []string) []string {
	values := slices.Clone(ids)
	slices.Sort(values)
	return slices.Compact(values)
}

func nextDraftVersion(previous time.Time) time.Time {
	next := time.Now().UTC()
	if !next.After(previous) {
		return previous.Add(time.Nanosecond)
	}
	return next
}

func (s *Service) SaveWorkingDraft(ctx context.Context, id string, in PostUpdateInput, expectedUpdatedAt ...string) (WorkingDraft, error) {
	var result WorkingDraft
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		live, _, err := currentSnapshot(ctx, tx, id)
		if err != nil {
			return err
		}
		d, err := readWorkingDraft(ctx, tx, id)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
		if err := d.checkVersion(expectedUpdatedAt); err != nil {
			return err
		}
		if d.ID == "" {
			d.Snapshot = live
			d.BaseHash, err = live.fingerprint()
			if err != nil {
				return err
			}
			d.ID, err = store.NewID()
			if err != nil {
				return err
			}
		}
		update, err := validatePostUpdate(ctx, tx, d.Snapshot.Row, in)
		if err != nil {
			return err
		}
		update.CustomFields, err = reconcileCustomFields(ctx, tx, live.Row.Kind, d.Snapshot.Row.CustomFields, in.CustomFields, false)
		if err != nil {
			return err
		}
		d.Snapshot.apply(update, in)
		d.ScheduledFor = nil
		d.UpdatedAt = nextDraftVersion(d.UpdatedAt)
		d.EditorID = in.CurrentUserID
		data, err := json.Marshal(d.Snapshot)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO working_drafts (post_id,id,snapshot,base_hash,editor_id,updated_at)
			VALUES (?,?,?,?,?,?) ON CONFLICT(post_id) DO UPDATE SET snapshot=excluded.snapshot,editor_id=excluded.editor_id,
			updated_at=excluded.updated_at,scheduled_for=NULL`, id, d.ID, string(data), d.BaseHash, d.EditorID, d.UpdatedAt.Format(time.RFC3339Nano))
		if err != nil {
			return err
		}
		result, err = d.hydrate(ctx, tx)
		if err != nil {
			return err
		}
		return recordAgentActivity(ctx, tx, id, "working_draft_saved")
	})
	return result, err
}

// publicationUpdate revalidates relations, slug and required fields at the point
// of publication. Definitions or slug ownership may change while a draft is idle.
func (d savedWorkingDraft) publicationUpdate(ctx context.Context, tx *sql.Tx, live draftSnapshot) (store.PostUpdate, error) {
	hash, err := live.fingerprint()
	if err != nil {
		return store.PostUpdate{}, err
	}
	if !bytes.Equal(hash, d.BaseHash) {
		return store.PostUpdate{}, &ValidationError{Fields: map[string]string{"working_draft": "The published version changed. Copy your edits before discarding this draft and starting from the latest version."}}
	}
	row := d.Snapshot.Row
	in := PostUpdateInput{Slug: &d.Snapshot.Row.Slug, AuthorID: &row.Author, CoverImage: &row.CoverImage, OGImage: &row.OGImage,
		CategoryIDs: &d.Snapshot.Categories, TagIDs: &d.Snapshot.Tags}
	row.Slug = live.Row.Slug // validate the proposed slug against the current public slug
	update, err := validatePostUpdate(ctx, tx, row, in)
	if err != nil {
		return store.PostUpdate{}, err
	}
	update.CustomFields, err = reconcileCustomFields(ctx, tx, row.Kind, row.CustomFields, nil, true)
	return update, err
}

func (s *Service) PublishWorkingDraft(ctx context.Context, id, editorID string, expectedUpdatedAt ...string) (Post, error) {
	return s.publishWorkingDraft(ctx, id, editorID, nil, expectedUpdatedAt)
}

func (s *Service) publishWorkingDraft(ctx context.Context, id, editorID string, due *time.Time, expected []string) (Post, error) {
	var published Post
	var previous *PostTaxonomy
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		d, err := readWorkingDraft(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := d.checkVersion(expected); err != nil {
			return err
		}
		if due != nil && (d.ScheduledFor == nil || d.ScheduledFor.After(*due)) {
			return ErrWorkingDraftConflict
		}
		live, terms, err := currentSnapshot(ctx, tx, id)
		if err != nil {
			return err
		}
		previous = terms
		update, err := d.publicationUpdate(ctx, tx, live)
		if err != nil {
			return err
		}
		if err := checkReviewApproval(ctx, tx, id); err != nil {
			return err
		}
		if err := store.UpdatePost(ctx, tx, id, update); err != nil {
			return err
		}
		if err := store.SetPostCategories(ctx, tx, id, d.Snapshot.Categories); err != nil {
			return err
		}
		if err := store.SetPostTags(ctx, tx, id, d.Snapshot.Tags); err != nil {
			return err
		}
		if editorID == "" {
			editorID = d.EditorID
		}
		if err := s.maybeCreateRevision(ctx, tx, id, update.Title, update.Excerpt, update.ContentJSON, update.ContentHTML, update.CustomFields, editorID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM working_drafts WHERE post_id=?`, id); err != nil {
			return err
		}
		row, err := store.GetPostByID(ctx, tx, id)
		if err != nil {
			return err
		}
		published, err = hydratePost(ctx, tx, row, nil)
		if err != nil {
			return err
		}
		return recordAgentActivity(ctx, tx, id, "working_draft_published")
	})
	if err != nil {
		return Post{}, err
	}
	s.events.PostUpdated(ctx, &published, previous)
	return published, nil
}

// A fixed precision allows SQLite to order UTC timestamps lexically.
const draftScheduleLayout = "2006-01-02T15:04:05.000000000Z"

func (s *Service) ScheduleWorkingDraft(ctx context.Context, id string, at time.Time, expectedUpdatedAt ...string) (WorkingDraft, error) {
	var result WorkingDraft
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		d, err := readWorkingDraft(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := d.checkVersion(expectedUpdatedAt); err != nil {
			return err
		}
		if !at.After(time.Now()) {
			return &ValidationError{Fields: map[string]string{"scheduled_for": scheduleNotFutureMessage}}
		}
		live, _, err := currentSnapshot(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err := d.publicationUpdate(ctx, tx, live); err != nil {
			return err
		}
		at = at.UTC()
		d.ScheduledFor = &at
		d.UpdatedAt = nextDraftVersion(d.UpdatedAt)
		_, err = tx.ExecContext(ctx, `UPDATE working_drafts SET scheduled_for=?,updated_at=? WHERE post_id=?`, at.Format(draftScheduleLayout), d.UpdatedAt.Format(time.RFC3339Nano), id)
		if err != nil {
			return err
		}
		result, err = d.hydrate(ctx, tx)
		if err != nil {
			return err
		}
		return recordAgentActivity(ctx, tx, id, "working_draft_scheduled")
	})
	return result, err
}

func (s *Service) DiscardWorkingDraft(ctx context.Context, id string, expectedUpdatedAt ...string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		d, err := readWorkingDraft(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := d.checkVersion(expectedUpdatedAt); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM working_drafts WHERE post_id=?`, id); err != nil {
			return err
		}
		return recordAgentActivity(ctx, tx, id, "working_draft_discarded")
	})
}

func (s *Service) promoteDueWorkingDrafts(ctx context.Context, now time.Time, promoted []Post) ([]Post, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT post_id,updated_at FROM working_drafts WHERE scheduled_for <= ? ORDER BY scheduled_for,post_id`, now.UTC().Format(draftScheduleLayout))
	if err != nil {
		return promoted, err
	}
	var due []struct{ id, version string }
	for rows.Next() {
		var item struct{ id, version string }
		if err := rows.Scan(&item.id, &item.version); err != nil {
			rows.Close()
			return promoted, err
		}
		due = append(due, item)
	}
	err = rows.Err()
	rows.Close() // release the connection before starting a write transaction
	if err != nil {
		return promoted, err
	}
	for _, item := range due {
		p, err := s.publishWorkingDraft(ctx, item.id, "", &now, []string{item.version})
		if errors.Is(err, ErrWorkingDraftConflict) || errors.Is(err, store.ErrNotFound) {
			continue
		}
		var invalid *ValidationError
		if errors.As(err, &invalid) {
			s.logger.Warn("scheduled working draft could not be published", slog.String("post_id", item.id), slog.String("reason", err.Error()))
			continue
		}
		if err != nil {
			return promoted, err
		}
		promoted = append(promoted, p)
	}
	return promoted, nil
}
