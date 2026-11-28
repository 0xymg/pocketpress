package content

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/pocketpress/pocketpress/internal/store"
)

// insertPostTx creates an entry, its taxonomy links and its first revision
// together. Every new draft uses the current custom field defaults.
func (s *Service) insertPostTx(ctx context.Context, tx *sql.Tx, in store.NewPost, values CustomFields, categories, tags []string, editorID string) (store.Post, error) {
	if in.Kind == "" {
		in.Kind = store.PostKindPost
	}
	custom, err := reconcileCustomFields(ctx, tx, in.Kind, in.CustomFields, values, false)
	if err != nil {
		return store.Post{}, err
	}
	in.CustomFields = custom
	p, err := store.CreatePost(ctx, tx, in)
	if err != nil {
		return store.Post{}, err
	}
	if err := store.SetPostCategories(ctx, tx, p.ID, categories); err != nil {
		return store.Post{}, err
	}
	if err := store.SetPostTags(ctx, tx, p.ID, tags); err != nil {
		return store.Post{}, err
	}
	if _, err := store.CreateRevision(ctx, tx, store.NewRevision{
		PostID: p.ID, Title: in.Title, Excerpt: in.Excerpt,
		ContentJSON: in.ContentJSON, ContentHTML: in.ContentHTML, CustomFields: in.CustomFields, EditorID: editorID,
	}); err != nil {
		return store.Post{}, err
	}
	if _, err := store.PruneRevisions(ctx, tx, p.ID, maxRevisionsPerPost); err != nil {
		return store.Post{}, err
	}
	return p, nil
}

func hasEditorDocument(contentJSON string, requireChildren bool) bool {
	var state struct {
		Root struct {
			Type     string            `json:"type"`
			Children []json.RawMessage `json:"children"`
		} `json:"root"`
	}
	return json.Unmarshal([]byte(contentJSON), &state) == nil && state.Root.Type == "root" &&
		state.Root.Children != nil && (!requireChildren || len(state.Root.Children) > 0)
}
