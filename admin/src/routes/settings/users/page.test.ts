import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { auth } from '$lib/auth.svelte';
import Page from './+page.svelte';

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

const EDITOR = {
	id: 'editor-1',
	name: 'Grace Hopper',
	email: 'grace@example.com',
	role: 'editor' as const,
	slug: 'grace-hopper',
	bio: '',
	website: '',
	location: '',
	avatar: '',
	active: true,
	last_login_at: null,
	created_at: '2024-01-01T00:00:00Z'
};

const INVITE = {
	id: 'invite-1', email: 'join@example.com', role: 'editor', status: 'pending',
	created_at: '2026-08-08T09:00:00Z', expires_at: '2099-08-15T09:00:00Z'
};
const invitesPath = '/api/admin/v1/invitations';

function response(body: unknown, status = 200) {
	return { ok: status < 400, status, text: async () => JSON.stringify(body) };
}

function mockUsersList(users: unknown[], more: Record<string, () => ReturnType<typeof response>> = {}) {
	const routes = {
		'GET /api/admin/v1/users': () => response({ users }),
		[`GET ${invitesPath}`]: () => response({ invitations: [], smtp_configured: false }),
		...more
	};
	return vi.fn(async (url: string, init: RequestInit) => {
		const key = `${init.method ?? 'GET'} ${url}`;
		const handle = routes[key as keyof typeof routes];
		if (!handle) throw new Error('Unexpected request ' + key);
		return handle();
	});
}

