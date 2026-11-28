import { render, screen } from '@testing-library/svelte';
import { createRawSnippet } from 'svelte';
import { expect, it, vi } from 'vitest';
import { auth } from '$lib/auth.svelte';
import Layout from '../+layout.svelte';

vi.mock('$app/state', () => ({ page: { url: new URL('http://localhost/f/contact') } }));
vi.mock('$app/navigation', () => ({ goto: vi.fn() }));

it('renders the public form immediately without bootstrapping admin auth or mounting the sidebar', () => {
	const init = vi.spyOn(auth, 'init').mockResolvedValue();
	try {
		auth.loading = true;
		const children = createRawSnippet(() => ({ render: () => '<h1>Public enquiry</h1>' }));
		render(Layout, { props: { children } });
		expect(screen.getByRole('heading', { name: 'Public enquiry' })).toBeInTheDocument();
		expect(screen.queryByRole('navigation')).not.toBeInTheDocument();
		expect(init).not.toHaveBeenCalled();
	} finally {
		init.mockRestore();
	}
});
