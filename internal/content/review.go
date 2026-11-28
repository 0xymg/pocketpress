package content

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pocketpress/pocketpress/internal/store"
)

var ErrStaleReview = errors.New("the draft or its review has changed")

// EditorialReview identifies a single submission. Each resubmission gets its
// own ID so an old reviewer tab cannot approve a newer version.
type EditorialReview struct {
	ID               string `json:"id"`
	ContentID        string `json:"content_id"`
	Kind             string `json:"kind"`
	WorkingCopy      bool   `json:"working_copy"`
	Title            string `json:"title"`
	Status           string `json:"status"`
	Note             string `json:"note"`
	SubmittedBy      string `json:"submitted_by"`
	SubmittedByAgent bool   `json:"submitted_by_agent"`
	SubmittedAt      string `json:"submitted_at"`
}

const reviewQuery = `SELECT r.id, r.content_id, p.kind, r.working_draft_id IS NOT NULL, r.title,
	r.status, r.note, r.submitted_by, r.submitted_by_agent, r.submitted_at
	FROM editorial_reviews r JOIN posts p ON p.id = r.content_id`

func scanReview(row interface{ Scan(...any) error }) (*EditorialReview, error) {
	var r EditorialReview
	err := row.Scan(&r.ID, &r.ContentID, &r.Kind, &r.WorkingCopy, &r.Title,
		&r.Status, &r.Note, &r.SubmittedBy, &r.SubmittedByAgent, &r.SubmittedAt)
	return &r, err
}

func getReview(ctx context.Context, q store.DBTX, id string) (*EditorialReview, error) {
	review, err := scanReview(q.QueryRowContext(ctx, reviewQuery+` WHERE r.content_id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return review, err
}

func (s *Service) GetReview(ctx context.Context, id string) (*EditorialReview, error) {
	current, err := getReview(ctx, s.db, id)
	if current != nil || err != nil {
		return current, err
	}
	var exists bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM posts WHERE id = ?)`, id).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, store.ErrNotFound
	}
	return nil, nil
}

func (s *Service) ListReviews(ctx context.Context) ([]EditorialReview, error) {
	rows, err := s.db.QueryContext(ctx, reviewQuery+` ORDER BY (r.status = 'pending') DESC, r.submitted_at, r.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []EditorialReview{}
	for rows.Next() {
		item, err := scanReview(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *item)
	}
	return items, rows.Err()
}

func (s *Service) SubmitReview(ctx context.Context, id, submitter string) (*EditorialReview, error) {
	key, isAgent := AgentFromContext(ctx)
	if isAgent {
		submitter = key.Name
	}
	var result *EditorialReview
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var title, status string
		var draftID, scheduled sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT p.status,
			COALESCE(json_extract(d.snapshot,'$.Row.Title'), p.title), d.id, d.scheduled_for
			FROM posts p LEFT JOIN working_drafts d ON d.post_id = p.id AND p.status = 'published' WHERE p.id = ?`, id).
			Scan(&status, &title, &draftID, &scheduled)
		if errors.Is(err, sql.ErrNoRows) {
			return store.ErrNotFound
		}
		if err != nil {
			return err
		}
		if status != store.PostStatusDraft && !(status == store.PostStatusPublished && draftID.Valid && !scheduled.Valid) {
			return &ValidationError{Fields: map[string]string{"status": "Only a saved, unscheduled draft can be submitted for review."}}
		}
		current, err := getReview(ctx, tx, id)
		if err != nil {
			return err
		}
		if current != nil && current.Status == "pending" {
			result = current
			return nil
		}
		reviewID, err := store.NewID()
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO editorial_reviews
			(id, content_id, working_draft_id, title, status, submitted_by, submitted_by_agent, submitted_at)
			VALUES (?, ?, ?, ?, 'pending', ?, CASE WHEN ? THEN 1 ELSE 0 END, ?)
			ON CONFLICT(content_id) DO UPDATE SET id = excluded.id, working_draft_id = excluded.working_draft_id,
			title = excluded.title, status = excluded.status, submitted_by = excluded.submitted_by,
			submitted_by_agent = excluded.submitted_by_agent, submitted_at = excluded.submitted_at, note = ''`,
			reviewID, id, draftID, title, submitter, isAgent, time.Now().UTC().Format(time.RFC3339Nano))
		if err != nil {
			return err
		}
		if err := recordAgentActivity(ctx, tx, id, "submitted_for_review"); err != nil {
			return err
		}
		result, err = getReview(ctx, tx, id)
		return err
	})
	return result, err
}

func (s *Service) RequestReviewChanges(ctx context.Context, id, reviewID, note string) (*EditorialReview, error) {
	note = strings.TrimSpace(note)
	if note == "" || utf8.RuneCountInString(note) > 2000 {
		return nil, &ValidationError{Fields: map[string]string{"note": "Describe the requested changes in 1 to 2000 characters."}}
	}
	var result *EditorialReview
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE editorial_reviews SET status = 'changes_requested', note = ?
			WHERE content_id = ? AND id = ? AND status = 'pending'`, note, id, reviewID)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrStaleReview
		}
		result, err = getReview(ctx, tx, id)
		return err
	})
	return result, err
}

type reviewApprovalKey struct{}

func checkReviewApproval(ctx context.Context, tx *sql.Tx, id string) error {
	expected, ok := ctx.Value(reviewApprovalKey{}).(string)
	if !ok {
		return nil
	}
	current, err := getReview(ctx, tx, id)
	if err != nil {
		return err
	}
	if current == nil || current.Status != "pending" || current.ID != expected {
		return ErrStaleReview
	}
	return nil
}

func (s *Service) PublishReviewedDraft(ctx context.Context, id, reviewID, userID string) (Post, error) {
	current, err := s.GetReview(ctx, id)
	if err != nil {
		return Post{}, err
	}
	if current == nil || current.ID != reviewID || current.Status != "pending" {
		return Post{}, ErrStaleReview
	}
	// Recheck in the publishing transaction to guard edits, discard and
	// resubmission between this dispatch and the actual state change.
	ctx = context.WithValue(ctx, reviewApprovalKey{}, reviewID)
	if current.WorkingCopy {
		return s.PublishWorkingDraft(ctx, id, userID)
	}
	return s.PublishPost(ctx, id)
}
