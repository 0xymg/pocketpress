import { adminFetch, type PostKind, type PostFull } from '$lib/api';

export interface EditorialReview {
	id: string;
	content_id: string;
	kind: PostKind;
	working_copy: boolean;
	title: string;
	status: 'pending' | 'changes_requested';
	note: string;
	submitted_by: string;
	submitted_by_agent: boolean;
	submitted_at: string;
}

function reviewPath(id: string) {
	return `/posts/${encodeURIComponent(id)}/review`;
}

export function listReviews(): Promise<{ reviews: EditorialReview[] }> {
	return adminFetch('/reviews');
}

export function getReview(id: string): Promise<{ review: EditorialReview | null }> {
	return adminFetch(reviewPath(id));
}

export function submitReview(id: string): Promise<{ review: EditorialReview }> {
	return adminFetch(reviewPath(id) + '/submit', { method: 'POST' });
}

export function requestReviewChanges(review: EditorialReview, note: string): Promise<{ review: EditorialReview }> {
	return adminFetch(reviewPath(review.content_id) + '/changes', {
		method: 'POST', body: JSON.stringify({ review_id: review.id, note })
	});
}

export function publishReview(review: EditorialReview): Promise<{ post: PostFull }> {
	return adminFetch(reviewPath(review.content_id) + '/publish', {
		method: 'POST', body: JSON.stringify({ review_id: review.id })
	});
}
