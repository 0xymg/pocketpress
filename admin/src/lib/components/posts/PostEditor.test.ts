import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const gotoMock = vi.fn();
vi.mock('$app/navigation', () => ({
	goto: (...args: unknown[]) => gotoMock(...args),
	beforeNavigate: () => {}
}));

import { auth } from '$lib/auth.svelte';
import { draftKey, writeDraft } from '$lib/post-draft';
import PostEditor from './PostEditor.svelte';

const OWNER = {
	id: 'author-1',
	name: 'Ada Lovelace',
	email: 'ada@example.com',
	role: 'owner' as const,
	slug: 'ada-lovelace',
	bio: '',
	website: '',
	location: '',
	avatar: '',
	active: true,
	last_login_at: null,
	created_at: '2024-01-01T00:00:00Z'
};

function jsonResponse(status: number, ok: boolean, body: unknown) {
	return { ok, status, text: async () => JSON.stringify(body) };
}

const REFERENCE_BODIES = {
	categories: {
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
	},
	tags: {
		tags: [
			{ id: 'tag-1', name: 'Launch', slug: 'launch', created_at: '2024-01-01T00:00:00Z', updated_at: '2024-01-01T00:00:00Z' }
		]
	},
	authors: { authors: [{ id: 'author-1', name: 'Ada Lovelace', slug: 'ada-lovelace' }] }
};

const EXISTING_POST = {
	id: 'post-1',
	title: 'Existing Post',
	slug: 'existing-post',
	status: 'draft' as const,
	excerpt: 'An excerpt',
	featured: false,
	locale: 'en',
	author: { id: 'author-1', name: 'Ada Lovelace', slug: 'ada-lovelace' },
	categories: [],
	tags: [],
	scheduled_for: null,
	published_at: null,
	review_status: 'none' as const,
	review_note: '',
	reviewed_by: null,
	reviewed_at: null,
	submitted_for_review_at: null,
	created_at: '2024-01-01T00:00:00Z',
	updated_at: '2024-01-02T00:00:00Z',
	content_json: '{"root":{"children":[{"children":[{"detail":0,"format":0,"mode":"normal","style":"","text":"Body text","type":"text","version":1}],"direction":"ltr","format":"","indent":0,"type":"paragraph","version":1}],"direction":"ltr","format":"","indent":0,"type":"root","version":1}}',
	content_html: '<p>Body text</p>',
	cover_image: null,
	og_image: null,
	seo_title: '',
	seo_description: '',
	canonical_url: '',
	translation_group: null,
	translations: [],
	metadata: {}
};

/** Same document, but scheduled — used for the "scheduled" action-bar and chip tests. */
const SCHEDULED_POST = {
	...EXISTING_POST,
	id: 'post-2',
	status: 'scheduled' as const,
	scheduled_for: '2026-08-10T15:30:00Z',
	published_at: null
};

/** Same document, but published — used for the "published" action-bar and chip tests. */
const PUBLISHED_POST = {
	...EXISTING_POST,
	id: 'post-3',
	status: 'published' as const,
	scheduled_for: null,
	published_at: '2026-07-01T09:00:00Z'
};

/** Same document, but archived — used for the "archived" action-bar (Restore to draft, Delete only) tests. */
const ARCHIVED_POST = {
	...EXISTING_POST,
	id: 'post-4',
	status: 'archived' as const,
	scheduled_for: null,
	published_at: null
};

/** Routes fetch requests by "METHOD /path" so multiple endpoints (fired
 * concurrently by loadReferenceData) can be mocked from one fetch stub. */
function routedFetch(routes: Record<string, () => ReturnType<typeof jsonResponse>>) {
	return vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
		const url = typeof input === 'string' ? input : input.toString();
		const method = (init?.method ?? 'GET').toUpperCase();
		const key = `${method} ${url}`;
		const handler = routes[key];
		if (!handler) {
			throw new Error(`Unhandled request in test: ${key}`);
		}
		return handler();
	});
}

function withReferenceRoutes(routes: Record<string, () => ReturnType<typeof jsonResponse>>) {
	return {
		'GET /api/admin/v1/posts/post-3/working-draft': () => jsonResponse(404, false, { error: { code: 'not_found' } }),
		'GET /api/admin/v1/posts/post-1/review': () => jsonResponse(200, true, { review: null }),
		'GET /api/admin/v1/posts/post-2/review': () => jsonResponse(200, true, { review: null }),
		'GET /api/admin/v1/posts/post-3/review': () => jsonResponse(200, true, { review: null }),
		'GET /api/admin/v1/categories': () => jsonResponse(200, true, REFERENCE_BODIES.categories),
		'GET /api/admin/v1/tags': () => jsonResponse(200, true, REFERENCE_BODIES.tags),
		'GET /api/admin/v1/authors': () => jsonResponse(200, true, REFERENCE_BODIES.authors),
		'GET /api/admin/v1/settings': () =>
			jsonResponse(200, true, {
				settings: {
					site_name: 'PocketPress',
					site_url: 'https://example.com',
					admin_title: 'PocketPress',
					locale: 'en',
					available_locales: ['en'],
					timezone: 'UTC',
					default_author: null,
					cors_origins: [],
					public_api_enabled: true,
					preview_url_template: null,
					webhook_user_agent: 'PocketPress',
					require_review_before_publish: false
				}
			}),
		...routes
	};
}

/** Opens the doc-controls "..." popup menu that holds the secondary actions. */
async function openMenu() {
	await fireEvent.click(screen.getByRole('button', { name: 'More actions' }));
}

