import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import Page from './+page.svelte';

afterEach(() => vi.unstubAllGlobals());

it('reviews an export, lets the user correct a collision and saves only selected drafts', async () => {
	const row = {
		title: 'First article', slug: 'first-article', excerpt: '',
		categories: ['News'], tags: ['Release'], warnings: [],
		slug_taken: true, content_html: '<h2>Imported heading</h2><p>Hello <strong>world</strong></p>'
	};
	const fetchMock = vi.fn(async (url: string, init: RequestInit) => {
		const review = url.includes('/preview');
		return {
			ok: true,
			status: review ? 200 : 201,
			text: async () => JSON.stringify({
				posts: review ? [row, { ...row, title: 'Leave behind', slug: 'leave-behind', slug_taken: false }] :
					[{ id: 'draft-id', title: 'First article', slug: 'corrected-slug' }],
				skipped: 0
			})
		};
	});
	vi.stubGlobal('fetch', fetchMock);
	render(Page);
	const file = new File(['{}'], 'ghost-export.json', { type: 'application/json' });
	await fireEvent.change(screen.getByLabelText('Export file'), { target: { files: [file] } });
	await fireEvent.click(screen.getByRole('button', { name: 'Review export' }));
	await waitFor(() => expect(screen.getByRole('checkbox', { name: 'First article' })).toBeInTheDocument());
	expect(fetchMock).toHaveBeenCalledTimes(1);
	expect(fetchMock.mock.calls[0][0]).toContain('/preview?format=ghost');
	expect(fetchMock.mock.calls[0][1].body).toBe(file);

	await fireEvent.click(screen.getByRole('checkbox', { name: 'First article' }));
	expect(screen.getByRole('button', { name: 'Create 1 draft' })).toBeDisabled();
	await fireEvent.click(screen.getAllByRole('button', { name: /^Preview$/ })[0]);
	expect(screen.getByTitle('Post content preview').getAttribute('srcdoc')).toContain('Imported heading');
	expect(screen.getByText('News', { exact: false })).toBeInTheDocument();
	await fireEvent.input(screen.getByLabelText('Slug'), { target: { value: 'corrected-slug' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Create 1 draft' }));

	await waitFor(() => expect(within(screen.getByRole('region', { name: 'Imported drafts' }))
		.getByRole('link', { name: 'First article' })).toHaveAttribute('href', '/posts/draft-id'));
	const { posts } = JSON.parse(String(fetchMock.mock.calls[1][1].body));
	expect(posts).toHaveLength(1);
	expect(posts[0]).toMatchObject({ slug: 'corrected-slug', categories: ['News'], tags: ['Release'] });
	expect(JSON.parse(posts[0].content_json).root.children[0].type).toBe('heading');
	expect(screen.getByRole('checkbox', { name: 'Leave behind' })).not.toBeChecked();
});

it('surfaces a server-side collision discovered after review without marking the post imported', async () => {
	const post = { title: 'Article', slug: 'article', excerpt: '', categories: [], tags: [],
		content_html: '<p>Hello</p>', warnings: [], slug_taken: false };
	vi.stubGlobal('fetch', vi.fn(async (url: string) => {
		const review = url.includes('/preview');
		return {
			ok: review,
			status: review ? 200 : 400,
			text: async () => JSON.stringify(review ? { posts: [post], skipped: 0 } :
				{ error: { code: 'validation_failed', message: 'Validation failed.', details: { '0.slug': 'This slug is already in use.' } } })
		};
	}));
	render(Page);
	await fireEvent.change(screen.getByLabelText('Export file'), { target: { files: [new File(['<xml/>'], 'export.xml')] } });
	await fireEvent.click(screen.getByRole('button', { name: 'Review export' }));
	await waitFor(() => expect(screen.getByRole('checkbox', { name: 'Article' })).toBeInTheDocument());
	await fireEvent.click(screen.getByRole('button', { name: 'Select ready posts' }));
	await fireEvent.click(screen.getByRole('button', { name: 'Create 1 draft' }));
	await waitFor(() => expect(screen.getByText('This slug is already in use.')).toBeInTheDocument());
	expect(screen.getByRole('button', { name: 'Create 1 draft' })).toBeDisabled();
	expect(screen.queryByRole('region', { name: 'Imported drafts' })).toBeNull();
});
