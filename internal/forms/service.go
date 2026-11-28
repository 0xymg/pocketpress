package forms

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/pocketpress/pocketpress/internal/store"
)

type Service struct{ db *sql.DB }

func NewService(db *sql.DB) *Service { return &Service{db: db} }

const selectForm = `SELECT f.id,f.slug_locked,f.draft_schema,f.published_schema,f.created_at,f.updated_at,f.published_at,
(SELECT COUNT(*) FROM form_submissions s WHERE s.form_id=f.id) FROM forms f`

// Fixed-precision UTC timestamps keep chronological ordering in SQLite.
const timeLayout = "2006-01-02T15:04:05.000000000Z"

func scanForm(row interface{ Scan(...any) error }) (Form, error) {
	var f Form
	var draft, created, updated string
	var published, publishedAt sql.NullString
	err := row.Scan(&f.ID, &f.SlugLocked, &draft, &published, &created, &updated, &publishedAt, &f.SubmissionCount)
	if errors.Is(err, sql.ErrNoRows) {
		return f, store.ErrNotFound
	}
	if err != nil {
		return f, err
	}
	if err := json.Unmarshal([]byte(draft), &f.Draft); err != nil {
		return f, err
	}
	f.CreatedAt, err = time.Parse(time.RFC3339Nano, created)
	if err != nil {
		return f, err
	}
	f.UpdatedAt, err = time.Parse(time.RFC3339Nano, updated)
	if err != nil {
		return f, err
	}
	if published.Valid {
		d := new(Definition)
		if err := json.Unmarshal([]byte(published.String), d); err != nil {
			return f, err
		}
		f.Published = d
		when, err := time.Parse(time.RFC3339Nano, publishedAt.String)
		if err != nil {
			return f, err
		}
		f.PublishedAt = &when
	}
	return f, nil
}

func getForm(ctx context.Context, db store.DBTX, id string) (Form, error) {
	return scanForm(db.QueryRowContext(ctx, selectForm+" WHERE f.id=?", id))
}
func (s *Service) Get(ctx context.Context, id string) (Form, error) { return getForm(ctx, s.db, id) }
func (s *Service) List(ctx context.Context) ([]Form, error) {
	rows, err := s.db.QueryContext(ctx, selectForm+" ORDER BY f.updated_at DESC,f.id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Form{}
	for rows.Next() {
		item, err := scanForm(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Service) Create(ctx context.Context, in Input) (Form, error) {
	return s.save(ctx, "", in)
}
func (s *Service) Update(ctx context.Context, id string, in Input) (Form, error) {
	if id == "" {
		return Form{}, store.ErrNotFound
	}
	return s.save(ctx, id, in)
}

func (s *Service) save(ctx context.Context, id string, in Input) (Form, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Form{}, err
	}
	defer tx.Rollback()
	creating := id == ""
	var previous Form
	if !creating {
		previous, err = getForm(ctx, tx, id)
		if err != nil {
			return Form{}, err
		}
	}
	d, err := normalizeDefinition(in, previous.Draft.Slug, false)
	if err != nil {
		return Form{}, err
	}
	if previous.SlugLocked && d.Slug != previous.Draft.Slug {
		return Form{}, &ValidationError{Fields: map[string]string{"slug": "The URL is fixed after first publication."}}
	}
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM forms WHERE slug=? AND id<>?)`, d.Slug, id).Scan(&exists); err != nil {
		return Form{}, err
	}
	if exists {
		return Form{}, ErrSlugTaken
	}
	data, err := json.Marshal(d)
	if err != nil {
		return Form{}, err
	}
	now := time.Now().UTC().Format(timeLayout)
	if creating {
		id, err = store.NewID()
		if err != nil {
			return Form{}, err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO forms(id,slug,draft_schema,created_at,updated_at) VALUES(?,?,?,?,?)`, id, d.Slug, string(data), now, now)
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE forms SET slug=?,draft_schema=?,updated_at=? WHERE id=?`, d.Slug, string(data), now, id)
	}
	if err != nil {
		return Form{}, err
	}
	f, err := getForm(ctx, tx, id)
	if err != nil {
		return Form{}, err
	}
	if err := tx.Commit(); err != nil {
		return Form{}, err
	}
	return f, nil
}

// configured, when supplied, must only consult previously captured configuration.
func (s *Service) Publish(ctx context.Context, id string, configured ...func(string) bool) (Form, error) {
	return s.setPublished(ctx, id, true, configured)
}
func (s *Service) Unpublish(ctx context.Context, id string) (Form, error) {
	return s.setPublished(ctx, id, false, nil)
}

func (s *Service) setPublished(ctx context.Context, id string, visible bool, configured []func(string) bool) (Form, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Form{}, err
	}
	defer tx.Rollback()
	f, err := getForm(ctx, tx, id)
	if err != nil {
		return Form{}, err
	}
	now := time.Now().UTC().Format(timeLayout)
	if visible {
		if provider := f.Draft.CaptchaProvider; provider != "" && (len(configured) == 0 || configured[0] == nil || !configured[0](provider)) {
			return Form{}, &ValidationError{Fields: map[string]string{"captcha_provider": "Configure both keys for this CAPTCHA provider before publishing."}}
		}
		if _, err := normalizeDefinition(f.Draft, f.Draft.Slug, true); err != nil {
			return Form{}, err
		}
		_, err = tx.ExecContext(ctx, `UPDATE forms SET published_schema=draft_schema,slug_locked=1,published_at=?,updated_at=? WHERE id=?`, now, now, id)
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE forms SET published_schema=NULL,published_at=NULL,updated_at=? WHERE id=?`, now, id)
	}
	if err != nil {
		return Form{}, err
	}
	f, err = getForm(ctx, tx, id)
	if err != nil {
		return Form{}, err
	}
	if err := tx.Commit(); err != nil {
		return Form{}, err
	}
	return f, nil
}