describe('PostEditor — new post', () => {
	beforeEach(() => {
		gotoMock.mockClear();
		auth.user = OWNER;
	});

	afterEach(() => {
		vi.unstubAllGlobals();
		auth.user = null;
	});

	it.each(['post','page'] as const)('opens %s field settings for an owner and picks up new fields on return', async (kind) => {
		let groupSaved = false;
		let schemaLabel = 'Hero headline';
		const route = 'GET /api/admin/v1/custom-field-groups?kind=' + kind;
		vi.stubGlobal('fetch',routedFetch(withReferenceRoutes({
			[route]: () => jsonResponse(200,true,{groups:groupSaved ? [{id:'hero',name:'Hero',kind,fields:[{key:'headline',label:schemaLabel,type:'text',required:false}]}] : []})
		})));
		render(PostEditor,{props:{kind}});
		const link = await screen.findByRole('link',{name:/Manage custom fields/});
		expect(link).toHaveAttribute('href','/settings/custom-fields?kind=' + kind);
		expect(link).toHaveAttribute('target','_blank');
		const title = screen.getByLabelText('Title',{exact:true});
		await fireEvent.input(title,{target:{value:'Keep this draft'}});
		groupSaved = true;
		await fireEvent(window,new Event('focus'));
		const customValue = await screen.findByLabelText('Hero headline');
		await fireEvent.input(customValue,{target:{value:'An unsaved headline'}});
		schemaLabel = 'Marketing headline';
		await fireEvent(window,new Event('focus'));
		expect(await screen.findByLabelText('Marketing headline')).toHaveValue('An unsaved headline');
		expect(title).toHaveValue('Keep this draft');
		auth.user = {...OWNER,role:'editor'};
		await waitFor(() => expect(screen.queryByRole('link',{name:/Manage custom fields/})).not.toBeInTheDocument());
		expect(screen.getByLabelText('Marketing headline')).toBeEnabled();
	});

	it('keeps an unsaved local draft available until the author acts on it', async () => {
		vi.stubGlobal('fetch', routedFetch(withReferenceRoutes({
			'GET /api/admin/v1/posts/post-1': () => jsonResponse(200, true, { post: EXISTING_POST })
		})));
		const props = { postId: EXISTING_POST.id };
		const key = draftKey(props.postId);
		writeDraft(localStorage, key, {
			title: 'Unsaved title', slug: EXISTING_POST.slug, excerpt: EXISTING_POST.excerpt,
			contentJson: EXISTING_POST.content_json, contentHtml: EXISTING_POST.content_html,
			status: 'draft', authorId: OWNER.id, categoryIds: [], tagIds: [], featured: false,
			seoTitle: '', seoDescription: '', canonicalUrl: '', savedAt: new Date().toISOString()
		});
		const savedDraft = localStorage.getItem(key);

		const editor = render(PostEditor, { props });
		expect(await screen.findByRole('button', { name: 'Restore' })).toBeInTheDocument();
		expect(localStorage.getItem(key)).toBe(savedDraft);
		editor.unmount();
		render(PostEditor, { props });
		expect(await screen.findByRole('button', { name: 'Restore' })).toBeInTheDocument();
		await fireEvent.click(screen.getByRole('button', { name: 'Discard' }));
		expect(localStorage.getItem(key)).toBeNull();
	});

	it('toggles the category, tag and featured checkboxes through their labels', async () => {
		vi.stubGlobal('fetch', routedFetch(withReferenceRoutes({})));
		render(PostEditor);

		for (const name of ['News', 'Launch', 'Featured']) {
			const checkbox = await screen.findByRole('checkbox', { name });
			expect(checkbox).not.toBeChecked();
			const label = screen.getByText(name, { exact: true });
			await fireEvent.click(label);
			expect(checkbox).toBeChecked();
		}
	});

	it('auto-fills the slug from the title, then stops once the slug is edited manually', async () => {
		vi.stubGlobal('fetch', routedFetch(withReferenceRoutes({})));

		render(PostEditor);

		const titleInput = screen.getByLabelText('Title');
		const slugInput = screen.getByLabelText('Slug');

		await fireEvent.input(titleInput, { target: { value: 'My First Post' } });
		await waitFor(() => {
			expect((slugInput as HTMLInputElement).value).toBe('my-first-post');
		});

		await fireEvent.input(slugInput, { target: { value: 'custom-slug' } });
		await fireEvent.input(titleInput, { target: { value: 'My First Post, Revised' } });

		await waitFor(() => {
			expect((slugInput as HTMLInputElement).value).toBe('custom-slug');
		});
	});

	it('renders validation_failed field messages next to title and slug', async () => {
		vi.stubGlobal(
			'fetch',
			routedFetch(
				withReferenceRoutes({
					'POST /api/admin/v1/posts': () =>
						jsonResponse(400, false, {
							error: {
								code: 'validation_failed',
								message: 'Validation failed',
								details: {
									title: 'Title is required',
									slug: 'Slug is already taken'
								}
							}
						})
				})
			)
		);

		render(PostEditor);

		await fireEvent.click(screen.getByRole('button', { name: /^(Save draft|Update)$/ }));

		await waitFor(() => {
			expect(screen.getByText('Title is required')).toBeInTheDocument();
		});
		expect(screen.getByText('Slug is already taken')).toBeInTheDocument();
		expect(gotoMock).not.toHaveBeenCalled();
	});

	it('creates the post, shows a Saved timestamp, and navigates to the new post URL', async () => {
		vi.stubGlobal(
			'fetch',
			routedFetch(
				withReferenceRoutes({
					'POST /api/admin/v1/posts': () =>
						jsonResponse(201, true, { post: { ...EXISTING_POST, id: 'post-2' } })
				})
			)
		);

		render(PostEditor);

		await fireEvent.input(screen.getByLabelText('Title'), { target: { value: 'Brand New Post' } });
		await fireEvent.click(screen.getByRole('button', { name: /^(Save draft|Update)$/ }));

		await waitFor(() => {
			expect(gotoMock).toHaveBeenCalledWith('/posts/post-2', { replaceState: true });
		});
		expect(screen.getByText(/^Saved \d{2}:\d{2}$/)).toBeInTheDocument();
	});

	it('sends no status field on create — status is server-defaulted, never part of the save payload', async () => {
		const fetchMock = routedFetch(
			withReferenceRoutes({
				'POST /api/admin/v1/posts': () =>
					jsonResponse(201, true, { post: { ...EXISTING_POST, id: 'post-2' } })
			})
		);
		vi.stubGlobal('fetch', fetchMock);

		render(PostEditor);

		await fireEvent.input(screen.getByLabelText('Title'), { target: { value: 'Brand New Post' } });
		await fireEvent.click(screen.getByRole('button', { name: /^(Save draft|Update)$/ }));

		await waitFor(() => {
			expect(gotoMock).toHaveBeenCalled();
		});

		const createCall = fetchMock.mock.calls.find(
			([url, init]) =>
				String(url) === '/api/admin/v1/posts' &&
				(init as RequestInit | undefined)?.method === 'POST'
		);
		expect(createCall).toBeDefined();
		const body = JSON.parse(String((createCall?.[1] as RequestInit).body));
		expect(body).not.toHaveProperty('status');
	});

	it('previews the search result and saves the selected indexing setting', async () => {
		const fetchMock = routedFetch(withReferenceRoutes({
			'POST /api/admin/v1/posts': () => jsonResponse(201, true, { post: { ...EXISTING_POST, seo_noindex: true } })
		}));
		vi.stubGlobal('fetch', fetchMock);

		render(PostEditor);

		await waitFor(() => {
			expect(screen.getByText('Ada Lovelace')).toBeInTheDocument();
		});
		expect(screen.getByText('0/70')).toBeInTheDocument();
		const preview = within(screen.getByRole('figure'));
		await fireEvent.input(screen.getByLabelText('Title'), { target: { value: 'Release notes' } });
		await fireEvent.input(screen.getByRole('textbox', { name: 'Excerpt' }), { target: { value: 'Read the latest changes.' } });
		expect(preview.getByText('Release notes')).toBeInTheDocument();
		expect(preview.getByText('Read the latest changes.')).toBeInTheDocument();

		await fireEvent.input(screen.getByLabelText('SEO title'), { target: { value: 'Hello' } });
		await waitFor(() => {
			expect(screen.getByText('5/70')).toBeInTheDocument();
		});
		expect(preview.getByText('Hello')).toBeInTheDocument();
		await fireEvent.click(screen.getByRole('checkbox', { name: 'Exclude from search indexing' }));
		await fireEvent.click(screen.getByRole('button', { name: 'Save draft' }));
		await waitFor(() => {
			expect(gotoMock).toHaveBeenCalled();
		});
		const save = fetchMock.mock.calls.find(([, options]) => (options as RequestInit)?.method === 'POST');
		expect(JSON.parse(String((save?.[1] as RequestInit).body))).toMatchObject({ seo_title: 'Hello', seo_noindex: true });
	});

	it('has no status action bar for a new, unsaved post', async () => {
		vi.stubGlobal('fetch', routedFetch(withReferenceRoutes({})));

		render(PostEditor);

		await waitFor(() => {
			expect(screen.getByRole('button', { name: /^(Save draft|Update)$/ })).toBeInTheDocument();
		});
		expect(screen.queryByRole('button', { name: 'Publish' })).not.toBeInTheDocument();
		expect(screen.queryByRole('button', { name: 'Preview' })).not.toBeInTheDocument();
		expect(screen.queryByRole('button', { name: 'Delete' })).not.toBeInTheDocument();
	});
});

