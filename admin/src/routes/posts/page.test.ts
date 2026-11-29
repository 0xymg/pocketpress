import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { auth } from '$lib/auth.svelte';
import { goto } from '$app/navigation';
import Page from './+page.svelte';

vi.mock('$app/navigation', () => ({ goto: vi.fn() }));

const OWNER = {
	id: 'owner-1',
	name: 'Ada Lovelace',
	email: 'ada@example.com',
	role: 'owner' as const,
	active: true,
	last_login_at: null,
	created_at: '2024-01-01T00:00:00Z'
};

function jsonResponse(status: number, ok: boolean, body: unknown) {
	return { ok, status, text: async () => JSON.stringify(body) };
}

const POST_A = {
	id: 'post-a',
	title: 'Announcing PocketPress',
	slug: 'announcing-pocketpress',
	status: 'draft' as const,
	excerpt: 'A calm little blog backend.',
	featured: false,
	author: { id: 'owner-1', name: 'Ada Lovelace' },
	categories: [],
	tags: [],
	scheduled_for: null,
	published_at: null,
	created_at: '2024-01-01T00:00:00Z',
	updated_at: '2024-01-05T00:00:00Z'
};

const POST_B = {
	...POST_A,
	id: 'post-b',
	title: 'A Second Post',
	status: 'archived' as const,
	excerpt: 'Older, archived.'
};

function defaultPostsResponse() {
	return {
		posts: [POST_A, POST_B],
		meta: { page: 1, per_page: 20, total_items: 2, total_pages: 1 }
	};
}

/** Routes every fetch call by method + path prefix (query strings vary and
 * are inspected separately via fetchMock.mock.calls). */
function routedFetch(overrides: {
	posts?: () => ReturnType<typeof jsonResponse>;
	duplicate?: () => ReturnType<typeof jsonResponse>;
	delete?: () => ReturnType<typeof jsonResponse>;
	categories?: () => ReturnType<typeof jsonResponse>;
	templates?: () => ReturnType<typeof jsonResponse>;
	saveTemplate?: () => ReturnType<typeof jsonResponse>;
	useTemplate?: () => ReturnType<typeof jsonResponse>;
}) {
	return vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
		const url = typeof input === 'string' ? input : input.toString();
		const method = (init?.method ?? 'GET').toUpperCase();

		if (url === '/api/admin/v1/templates') {
			if (method === 'POST' && overrides.saveTemplate) return overrides.saveTemplate();
			if (method === 'GET' && overrides.templates) return overrides.templates();
		}
		if (method === 'POST' && url === '/api/admin/v1/templates/template-a/create-post' && overrides.useTemplate) {
			return overrides.useTemplate();
		}
		if (url.startsWith('/api/admin/v1/categories')) {
			return (overrides.categories ?? (() => jsonResponse(200, true, { categories: [] })))();
		}
		if (method === 'POST' && url.includes('/duplicate')) {
			return (overrides.duplicate ?? (() => jsonResponse(201, true, { post: POST_A })))();
		}
		if (method === 'DELETE') {
			return (overrides.delete ?? (() => jsonResponse(204, true, null)))();
		}
		if (url.startsWith('/api/admin/v1/posts')) {
			return (overrides.posts ?? (() => jsonResponse(200, true, defaultPostsResponse())))();
		}
		throw new Error(`Unhandled request in test: ${method} ${url}`);
	});
}