describe('Users settings page', () => {
	afterEach(async () => {
		cleanup();
		await waitFor(() => expect(document.body.style.overflow).not.toBe('hidden'));
		vi.unstubAllGlobals();
		Reflect.deleteProperty(navigator, 'clipboard');
	});

	it('renders the user list for an owner', async () => {
		auth.user = OWNER;
		vi.stubGlobal('fetch', mockUsersList([OWNER, EDITOR]));

		render(Page);

		await waitFor(() => {
			expect(screen.getByText('Grace Hopper')).toBeInTheDocument();
		});
		expect(screen.getByText('ada@example.com')).toBeInTheDocument();
		expect(screen.getByText('grace@example.com')).toBeInTheDocument();
	});

	it('blocks editors with a friendly no-access state and never calls the users API', async () => {
		auth.user = EDITOR;
		const fetchMock = mockUsersList([OWNER, EDITOR]);
		vi.stubGlobal('fetch', fetchMock);

		render(Page);

		expect(
			screen.getByText("You don't have access to this page. Ask an owner for access.")
		).toBeInTheDocument();
		expect(fetchMock).not.toHaveBeenCalled();
	});

	it('keeps direct account creation available in its own form', async () => {
		auth.user = OWNER;
		const fetchMock = mockUsersList([OWNER], { 'POST /api/admin/v1/users': () => response({ user: EDITOR }, 201) });
		vi.stubGlobal('fetch', fetchMock);
		render(Page);
		const trigger = screen.getByRole('button', { name: 'Add user' });
		await fireEvent.click(trigger);
		const dialog = within(await screen.findByRole('dialog', { name: 'Add user' }));
		const name = dialog.getByLabelText('Name');
		await waitFor(() => expect(name).toHaveFocus());
		await fireEvent.input(name, { target: { value: EDITOR.name } });
		await fireEvent.input(dialog.getByLabelText('Email'), { target: { value: EDITOR.email } });
		await fireEvent.input(dialog.getByLabelText('Password'), { target: { value: 'test-only-password' } });
		await fireEvent.click(dialog.getByRole('button', { name: 'Create user' }));
		expect(await screen.findByText(EDITOR.name)).toBeInTheDocument();
		await waitFor(() => expect(trigger).toHaveFocus());
		expect(fetchMock.mock.calls.filter(([, init]) => init.method === 'POST').map(([url]) => url)).toEqual(['/api/admin/v1/users']);
	});

	it('creates an editor invitation, copies the absolute link and clears it when dismissed', async () => {
		auth.user = OWNER;
		const clipboard = { writeText: vi.fn().mockResolvedValue(undefined) };
		Object.defineProperty(navigator, 'clipboard', { configurable: true, value: clipboard });
		const fetchMock = mockUsersList([OWNER], {
			[`POST ${invitesPath}`]: () => response({ invitation: INVITE, invite_url: '/invite#token=once', delivery: 'manual' }, 201)
		});
		vi.stubGlobal('fetch', fetchMock);
		render(Page);
		const trigger = screen.getByRole('button', { name: 'Invite by email' });
		await fireEvent.click(trigger);
		const email = await screen.findByLabelText('Email', { selector: 'input' });
		await waitFor(() => expect(email).toHaveFocus());
		await fireEvent.input(email, { target: { value: INVITE.email } });
		expect(screen.queryByLabelText('Password')).not.toBeInTheDocument();
		await fireEvent.click(screen.getByRole('button', { name: 'Create invitation' }));
		const receipt = within(await screen.findByRole('dialog', { name: 'Invitation link' }));
		expect(receipt.getByText('Share this link with join@example.com.')).toBeInTheDocument();
		await waitFor(() => expect(receipt.getByLabelText('Invitation link')).toHaveFocus());
		const absolute = new URL('/invite#token=once', window.location.origin).href;
		await fireEvent.click(receipt.getByRole('button', { name: 'Copy link' }));
		expect(clipboard.writeText).toHaveBeenCalledWith(absolute);
		expect(await receipt.findByRole('button', { name: 'Copied' })).toBeInTheDocument();
		await fireEvent.click(receipt.getByRole('button', { name: 'Done' }));
		expect(screen.queryByDisplayValue(absolute)).not.toBeInTheDocument();
		expect(await screen.findByText(INVITE.email)).toBeInTheDocument();
		await waitFor(() => expect(trigger).toHaveFocus());
		const request = fetchMock.mock.calls.find(([, init]) => init.method === 'POST');
		expect(JSON.parse(String(request?.[1].body))).toEqual({ email: INVITE.email, role: 'editor' });
	});

	it.each(['sent', 'failed'])('rotates an expired link with SMTP delivery %s and confirms revoke', async (delivery) => {
		auth.user = OWNER;
		const fetchMock = mockUsersList([OWNER], {
			[`GET ${invitesPath}`]: () => response({ invitations: [{ ...INVITE, status: 'expired', expires_at: '2020-01-01T00:00:00Z' }], smtp_configured: true }),
			[`POST ${invitesPath}/invite-1/reissue`]: () => response({ invitation: INVITE, invite_url: '/invite#token=rotated', delivery }),
			[`DELETE ${invitesPath}/invite-1`]: () => response(null, 204)
		});
		vi.stubGlobal('fetch', fetchMock);
		render(Page);
		expect(await screen.findByText('Expired')).toBeInTheDocument();
		const resend = screen.getByRole('button', { name: 'Resend' });
		await fireEvent.click(resend);
		const dialog = within(await screen.findByRole('dialog', { name: 'Invitation link' }));
		expect(dialog.getByText(delivery === 'sent' ? /Invitation emailed/ : /Email delivery failed/)).toBeInTheDocument();
		await fireEvent.click(dialog.getByRole('button', { name: 'Done' }));
		await waitFor(() => expect(resend).toHaveFocus());
		expect(await screen.findByText('Pending')).toBeInTheDocument();
		await fireEvent.click(screen.getByRole('button', { name: 'Revoke' }));
		expect(fetchMock.mock.calls.some(([, init]) => init.method === 'DELETE')).toBe(false);
		await fireEvent.click(screen.getByRole('button', { name: 'Confirm revoke' }));
		expect(await screen.findByText('No outstanding invitations.')).toBeInTheDocument();
	});

	it('preserves the email and focuses the field after a duplicate invitation', async () => {
		auth.user = OWNER;
		vi.stubGlobal('fetch', mockUsersList([OWNER], {
			[`POST ${invitesPath}`]: () => response({ error: { code: 'invitation_pending', message: 'An invitation is already pending.' } }, 409)
		}));
		render(Page);
		await fireEvent.click(screen.getByRole('button', { name: 'Invite by email' }));
		const email = await screen.findByLabelText('Email', { selector: 'input' });
		await fireEvent.input(email, { target: { value: INVITE.email } });
		await fireEvent.click(screen.getByRole('button', { name: 'Create invitation' }));
		expect(await screen.findByText('An invitation is already pending.')).toBeInTheDocument();
		expect(email).toHaveFocus();
		expect(email).toHaveValue(INVITE.email);
		expect(email).toHaveAttribute('aria-invalid', 'true');
	});
});