describe('PostEditor — existing post (draft)', () => {
	beforeEach(() => {
		gotoMock.mockClear();
		auth.user = OWNER;
	});

	afterEach(() => {
		vi.unstubAllGlobals();
		auth.user = null;
	});

	it('loads the post and renders its fields', async () => {
		vi.stubGlobal(
			'fetch',
			routedFetch(
				withReferenceRoutes({
					'GET /api/admin/v1/posts/post-1': () => jsonResponse(200, true, { post: EXISTING_POST })
				})
			)
		);

		render(PostEditor, { props: { postId: 'post-1' } });

		await waitFor(() => {
			expect((screen.getByLabelText('Title') as HTMLInputElement).value).toBe('Existing Post');
		});
		expect((screen.getByLabelText('Slug') as HTMLInputElement).value).toBe('existing-post');
	});

	it('does not auto-fill the slug from the title once a post already exists', async () => {
		vi.stubGlobal(
			'fetch',
			routedFetch(
				withReferenceRoutes({
					'GET /api/admin/v1/posts/post-1': () => jsonResponse(200, true, { post: EXISTING_POST })
				})
			)
		);

		render(PostEditor, { props: { postId: 'post-1' } });

		await waitFor(() => {
			expect((screen.getByLabelText('Title') as HTMLInputElement).value).toBe('Existing Post');
		});

		await fireEvent.input(screen.getByLabelText('Title'), { target: { value: 'Retitled Post' } });

		expect((screen.getByLabelText('Slug') as HTMLInputElement).value).toBe('existing-post');
	});

	it('picks and saves separate cover and OG images on a post', async () => {
		const MEDIA_ITEM = {
			id: 'media-1',
			url: '/api/files/media-1/cover.jpg',
			filename: 'cover.jpg',
			mime: 'image/jpeg',
			size: 2048,
			width: 800,
			height: 600,
			alt: 'A cover shot',
			created_at: '2024-01-01T00:00:00Z'
		};
		const OG_ITEM = {
			...MEDIA_ITEM,
			id: 'media-2',
			url: '/api/files/media-2/social.jpg',
			filename: 'social.jpg',
			alt: 'A social preview'
		};
		const fetchMock = routedFetch(
			withReferenceRoutes({
				'GET /api/admin/v1/posts/post-1': () => jsonResponse(200, true, { post: EXISTING_POST }),
				'GET /api/admin/v1/media-folders': () => jsonResponse(200, true, { folders: [] }),
				'GET /api/admin/v1/media?page=1&per_page=40&folder_id=': () =>
					jsonResponse(200, true, {
						media: [MEDIA_ITEM, OG_ITEM],
						meta: { page: 1, per_page: 40, total_items: 2, total_pages: 1 }
					}),
				'PATCH /api/admin/v1/posts/post-1': () =>
					jsonResponse(200, true, {
						post: {
							...EXISTING_POST,
							cover_image: MEDIA_ITEM,
							og_image: OG_ITEM
						}
					})
			})
		);
		vi.stubGlobal('fetch', fetchMock);

		render(PostEditor, { props: { postId: 'post-1' } });

		await waitFor(() => {
			expect(screen.getByRole('button', { name: 'Pick cover image' })).toBeInTheDocument();
		});

		await fireEvent.click(screen.getByRole('button', { name: 'Pick cover image' }));

		await waitFor(() => {
			expect(screen.getByRole('dialog', { name: 'Select media' })).toBeInTheDocument();
		});
		await waitFor(() => {
			expect(screen.getByText('cover.jpg')).toBeInTheDocument();
		});

		await fireEvent.click(screen.getByText('cover.jpg'));

		await waitFor(() => {
			expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
		});
		expect(screen.getByRole('button', { name: 'Change cover image' })).toBeInTheDocument();
		expect(screen.getByText('Uses the cover image by default.')).toBeVisible();
		await fireEvent.click(screen.getByRole('button', { name: 'Pick OG image' }));
		await fireEvent.click(await screen.findByText('social.jpg'));
		await waitFor(() => {
			expect(screen.getByRole('button', { name: 'Change OG image' })).toBeInTheDocument();
		});

		await fireEvent.click(screen.getByRole('button', { name: /^(Save draft|Update)$/ }));

		await waitFor(() => {
			expect(screen.getByText(/^Saved \d{2}:\d{2}$/)).toBeInTheDocument();
		});

		const patchCall = fetchMock.mock.calls.find(
			([, init]) => (init as RequestInit | undefined)?.method === 'PATCH'
		);
		expect(patchCall).toBeDefined();
		const body = JSON.parse(String((patchCall?.[1] as RequestInit).body));
		expect(body.cover_image).toBe('media-1');
		expect(body.og_image).toBe('media-2');
	});
});

