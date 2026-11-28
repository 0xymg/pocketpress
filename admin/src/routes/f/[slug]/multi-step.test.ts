import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import type { FormDefinition } from '$lib/public-forms';
import FormPreview from '../../forms/FormPreview.svelte';
import Page from './+page.svelte';

const definition: FormDefinition = {
	name: 'Commission a project', slug: 'enquiry', submit_label: 'Send request', success_message: 'Request received.',
	steps: [{ id: 'about', title: 'About you', description: 'Tell us how to reach you.' }, { id: 'brief', title: 'Project brief' }],
	fields: [
		{ step_id: 'about', type: 'text', key: 'name', label: 'Name', required: true, min_length: 2, max_length: 6,
			placeholder: 'Your name', help_text: 'Two to six characters.', width: 'half' },
		{ step_id: 'about', type: 'tel', key: 'phone', label: 'Phone', required: false, width: 'half' },
		{ step_id: 'about', type: 'url', key: 'site', label: 'Website', required: false, width: 'third', new_row: true },
		{ step_id: 'brief', type: 'number', key: 'guests', label: 'Guests', required: true, min: 2, max: 6 },
		{ step_id: 'brief', type: 'date', key: 'day', label: 'Day', required: false },
		{ step_id: 'brief', type: 'radio', key: 'plan', label: 'Plan', required: true, options: ['Small', 'Large'] }
	]
};
const page = () => render(Page, { props: { data: { slug: 'enquiry' } } });
const advance = () => fireEvent.click(screen.getByRole('button', { name: 'Next' }));
const send = () => fireEvent.click(screen.getByRole('button', { name: 'Send request' }));
const back = () => fireEvent.click(screen.getByRole('button', { name: 'Back' }));
const enter = (control: HTMLElement, value: string) => fireEvent.input(control, { target: { value } });

afterEach(() => {
	vi.unstubAllGlobals();
	Reflect.deleteProperty(window, 'turnstile');
});

it('keeps answers across steps, uses row and width settings, and directs server errors to the right step', async () => {
	const fetch = vi.fn().mockResolvedValueOnce(Response.json({ data: definition }))
		.mockResolvedValueOnce(Response.json({ error: { code: 'validation_failed', details: {
			'values.name': 'Name already taken.', 'values.plan': 'Choose another plan.'
		} } }, { status: 400 }))
		.mockResolvedValueOnce(Response.json({ data: { submitted: true } }, { status: 201 }));
	vi.stubGlobal('fetch', fetch);
	page();
	const name = await screen.findByPlaceholderText('Your name');
	const phone = screen.getByRole('textbox', { name: 'Phone' });
	const site = screen.getByRole('textbox', { name: 'Website' });
	expect(phone.closest('.grid')).toBe(name.closest('.grid'));
	expect(site.closest('.grid')).not.toBe(name.closest('.grid'));
	expect(name.closest('.grid')?.firstElementChild).toHaveClass('@md/form-grid:col-span-6');
	expect(site.closest('.grid')?.firstElementChild).toHaveClass('@md/form-grid:col-span-4');
	expect(name).toHaveAccessibleDescription('Two to six characters.');
	expect(screen.queryByRole('radio')).not.toBeInTheDocument();
	await enter(name, 'A');
	await advance();
	expect(name).toHaveFocus();
	expect(name).toHaveAccessibleDescription(/at least 2 characters/);
	await enter(name, 'Sam');
	await enter(phone, '+49 (89) 123');
	await enter(site, 'ftp://example.com');
	await advance();
	expect(site).toHaveFocus();
	await enter(site, 'https://example.com');
	await advance();
	expect(screen.getByRole('heading', { name: 'Project brief' })).toHaveFocus();
	await enter(screen.getByRole('spinbutton', { name: 'Guests' }), '7');
	await send();
	expect(screen.getByText('Enter a number of at most 6.')).toBeInTheDocument();
	expect(fetch).toHaveBeenCalledTimes(1);
	await enter(screen.getByRole('spinbutton', { name: 'Guests' }), '3');
	await enter(screen.getByLabelText('Day'), '2028-02-29');
	await fireEvent.click(screen.getByRole('radio', { name: 'Large' }));
	await back();
	expect(screen.getByRole('textbox', { name: 'Name' })).toHaveValue('Sam');
	await advance();
	expect(screen.getByRole('radio', { name: 'Large' })).toBeChecked();
	await send();
	expect(await screen.findByText('Name already taken.')).toBeInTheDocument();
	await waitFor(() => expect(screen.getByRole('textbox', { name: 'Name' })).toHaveFocus());
	await enter(screen.getByRole('textbox', { name: 'Name' }), 'Sam B');
	await advance();
	expect(screen.getByRole('radiogroup', { name: 'Plan' })).toHaveAccessibleDescription('Choose another plan.');
	await fireEvent.click(screen.getByRole('radio', { name: 'Small' }));
	await send();
	expect(await screen.findByText('Request received.')).toBeInTheDocument();
	expect(JSON.parse(fetch.mock.lastCall![1].body)).toEqual({
		values: { name: 'Sam B', phone: '+49 (89) 123', site: 'https://example.com', guests: 3, day: '2028-02-29', plan: 'Small' }, website: ''
	});
});

