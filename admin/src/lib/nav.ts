export type NavKey =
	| 'dashboard'
	| 'posts'
	| 'calendar' | 'templates' | 'profile' | 'api-keys'
	| 'all-posts'
	| 'add-post'
	| 'pages'
	| 'reviews'
	| 'all-pages'
	| 'add-page'
	| 'categories'
	| 'tags'
	| 'media'
	| 'forms'
	| 'users'
	| 'settings'
	| 'general'
	| 'backups'
	| 'api'
	| 'webhooks'
	| 'custom-fields'
	| 'agents';

type NavLink = { key: NavKey; href: string; label: string };

export interface NavItem extends NavLink {
	key: 'calendar' | 'templates' | 'profile' | 'dashboard' | 'posts' | 'pages' | 'reviews' | 'media' | 'forms' | 'users' | 'settings';
	ownerOnly?: boolean;
	children?: NavLink[];
}

export const NAV_ITEMS: NavItem[] = [
	{ key: 'dashboard', href: '/', label: 'Dashboard' },
	{
		key: 'posts', href: '/posts', label: 'Posts',
		children: [
			{ key: 'all-posts', href: '/posts', label: 'All Posts' },
			{ key: 'add-post', href: '/posts/new', label: 'Add New Post' },
			{ key: 'categories', href: '/categories', label: 'Categories' },
			{ key: 'tags', href: '/tags', label: 'Tags' }
		]
	},
	{
		key: 'pages', href: '/pages', label: 'Pages',
		children: [
			{ key: 'all-pages', href: '/pages', label: 'All Pages' },
			{ key: 'add-page', href: '/pages/new', label: 'Add New Page' }
		]
	},
	{ key: 'calendar', href: '/calendar', label: 'Calendar' },
	{ key: 'templates', href: '/templates', label: 'Templates' },
	{ key: 'profile', href: '/settings/profile', label: 'Author profile' },
	{ key: 'reviews', href: '/reviews', label: 'Review queue' },
	{ key: 'media', href: '/media', label: 'Media' },
	{ key: 'forms', href: '/forms', label: 'Forms' },
	{ key: 'users', href: '/settings/users', label: 'Users', ownerOnly: true },
	{
		key: 'settings', href: '/settings/general', label: 'Settings', ownerOnly: true,
		children: [
			{ key: 'general', href: '/settings/general', label: 'General' },
			{ key: 'backups', href: '/settings/backups', label: 'Backups' },
			{ key: 'api-keys', href: '/settings/api-keys', label: 'API keys' },
			{ key: 'api', href: '/settings/api', label: 'API & Preview' },
			{ key: 'webhooks', href: '/settings/webhooks', label: 'Webhooks' },
			{ key: 'custom-fields', href: '/settings/custom-fields', label: 'Custom Fields' },
			{ key: 'agents', href: '/settings/agents', label: 'Agents' }
		]
	}
];

export function activeKeyFromPath(pathname: string): NavKey | null {
	const path = pathname.replace(/\/+$/, '') || '/';
	for (const item of NAV_ITEMS) {
		const child = item.children?.find(({ href }) => href === path);
		if (child) return child.key;
		if (item.href === path) return item.key;
	}
	if (path.startsWith('/forms/')) return 'forms';
	if (path.startsWith('/pages/')) return 'pages';
	return path.startsWith('/posts/') ? 'posts' : null;
}
