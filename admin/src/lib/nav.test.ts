import { describe, expect, it } from 'vitest';
import { activeKeyFromPath, NAV_ITEMS, type NavKey } from './nav';

describe('activeKeyFromPath', () => {
	const cases: [string, NavKey | null][] = [
		['/', 'dashboard'],
		['/posts', 'all-posts'],
		['/posts/new', 'add-post'],
		['/posts/new/', 'add-post'],
		['/posts/abc-123', 'posts'],
		['/posts/import/export', 'posts'],
		['/categories', 'categories'],
		['/tags', 'tags'],
		['/media', 'media'],
		['/forms', 'forms'],
		['/forms/new', 'forms'],
		['/forms/form-id', 'forms'],
		['/settings/users', 'users'],
		['/settings/general', 'general'],
		['/settings/webhooks', 'webhooks'],
		['/login', null],
		['/setup', null],
		['/postscripts', null],
		['/nonexistent', null]
	];

	it.each(cases)('maps %s -> %s', (pathname, expected) => {
		expect(activeKeyFromPath(pathname)).toBe(expected);
	});
});

describe('NAV_ITEMS', () => {
	it('groups the post routes and keeps user and settings pages owner-only', () => {
		const posts = NAV_ITEMS.find((item) => item.key === 'posts');
		const settings = NAV_ITEMS.find((item) => item.key === 'settings');
		expect(posts?.children?.map((link) => link.key)).toEqual(['all-posts', 'add-post', 'categories', 'tags']);
		expect(settings?.children?.map((link) => link.key)).toEqual(['general', 'backups', 'api-keys', 'api', 'webhooks', 'custom-fields', 'agents']);
		expect(NAV_ITEMS.filter((item) => item.ownerOnly).map((item) => item.key)).toEqual(['users', 'settings']);
	});
});
