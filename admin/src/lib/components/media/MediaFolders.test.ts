import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { page } from '$app/state';
import { goto } from '$app/navigation';
import { mediaPicker } from '$lib/media-picker-state.svelte';
import MediaPicker from './MediaPicker.svelte';
import Page from '../../../routes/media/+page.svelte';

vi.mock('$app/state', async () => {
	const { SvelteURL } = await import('svelte/reactivity');
	return { page: { url: new SvelteURL('http://local.test/media') } };
});
vi.mock('$app/navigation', () => ({
	goto: vi.fn(async (url: URL) => { page.url.href = url.href; })
}));
beforeEach(() => {
	page.url.href = 'http://local.test/media';
	vi.mocked(goto).mockClear();
});

const folders = [
	{ id: 'press', name: 'Press', parent_id: '' },
	{ id: 'seasonal', name: 'Seasonal', parent_id: 'press' }
];
const cover = {
	id: 'cover', folder_id: 'seasonal', url: '/api/files/cover/photo.jpg', filename: 'photo.jpg',
	mime: 'image/jpeg', size: 1024, width: 80, height: 60, alt: '', created_at: '2026-01-01T09:00:00Z'
};
const listing = (files: typeof cover[]) => Response.json({
	media: files, meta: { page: 1, per_page: 40, total_items: files.length, total_pages: 1 }
});
const btn = (name: string) => screen.getByRole('button', { name });
const current = () => within(screen.getByRole('navigation', { name: 'Folder path' }));
async function openFolderMenu(label: string) {
	await fireEvent.keyDown(btn('Folder actions'), { key: 'ArrowDown' });
	await fireEvent.click(await screen.findByRole('menuitem', { name: label }));
}
async function selectDestination(label: string, value: string) {
	await fireEvent.keyDown(screen.getByRole('button', { name: label }), { key: 'ArrowDown' });
	await fireEvent.pointerUp(await screen.findByRole('option', { name: value }), { pointerType: 'mouse' });
}
afterEach(() => {
	vi.unstubAllGlobals();
	if (mediaPicker.open) mediaPicker.cancel();
});

it('opens nested folders in the editor picker, uploads into the current folder and picks the image', async () => {
	page.url.href = 'http://local.test/posts/example?folder=seasonal';
	let uploaded = false;
	const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
		const url = new URL(String(input), 'http://local.test');
		if (url.pathname.endsWith('/media-folders')) return Response.json({ folders });
		if (init?.method === 'POST') {
			expect((init.body as FormData).get('folder_id')).toBe('seasonal');
			uploaded = true;
			return Response.json({ media: cover }, { status: 201 });
		}
		return listing(uploaded && url.searchParams.get('folder_id') === 'seasonal' ? [cover] : []);
	});
	vi.stubGlobal('fetch', fetchMock);
	render(MediaPicker);
	const selection = mediaPicker.pick();
	await fireEvent.click(await screen.findByRole('button', { name: 'Open folder Press' }));
	await fireEvent.click(await screen.findByRole('button', { name: 'Open folder Seasonal' }));
	expect(current().getByRole('button', { name: 'Seasonal' })).toHaveAttribute('aria-current', 'location');
	expect(screen.queryByRole('button', { name: 'New folder' })).not.toBeInTheDocument();
	await fireEvent.change(screen.getByLabelText('Upload media'), { target: { files: [new File(['x'], 'photo.jpg', { type: 'image/jpeg' })] } });
	await fireEvent.click(await screen.findByText('photo.jpg'));
	expect(await selection).toEqual(cover);
	expect(goto).not.toHaveBeenCalled();
});