it('mounts CAPTCHA on the final hosted step only, clears on Back and requires a fresh token after rejection', async () => {
	const guarded = { ...definition, fields: [], captcha_provider: 'turnstile', captcha_site_key: 'test-key' };
	const fetch = vi.fn().mockResolvedValueOnce(Response.json({ data: guarded }))
		.mockResolvedValueOnce(Response.json({ error: { code: 'validation_failed', details: { captcha_token: 'Verification expired.' } } }, { status: 400 }))
		.mockResolvedValueOnce(Response.json({ data: { submitted: true } }, { status: 201 }));
	vi.stubGlobal('fetch', fetch);
	let solve!: (token: string) => void;
	const renderWidget = vi.fn((_element: HTMLElement, options: { callback: typeof solve }) => { solve = options.callback; return 'widget'; });
	const remove = vi.fn();
	Reflect.set(window, 'turnstile', { render: renderWidget, remove });
	page();
	await screen.findByText('Step 1 of 2');
	expect(renderWidget).not.toHaveBeenCalled();
	await advance();
	await waitFor(() => expect(renderWidget).toHaveBeenCalledTimes(1));
	expect(screen.getByRole('button', { name: 'Send request' })).toBeDisabled();
	solve('discard-on-back');
	await back();
	expect(remove).toHaveBeenCalled();
	await advance();
	await waitFor(() => expect(renderWidget).toHaveBeenCalledTimes(2));
	expect(screen.getByRole('button', { name: 'Send request' })).toBeDisabled();
	solve('first');
	await waitFor(() => expect(screen.getByRole('button', { name: 'Send request' })).toBeEnabled());
	await send();
	expect(await screen.findByText('Verification expired.')).toBeInTheDocument();
	await waitFor(() => expect(renderWidget).toHaveBeenCalledTimes(3));
	expect(await screen.findByRole('button', { name: 'Send request' })).toBeDisabled();
	solve('fresh');
	await waitFor(() => expect(screen.getByRole('button', { name: 'Send request' })).toBeEnabled());
	await send();
	expect(await screen.findByText('Request received.')).toBeInTheDocument();
	expect(fetch.mock.calls.slice(1).map(call => JSON.parse(call[1].body).captcha_token)).toEqual(['first', 'fresh']);
});

it('runs the same step validation and success flow locally inside draft preview', async () => {
	const remote = vi.fn();
	vi.stubGlobal('fetch', remote);
	render(FormPreview, { props: { definition: { ...definition, captcha_provider: 'turnstile', captcha_site_key: 'test' } } });
	await fireEvent.click(screen.getByRole('button', { name: 'Preview draft' }));
	const dialog = within(await screen.findByRole('dialog'));
	await advance();
	expect(dialog.getByRole('textbox', { name: 'Name' })).toHaveFocus();
	await enter(dialog.getByRole('textbox', { name: 'Name' }), 'Iris');
	await advance();
	await enter(dialog.getByRole('spinbutton', { name: 'Guests' }), '2');
	await fireEvent.click(dialog.getByRole('radio', { name: 'Small' }));
	await send();
	expect(await dialog.findByText('Request received.')).toBeInTheDocument();
	expect(remote).not.toHaveBeenCalled();
	expect(document.querySelector('script[src*="turnstile"]')).not.toBeInTheDocument();
	await fireEvent.click(dialog.getByRole('button', { name: 'Reset preview' }));
	expect(dialog.getByText('Step 1 of 2')).toBeInTheDocument();
});