describe('Posts list', () => {
	beforeEach(() => {
		auth.user = OWNER;
		vi.mocked(goto).mockReset();
	});

	afterEach(() => {
		vi.unstubAllGlobals();
		auth.user = null;
	});

	it('renders post rows with title, status, author and updated date', async () => {
		vi.stubGlobal('fetch', routedFetch({}));

		render(Page);

		await waitFor(() => {
			expect(screen.getByText('Announcing PocketPress')).toBeInTheDocument();
		});
		expect(screen.getByText('A Second Post')).toBeInTheDocument();
		expect(screen.getByText('draft')).toBeInTheDocument();
		expect(screen.getByText('archived')).toBeInTheDocument();
		// Both post rows list the same author. The sidebar (which also shows the
		// signed-in user's name) is rendered by the layout, not this page.
		expect(screen.getAllByText('Ada Lovelace')).toHaveLength(2);
	});

	it('links the New post button to /posts/new', async () => {
		vi.stubGlobal('fetch', routedFetch({}));

		render(Page);

		await waitFor(() => {
			expect(screen.getByText('Announcing PocketPress')).toBeInTheDocument();
		});
		expect(screen.getByRole('link', { name: 'New post' })).toHaveAttribute('href', '/posts/new');
	});

	it('opens both import links from the post actions menu', async () => {
		vi.stubGlobal('fetch', routedFetch({}));
		render(Page);

		expect(screen.queryByText('Import Markdown')).not.toBeInTheDocument();
		const actions = screen.getByRole('button', { name: 'More post actions' });
		await fireEvent.keyDown(actions, { key: 'Enter' });

		expect(await screen.findByRole('menuitem', { name: 'Import Markdown' })).toHaveAttribute('href', '/posts/import');
		expect(screen.getByRole('menuitem', { name: 'Import Ghost or WordPress' })).toHaveAttribute('href', '/posts/import/export');
	});

	it('creates a draft from a template and opens its editor', async () => {
		const fetchMock = routedFetch({
			templates: () => jsonResponse(200, true, { templates: [{ id: 'template-a', name: 'Changelog' }] }),
			useTemplate: () => jsonResponse(201, true, { post: { id: 'new-draft', status: 'draft' } })
		});
		vi.stubGlobal('fetch', fetchMock);
		render(Page);

		expect(fetchMock.mock.calls.some(([url]) => url === '/api/admin/v1/templates')).toBe(false);
		await fireEvent.keyDown(screen.getByRole('button', { name: 'New from template' }), { key: 'Enter' });
		await fireEvent.click(await screen.findByRole('menuitem', { name: 'Changelog' }));

		await waitFor(() => expect(goto).toHaveBeenCalledWith('/posts/new-draft'));
		expect(fetchMock).toHaveBeenCalledWith(
			'/api/admin/v1/templates/template-a/create-post',
			expect.objectContaining({ method: 'POST' })
		);
	});

	it('saves the selected post as a named template', async () => {
		const fetchMock = routedFetch({
			saveTemplate: () => jsonResponse(201, true, { template: { id: 'template-a', name: 'Release notes' } }),
			templates: () => jsonResponse(200, true, { templates: [{ id: 'template-a', name: 'Release notes' }] })
		});
		vi.stubGlobal('fetch', fetchMock);
		render(Page);

		const row = (await screen.findByText(POST_B.title)).closest('tr')!;
		await fireEvent.click(within(row).getByRole('button', { name: 'Save as template' }));
		const dialog = await screen.findByRole('dialog', { name: 'Save as template' });
		const input = within(dialog).getByLabelText('Template name');
		expect(input).toHaveValue(`${POST_B.title} template`);
		await fireEvent.input(input, { target: { value: 'Release notes' } });
		await fireEvent.click(within(dialog).getByRole('button', { name: 'Save template' }));

		expect(await screen.findByText('Saved “Release notes” as a template.')).toBeInTheDocument();
		expect(fetchMock).toHaveBeenCalledWith('/api/admin/v1/templates', expect.objectContaining({
			method: 'POST',
			body: JSON.stringify({ name: 'Release notes', from_post: POST_B.id })
		}));
		await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
		await fireEvent.keyDown(screen.getByRole('button', { name: 'New from template' }), { key: 'Enter' });
		expect(await screen.findByRole('menuitem', { name: 'Release notes' })).toBeInTheDocument();
	});

	it('requests status=draft when the status filter changes', async () => {
		const fetchMock = routedFetch({});
		vi.stubGlobal('fetch', fetchMock);

		render(Page);
		await waitFor(() => {
			expect(screen.getByText('Announcing PocketPress')).toBeInTheDocument();
		});

		await fireEvent.click(screen.getByRole('button', { name: 'Drafts' }));

		await waitFor(() => {
			const calledWithStatus = fetchMock.mock.calls.some(([reqUrl]) =>
				String(reqUrl).includes('status=draft')
			);
			expect(calledWithStatus).toBe(true);
		});
	});

	it('requests category=<id> when the category filter changes', async () => {
		const fetchMock = routedFetch({
			categories: () =>
				jsonResponse(200, true, {
					categories: [
						{
							id: 'cat-1',
							name: 'News',
							slug: 'news',
							description: null,
							created_at: '2024-01-01T00:00:00Z',
							updated_at: '2024-01-01T00:00:00Z'
						}
					]
				})
		});
		vi.stubGlobal('fetch', fetchMock);

		render(Page);
		await waitFor(() => {
			expect(screen.getByText('Announcing PocketPress')).toBeInTheDocument();
		});

		await fireEvent.change(screen.getByLabelText('Category'), { target: { value: 'cat-1' } });

		await waitFor(() => {
			const calledWithCategory = fetchMock.mock.calls.some(([reqUrl]) =>
				String(reqUrl).includes('category=cat-1')
			);
			expect(calledWithCategory).toBe(true);
		});
	});

	it('debounces the search input and requests search=<query>', async () => {
		const fetchMock = routedFetch({});
		vi.stubGlobal('fetch', fetchMock);

		render(Page);
		await waitFor(() => {
			expect(screen.getByText('Announcing PocketPress')).toBeInTheDocument();
		});

		await fireEvent.input(screen.getByLabelText('Search'), { target: { value: 'pocketpress' } });

		await waitFor(
			() => {
				const calledWithSearch = fetchMock.mock.calls.some(([reqUrl]) =>
					String(reqUrl).includes('search=pocketpress')
				);
				expect(calledWithSearch).toBe(true);
			},
			{ timeout: 2000 }
		);
	});

	it('keeps the latest search result when an older request finishes later', async () => {
		let releaseOld = () => {};
		const old = new Promise<ReturnType<typeof jsonResponse>>((resolve) => {
			releaseOld = () => resolve(jsonResponse(200, true, defaultPostsResponse()));
		});
		const fallback = routedFetch({});
		const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
			if (String(input).includes('search=first')) return old;
			if (String(input).includes('search=second')) {
				return jsonResponse(200, true, { ...defaultPostsResponse(), posts: [POST_B] });
			}
			return fallback(input);
		});
		vi.stubGlobal('fetch', fetchMock);
		render(Page);
		await screen.findByText(POST_A.title);
		const search = screen.getByLabelText('Search');
		await fireEvent.input(search, { target: { value: 'first' } });
		await waitFor(() => expect(fetchMock.mock.calls.some(([url]) => String(url).includes('search=first'))).toBe(true));
		await fireEvent.input(search, { target: { value: 'second' } });
		await screen.findByText(POST_B.title);
		releaseOld();
		await new Promise((resolve) => setTimeout(resolve, 0));
		expect(screen.queryByText(POST_A.title)).not.toBeInTheDocument();
	});

	it('duplicates a post and refreshes the list', async () => {
		const fetchMock = routedFetch({});
		vi.stubGlobal('fetch', fetchMock);

		render(Page);
		await waitFor(() => {
			expect(screen.getByText('Announcing PocketPress')).toBeInTheDocument();
		});

		const duplicateButtons = screen.getAllByRole('button', { name: 'Duplicate' });
		await fireEvent.click(duplicateButtons[0]);

		await waitFor(() => {
			const calledDuplicate = fetchMock.mock.calls.some(
				([reqUrl, init]) =>
					String(reqUrl).includes('/duplicate') &&
					(init as RequestInit | undefined)?.method === 'POST'
			);
			expect(calledDuplicate).toBe(true);
		});
	});

	it('deletes a post after inline confirmation', async () => {
		const fetchMock = routedFetch({});
		vi.stubGlobal('fetch', fetchMock);

		render(Page);
		await waitFor(() => {
			expect(screen.getByText('Announcing PocketPress')).toBeInTheDocument();
		});

		const deleteButtons = screen.getAllByRole('button', { name: 'Delete' });
		await fireEvent.click(deleteButtons[0]);

		await fireEvent.click(screen.getByRole('button', { name: 'Confirm' }));

		await waitFor(() => {
			const calledDelete = fetchMock.mock.calls.some(
				([, init]) => (init as RequestInit | undefined)?.method === 'DELETE'
			);
			expect(calledDelete).toBe(true);
		});
	});

	it('offers all four status options in the filter, including scheduled and published', async () => {
		vi.stubGlobal('fetch', routedFetch({}));

		render(Page);

		await waitFor(() => {
			expect(screen.getByText('Announcing PocketPress')).toBeInTheDocument();
		});

		for (const name of ['All', 'Drafts', 'Scheduled', 'Published', 'Archived']) {
			expect(screen.getByRole('button', { name })).toHaveAttribute('aria-pressed', String(name === 'All'));
		}
	});

	it('shows distinct status badges for scheduled/published, and a scheduled date only for scheduled posts', async () => {
		const POST_SCHEDULED = {
			...POST_A,
			id: 'post-c',
			title: 'Scheduled Post',
			status: 'scheduled' as const,
			scheduled_for: '2026-09-01T10:00:00Z'
		};
		const POST_PUBLISHED = {
			...POST_A,
			id: 'post-d',
			title: 'Published Post',
			status: 'published' as const,
			published_at: '2026-07-01T09:00:00Z'
		};

		vi.stubGlobal(
			'fetch',
			routedFetch({
				posts: () =>
					jsonResponse(200, true, {
						posts: [POST_SCHEDULED, POST_PUBLISHED],
						meta: { page: 1, per_page: 20, total_items: 2, total_pages: 1 }
					})
			})
		);

		render(Page);

		await waitFor(() => {
			expect(screen.getByText('Scheduled Post')).toBeInTheDocument();
		});
		expect(screen.getByText('scheduled')).toBeInTheDocument();
		expect(screen.getByText('published')).toBeInTheDocument();

		const scheduledRow = screen.getByText('Scheduled Post').closest('tr');
		expect(scheduledRow?.textContent).toMatch(/2026/);

		const publishedRow = screen.getByText('Published Post').closest('tr');
		expect(publishedRow?.textContent).toContain('—');
	});

	it('shows an empty state when no posts match the filters', async () => {
		vi.stubGlobal(
			'fetch',
			routedFetch({
				posts: () =>
					jsonResponse(200, true, {
						posts: [],
						meta: { page: 1, per_page: 20, total_items: 0, total_pages: 1 }
					})
			})
		);

		render(Page);

		await waitFor(() => {
			expect(screen.getByText('No posts match these filters yet.')).toBeInTheDocument();
		});
	});
});