it('opens a shared folder, follows folder history and replaces a deleted location with root', async () => {
	page.url.href = 'http://local.test/media?view=grid&folder=seasonal';
	const api = vi.fn(async (input: RequestInfo | URL) => {
		const url = new URL(String(input), 'http://local.test');
		if (url.pathname.endsWith('/media-folders')) return Response.json({ folders });
		return listing(url.searchParams.get('folder_id') === 'seasonal' ? [cover] : []);
	});
	vi.stubGlobal('fetch', api);
	render(Page);
	expect(await current().findByRole('button', { name: 'Seasonal' })).toHaveAttribute('aria-current', 'location');
	expect(await screen.findByText('photo.jpg')).toBeInTheDocument();
	expect(goto).not.toHaveBeenCalled();

	await fireEvent.click(current().getByRole('button', { name: 'Press' }));
	expect(page.url.searchParams.get('folder')).toBe('press');
	expect(page.url.searchParams.get('view')).toBe('grid');
	expect(vi.mocked(goto).mock.calls[0][1]).toMatchObject({ replaceState: false });

	// SvelteKit exposes browser back/forward and address-bar navigations through page.url.
	page.url.searchParams.set('folder', 'seasonal');
	expect(await screen.findByText('photo.jpg')).toBeInTheDocument();
	await fireEvent.click(screen.getByText('photo.jpg'));
	expect(screen.getByRole('complementary', { name: 'Image details' })).toBeInTheDocument();
	page.url.searchParams.set('folder', 'press');
	await waitFor(() => expect(screen.queryByRole('complementary', { name: 'Image details' })).not.toBeInTheDocument());
	expect(current().getByRole('button', { name: 'Press' })).toHaveAttribute('aria-current', 'location');
	expect(goto).toHaveBeenCalledTimes(1);

	page.url.searchParams.set('folder', 'deleted-id');
	await waitFor(() => expect(page.url.searchParams.has('folder')).toBe(false));
	expect(current().getByRole('button', { name: 'Media library' })).toHaveAttribute('aria-current', 'location');
	expect(vi.mocked(goto).mock.calls[1][1]).toMatchObject({ replaceState: true });
	expect(goto).toHaveBeenCalledTimes(2);
});

it('organizes folders, moves a file to root, and distinguishes a global search from browsing root', async () => {
	let tree = folders.map(folder => ({ ...folder }));
	let image = { ...cover };
	const api = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
		const url = new URL(String(input), 'http://local.test');
		const body = init?.body ? JSON.parse(String(init.body)) : {};
		if (url.pathname.endsWith('/media-folders') && !init?.method) return Response.json({ folders: tree });
		if (url.pathname.endsWith('/media-folders') && init?.method === 'POST') {
			expect(body).toEqual({ name: 'Launch', parent_id: 'press' });
			const folder = { id: 'new', ...body };
			tree.push(folder);
			return Response.json({ folder });
		}
		if (url.pathname.endsWith('/media-folders/new')) {
			if (init?.method === 'DELETE') {
				tree = tree.filter(folder => folder.id !== 'new');
				return new Response(null, { status: 204 });
			}
			const folder = tree.find(folder => folder.id === 'new')!;
			Object.assign(folder, body);
			return Response.json({ folder });
		}
		if (url.pathname.endsWith('/media/cover/folder')) {
			expect(body).toEqual({ folder_id: '' });
			image = { ...image, folder_id: '' };
			return Response.json({ media: image });
		}
		const folder = url.searchParams.get('folder_id');
		return listing(folder === image.folder_id || folder === null ? [image] : []);
	});
	vi.stubGlobal('fetch', api);
	render(Page);
	await fireEvent.click(await screen.findByRole('button', { name: 'Open folder Press' }));
	await fireEvent.click(btn('New folder'));
	await fireEvent.input(screen.getByRole('textbox', { name: 'Folder name' }), { target: { value: 'Launch' } });
	await fireEvent.click(btn('Create folder'));
	await current().findByRole('button', { name: 'Launch' });
	await openFolderMenu('Rename folder');
	await fireEvent.input(screen.getByRole('textbox', { name: 'Folder name' }), { target: { value: 'Fall' } });
	await fireEvent.click(btn('Save name'));
	await current().findByRole('button', { name: 'Fall' });
	await openFolderMenu('Move folder');
	await selectDestination('Destination folder', 'Media library');
	await fireEvent.click(btn('Move here'));
	await waitFor(() => expect(current().queryByRole('button', { name: 'Press' })).not.toBeInTheDocument());
	await openFolderMenu('Delete folder');
	await fireEvent.click(btn('Confirm delete'));
	await waitFor(() => expect(current().getByRole('button', { name: 'Media library' })).toHaveAttribute('aria-current', 'location'));
	await fireEvent.input(screen.getByRole('textbox', { name: 'Search' }), { target: { value: 'photo' } });
	await fireEvent.click(await screen.findByText('photo.jpg'));
	expect(api.mock.calls.some(([path]) => String(path).includes('search=photo') && !String(path).includes('folder_id'))).toBe(true);
	await selectDestination('File destination folder', 'Media library');
	await fireEvent.click(btn('Move file'));
	expect(await screen.findByText('Moved to Media library.')).toBeInTheDocument();
});

