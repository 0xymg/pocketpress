import { fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import { auth } from '$lib/auth.svelte';
import Page from './+page.svelte';

afterEach(() => {
	auth.user = null;
	vi.unstubAllGlobals();
});

it('creates draft credentials by default and shows the key until dismissed', async () => {
	auth.user = {
		id: 'owner-1', name: 'Owner', email: 'owner@example.test', role: 'owner', active: true,
		last_login_at: null, created_at: '2026-11-20T00:00:00Z'
	};
	const scopes = ['content:read', 'draft:write', 'media:read', 'preview:read'];
	const token = 'test-only-agent-key';
	const fetchMock = vi.fn(async (_input: RequestInfo | URL, init?: RequestInit) => {
		if (init?.method !== 'POST') return Response.json({ keys: [] });
		return Response.json({
			key: { id: 'key-1', name: 'Editorial assistant', prefix: 'test-only', scopes, expires_at: null, revoked_at: null },
			token
		}, { status: 201 });
	});
	vi.stubGlobal('fetch', fetchMock);
	render(Page);

	await screen.findByText('No credentials yet');
	expect(screen.getByRole('checkbox', { name: 'Publish and edit live content' })).not.toBeChecked();
	await fireEvent.input(screen.getByRole('textbox', { name: 'Agent name' }), { target: { value: 'Editorial assistant' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Create credential' }));

	expect(await screen.findByRole('textbox', { name: 'Agent key' })).toHaveValue(token);
	expect(screen.getByRole('heading', { name: 'Editorial assistant' })).toBeInTheDocument();
	const request = fetchMock.mock.calls.find(([, init]) => init?.method === 'POST')?.[1];
	expect(JSON.parse(String(request?.body))).toEqual({ name: 'Editorial assistant', scopes });
	await fireEvent.click(screen.getByRole('button', { name: 'Done' }));
	expect(screen.queryByRole('textbox', { name: 'Agent key' })).not.toBeInTheDocument();
});
