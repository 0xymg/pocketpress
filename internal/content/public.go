package content

import (
	"context"
	"time"

	"github.com/pocketpress/pocketpress/internal/discovery"
	"github.com/pocketpress/pocketpress/internal/store"
)

// ListPublications lists bounded public metadata without hydrating entire
// posts. One extra row lets the sitemap reject overflow without truncation.
func (s *Service) ListPublications(ctx context.Context, limit int, includePosts, includePages, indexableOnly bool) ([]store.Publication, error) {
	if limit < 1 {
		limit = 20
	}
	if limit > discovery.MaxSitemapPosts+1 {
		limit = discovery.MaxSitemapPosts + 1
	}
	return store.ListPublications(ctx, s.db, time.Now().UTC(), limit, includePosts, includePages, indexableOnly)
}

// PublicPostListQuery is the resolved (already clamped/normalized by the
// handler) query for ListPublicPosts. CategoryID/TagID are resolved from
// the request's category/tag slugs by the caller (empty = no filter);
// Featured nil means "any"; AuthorID is a user id ("" = any).
// Search is the public `q` full-text query ("" = no FTS filter).
type PublicPostListQuery struct {
	Kind       string
	Page       int
	PerPage    int
	CategoryID string
	TagID      string
	Featured   *bool
	AuthorID   string
	Locale     string
	Search     string
	Sort       store.PostSortField
	SortDesc   bool
}

// ListPublicPosts returns one page of publicly-visible posts — status
// PostStatusPublished, published_at set and not in the future — hydrated
// with their author, categories, tags and cover/OG media. now is pinned
// once per call so the count and the page of rows it returns agree even as
// time advances during the request.
//
// This is the public API's own query path: it never accepts a Status
// filter from the caller (unlike the admin ListPosts), so a public request
// can never surface a draft, scheduled or archived post.
func (s *Service) ListPublicPosts(ctx context.Context, q PublicPostListQuery) (PostListResult, error) {
	now := time.Now().UTC()
	kind := q.Kind
	if kind == "" {
		kind = store.PostKindPost
	}
	filter := store.PostFilter{
		Kind:            kind,
		Status:          store.PostStatusPublished,
		PublishedBefore: &now,
		CategoryID:      q.CategoryID,
		TagID:           q.TagID,
		Featured:        q.Featured,
		AuthorID:        q.AuthorID,
		Locale:          q.Locale,
		Search:          q.Search,
	}

	total, err := store.CountPosts(ctx, s.db, filter)
	if err != nil {
		return PostListResult{}, err
	}

	offset := (q.Page - 1) * q.PerPage
	rows, err := store.ListPosts(ctx, s.db, filter, q.Sort, q.SortDesc, q.PerPage, offset)
	if err != nil {
		return PostListResult{}, err
	}

	authorCache := map[string]store.User{}
	posts := make([]Post, 0, len(rows))
	for _, row := range rows {
		p, err := hydratePost(ctx, s.db, row, authorCache)
		if err != nil {
			return PostListResult{}, err
		}
		posts = append(posts, p)
	}

	totalPages := 0
	if q.PerPage > 0 {
		totalPages = (total + q.PerPage - 1) / q.PerPage
	}

	return PostListResult{
		Posts:      posts,
		Page:       q.Page,
		PerPage:    q.PerPage,
		TotalItems: total,
		TotalPages: totalPages,
	}, nil
}

// GetPublicContentBySlug returns a publicly visible entry of the requested kind.
func (s *Service) GetPublicContentBySlug(ctx context.Context, slug, kind string) (Post, error) {
	row, err := store.GetPostBySlug(ctx, s.db, slug)
	if err != nil {
		return Post{}, err
	}
	if row.Kind != kind || !isPubliclyVisible(row, time.Now().UTC()) {
		return Post{}, store.ErrNotFound
	}
	return hydratePost(ctx, s.db, row, nil)
}

// isPubliclyVisible implements the public API's hard visibility rule:
// status must be published, published_at must be set, and published_at
// must not be in the future.
func isPubliclyVisible(p store.Post, now time.Time) bool {
	return p.Status == store.PostStatusPublished && p.PublishedAt != nil && !p.PublishedAt.After(now)
}

// GetCategoryBySlug and GetTagBySlug resolve a slug to a category/tag, for
// the public API's category/tag detail and category/tag-scoped post-list
// endpoints. There is no visibility rule for categories or tags themselves
// — only posts carry draft/scheduled/archived states.
func (s *Service) GetCategoryBySlug(ctx context.Context, slug string) (store.Category, error) {
	return store.GetCategoryBySlug(ctx, s.db, slug)
}

func (s *Service) GetTagBySlug(ctx context.Context, slug string) (store.Tag, error) {
	return store.GetTagBySlug(ctx, s.db, slug)
}