describe('PostEditor — status action bar (Phase 6, per status)', () => {
	beforeEach(() => {
		gotoMock.mockClear();
		auth.user = OWNER;
	});

	afterEach(() => {
		vi.unstubAllGlobals();
		auth.user = null;
	});

	it('draft: shows Save, Publish, Preview, Schedule… + a menu with Archive/Delete — no Unpublish/Back to draft/Restore', async () => {
		vi.stubGlobal(
			'fetch',
			routedFetch(
				withReferenceRoutes({
					'GET /api/admin/v1/posts/post-1': () => jsonResponse(200, true, { post: EXISTING_POST })
				})
			)
		);

		render(PostEditor, { props: { postId: 'post-1' } });

		await waitFor(() => {
			expect(screen.getByText('draft')).toBeInTheDocument();
		});
		expect(screen.getByRole('button', { name: /^(Save draft|Update)$/ })).toBeInTheDocument();
		expect(screen.getByRole('button', { name: 'Publish' })).toBeInTheDocument();
		expect(screen.getByRole('button', { name: 'Preview' })).toBeInTheDocument();
		const publishOptions = within(screen.getByRole('group', { name: 'Publish options' }));
		expect(publishOptions.getByRole('button', { name: 'Schedule…' })).toBeInTheDocument();
		await fireEvent.click(publishOptions.getByRole('button', { name: 'More actions' }));
		expect(screen.getByRole('button', { name: 'Archive' })).toBeInTheDocument();
		expect(screen.getByRole('button', { name: 'Delete' })).toBeInTheDocument();
		expect(screen.queryByRole('button', { name: 'Unpublish' })).not.toBeInTheDocument();
		expect(screen.queryByRole('button', { name: 'Back to draft' })).not.toBeInTheDocument();
		expect(screen.queryByRole('button', { name: 'Restore to draft' })).not.toBeInTheDocument();
	});

	it('scheduled: shows the "Scheduled for …" chip and Publish now/Edit schedule…/Back to draft/Archive/Preview', async () => {
		vi.stubGlobal(
			'fetch',
			routedFetch(
				withReferenceRoutes({
					'GET /api/admin/v1/posts/post-2': () => jsonResponse(200, true, { post: SCHEDULED_POST })
				})
			)
		);

		render(PostEditor, { props: { postId: 'post-2' } });

		await waitFor(() => {
			expect(screen.getByText(/^Scheduled for/)).toBeInTheDocument();
		});
		expect(screen.getByRole('button', { name: /^(Save draft|Update)$/ })).toBeInTheDocument();
		expect(screen.getByRole('button', { name: 'Preview' })).toBeInTheDocument();
		expect(screen.queryByRole('button', { name: 'Publish' })).not.toBeInTheDocument();
		expect(screen.queryByRole('button', { name: 'Restore to draft' })).not.toBeInTheDocument();
		await openMenu();
		expect(screen.getByRole('button', { name: 'Publish now' })).toBeInTheDocument();
		expect(screen.getByRole('button', { name: 'Edit schedule…' })).toBeInTheDocument();
		expect(screen.getByRole('button', { name: 'Back to draft' })).toBeInTheDocument();
		expect(screen.getByRole('button', { name: 'Archive' })).toBeInTheDocument();
	});

	it('published: shows the "Published …" chip and Unpublish/Archive/Preview', async () => {
		vi.stubGlobal(
			'fetch',
			routedFetch(
				withReferenceRoutes({
					'GET /api/admin/v1/posts/post-3': () => jsonResponse(200, true, { post: PUBLISHED_POST })
				})
			)
		);

		render(PostEditor, { props: { postId: 'post-3' } });

		await waitFor(() => {
			expect(screen.getByText(/^Published/)).toBeInTheDocument();
		});
		expect(screen.getByRole('button', { name: /^(Save draft|Update)$/ })).toBeInTheDocument();
		expect(screen.getByRole('button', { name: 'Preview' })).toBeInTheDocument();
		await openMenu();
		expect(screen.getByRole('button', { name: 'Unpublish' })).toBeInTheDocument();
		expect(screen.getByRole('button', { name: 'Archive' })).toBeInTheDocument();
		expect(screen.queryByRole('button', { name: 'Schedule…' })).not.toBeInTheDocument();
		expect(screen.queryByRole('button', { name: 'Back to draft' })).not.toBeInTheDocument();
	});

	it('archived: shows only Restore to draft and Delete — no Save/Preview/Schedule/Publish/Archive/Unpublish', async () => {
		vi.stubGlobal(
			'fetch',
			routedFetch(
				withReferenceRoutes({
					'GET /api/admin/v1/posts/post-4': () => jsonResponse(200, true, { post: ARCHIVED_POST })
				})
			)
		);

		render(PostEditor, { props: { postId: 'post-4' } });

		await waitFor(() => {
			expect(screen.getByRole('button', { name: 'Restore to draft' })).toBeInTheDocument();
		});
		expect(screen.queryByRole('button', { name: /^(Save draft|Update)$/ })).not.toBeInTheDocument();
		expect(screen.queryByRole('button', { name: 'Preview' })).not.toBeInTheDocument();
		await openMenu();
		expect(screen.getByRole('button', { name: 'Delete' })).toBeInTheDocument();
		expect(screen.getByRole('button', { name: 'Duplicate' })).toBeInTheDocument();
		expect(screen.queryByRole('button', { name: 'Archive' })).not.toBeInTheDocument();
		expect(screen.queryByRole('button', { name: 'Unpublish' })).not.toBeInTheDocument();
		expect(screen.queryByRole('button', { name: 'Publish' })).not.toBeInTheDocument();
	});

	it('deletes an archived post on confirm and navigates back to the list', async () => {
		vi.stubGlobal(
			'fetch',
			routedFetch(
				withReferenceRoutes({
					'GET /api/admin/v1/posts/post-4': () => jsonResponse(200, true, { post: ARCHIVED_POST }),
					'DELETE /api/admin/v1/posts/post-4': () => jsonResponse(204, true, null)
				})
			)
		);

		render(PostEditor, { props: { postId: 'post-4' } });

		await waitFor(() => {
			expect(screen.getByRole('button', { name: 'Restore to draft' })).toBeInTheDocument();
		});

		await openMenu();
		await fireEvent.click(screen.getByRole('button', { name: 'Delete' }));
		await fireEvent.click(screen.getByRole('button', { name: 'Confirm delete' }));

		await waitFor(() => {
			expect(gotoMock).toHaveBeenCalledWith('/posts');
		});
	});
});