it('moves an existing thumbnail to a folder by drag and drop without uploading a second copy', async () => {
	let location = '';
	const api = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
		const url = new URL(String(input), 'http://local.test');
		if (url.pathname.endsWith('/media-folders')) return Response.json({ folders });
		if (url.pathname.endsWith('/media/cover/folder') && init?.method === 'PUT') {
			location = JSON.parse(String(init.body)).folder_id;
			return Response.json({ media: { ...cover, folder_id: location } });
		}
		return listing(url.searchParams.get('folder_id') === location ? [{ ...cover, folder_id: location }] : []);
	});
	vi.stubGlobal('fetch', api);
	render(Page);
	const file = await screen.findByRole('button', { name: /photo.jpg/ });
	const folder = await screen.findByRole('button', { name: 'Open folder Press' });
	const values = new Map<string, string>();
	const dataTransfer = {
		get types() { return [...values.keys()]; },
		files: [],
		setData(type: string, value: string) { values.set(type, value); },
		getData(type: string) { return values.get(type) ?? ''; }
	};
	await fireEvent.dragStart(file, { dataTransfer });
	await fireEvent.dragOver(folder, { dataTransfer });
	await fireEvent.drop(folder, { dataTransfer });
	await waitFor(() => expect(screen.queryByRole('button', { name: /photo.jpg/ })).not.toBeInTheDocument());
	expect(location).toBe('press');
	expect(api.mock.calls.filter(([, init]) => init?.method === 'PUT')).toHaveLength(1);
	expect(api.mock.calls.some(([, init]) => init?.method === 'POST')).toBe(false);
	await fireEvent.click(folder);
	expect(await screen.findByText('photo.jpg')).toBeInTheDocument();
});

