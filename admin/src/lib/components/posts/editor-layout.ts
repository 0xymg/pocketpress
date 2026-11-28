import type { PostKind } from '$lib/api';

export const PANEL_TITLES = {
	settings: 'Post settings',
	categories: 'Categories',
	tags: 'Tags',
	cover: 'Cover image',
	seo: 'SEO and social',
	excerpt: 'Excerpt'
} as const;

export type PanelId = keyof typeof PANEL_TITLES;
export type PanelColumn = 'main' | 'sidebar';
export type PanelLayout = Record<PanelColumn, PanelId[]>;

const defaults: PanelLayout = {
	main: ['excerpt', 'seo'],
	sidebar: ['settings', 'categories', 'tags', 'cover']
};

export function panelTitle(id: PanelId, kind: PostKind): string {
	return kind === 'page' && id === 'settings' ? 'Page settings' : PANEL_TITLES[id];
}

export function defaultPanelLayout(kind: PostKind = 'post'): PanelLayout {
	const sidebar = kind === 'page' ? defaults.sidebar.filter((id) => id !== 'categories' && id !== 'tags') : defaults.sidebar;
	return { main: [...defaults.main], sidebar: [...sidebar] };
}

export function restorePanelLayout(raw: string | null, kind: PostKind = 'post'): PanelLayout {
	const fallback = defaultPanelLayout(kind);
	const supported = new Set([...fallback.main, ...fallback.sidebar]);
	try {
		const data: unknown = JSON.parse(raw ?? 'null');
		if (!data || typeof data !== 'object') return fallback;

		const saved = data as Partial<Record<PanelColumn, unknown>>;
		const layout: PanelLayout = { main: [], sidebar: [] };
		const seen = new Set<PanelId>();
		for (const column of ['main', 'sidebar'] as const) {
			const ids = saved[column];
			if (!Array.isArray(ids)) continue;
			for (const id of ids) {
				if (typeof id !== 'string' || !supported.has(id as PanelId) || seen.has(id as PanelId)) continue;
				seen.add(id as PanelId);
				layout[column].push(id as PanelId);
			}
		}
		for (const column of ['main', 'sidebar'] as const) {
			layout[column].push(...fallback[column].filter((id) => !seen.has(id)));
		}
		return layout;
	} catch {
		return fallback;
	}
}

// index is the destination position after removing the panel from its old column.
export function movePanel(layout: PanelLayout, id: PanelId, column: PanelColumn, index: number): PanelLayout {
	const next = {
		main: layout.main.filter((panel) => panel !== id),
		sidebar: layout.sidebar.filter((panel) => panel !== id)
	};
	const position = Math.max(0, Math.min(index, next[column].length));
	next[column].splice(position, 0, id);
	return next;
}