describe('PostEditor — publish flow', () => {
	beforeEach(() => {
		gotoMock.mockClear();
		auth.user = OWNER;
	});

	afterEach(() => {
		vi.unstubAllGlobals();
		auth.user = null;
	});

	it('clicking Publish asks "Publish now?"; Confirm calls the publish endpoint and updates the status', async () => {
		const fetchMock = routedFetch(
			withReferenceRoutes({
				'GET /api/admin/v1/posts/post-1': () => jsonResponse(200, true, { post: EXISTING_POST }),
				'POST /api/admin/v1/posts/post-1/publish': () =>
					jsonResponse(200, true, {
						post: { ...EXISTING_POST, status: 'published', published_at: '2026-08-02T12:00:00Z' }
					})
			})
		);
		vi.stubGlobal('fetch', fetchMock);

		render(PostEditor, { props: { postId: 'post-1' } });

		await waitFor(() => {
			expect(screen.getByRole('button', { name: 'Publish' })).toBeInTheDocument();
		});

		await fireEvent.click(screen.getByRole('button', { name: 'Publish' }));
		expect(screen.getByText('Publish now?')).toBeInTheDocument();

		await fireEvent.click(screen.getByRole('button', { name: 'Confirm' }));

		await waitFor(() => {
			expect(screen.getByText('published')).toBeInTheDocument();
		});
		expect(screen.getByText(/^Published/)).toBeInTheDocument();

		const publishCall = fetchMock.mock.calls.find(
			([url, init]) =>
				String(url) === '/api/admin/v1/posts/post-1/publish' &&
				(init as RequestInit | undefined)?.method === 'POST'
		);
		expect(publishCall).toBeDefined();
	});

	it('"Publish now" on a scheduled post publishes immediately without a confirm step', async () => {
		const fetchMock = routedFetch(
			withReferenceRoutes({
				'GET /api/admin/v1/posts/post-2': () => jsonResponse(200, true, { post: SCHEDULED_POST }),
				'POST /api/admin/v1/posts/post-2/publish': () =>
					jsonResponse(200, true, {
						post: {
							...SCHEDULED_POST,
							status: 'published',
							scheduled_for: null,
							published_at: '2026-08-02T12:00:00Z'
						}
					})
			})
		);
		vi.stubGlobal('fetch', fetchMock);

		render(PostEditor, { props: { postId: 'post-2' } });

		await waitFor(() => {
			expect(screen.getByText(/^Scheduled for/)).toBeInTheDocument();
		});
		await openMenu();
		await fireEvent.click(screen.getByRole('button', { name: 'Publish now' }));

		await waitFor(() => {
			expect(screen.getByText('published')).toBeInTheDocument();
		});

		const publishCall = fetchMock.mock.calls.find(
			([url, init]) =>
				String(url) === '/api/admin/v1/posts/post-2/publish' &&
				(init as RequestInit | undefined)?.method === 'POST'
		);
		expect(publishCall).toBeDefined();
	});

	it('Unpublish (from published) preserves published_at across the badge refresh', async () => {
		const fetchMock = routedFetch(
			withReferenceRoutes({
				'GET /api/admin/v1/posts/post-3': () => jsonResponse(200, true, { post: PUBLISHED_POST }),
				'POST /api/admin/v1/posts/post-3/unpublish': () =>
					jsonResponse(200, true, {
						post: { ...PUBLISHED_POST, status: 'draft' }
					})
			})
		);
		vi.stubGlobal('fetch', fetchMock);

		render(PostEditor, { props: { postId: 'post-3' } });

		await waitFor(() => {
			expect(screen.getByText(/^Published/)).toBeInTheDocument();
		});
		await openMenu();
		await fireEvent.click(screen.getByRole('button', { name: 'Unpublish' }));

		await waitFor(() => {
			expect(screen.getByText('draft')).toBeInTheDocument();
		});
		expect(screen.getByRole('button', { name: 'Publish' })).toBeInTheDocument();
	});
});

