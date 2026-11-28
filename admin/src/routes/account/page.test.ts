import { fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { auth } from '$lib/auth.svelte';
import type { User, UserRole } from '$lib/api';
import Page from './+page.svelte';

function user(role: UserRole): User {
	return {
		id: 'user-1', name: 'Ada', role, email: 'ada@example.test', active: true,
		created_at: '2026-01-01T00:00:00Z', last_login_at: null
	};
}

function change(label: string, value: string) {
	return fireEvent.input(screen.getByLabelText(label), { target: { value } });
}

const save = () => fireEvent.click(screen.getByRole('button', { name: 'Save changes' }));

describe('account settings', () => {
	afterEach(() => {
		auth.user = null;
		vi.unstubAllGlobals();
	});

	it.each(['owner', 'editor'] as const)('lets an %s update their own display name', async role => {
		auth.user = user(role);
		const fetch = vi.fn().mockResolvedValue(Response.json({ user: { ...auth.user, name: 'Ada Lovelace' } }));
		vi.stubGlobal('fetch', fetch);
		render(Page);
		expect(screen.getByRole('button', { name: 'Save changes' })).toBeDisabled();
		expect(screen.queryByRole('combobox')).not.toBeInTheDocument();
		await change('Display name', ' Ada Lovelace ');
		expect(screen.queryByLabelText('Current password')).not.toBeInTheDocument();
		await save();
		expect(await screen.findByRole('status')).toHaveTextContent('Account updated.');
		expect(fetch).toHaveBeenCalledWith('/api/admin/v1/auth/me', expect.objectContaining({
			method: 'PATCH', body: JSON.stringify({ name: 'Ada Lovelace' })
		}));
		expect(auth.user?.name).toBe('Ada Lovelace');
	});

	it('keeps a failed email change editable and accepts the corrected password', async () => {
		auth.user = user('editor');
		const fetch = vi.fn()
			.mockResolvedValueOnce(Response.json({ error: { code: 'validation_failed', message: 'Invalid account.',
				details: { current_password: 'Check your current password.' } } }, { status: 422 }))
			.mockResolvedValueOnce(Response.json({ user: { ...auth.user, email: 'new@example.test' } }));
		vi.stubGlobal('fetch', fetch);
		render(Page);
		await change('Sign-in email', 'new@example.test');
		await save();
		expect(await screen.findByText('Enter your current password.')).toBeInTheDocument();
		expect(fetch).not.toHaveBeenCalled();
		await change('Current password', 'wrong-password');
		await save();
		expect(await screen.findByText('Check your current password.')).toBeInTheDocument();
		expect(screen.getByLabelText('Sign-in email')).toHaveValue('new@example.test');
		expect(auth.user.email).toBe('ada@example.test');
		await change('Current password', 'existing-password');
		await save();
		expect(await screen.findByRole('status')).toHaveTextContent('Your other sessions were signed out.');
		expect(JSON.parse(fetch.mock.lastCall![1].body)).toEqual({ email: 'new@example.test', current_password: 'existing-password' });
		expect(auth.user.email).toBe('new@example.test');
		expect(screen.queryByLabelText('Current password')).not.toBeInTheDocument();
	});

	it('checks password length and confirmation, then clears credentials on success', async () => {
		auth.user = user('owner');
		const fetch = vi.fn().mockResolvedValue(Response.json({ user: auth.user }));
		vi.stubGlobal('fetch', fetch);
		render(Page);
		await fireEvent.click(screen.getByRole('button', { name: 'Change password' }));
		await change('Current password', 'existing-password');
		await change('New password', 'short');
		await change('Confirm new password', 'does not match');
		await save();
		expect(await screen.findByText('Use at least 10 characters.')).toBeInTheDocument();
		expect(screen.getByLabelText('Confirm new password')).toHaveAccessibleDescription('Enter the same new password in both fields.');
		expect(fetch).not.toHaveBeenCalled();
		await change('New password', 'new-long-password');
		await change('Confirm new password', 'new-long-password');
		await save();
		expect(await screen.findByRole('status')).toHaveTextContent('Account updated.');
		expect(JSON.parse(fetch.mock.lastCall![1].body)).toEqual({ current_password: 'existing-password', new_password: 'new-long-password' });
		await fireEvent.click(screen.getByRole('button', { name: 'Change password' }));
		for (const label of ['Current password', 'New password', 'Confirm new password']) {
			expect(screen.getByLabelText(label)).toHaveValue('');
		}
	});
});
