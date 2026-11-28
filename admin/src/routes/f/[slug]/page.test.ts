import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { FormDefinition } from '$lib/public-forms';
import Page from './+page.svelte';

const schema: FormDefinition = {
	name: 'Project enquiry', slug: 'contact', submit_label: 'Send enquiry', success_message: 'We will be in touch.',
	fields: [
		{ key: 'name', type: 'text', label: 'Name', required: true },
		{ key: 'email', type: 'email', label: 'Email', required: false },
		{ key: 'note', type: 'textarea', label: 'Notes', required: false },
		{ key: 'guests', type: 'number', label: 'Guests', required: false },
		{ key: 'source', type: 'select', label: 'Source', options: ['Referral', 'Website'], required: false },
		{ key: 'consent', type: 'checkbox', label: 'I agree', required: true }
	]
};

function open() {
	return render(Page, { props: { data: { slug: 'contact' } } });
}

async function fillRequired() {
	await fireEvent.input(await screen.findByRole('textbox', { name: 'Name' }), { target: { value: ' Sam ' } });
	await fireEvent.click(screen.getByRole('checkbox', { name: 'I agree' }));
}

describe('hosted public forms', () => {
	afterEach(() => vi.unstubAllGlobals());

	it('renders each public field type and posts typed values and the honeypot without credentials', async () => {
		const fetch = vi.fn()
			.mockResolvedValueOnce(Response.json({ data: schema }))
			.mockResolvedValueOnce(Response.json({ data: { submitted: true } }, { status: 201 }));
		vi.stubGlobal('fetch', fetch);
		const { container } = open();
		await fillRequired();
		await fireEvent.input(screen.getByRole('textbox', { name: 'Notes' }), { target: { value: 'Test message' } });
		await fireEvent.input(screen.getByRole('spinbutton', { name: 'Guests' }), { target: { value: '0' } });
		await fireEvent.keyDown(screen.getByRole('button', { name: 'Source' }), { key: 'ArrowDown' });
		await fireEvent.pointerUp(await screen.findByRole('option', { name: 'Referral' }), { pointerType: 'mouse' });
		await fireEvent.input(container.querySelector<HTMLInputElement>('input[name="website"]')!, { target: { value: 'bot' } });
		await fireEvent.click(screen.getByRole('button', { name: 'Send enquiry' }));
		await waitFor(() => expect(screen.getByRole('status')).toHaveTextContent(schema.success_message));
		expect(fetch.mock.calls[0]).toEqual(['/api/v1/forms/contact', expect.objectContaining({ method: 'GET', credentials: 'omit' })]);
		expect(fetch.mock.calls[1]).toEqual(['/api/v1/forms/contact/submissions', expect.objectContaining({ method: 'POST', credentials: 'omit' })]);
		expect(JSON.parse(fetch.mock.calls[1][1].body)).toEqual({
			values: { name: 'Sam', note: 'Test message', guests: 0, source: 'Referral', consent: true }, website: 'bot'
		});
		expect(screen.queryByRole('button', { name: 'Send enquiry' })).not.toBeInTheDocument();
	});

	it('links required and per-field server errors to their controls and preserves answers when refreshing the schema', async () => {
		const fetch = vi.fn()
			.mockResolvedValueOnce(Response.json({ data: schema }))
			.mockResolvedValueOnce(Response.json({ error: { code: 'validation_failed', details: { 'values.name': 'Enter a shorter name.' } } }, { status: 400 }))
			.mockResolvedValueOnce(Response.json({ data: { ...schema, submit_label: 'Send response' } }));
		vi.stubGlobal('fetch', fetch);
		open();
		const send = await screen.findByRole('button', { name: 'Send enquiry' });
		await fireEvent.click(send);
		expect(screen.getByRole('textbox', { name: 'Name' })).toHaveFocus();
		expect(screen.getByRole('checkbox', { name: 'I agree' })).toHaveAccessibleDescription('Check this box to continue.');
		expect(fetch).toHaveBeenCalledTimes(1);
		await fillRequired();
		await fireEvent.click(send);
		expect(await screen.findByText('Enter a shorter name.')).toBeInTheDocument();
		expect(screen.getByRole('textbox', { name: 'Name' })).toHaveAccessibleDescription('Enter a shorter name.');
		await fireEvent.click(screen.getByRole('button', { name: 'Reload form' }));
		expect(await screen.findByRole('button', { name: 'Send response' })).toBeInTheDocument();
		expect(screen.getByRole('textbox', { name: 'Name' })).toHaveValue(' Sam ');
		expect(screen.getByRole('checkbox', { name: 'I agree' })).toBeChecked();
	});

	it('offers retry on network failure and never shows fields for an unpublished form', async () => {
		vi.stubGlobal('fetch', vi.fn().mockRejectedValueOnce(new Error('offline'))
			.mockResolvedValueOnce(Response.json({ error: { code: 'form_not_found' } }, { status: 404 })));
		open();
		await fireEvent.click(await screen.findByRole('button', { name: 'Retry' }));
		expect(await screen.findByRole('heading', { name: 'Form unavailable' })).toBeInTheDocument();
		expect(screen.queryByRole('form')).not.toBeInTheDocument();
	});
});