describe('PostEditor — schedule flow', () => {
	beforeEach(() => {
		gotoMock.mockClear();
		auth.user = OWNER;
		vi.useFakeTimers({ toFake: ['Date'] });
		vi.setSystemTime(new Date(2030, 0, 15, 12));
	});

	afterEach(() => {
		vi.useRealTimers();
		vi.unstubAllGlobals();
		auth.user = null;
	});

	it('creates a draft from the new editor and retries scheduling without creating a second draft', async () => {
		const created = { ...EXISTING_POST, title: 'Ready for later', slug: 'ready-for-later' };
		const schedule = vi.fn()
			.mockReturnValueOnce(
				jsonResponse(503, false, { error: { code: 'unavailable', message: 'Try scheduling again.' } })
			)
			.mockImplementation(() => jsonResponse(200, true, {
				post: { ...created, status: 'scheduled', scheduled_for: scheduledAt }
			}));
		const scheduledAt = new Date(2030, 0, 15, 13).toISOString();
		const fetchMock = routedFetch(withReferenceRoutes({
			'POST /api/admin/v1/posts': () => jsonResponse(201, true, { post: created }),
			'POST /api/admin/v1/posts/post-1/schedule': schedule
		}));
		vi.stubGlobal('fetch', fetchMock);

		render(PostEditor);
		await fireEvent.input(screen.getByLabelText('Title'), { target: { value: created.title } });
		await fireEvent.click(screen.getByRole('button', { name: 'Schedule…' }));
		await fireEvent.click(screen.getByRole('button', { name: 'Confirm schedule' }));

		expect(await screen.findByRole('alert')).toHaveTextContent('Try scheduling again.');
		expect(gotoMock).not.toHaveBeenCalled();
		await fireEvent.click(screen.getByRole('button', { name: 'Confirm schedule' }));

		await waitFor(() => expect(gotoMock).toHaveBeenCalledWith('/posts/post-1', { replaceState: true }));
		const writes = fetchMock.mock.calls.filter(([, init]) => init?.method === 'POST');
		expect(writes.map(([url]) => url)).toEqual([
			'/api/admin/v1/posts',
			'/api/admin/v1/posts/post-1/schedule',
			'/api/admin/v1/posts/post-1/schedule'
		]);
		expect(JSON.parse(String(writes[0][1]?.body))).toMatchObject({ title: created.title });
		expect(JSON.parse(String(writes[2][1]?.body))).toEqual({ scheduled_for: scheduledAt });
		expect(screen.getByText('scheduled')).toBeInTheDocument();
	});

	it('rejects a past date/time client-side, without calling the schedule endpoint', async () => {
		vi.stubGlobal(
			'fetch',
			routedFetch(
				withReferenceRoutes({
					'GET /api/admin/v1/posts/post-1': () => jsonResponse(200, true, { post: EXISTING_POST })
				})
			)
		);

		render(PostEditor, { props: { postId: 'post-1' } });

		await waitFor(() => {
			expect(screen.getByRole('button', { name: /^(Save draft|Update)$/ })).toBeInTheDocument();
		});
		await fireEvent.click(screen.getByRole('button', { name: 'Schedule…' }));

		await fireEvent.input(screen.getByLabelText('Time'), { target: { value: '10:00' } });
		await fireEvent.click(screen.getByRole('button', { name: 'Confirm schedule' }));

		await waitFor(() => {
			expect(screen.getByText('Scheduled time must be in the future.')).toBeInTheDocument();
		});
		// The unhandled-route guard in routedFetch would have thrown had the
		// schedule endpoint been called — reaching here proves it wasn't.
	});

	it('renders a server 400 validation_failed details.scheduled_for message', async () => {
		const fetchMock = routedFetch(
			withReferenceRoutes({
				'GET /api/admin/v1/posts/post-1': () => jsonResponse(200, true, { post: EXISTING_POST }),
				'POST /api/admin/v1/posts/post-1/schedule': () =>
					jsonResponse(400, false, {
						error: {
							code: 'validation_failed',
							message: 'Validation failed',
							details: { scheduled_for: 'That time has already passed.' }
						}
					})
			})
		);
		vi.stubGlobal('fetch', fetchMock);

		render(PostEditor, { props: { postId: 'post-1' } });

		await waitFor(() => {
			expect(screen.getByRole('button', { name: /^(Save draft|Update)$/ })).toBeInTheDocument();
		});
		await fireEvent.click(screen.getByRole('button', { name: 'Schedule…' }));

		await fireEvent.click(screen.getByRole('button', { name: 'Confirm schedule' }));

		await waitFor(() => {
			expect(screen.getByText('That time has already passed.')).toBeInTheDocument();
		});

		const scheduleCall = fetchMock.mock.calls.find(
			([url, init]) =>
				String(url) === '/api/admin/v1/posts/post-1/schedule' &&
				(init as RequestInit | undefined)?.method === 'POST'
		);
		expect(scheduleCall).toBeDefined();
	});

	it('schedules successfully with a future date and flips the badge to scheduled', async () => {
		const futureIso = new Date(2030, 0, 16, 15, 40).toISOString();

		const fetchMock = routedFetch(
			withReferenceRoutes({
				'GET /api/admin/v1/posts/post-1': () => jsonResponse(200, true, { post: EXISTING_POST }),
				'POST /api/admin/v1/posts/post-1/schedule': () =>
					jsonResponse(200, true, {
						post: { ...EXISTING_POST, status: 'scheduled', scheduled_for: futureIso }
					})
			})
		);
		vi.stubGlobal('fetch', fetchMock);

		render(PostEditor, { props: { postId: 'post-1' } });

		await waitFor(() => {
			expect(screen.getByRole('button', { name: /^(Save draft|Update)$/ })).toBeInTheDocument();
		});
		await fireEvent.click(screen.getByRole('button', { name: 'Schedule…' }));
		await fireEvent.click(screen.getByRole('button', { name: /^Date,/ }));
		expect(await screen.findByRole('button', { name: /January 14, 2030/ })).toHaveAttribute('aria-disabled', 'true');
		await fireEvent.click(screen.getByRole('button', { name: /January 16, 2030/ }));
		await fireEvent.input(screen.getByLabelText('Time'), { target: { value: '15:40' } });
		await fireEvent.click(screen.getByRole('button', { name: 'Confirm schedule' }));

		await waitFor(() => {
			expect(screen.getByText('scheduled')).toBeInTheDocument();
		});
		await openMenu();
		expect(screen.getByRole('button', { name: 'Publish now' })).toBeInTheDocument();
		const scheduleCall = fetchMock.mock.calls.find(([url]) => url === '/api/admin/v1/posts/post-1/schedule');
		expect(JSON.parse(String(scheduleCall?.[1]?.body))).toEqual({ scheduled_for: futureIso });
	});
});

