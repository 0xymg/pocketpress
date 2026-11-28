import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { auth } from '$lib/auth.svelte';
import Page from './+page.svelte';

const { goto } = vi.hoisted(() => ({ goto: vi.fn() }));
vi.mock('$app/navigation', () => ({ goto }));

const invitation = { email: 'writer@example.test', role: 'editor', expires_at: '2027-02-01T12:00:00Z' };
const invitedUser = {
	id: 'new', email: invitation.email, role: 'editor' as const, name: 'Casey', active: true,
	created_at: '2027-01-25T12:34:00Z', last_login_at: null
};

function mockFetch() {
	const fetch = vi.fn().mockResolvedValueOnce(Response.json({ invitation }));
	vi.stubGlobal('fetch', fetch);
	return fetch;
}

async function fill() {
	await fireEvent.input(await screen.findByLabelText('Your name'), { target: { value: ' Casey ' } });
	await fireEvent.input(screen.getByLabelText('Password'), { target: { value: 'a-long-test-password' } });
}

describe('invitation acceptance', () => {
	beforeEach(() => {
		history.replaceState(null, '', '/invite#token=single-use');
		auth.user = null;
		auth.initialized = true;
		goto.mockClear();
	});
	afterEach(() => {
		history.replaceState(null, '', '/');
		auth.user = null;
		vi.unstubAllGlobals();
	});

	it('looks up the fragment in a POST body and signs in after the separate acceptance', async () => {
		const fetch = mockFetch().mockResolvedValueOnce(Response.json({ user: invitedUser }, { status: 201 }));
		render(Page);
		expect(await screen.findByText(invitation.email)).toBeInTheDocument();
		expect(screen.getByText('Editor')).toBeInTheDocument();
		expect(fetch).toHaveBeenCalledTimes(1);
		expect(fetch.mock.calls[0][0]).toBe('/api/admin/v1/invitations/lookup');
		expect(JSON.parse(fetch.mock.calls[0][1].body)).toEqual({ token: 'single-use' });
		expect(screen.queryByRole('combobox')).not.toBeInTheDocument();
		await fill();
		await fireEvent.click(screen.getByRole('button', { name: 'Accept invitation' }));
		await waitFor(() => expect(goto).toHaveBeenCalledWith('/', { replaceState: true }));
		expect(fetch.mock.calls[1][0]).toBe('/api/admin/v1/invitations/accept');
		expect(JSON.parse(fetch.mock.calls[1][1].body)).toEqual({ token: 'single-use', name: 'Casey', password: 'a-long-test-password' });
		expect(auth.user).toEqual(invitedUser);
	});

	it('preserves the active session until an explicit switch is accepted', async () => {
		auth.user = { ...invitedUser, id: 'existing', role: 'owner', email: 'owner@example.test' };
		const fetch = mockFetch().mockResolvedValueOnce(Response.json({ user: invitedUser }, { status: 201 }));
		render(Page);
		await fill();
		expect(screen.getByText('owner@example.test')).toBeInTheDocument();
		expect(screen.getByRole('link', { name: 'Keep current account' })).toHaveAttribute('href', '/');
		expect(fetch).toHaveBeenCalledTimes(1);
		expect(auth.user.email).toBe('owner@example.test');
		await fireEvent.click(screen.getByRole('button', { name: 'Accept and switch account' }));
		await waitFor(() => expect(auth.user?.id).toBe(invitedUser.id));
	});

	it('allows retry after a lookup failure and handles links that expired before submission', async () => {
		const fetch = vi.fn().mockRejectedValueOnce(new Error('offline'))
			.mockResolvedValueOnce(Response.json({ invitation }))
			.mockResolvedValueOnce(Response.json({ error: { code: 'invalid_invitation' } }, { status: 404 }));
		vi.stubGlobal('fetch', fetch);
		render(Page);
		await fireEvent.click(await screen.findByRole('button', { name: 'Retry' }));
		await fill();
		await fireEvent.click(screen.getByRole('button', { name: 'Accept invitation' }));
		expect(await screen.findByRole('heading', { name: 'Invitation unavailable' })).toBeInTheDocument();
		expect(screen.getByRole('link', { name: 'Go to sign in' })).toHaveAttribute('href', '/login');
		expect(goto).not.toHaveBeenCalled();
	});

	it('does not look up a token supplied as a query parameter', async () => {
		history.replaceState(null, '', '/invite?token=wrong-location');
		const fetch = mockFetch();
		render(Page);
		expect(await screen.findByRole('heading', { name: 'Invitation unavailable' })).toBeInTheDocument();
		expect(fetch).not.toHaveBeenCalled();
	});

	it('validates the name and password, retaining them after a recoverable network error', async () => {
		const fetch = mockFetch().mockRejectedValueOnce(new Error('offline'));
		render(Page);
		const button = await screen.findByRole('button', { name: 'Accept invitation' });
		await fireEvent.click(button);
		expect(screen.getByLabelText('Your name')).toHaveFocus();
		expect(screen.getByLabelText('Password')).toHaveAccessibleDescription('Use at least 10 characters.');
		expect(fetch).toHaveBeenCalledTimes(1);
		await fill();
		await fireEvent.click(button);
		expect(await screen.findByRole('alert')).toHaveTextContent('Could not accept the invitation');
		expect(screen.getByLabelText('Your name')).toHaveValue(' Casey ');
		expect(button).toBeEnabled();
	});
});
