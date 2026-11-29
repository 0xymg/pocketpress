import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { createRawSnippet } from 'svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';

vi.mock('$app/navigation', () => ({ goto: vi.fn() }));
import { goto } from '$app/navigation';

import { auth } from '$lib/auth.svelte';
import AppShell from './AppShell.svelte';

const OWNER = {
	id: 'owner-1',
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

const content = createRawSnippet(() => ({
	render: () => `<p data-testid="page-content">Page content</p>`
}));

async function openAccount() {
	const trigger = screen.getByRole('button', { name: 'Account menu' });
	await fireEvent.keyDown(trigger, { key: 'ArrowDown' });
	return screen.findByRole('menuitem', { name: 'Account settings' });
}

async function openPreference(label: string) {
	const item = screen.getByRole('menuitem', { name: label });
	await fireEvent.keyDown(item, { key: 'ArrowRight' });
	await screen.findAllByRole('menuitemradio');
}

describe('AppShell', () => {
	afterEach(() => {
		vi.useRealTimers();
		auth.user = null;
		localStorage.removeItem('pp:admin:theme');
		localStorage.removeItem('pp:admin:density');
		localStorage.removeItem('pp:admin:mode');
		delete document.documentElement.dataset.adminTheme;
		delete document.documentElement.dataset.adminDensity;
		delete document.documentElement.dataset.adminMode;
		vi.restoreAllMocks();
	});

	it('offers six schemes and persists the theme and layout independently', async () => {
		auth.user = OWNER;
		const shell = render(AppShell, { pathname: '/', children: content });
		expect(screen.queryByText('Black & white')).not.toBeInTheDocument();
		await openAccount();
		expect(screen.getByRole('menuitem', { name: 'Theme' })).toHaveTextContent('Black & white');
		expect(screen.getByRole('menuitem', { name: 'Layout density' })).toHaveTextContent('Comfort');
		await openPreference('Theme');
		expect(screen.getAllByRole('menuitemradio').map((option) => option.textContent?.trim())).toEqual([
			'Black & white', 'Violet', 'Ocean', 'Forest', 'Sand', 'Rose'
		]);
		await fireEvent.click(screen.getByRole('menuitemradio', { name: 'Forest' }));
		await openAccount();
		await openPreference('Layout density');
		await fireEvent.click(screen.getByRole('menuitemradio', { name: 'Compact' }));
		expect(document.documentElement).toHaveAttribute('data-admin-theme', 'forest');
		expect(document.documentElement).toHaveAttribute('data-admin-density', 'compact');

		shell.unmount();
		delete document.documentElement.dataset.adminTheme;
		delete document.documentElement.dataset.adminDensity;
		render(AppShell, { pathname: '/posts/new', children: content });
		await openAccount();
		expect(screen.getByRole('menuitem', { name: 'Theme' })).toHaveTextContent('Forest');
		expect(screen.getByRole('menuitem', { name: 'Layout density' })).toHaveTextContent('Compact');
	});

	it('applies and remembers dark mode independently of the color scheme', async () => {
		auth.user = OWNER;
		localStorage.setItem('pp:admin:theme', 'forest');
		localStorage.setItem('pp:admin:mode', 'system');
		const shell = render(AppShell, { pathname: '/settings/api', children: content });
		await openAccount();
		expect(screen.getByRole('menuitem', { name: 'Color mode' })).toHaveTextContent('System');
		await openPreference('Color mode');
		await fireEvent.click(screen.getByRole('menuitemradio', { name: 'Dark' }));
		expect(document.documentElement).toHaveAttribute('data-admin-mode', 'dark');
		expect(document.documentElement).toHaveAttribute('data-admin-theme', 'forest');
		expect(localStorage.getItem('pp:admin:mode')).toBe('dark');

		shell.unmount();
		delete document.documentElement.dataset.adminMode;
		render(AppShell, { pathname: '/settings/agents', children: content });
		await openAccount();
		expect(screen.getByRole('menuitem', { name: 'Color mode' })).toHaveTextContent('Dark');
		expect(document.documentElement).toHaveAttribute('data-admin-mode', 'dark');
	});

	it('renders the page content it is given', () => {
		auth.user = OWNER;
		render(AppShell, { pathname: '/', children: content });

		expect(screen.getByTestId('page-content')).toBeInTheDocument();
		expect(document.documentElement).toHaveAttribute('data-admin-mode', 'dark');
	});

	it('shows loading only when a page transition takes longer', async () => {
		vi.useFakeTimers();
		const { rerender } = render(AppShell, { pathname: '/', children: content });

		await rerender({ pagePending: true });
		expect(screen.getByRole('main')).toHaveAttribute('aria-busy', 'true');
		await vi.advanceTimersByTimeAsync(80);
		expect(screen.queryByRole('progressbar')).not.toBeInTheDocument();
		await rerender({ pagePending: false });
		await vi.advanceTimersByTimeAsync(100);
		expect(screen.queryByRole('progressbar')).not.toBeInTheDocument();

		await rerender({ pagePending: true });
		await vi.advanceTimersByTimeAsync(120);
		expect(screen.getByRole('progressbar', { name: 'Loading page' })).toBeInTheDocument();
		await rerender({ pathname: '/posts', pagePending: false });
		expect(screen.getByRole('main')).toHaveAttribute('aria-busy', 'false');
		expect(screen.queryByRole('progressbar')).not.toBeInTheDocument();
	});

	it('animates the page content on navigation without remounting it or the toolbar', async () => {
		const { rerender } = render(AppShell, { pathname: '/', children: content });
		const toolbar = screen.getByRole('banner');
		const page = screen.getByTestId('page-content');
		const animate = vi.fn(() => ({ cancel: vi.fn() }));
		Object.defineProperty(page.parentElement, 'animate', { value: animate });

		await rerender({ pagePending: true });
		expect(animate).not.toHaveBeenCalled();
		await rerender({ pathname: '/posts', pagePending: false });
		expect(animate).toHaveBeenCalledTimes(1);
		expect(screen.getByRole('banner')).toBe(toolbar);
		expect(screen.getByTestId('page-content')).toBe(page);
	});

	it('provides quick create and logout in the admin toolbar', async () => {
		auth.user = OWNER;
		const logout = vi.spyOn(auth, 'logout').mockResolvedValue(undefined);
		render(AppShell, { pathname: '/', children: content });
		expect(screen.getByRole('link', { name: 'Create a post' })).toHaveAttribute('href', '/posts/new');
		expect(screen.getByRole('button', { name: 'Account menu' })).toHaveTextContent('AL');
		expect(screen.getByRole('button', { name: 'Account menu' })).toHaveAccessibleDescription('Ada Lovelace ada@example.com');
		expect(screen.getByText('ada@example.com')).toBeVisible();
		expect(await openAccount()).toHaveAttribute('href', '/account');
		expect(screen.getByText('Ada Lovelace')).toBeVisible();
		await fireEvent.click(screen.getByRole('menuitem', { name: 'Log out' }));
		await waitFor(() => expect(goto).toHaveBeenCalledWith('/login'));
		expect(logout).toHaveBeenCalledTimes(1);
	});

	it('mobile hamburger opens the drawer (backdrop appears); backdrop closes it', async () => {
		auth.user = OWNER;
		render(AppShell, { pathname: '/', children: content });

		// Drawer starts closed: no backdrop, hamburger is collapsed.
		const hamburger = screen.getByRole('button', { name: 'Open navigation' });
		expect(hamburger).toHaveAttribute('aria-expanded', 'false');
		expect(screen.queryByRole('button', { name: 'Close navigation' })).not.toBeInTheDocument();

		// Open it.
		await fireEvent.click(hamburger);
		expect(hamburger).toHaveAttribute('aria-expanded', 'true');
		const backdrop = screen.getByRole('button', { name: 'Close navigation' });
		expect(backdrop).toBeInTheDocument();

		// Close it via the backdrop.
		await fireEvent.click(backdrop);
		expect(screen.queryByRole('button', { name: 'Close navigation' })).not.toBeInTheDocument();
		expect(hamburger).toHaveAttribute('aria-expanded', 'false');
	});
});