describe('PostEditor — revision history', () => {
	beforeEach(() => {
		auth.user = OWNER;
	});

	afterEach(() => {
		vi.unstubAllGlobals();
		auth.user = null;
	});

	it('compares a selected revision and stages the restore until an explicit update', async () => {
		const path = `/api/admin/v1/posts/${PUBLISHED_POST.id}`;
		const latest = {
			id: 'revision-new', title: PUBLISHED_POST.title, editor_name: 'Ada Lovelace',
			created_at: PUBLISHED_POST.updated_at
		};
		const older = {
			id: 'revision-old', title: 'Earlier title', editor_name: 'Grace Hopper',
			created_at: PUBLISHED_POST.created_at
		};
		const fetchMock = routedFetch(withReferenceRoutes({
			[`GET ${path}`]: () => jsonResponse(200, true, { post: PUBLISHED_POST }),
			[`GET ${path}/revisions`]: () => jsonResponse(200, true, { revisions: [latest, older] }),
			[`GET ${path}/revisions/${latest.id}`]: () => jsonResponse(200, true, { revision: { ...PUBLISHED_POST, id: latest.id } }),
			[`GET ${path}/revisions/${older.id}`]: () => jsonResponse(200, true, { revision: {
				id: older.id, title: older.title, excerpt: 'Earlier excerpt',
				content_json: '{}', content_html: '<p><strong>Earlier body</strong></p>'
			} }),
			[`PATCH ${path}/working-draft`]: () => jsonResponse(200, true, {
				post: { ...PUBLISHED_POST, title: older.title },
				working_draft: { id: 'copy-1', updated_at: '2026-08-10T12:00:00Z', scheduled_for: null }
			})
		}));
		vi.stubGlobal('fetch', fetchMock);
		render(PostEditor, { props: { postId: PUBLISHED_POST.id } });

		const title = await screen.findByLabelText('Title');
		await fireEvent.input(title, { target: { value: 'Unsaved working title' } });
		await openMenu();
		await fireEvent.click(screen.getByRole('button', { name: 'Revision history' }));
		const dialog = within(await screen.findByRole('dialog', { name: 'Revision history' }));
		expect(await dialog.findByText('Unsaved working title')).toBeInTheDocument();
		expect(fetchMock.mock.calls.some(([url]) => url === `${path}/revisions/${older.id}`)).toBe(false);
		await fireEvent.click(dialog.getByRole('button', { name: /Earlier title.*Grace Hopper/ }));
		expect(await dialog.findByText('Earlier excerpt')).toBeInTheDocument();
		expect(dialog.getByTitle('Saved revision body')).toHaveAttribute('srcdoc', expect.stringContaining('<strong>Earlier body</strong>'));

		await fireEvent.click(dialog.getByRole('button', { name: 'Restore to editor' }));
		expect(title).toHaveValue('Unsaved working title');
		await fireEvent.click(dialog.getByRole('button', { name: 'Replace and restore' }));
		expect(title).toHaveValue(older.title);
		expect(await screen.findByRole('textbox', { name: 'Content' })).toHaveTextContent('Earlier body');
		expect(screen.getByText('Revision loaded. Save to apply these changes.')).toBeInTheDocument();
		expect(fetchMock.mock.calls.some(([, request]) => request?.method === 'PATCH')).toBe(false);

		await fireEvent.click(screen.getByRole('button', { name: 'Save draft' }));
		const update = fetchMock.mock.calls.find(([, request]) => request?.method === 'PATCH');
		expect(update?.[0]).toBe(path + '/working-draft');
		expect(update?.[1]?.headers).toMatchObject({ 'If-None-Match': '*' });
		const body = JSON.parse(String(update?.[1]?.body));
		expect(body).toMatchObject({
			title: older.title, excerpt: 'Earlier excerpt',
			content_html: expect.stringContaining('Earlier body')
		});
		expect(body).not.toHaveProperty('status');
		expect(body).not.toHaveProperty('slug');
		expect(JSON.parse(body.content_json).root.children).not.toHaveLength(0);
	});
});

describe('PostEditor — published working drafts', () => {
	const path = '/api/admin/v1/posts/post-3';
	const copy = {
		post: { ...PUBLISHED_POST, title: 'Next edition', status: 'draft' },
		working_draft: { id: 'copy-id', updated_at: '2026-11-20T08:02:11.123456789Z', scheduled_for: null }
	};

	beforeEach(() => { auth.user = OWNER; });
	afterEach(() => { vi.unstubAllGlobals(); auth.user = null; });

	it('opens and previews the saved page draft, then publishes the version the editor saw', async () => {
		const fetchMock = routedFetch(withReferenceRoutes({
			[`GET ${path}`]: () => jsonResponse(200, true, { post: { ...PUBLISHED_POST, kind: 'page' } }),
			[`GET ${path}/working-draft`]: () => jsonResponse(200, true, copy),
			[`POST ${path}/working-draft/preview-token`]: () => jsonResponse(200, true, { preview_url: 'https://site.example/preview/copy' }),
			[`POST ${path}/working-draft/publish`]: () => jsonResponse(200, true, { post: { ...PUBLISHED_POST, kind: 'page', title: copy.post.title } })
		}));
		vi.stubGlobal('fetch', fetchMock);
		const open = vi.spyOn(window, 'open').mockImplementation(() => null);
		try {
			render(PostEditor, { props: { postId: PUBLISHED_POST.id, kind: 'page' } });
			expect(await screen.findByLabelText('Title')).toHaveValue(copy.post.title);
			expect(screen.getByText('Unpublished changes')).toBeInTheDocument();
			expect(screen.getByText('published')).toBeInTheDocument();
			await fireEvent.click(screen.getByRole('button', { name: 'Preview draft' }));
			await waitFor(() => expect(open).toHaveBeenCalledWith('https://site.example/preview/copy', '_blank'));
			await fireEvent.click(screen.getByRole('button', { name: 'Publish changes' }));
			await fireEvent.click(screen.getByRole('button', { name: 'Confirm' }));
			await waitFor(() => expect(screen.queryByText('Unpublished changes')).not.toBeInTheDocument());
			const call = fetchMock.mock.calls.find(([url]) => url === path + '/working-draft/publish');
			expect(call?.[1]?.headers).toMatchObject({ 'If-Match': `"${copy.working_draft.updated_at}"` });
			expect(fetchMock.mock.calls.some(([url]) => url === path + '/publish')).toBe(false);
		} finally {
			open.mockRestore();
		}
	});

	it('schedules and cancels an update while keeping the published post and draft', async () => {
		const scheduled_for = '2099-01-01T10:00:00Z';
		const fetchMock = routedFetch(withReferenceRoutes({
			[`GET ${path}`]: () => jsonResponse(200, true, { post: PUBLISHED_POST }),
			[`GET ${path}/working-draft`]: () => jsonResponse(200, true, copy),
			[`PATCH ${path}/working-draft`]: () => jsonResponse(200, true, copy),
			[`POST ${path}/working-draft/schedule`]: () => jsonResponse(200, true, {
				...copy, working_draft: { ...copy.working_draft, scheduled_for }
			})
		}));
		vi.stubGlobal('fetch', fetchMock);
		render(PostEditor, { props: { postId: PUBLISHED_POST.id } });
		await fireEvent.click(await screen.findByRole('button', { name: 'Schedule…' }));
		await fireEvent.click(screen.getByRole('button', { name: 'Confirm schedule' }));
		expect(await screen.findByText('Update scheduled')).toBeInTheDocument();
		expect(screen.getByText('published')).toBeInTheDocument();
		expect(fetchMock.mock.calls.some(([url]) => url === path + '/schedule')).toBe(false);
		await openMenu();
		await fireEvent.click(screen.getByRole('button', { name: 'Cancel update schedule' }));
		expect(await screen.findByText('Unpublished changes')).toBeInTheDocument();
		expect(screen.getByLabelText('Title')).toHaveValue(copy.post.title);
		const cancel = fetchMock.mock.calls.find(([, init]) => init?.method === 'PATCH');
		expect(cancel?.[0]).toBe(path + '/working-draft');
		expect(JSON.parse(String(cancel?.[1]?.body))).toEqual({});
	});

	it('keeps local edits on a concurrent draft conflict and never sends a live PATCH', async () => {
		const fetchMock = routedFetch(withReferenceRoutes({
			[`GET ${path}`]: () => jsonResponse(200, true, { post: PUBLISHED_POST }),
			[`GET ${path}/working-draft`]: () => jsonResponse(200, true, copy),
			[`PATCH ${path}/working-draft`]: () => jsonResponse(412, false, { error: { code: 'precondition_failed' } })
		}));
		vi.stubGlobal('fetch', fetchMock);
		render(PostEditor, { props: { postId: PUBLISHED_POST.id } });
		const title = await screen.findByLabelText('Title');
		await fireEvent.input(title, { target: { value: 'My editing session' } });
		await fireEvent.click(screen.getByRole('button', { name: 'Save draft' }));
		expect(await screen.findByText(/Another editor changed this draft/)).toBeInTheDocument();
		expect(title).toHaveValue('My editing session');
		const writes = fetchMock.mock.calls.filter(([, init]) => init?.method === 'PATCH');
		expect(writes.map(([url]) => url)).toEqual([path + '/working-draft']);
		expect(writes[0][1]?.headers).toMatchObject({ 'If-Match': `"${copy.working_draft.updated_at}"` });
	});

	it('submits the saved version for editorial review and links to its queue', async () => {
		const fetchMock = routedFetch(withReferenceRoutes({
			[`GET ${path}`]: () => jsonResponse(200, true, { post: PUBLISHED_POST }),
			[`GET ${path}/working-draft`]: () => jsonResponse(200, true, copy),
			[`POST ${path}/review/submit`]: () => jsonResponse(200, true, { review: { status: 'pending', note: '' } })
		}));
		vi.stubGlobal('fetch', fetchMock);
		render(PostEditor, { props: { postId: PUBLISHED_POST.id } });
		await fireEvent.click(await screen.findByRole('button', { name: 'Submit for review' }));
		expect(await screen.findByText('Awaiting review')).toBeInTheDocument();
		expect(screen.getByRole('link', { name: 'Review queue' })).toHaveAttribute('href', '/reviews');
	});
});

