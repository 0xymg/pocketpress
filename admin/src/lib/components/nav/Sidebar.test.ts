import { fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { auth } from '$lib/auth.svelte';
import Sidebar from './Sidebar.svelte';

const OWNER = {
	id: 'owner-1',
	name: 'Ada Lovelace',
	email: 'ada@example.com',
	role: 'owner' as const,
	active: true,
	last_login_at: null,
	created_at: '2024-01-01T00:00:00Z'
};

describe('Sidebar', () => {
	afterEach(() => {
		auth.user = null;
		vi.unstubAllGlobals();
	});

	it('expands the Posts submenu without navigating', async () => {
		auth.user = { ...OWNER, role: 'editor' };
		render(Sidebar, { pathname: '/' });
		const toggle = screen.getByRole('button', { name: 'Toggle Posts submenu' });
		expect(toggle).toHaveAttribute('aria-expanded', 'false');
		expect(screen.queryByRole('link', { name: 'Categories' })).not.toBeInTheDocument();
		await fireEvent.click(toggle);
		expect(toggle).toHaveAttribute('aria-expanded', 'true');
		for (const [name, href] of [
			['All Posts', '/posts'],
			['Add New Post', '/posts/new'],
			['Categories', '/categories'],
			['Tags', '/tags']
		]) {
			expect(screen.getByRole('link', { name })).toHaveAttribute('href', href);
		}
	});

	it('opens the active settings section for owners', () => {
		auth.user = OWNER;
		render(Sidebar, { pathname: '/settings/webhooks' });
		expect(screen.getByRole('link', { name: 'Users' })).toHaveAttribute('href', '/settings/users');
		expect(screen.getByRole('link', { name: 'General' })).toHaveAttribute('href', '/settings/general');
		expect(screen.getByRole('link', { name: 'Webhooks' })).toHaveAttribute('aria-current', 'page');
	});

	it('hides users and settings from editors', () => {
		auth.user = { ...OWNER, role: 'editor' };
		render(Sidebar, { pathname: '/' });
		expect(screen.queryByRole('link', { name: 'Users' })).not.toBeInTheDocument();
		expect(screen.queryByRole('link', { name: 'Settings' })).not.toBeInTheDocument();
		expect(screen.getByRole('link', { name: 'Media' })).toBeInTheDocument();
	});

	it('rotates the settings gear when the pointer enters its link', async () => {
		auth.user = OWNER;
		render(Sidebar, { pathname: '/' });
		const link = screen.getByRole('link', { name: 'Settings' });
		const svg = link.querySelector('svg')!;
		const play = vi.fn(() => ({ cancel: vi.fn() }));
		Object.defineProperty(svg, 'animate', { value: play });

		await fireEvent.pointerEnter(link);

		expect(play).toHaveBeenCalledWith(
			[{ transform: 'rotate(0deg)' }, { transform: 'rotate(90deg)' }, { transform: 'rotate(180deg)' }],
			expect.objectContaining({ duration: 1250 })
		);
	});

	it('keeps the icon still when reduced motion is requested', async () => {
		vi.stubGlobal('matchMedia', () => ({
			matches: true, addEventListener: vi.fn(), removeEventListener: vi.fn()
		}));
		auth.user = OWNER;
		render(Sidebar, { pathname: '/' });
		const link = screen.getByRole('link', { name: 'Settings' });
		const play = vi.fn();
		Object.defineProperty(link.querySelector('svg')!, 'animate', { value: play });

		await fireEvent.pointerEnter(link);

		expect(play).not.toHaveBeenCalled();
	});

	it('marks the active child and keeps its parent open', () => {
		auth.user = OWNER;
		render(Sidebar, { pathname: '/posts/new' });
		expect(screen.getByRole('link', { name: 'Add New Post' })).toHaveAttribute('aria-current', 'page');
		expect(screen.getByRole('link', { name: 'Posts' })).not.toHaveAttribute('aria-current');
		expect(screen.getByRole('button', { name: 'Toggle Posts submenu' })).toHaveAttribute('aria-expanded', 'true');
	});
});