func (s *Service) Delete(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	f, err := getForm(ctx, tx, id)
	if err != nil {
		return err
	}
	if f.SubmissionCount > 0 {
		return ErrHasSubmissions
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM forms WHERE id=?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

func publicDefinition(ctx context.Context, db store.DBTX, slug string) (id, schema string, err error) {
	err = db.QueryRowContext(ctx, `SELECT id,published_schema FROM forms WHERE slug=? AND published_schema IS NOT NULL`, slug).Scan(&id, &schema)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", store.ErrNotFound
	}
	return id, schema, err
}
func (s *Service) GetPublic(ctx context.Context, slug string) (Definition, error) {
	var d Definition
	_, data, err := publicDefinition(ctx, s.db, slug)
	if err != nil {
		return d, err
	}
	err = json.Unmarshal([]byte(data), &d)
	return d, err
}

// Submit reads the live definition, validates and captures the same snapshot
// atomically, including when an editor is republishing or taking the form offline.
func (s *Service) Submit(ctx context.Context, slug string, values map[string]json.RawMessage) (Submission, error) {
	return s.SubmitVerified(ctx, slug, values, "", "")
}

// SubmitVerified expects the provider verified by the caller and the hex
// SHA-256 digest of the provider-bound token. Rechecking the live provider
// and consuming the digest in the insert transaction closes both races.
func (s *Service) SubmitVerified(ctx context.Context, slug string, values map[string]json.RawMessage, provider, tokenHash string) (Submission, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Submission{}, err
	}
	defer tx.Rollback()
	id, schema, err := publicDefinition(ctx, tx, slug)
	if err != nil {
		return Submission{}, err
	}
	sub := Submission{FormID: id, CreatedAt: time.Now().UTC()}
	if err := json.Unmarshal([]byte(schema), &sub.Schema); err != nil {
		return Submission{}, err
	}
	if sub.Schema.CaptchaProvider != provider {
		return Submission{}, ErrCaptchaChanged
	}
	sub.Values, err = normalizeValues(sub.Schema, values)
	if err != nil {
		return Submission{}, err
	}
	if provider != "" {
		if err := redeemCaptcha(ctx, tx, tokenHash, sub.CreatedAt); err != nil {
			return Submission{}, err
		}
	}
	payload, err := json.Marshal(sub.Values)
	if err != nil {
		return Submission{}, err
	}
	sub.ID, err = store.NewID()
	if err != nil {
		return Submission{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO form_submissions(id,form_id,schema_snapshot,field_values,created_at) VALUES(?,?,?,?,?)`,
		sub.ID, id, schema, string(payload), sub.CreatedAt.Format(timeLayout))
	if err != nil {
		return Submission{}, err
	}
	if err := tx.Commit(); err != nil {
		return Submission{}, err
	}
	return sub, nil
}

// Siteverify replay detection can converge after the first successful response.
func redeemCaptcha(ctx context.Context, tx *sql.Tx, digest string, now time.Time) error {
	decoded, err := hex.DecodeString(digest)
	if err != nil || len(decoded) != 32 {
		return &ValidationError{Fields: map[string]string{"captcha": "Complete the verification again."}}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM form_captcha_redemptions WHERE expires_at<=?`, now.Unix()); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO form_captcha_redemptions(token_hash,expires_at) VALUES(?,?)
		ON CONFLICT(token_hash) DO NOTHING`, hex.EncodeToString(decoded), now.Add(10*time.Minute).Unix())
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return ErrCaptchaReplay
	}
	return err
}

func (s *Service) ListSubmissions(ctx context.Context, id string, page, perPage int) (SubmissionList, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = 20
	}
	if perPage > 100 {
		perPage = 100
	}
	out := SubmissionList{Submissions: []Submission{}, Page: page, PerPage: perPage}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	f, err := getForm(ctx, tx, id)
	if err != nil {
		return out, err
	}
	out.TotalItems = f.SubmissionCount
	if out.TotalItems == 0 || page-1 > (out.TotalItems-1)/perPage {
		return out, nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,created_at,schema_snapshot,field_values FROM form_submissions
	WHERE form_id=? ORDER BY created_at DESC,id DESC LIMIT ? OFFSET ?`, id, perPage, (page-1)*perPage)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		sub := Submission{FormID: id}
		var timestamp, schema, values string
		if err := rows.Scan(&sub.ID, &timestamp, &schema, &values); err != nil {
			return out, err
		}
		sub.CreatedAt, err = time.Parse(time.RFC3339Nano, timestamp)
		if err != nil {
			return out, err
		}
		if err := json.Unmarshal([]byte(schema), &sub.Schema); err != nil {
			return out, err
		}
		if err := json.Unmarshal([]byte(values), &sub.Values); err != nil {
			return out, err
		}
		out.Submissions = append(out.Submissions, sub)
	}
	return out, rows.Err()
}

// DeleteSubmission scopes a deletion to the form currently being managed.
func (s *Service) DeleteSubmission(ctx context.Context, formID, submissionID string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM form_submissions WHERE form_id=? AND id=?`, formID, submissionID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return store.ErrNotFound
	}
	return nil
}
