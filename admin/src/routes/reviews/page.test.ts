import { fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import Page from './+page.svelte';

afterEach(() => vi.unstubAllGlobals());

it('reviews the saved working copy and requests changes on that exact submission', async () => {
	const review = {
		content_id: 'page-1', id: 'submission-7', kind: 'page', title: 'A new landing page',
		working_copy: true, submitted_by: 'Copywriter', submitted_by_agent: true,
		status: 'pending', note: '', submitted_at: '2026-11-21T00:00:00Z'
	};
	const post = {
		title: review.title, excerpt: '', content_json: '{}', content_html: '<p>New copy</p>',
		custom_fields: {}, seo_title: '', seo_description: '', cover_image: null
	};
	const base = '/api/admin/v1/posts/page-1';
	const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
		const path = input.toString();
		if (path.endsWith('/reviews')) return Response.json({ reviews: [review] });
		if (path === base + '/working-draft') return Response.json({ post, working_draft: {} });
		if (path.endsWith('/custom-field-groups?kind=page')) {
			return Response.json({ groups: [{ fields: [{ key: 'cta', label: 'CTA', required: true }] }] });
		}
		if (path === base + '/working-draft/preview-token') {
			return Response.json({ preview_url: 'https://example.test/page-preview' });
		}
		if (path === base + '/review/changes') {
			const body = JSON.parse(String(init?.body));
			expect(body).toEqual({ review_id: review.id, note: 'Please update the CTA.' });
			review.status = 'changes_requested';
			review.note = body.note;
			return Response.json({ review });
		}
		throw new Error('Unexpected request ' + path);
	});
	vi.stubGlobal('fetch', fetchMock);
	render(Page);
	await fireEvent.click(await screen.findByRole('button', { name: 'View draft' }));
	expect(await screen.findByRole('link', { name: /Preview on site/ })).toHaveAttribute('href', 'https://example.test/page-preview');
	expect(screen.getByRole('link', { name: 'Open editor' })).toHaveAttribute('href', '/pages/page-1');
	expect(screen.getByRole('button', { name: 'Approve and publish' })).toBeDisabled();
	await fireEvent.click(screen.getByRole('button', { name: 'Request changes' }));
	await fireEvent.input(screen.getByRole('textbox', { name: 'What needs to change?' }), { target: { value: 'Please update the CTA.' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Send feedback' }));
	await screen.findByText('No drafts are awaiting review.');
	await fireEvent.click(screen.getByRole('button', { name: /Changes requested/ }));
	expect(await screen.findByText('Please update the CTA.')).toBeInTheDocument();
});
