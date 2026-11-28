import { fireEvent, render, screen, within } from '@testing-library/svelte';
import { createRawSnippet } from 'svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import EditorLayout from './EditorLayout.svelte';
import { defaultPanelLayout, restorePanelLayout, type PanelId } from './editor-layout';

const legacyStorageKey = 'pp:post-editor:layout:owner';
const storageKey = `${legacyStorageKey}:v2`;
const content = createRawSnippet(() => ({ render: () => '<div>Writing canvas</div>' }));
const publish = createRawSnippet(() => ({ render: () => '<p>Publishing controls</p>' }));
const panel = createRawSnippet<[PanelId]>((id) => ({ render: () => `<p>Panel body ${id()}</p>` }));

function renderLayout(userId = 'owner') {
	return render(EditorLayout, { props: { userId, content, publish, panel, invalid: {} } });
}

describe('post editor panel layout', () => {
	afterEach(() => localStorage.clear());

	it('moves a panel across columns, restores its position and supports reset', async () => {
		const instance = renderLayout();
		await fireEvent.click(screen.getByRole('button', { name: 'Move Categories' }));
		await fireEvent.click(screen.getByRole('menuitem', { name: 'Move below editor' }));
		const main = screen.getByRole('group', { name: 'Panels below editor' });
		expect(within(main).getByRole('region', { name: 'Categories' })).toBeInTheDocument();
		expect(screen.getByRole('button', { name: 'Move Categories' })).toHaveFocus();
		expect(screen.getByRole('status')).toHaveTextContent('position 3 below the editor');

		instance.unmount();
		renderLayout();
		expect(within(screen.getByRole('group', { name: 'Panels below editor' })).getByRole('region', { name: 'Categories' })).toBeInTheDocument();
		await fireEvent.click(screen.getByRole('button', { name: 'Move Categories' }));
		await fireEvent.click(screen.getByRole('menuitem', { name: 'Reset panel layout' }));
		expect(JSON.parse(localStorage.getItem(storageKey) ?? '')).toEqual(defaultPanelLayout());
	});

	it('reorders cards by dropping a drag handle in the same column', async () => {
		renderLayout();
		const sidebar = screen.getByRole('group', { name: 'Sidebar panels' });
		const transfer = { setData: vi.fn(), setDragImage: vi.fn() };
		await fireEvent.dragStart(within(sidebar).getByRole('button', { name: 'Move Tags' }), { dataTransfer: transfer });
		const target = within(sidebar).getByRole('region', { name: 'Post settings' });
		await fireEvent.dragOver(target, { dataTransfer: transfer, clientY: 0 });
		await fireEvent.drop(target, { dataTransfer: transfer });
		expect(JSON.parse(localStorage.getItem(storageKey) ?? '').sidebar).toEqual([
			'tags', 'settings', 'categories', 'cover'
		]);
	});

	it('keeps Publish first with no move control even when an old layout moved it', () => {
		localStorage.setItem(legacyStorageKey, JSON.stringify({ main: ['publish', 'excerpt'], sidebar: ['tags'] }));
		renderLayout();
		const options = screen.getByRole('complementary', { name: 'Post options' });
		const regions = within(options).getAllByRole('region');
		expect(regions[0]).toHaveAccessibleName('Publish');
		expect(regions[1]).toHaveAccessibleName('Tags');
		expect(within(regions[0]).queryByRole('button', { name: /move/i })).not.toBeInTheDocument();
		expect(screen.getAllByRole('region', { name: 'Publish' })).toHaveLength(1);
	});

	it('keeps saved positions separate per account and normalizes legacy values', () => {
		localStorage.setItem(storageKey, JSON.stringify({ main: ['seo'], sidebar: ['excerpt'] }));
		renderLayout('another-user');
		const panels = within(screen.getByRole('group', { name: 'Panels below editor' })).getAllByRole('region');
		expect(panels[0]).toHaveAccessibleName('Excerpt');
		expect(panels[1]).toHaveAccessibleName('SEO and social');

		expect(restorePanelLayout('invalid JSON')).toEqual(defaultPanelLayout());
		expect(restorePanelLayout(JSON.stringify({ main: ['seo', '__proto__'], sidebar: ['seo', 'publish'] }))).toEqual({
			main: ['seo', 'excerpt'],
			sidebar: ['settings', 'categories', 'tags', 'cover']
		});
	});

	it('moves SEO immediately below Excerpt once in a saved layout', async () => {
		localStorage.setItem(legacyStorageKey, JSON.stringify({
			main: ['tags', 'seo'], sidebar: ['cover', 'excerpt', 'settings', 'categories']
		}));
		const instance = renderLayout();
		expect(JSON.parse(localStorage.getItem(storageKey) ?? '')).toEqual({
			main: ['tags'], sidebar: ['cover', 'excerpt', 'seo', 'settings', 'categories']
		});
		await fireEvent.click(screen.getByRole('button', { name: 'Move SEO and social' }));
		await fireEvent.click(screen.getByRole('menuitem', { name: 'Move below editor' }));
		instance.unmount();
		renderLayout();
		const main = screen.getByRole('group', { name: 'Panels below editor' });
		expect(within(main).getByRole('region', { name: 'SEO and social' })).toBeInTheDocument();
	});
});
