import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';

const gotoMock = vi.fn();
vi.mock('$app/navigation', () => ({ goto: (...args: unknown[]) => gotoMock(...args) }));
import Page from './+page.svelte';

const SOURCE = '---\ntitle: Imported article\ntags: [Release]\n---\n# Hello\n\nA **bold** paragraph.';

function file(source = SOURCE, name = 'article.md') {
	const result = new File([source], name, { type: 'text/markdown' });
	Object.defineProperty(result, 'arrayBuffer', { value: async () => new TextEncoder().encode(source).buffer });
	return result;
}

function mockAPI(conflict = false) {
	return vi.fn(async (url: RequestInfo | URL, init?: RequestInit) => {
		const payload = JSON.parse(String(init?.body));
		const preview = {
			title: payload.title ?? 'Imported article', slug: payload.slug ?? 'imported-article', excerpt: '',
			content_json: payload.content_json, content_html: '<h1>Hello</h1><p>A <strong>bold</strong> paragraph.</p>',
			categories: [], tags: [{ name: 'Release', slug: 'release', existing_id: '' }], warnings: [],
			errors: conflict && payload.slug !== 'available-slug' ? { slug: 'This slug is already in use.' } : {}
		};
		return { ok: true, status: String(url).endsWith('/preview') ? 200 : 201,
			text: async () => JSON.stringify(String(url).endsWith('/preview') ? { preview } : { post: { id: 'imported-1' } }) };
	});
}

describe('Markdown import page', () => {
	afterEach(() => { vi.unstubAllGlobals(); gotoMock.mockClear(); });

	it('previews without saving and creates a draft only after confirmation', async () => {
		const fetchMock = mockAPI();
		vi.stubGlobal('fetch', fetchMock);
		render(Page);
		await fireEvent.change(screen.getByLabelText('Markdown file'), { target: { files: [file()] } });
		await waitFor(() => expect(screen.getByLabelText('Title')).toHaveValue('Imported article'));
		expect(fetchMock).toHaveBeenCalledTimes(1);
		expect(String(fetchMock.mock.calls[0][0])).toContain('/preview');
		expect(screen.getByText('Release')).toBeInTheDocument();
		expect(screen.getByText('(will be created)')).toBeInTheDocument();
		expect(screen.getByTitle('Markdown preview').getAttribute('srcdoc')).toContain('<strong>bold</strong>');
		await fireEvent.click(screen.getByRole('button', { name: 'Create draft' }));
		await waitFor(() => expect(gotoMock).toHaveBeenCalledWith('/posts/imported-1'));
		expect(String(fetchMock.mock.calls[1][0])).toBe('/api/admin/v1/posts/import/markdown');
		const saved = JSON.parse(String(fetchMock.mock.calls[1][1]?.body));
		expect(saved.markdown).toBe(SOURCE);
		expect(JSON.parse(saved.content_json).root.children.length).toBeGreaterThan(0);
	});

	it('requires a refreshed, valid preview after correcting a duplicate slug', async () => {
		vi.stubGlobal('fetch', mockAPI(true));
		render(Page);
		await fireEvent.change(screen.getByLabelText('Markdown file'), { target: { files: [file()] } });
		await waitFor(() => expect(screen.getByText('slug: This slug is already in use.')).toBeInTheDocument());
		expect(screen.getByRole('button', { name: 'Create draft' })).toBeDisabled();
		await fireEvent.input(screen.getByLabelText('Slug'), { target: { value: 'available-slug' } });
		expect(screen.getByRole('button', { name: 'Create draft' })).toBeDisabled();
		await fireEvent.click(screen.getByRole('button', { name: 'Refresh preview' }));
		await waitFor(() => expect(screen.getByRole('button', { name: 'Create draft' })).toBeEnabled());
	});

	it('rejects unsupported files before conversion or API calls', async () => {
		const fetchMock = mockAPI();
		vi.stubGlobal('fetch', fetchMock);
		render(Page);
		await fireEvent.change(screen.getByLabelText('Markdown file'), { target: { files: [file('body', 'archive.zip')] } });
		await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent('Choose a .md or .markdown file.'));
		expect(fetchMock).not.toHaveBeenCalled();
	});
});