it('browses the explorer tree, All files and Unfiled in either view with navigable URLs', async () => {
	const rootFile = { ...cover, id: 'loose', folder_id: '', filename: 'root-photo.jpg' };
	const requests: URL[] = [];
	vi.stubGlobal('fetch', vi.fn(async (input: RequestInfo | URL) => {
		const url = new URL(String(input), 'http://local.test');
		if (url.pathname.endsWith('/media-folders')) return Response.json({ folders });
		requests.push(url);
		const scope = url.searchParams.get('folder_id');
		return listing([rootFile, cover].filter(item => scope === null || item.folder_id === scope));
	}));
	render(Page);
	const tree = within(screen.getByRole('navigation', { name: 'Media navigation' }));
	const files = within(screen.getByRole('region', { name: 'Media files' }));
	expect(await files.findByText('root-photo.jpg')).toBeInTheDocument();
	expect(files.queryByText('photo.jpg')).not.toBeInTheDocument();
	expect(files.getByRole('button', { name: 'Open folder Press' })).toBeInTheDocument();
	expect(files.getByRole('columnheader', { name: 'Date added' })).toBeInTheDocument();
	expect(files.getByText('JPEG image')).toBeInTheDocument();
	expect(files.getByText('1.0 KB')).toBeInTheDocument();
	expect(tree.queryByRole('button', {name: 'Browse Seasonal'})).not.toBeInTheDocument();
	await fireEvent.click(tree.getByRole('button', {name: 'Expand Press'}));
	await fireEvent.click(tree.getByRole('button', {name: 'Browse Seasonal'}));
	expect(await files.findByText('photo.jpg')).toBeInTheDocument();
	expect(page.url.searchParams.get('folder')).toBe('seasonal');
	await fireEvent.click(btn('Up one level'));
	expect(page.url.searchParams.get('folder')).toBe('press');
	await fireEvent.click(tree.getByRole('button', { name: 'All files' }));
	expect(await files.findByText('root-photo.jpg')).toBeInTheDocument();
	expect(files.getByText('photo.jpg')).toBeInTheDocument();
	expect(files.queryByRole('button', { name: 'Open folder Press' })).not.toBeInTheDocument();
	expect(page.url.searchParams.get('scope')).toBe('all');
	expect(requests.at(-1)?.searchParams.has('folder_id')).toBe(false);
	await fireEvent.click(tree.getByRole('button', {name: 'Unfiled'}));
	await waitFor(() => expect(files.queryByText('photo.jpg')).not.toBeInTheDocument());
	expect(await files.findByText('root-photo.jpg')).toBeInTheDocument();
	expect(requests.at(-1)?.searchParams.get('folder_id')).toBe('');
	expect(files.queryByRole('button', {name: 'Open folder Press'})).not.toBeInTheDocument();
	await fireEvent.click(btn('Thumbnails view'));
	expect(files.queryByRole('table')).not.toBeInTheDocument();
	expect(btn('Thumbnails view')).toHaveAttribute('aria-pressed', 'true');
	expect(page.url.searchParams.get('view')).toBe('grid');
	expect(page.url.searchParams.get('scope')).toBe('unfiled');
	// An address-bar navigation or browser Back switches both location and view.
	page.url.href = 'http://local.test/media?folder=seasonal&view=details';
	expect(await files.findByRole('table', { name: 'File details' })).toBeInTheDocument();
	expect(await files.findByText('photo.jpg')).toBeInTheDocument();
	expect(tree.getByRole('button', {name: 'Browse Seasonal'})).toHaveAttribute('aria-current', 'location');
	await fireEvent.click(btn('Folder navigation'));
	expect(screen.queryByRole('navigation', {name: 'Media navigation'})).not.toBeInTheDocument();
	expect(current().getByRole('button', {name: 'Seasonal'})).toBeInTheDocument();
});

it('sorts the whole listing through the API, resets pagination and links to containing folders', async () => {
	page.url.href = 'http://local.test/media?scope=all';
	const requests: URL[] = [];
	vi.stubGlobal('fetch', vi.fn(async (input: RequestInfo | URL) => {
		const url = new URL(String(input), 'http://local.test');
		if (url.pathname.endsWith('/media-folders')) return Response.json({ folders });
		requests.push(url);
		return Response.json({
			media: [cover], meta: { page: Number(url.searchParams.get('page') || 1), per_page: 40, total_items: 65, total_pages: 2 }
		});
	}));
	render(Page);
	const details = within(await screen.findByRole('table', { name: 'File details' }));
	expect(details.getByRole('columnheader', {name: 'Date added'})).toHaveAttribute('aria-sort', 'descending');
	await fireEvent.click(btn('Next'));
	await waitFor(() => expect(requests.at(-1)?.searchParams.get('page')).toBe('2'));
	const sortByName = details.getByRole('button', {name: 'Name'});
	await fireEvent.click(sortByName);
	await waitFor(() => expect(requests.at(-1)?.searchParams.get('sort')).toBe('name'));
	expect(requests.at(-1)?.searchParams.get('order')).toBe('asc');
	expect(requests.at(-1)?.searchParams.get('page')).toBe('1');
	expect(details.getByRole('columnheader', {name: 'Name'})).toHaveAttribute('aria-sort','ascending');
	await fireEvent.click(sortByName);
	await waitFor(() => expect(requests.at(-1)?.searchParams.get('order')).toBe('desc'));
	expect(page.url.searchParams.get('sort')).toBe('name');
	expect(page.url.searchParams.get('order')).toBe('desc');
	const location = details.getByRole('button', {name: 'Open containing folder for photo.jpg'});
	expect(location).toHaveTextContent('Media library / Press / Seasonal');
	await fireEvent.click(location);
	expect(page.url.searchParams.get('folder')).toBe('seasonal');
	expect(page.url.searchParams.has('scope')).toBe(false);
	expect(page.url.searchParams.get('sort')).toBe('name');
});
