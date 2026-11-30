import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const gotoMock = vi.fn();
vi.mock('$app/navigation', () => ({
	goto: (...args: unknown[]) => gotoMock(...args)
}));

import { auth } from '$lib/auth.svelte';
import Page from './+page.svelte';

function mockJsonResponse(status: number, ok: boolean, body: unknown) {
	return vi.fn().mockResolvedValue({
		ok,
		status,
		text: async () => JSON.stringify(body)
	});
}

async function advanceStep() {
	await fireEvent.click(screen.getByRole('button', { name: 'Continue' }));
}

async function openOwnerStep() {
	await advanceStep();
	await advanceStep();
}

async function fillValidForm() {
	await fireEvent.input(screen.getByLabelText('Site name'), { target: { value: 'My Blog' } });
	await fireEvent.input(screen.getByLabelText('Site URL'), {
		target: { value: 'https://example.com' }
	});
	await fireEvent.input(screen.getByLabelText('Owner name'), { target: { value: 'Ada Lovelace' } });
	await fireEvent.input(screen.getByLabelText('Owner email'), {
		target: { value: 'ada@example.com' }
	});
	await fireEvent.input(screen.getByLabelText('Password'), {
		target: { value: 'hunter2hunter2' }
	});
}

describe('Setup wizard', () => {
	beforeEach(() => {
		gotoMock.mockClear();
		auth.initialized = false;
		auth.user = null;
		auth.setupStorage = { default_driver: 'local', drivers: ['local'] };
		auth.setupDatabase = { default_driver: 'sqlite', drivers: ['sqlite'] };
		vi.stubGlobal('fetch', mockJsonResponse(204, true, null));
	});

	afterEach(() => {
		vi.unstubAllGlobals();
	});

	it('renders database, storage and site settings in separate steps', async () => {
		render(Page);

		const database = within(screen.getByRole('group', { name: 'Database' }));
		expect(database.getAllByRole('radio')).toHaveLength(3);
		expect(database.getByRole('radio', { name: 'SQLite' })).toBeChecked();
		expect(database.getByRole('radio', { name: 'PostgreSQL' })).toBeDisabled();
		expect(database.getByRole('radio', { name: 'MySQL' })).toBeDisabled();
		expect(screen.queryByLabelText('Site name')).not.toBeInTheDocument();
		await advanceStep();
		expect(screen.getByLabelText('Media storage')).toHaveValue('local');
		expect(screen.getByRole('option', { name: 'S3-compatible bucket' })).toBeDisabled();
		await advanceStep();
		expect(screen.getByLabelText('Site name')).toBeInTheDocument();
		expect(screen.getByLabelText('Site URL')).toBeInTheDocument();
		expect(screen.getByLabelText('Owner name')).toBeInTheDocument();
		expect(screen.getByLabelText('Owner email')).toBeInTheDocument();
		expect(screen.getByLabelText('Password')).toBeInTheDocument();
		expect(screen.getByLabelText('Timezone')).toBeInTheDocument();
	});

	it('pre-selects the browser-detected timezone', async () => {
		render(Page);

		await openOwnerStep();
		const select = screen.getByLabelText('Timezone') as HTMLSelectElement;
		expect(select.value).toBe(Intl.DateTimeFormat().resolvedOptions().timeZone);
	});

	it('requires connection details for a manually configured database', async () => {
		auth.setupDatabase = {
			default_driver: 'sqlite',
			drivers: ['sqlite', 'postgresql', 'mysql'],
			needs_connection: ['mysql']
		};
		render(Page);
		await fireEvent.click(screen.getByRole('radio', { name: 'MySQL' }));
		await advanceStep();
		expect(screen.getByText('Enter a database connection string.')).toBeInTheDocument();
		expect(screen.getByText('Enter the setup code.')).toBeInTheDocument();
		expect(screen.queryByLabelText('Media storage')).not.toBeInTheDocument();
	});

	it('requires the installation code even when using SQLite', async () => {
		auth.setupDatabase = { default_driver: 'sqlite', drivers: ['sqlite'], setup_token_required: true };
		render(Page);
		await advanceStep();
		expect(fetch).not.toHaveBeenCalled();
		await fireEvent.input(screen.getByLabelText('Setup code'), { target: { value: ' setup-code ' } });
		await advanceStep();
		expect(fetch).toHaveBeenCalledWith('/api/admin/v1/setup/database/test', expect.objectContaining({
			body: JSON.stringify({ database_driver: 'sqlite', database_setup_token: 'setup-code' })
		}));
		expect(await screen.findByLabelText('Media storage')).toBeInTheDocument();
	});

	it('blocks submission client-side when required fields are empty', async () => {
		render(Page);
		await openOwnerStep();
		await fireEvent.click(screen.getByRole('button', { name: 'Create site' }));

		expect(screen.getByText('Site name is required.')).toBeInTheDocument();
		expect(fetch).toHaveBeenCalledTimes(1);
		expect(gotoMock).not.toHaveBeenCalled();
	});

	it('renders per-field messages from a mocked 400 validation_failed response', async () => {
		vi.stubGlobal(
			'fetch',
			mockJsonResponse(400, false, {
				error: {
					code: 'validation_failed',
					message: 'Validation failed',
					details: {
						site_name: 'Site name is already taken',
						owner_email: 'Must be a valid email address'
					}
				}
			}).mockResolvedValueOnce({ status: 204 })
		);

		render(Page);
		await openOwnerStep();
		await fillValidForm();
		await fireEvent.click(screen.getByRole('button', { name: 'Create site' }));

		await waitFor(() => {
			expect(screen.getByText('Site name is already taken')).toBeInTheDocument();
		});
		expect(screen.getByText('Must be a valid email address')).toBeInTheDocument();
		expect(gotoMock).not.toHaveBeenCalled();
	});

	it('refreshes auth state and redirects to /posts/new on success', async () => {
		auth.setupStorage = { default_driver: 'local', drivers: ['local', 's3'] };
		auth.setupDatabase = { default_driver: 'sqlite', drivers: ['sqlite', 'postgresql', 'mysql'] };
		vi.stubGlobal(
			'fetch',
			mockJsonResponse(201, true, {
				user: {
					id: '1',
					name: 'Ada Lovelace',
					email: 'ada@example.com',
					role: 'owner',
					slug: 'ada-lovelace',
					bio: '',
					website: '',
					location: '',
					avatar: '',
					active: true,
					last_login_at: null,
					created_at: '2024-01-01T00:00:00Z'
				}
			}).mockResolvedValueOnce({ status: 204 }).mockResolvedValueOnce({ status: 204 })
		);

		render(Page);
		await fireEvent.click(screen.getByRole('radio', { name: 'PostgreSQL' }));
		await advanceStep();
		await fireEvent.change(screen.getByLabelText('Media storage'), { target: { value: 's3' } });
		await fireEvent.click(screen.getByRole('button', { name: 'Back' }));
		expect(screen.getByRole('radio', { name: 'PostgreSQL' })).toBeChecked();
		await advanceStep();
		expect(screen.getByLabelText('Media storage')).toHaveValue('s3');
		await advanceStep();
		await fillValidForm();
		await fireEvent.click(screen.getByRole('button', { name: 'Create site' }));

		await waitFor(() => {
			expect(gotoMock).toHaveBeenCalledWith('/posts/new');
		});
		expect(auth.initialized).toBe(true);
		expect(auth.user?.email).toBe('ada@example.com');
		const [, request] = vi.mocked(fetch).mock.calls[2];
		expect(JSON.parse(String(request?.body))).toMatchObject({ database_driver: 'postgresql', storage_driver: 's3' });
	});

	it('keeps the installer on database selection when the connection fails', async () => {
		auth.setupDatabase = { default_driver: 'sqlite', drivers: ['sqlite', 'postgresql'] };
		const fetchMock = mockJsonResponse(400, false, { error: {
			code: 'validation_failed', details: { database_driver: 'Could not connect.' }
		} });
		vi.stubGlobal('fetch', fetchMock);
		render(Page);
		await fireEvent.click(screen.getByRole('radio', { name: 'PostgreSQL' }));
		await advanceStep();
		expect(fetchMock).toHaveBeenCalledWith('/api/admin/v1/setup/database/test', expect.objectContaining({
			method: 'POST', body: JSON.stringify({ database_driver: 'postgresql' })
		}));
		expect(await screen.findByText('Could not connect.')).toBeInTheDocument();
		expect(screen.queryByLabelText('Media storage')).not.toBeInTheDocument();
	});
});
