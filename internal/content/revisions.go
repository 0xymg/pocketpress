package content

import (
	"context"

	"github.com/pocketpress/pocketpress/internal/store"
)

func (s *Service) ListPostRevisions(ctx context.Context, postID string) ([]store.PostRevisionSummary, error) {
	history, err := store.ListPostRevisions(ctx, s.db, postID, maxRevisionsPerPost)
	if err != nil {
		return nil, err
	}
	if len(history) == 0 {
		// A post imported or created before revision tracking may have no snapshots.
		if _, err := store.GetPostByID(ctx, s.db, postID); err != nil {
			return nil, err
		}
	}
	return history, nil
}

func (s *Service) GetPostRevision(ctx context.Context, postID, revisionID string) (store.PostRevision, error) {
	return store.GetPostRevision(ctx, s.db, postID, revisionID)
}