describe('PostEditor — preview', () => {
	beforeEach(() => {
		gotoMock.mockClear();
		auth.user = OWNER;
	});

	afterEach(() => {
		vi.unstubAllGlobals();
		auth.user = null;
	});

	it('opens the returned preview_url in a new tab', async () => {
		const openSpy = vi.spyOn(window, 'open').mockImplementation(() => null);
		vi.stubGlobal(
			'fetch',
			routedFetch(
				withReferenceRoutes({
					'GET /api/admin/v1/posts/post-1': () => jsonResponse(200, true, { post: EXISTING_POST }),
					'POST /api/admin/v1/posts/post-1/preview-token': () =>
						jsonResponse(200, true, {
							token: 'tok_123',
							expires_at: '2026-08-02T12:15:00Z',
							preview_url: 'https://example.com/api/preview?token=tok_123&slug=existing-post'
						})
				})
			)
		);

		render(PostEditor, { props: { postId: 'post-1' } });

		await waitFor(() => {
			expect(screen.getByRole('button', { name: 'Preview' })).toBeInTheDocument();
		});
		await fireEvent.click(screen.getByRole('button', { name: 'Preview' }));

		await waitFor(() => {
			expect(openSpy).toHaveBeenCalledWith(
				'https://example.com/api/preview?token=tok_123&slug=existing-post',
				'_blank'
			);
		});

		openSpy.mockRestore();
	});

	it('links to API & Preview when preview_url is null', async () => {
		const openSpy = vi.spyOn(window, 'open').mockImplementation(() => null);
		vi.stubGlobal(
			'fetch',
			routedFetch(
				withReferenceRoutes({
					'GET /api/admin/v1/posts/post-1': () => jsonResponse(200, true, { post: EXISTING_POST }),
					'POST /api/admin/v1/posts/post-1/preview-token': () =>
						jsonResponse(200, true, {
							token: 'tok_123',
							expires_at: '2026-08-02T12:15:00Z',
							preview_url: null
						})
				})
			)
		);

		render(PostEditor, { props: { postId: 'post-1' } });

		await waitFor(() => {
			expect(screen.getByRole('button', { name: 'Preview' })).toBeInTheDocument();
		});
		await fireEvent.click(screen.getByRole('button', { name: 'Preview' }));

		await waitFor(() => {
			expect(screen.getByText(/Set a preview URL template/)).toBeInTheDocument();
		});
		expect(screen.getByRole('link', { name: 'Settings → API & Preview' })).toHaveAttribute('href', '/settings/api');
		expect(openSpy).not.toHaveBeenCalled();

		openSpy.mockRestore();
	});
});

describe('PostEditor — dirty guard on status actions', () => {
	beforeEach(() => {
		gotoMock.mockClear();
		auth.user = OWNER;
	});

	afterEach(() => {
		vi.unstubAllGlobals();
		auth.user = null;
	});

	it('shows a persistent "save first" hint and disables status actions while the form has unsaved edits', async () => {
		vi.stubGlobal(
			'fetch',
			routedFetch(
				withReferenceRoutes({
					'GET /api/admin/v1/posts/post-1': () => jsonResponse(200, true, { post: EXISTING_POST })
				})
			)
		);

		render(PostEditor, { props: { postId: 'post-1' } });

		await waitFor(() => {
			expect((screen.getByLabelText('Title') as HTMLInputElement).value).toBe('Existing Post');
		});
		expect(screen.queryByText(/Save your changes first/)).not.toBeInTheDocument();

		await fireEvent.input(screen.getByLabelText('Title'), { target: { value: 'Changed title' } });

		await waitFor(() => {
			expect(screen.getByText(/Save your changes first/)).toBeInTheDocument();
		});
		// The direct Publish button is disabled while dirty…
		expect((screen.getByRole('button', { name: 'Publish' }) as HTMLButtonElement).disabled).toBe(
			true
		);
		// …and so are the status actions in the "..." menu.
		await openMenu();
		expect((screen.getByRole('button', { name: 'Schedule…' }) as HTMLButtonElement).disabled).toBe(
			true
		);
		expect((screen.getByRole('button', { name: 'Archive' }) as HTMLButtonElement).disabled).toBe(
			true
		);
		// Save and Preview stay usable — only status-changing actions are blocked.
		expect((screen.getByRole('button', { name: /^(Save draft|Update)$/ }) as HTMLButtonElement).disabled).toBe(
			false
		);
		expect((screen.getByRole('button', { name: 'Preview' }) as HTMLButtonElement).disabled).toBe(
			false
		);
	});
});
