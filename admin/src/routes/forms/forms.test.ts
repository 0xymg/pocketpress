import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import { goto } from '$app/navigation';
import type { ManagedForm } from '$lib/forms';
import type { FormDefinition } from '$lib/public-forms';
import Editor from './FormEditor.svelte';
import Forms from './+page.svelte';
import Inbox from './[id]/submissions/+page.svelte';

vi.mock('$app/navigation', () => ({ goto: vi.fn(), beforeNavigate: vi.fn() }));
const base = '/api/admin/v1/forms';
const definition: FormDefinition = {
	name: 'Contact', slug: 'contact', submit_label: 'Send', success_message: 'Thanks for writing.',
	fields: [{ key: 'email', label: 'Your email', type: 'email', required: true }]
};
const form: ManagedForm = {
	id: 'form1', draft: definition, published: definition, slug_locked: true,
	created_at: '2026-01-01T10:00:00Z', updated_at: '2026-01-04T10:00:00Z', published_at: '2026-01-04T10:00:00Z', submission_count: 1
};
const reply = (body: unknown, status = 200) => Response.json(body, { status });
function api(handler: (url: string, method: string, body: Record<string, unknown>) => Response) {
	const fetch = vi.fn(async (url: string, init: RequestInit = {}) => handler(url, init.method ?? 'GET', init.body ? JSON.parse(String(init.body)) : {}));
	vi.stubGlobal('fetch', (url:string,init?: RequestInit) => url === base + '/captcha-providers' ? Promise.resolve(reply({ providers: [] })) : fetch(url,init));
	return fetch;
}
afterEach(() => { vi.unstubAllGlobals(); vi.clearAllMocks(); });

it('creates a draft with ordered fields and previews unsaved values without a submission', async () => {
	const fetch = api((url, method, body) => {
		expect([url, method]).toEqual([base, 'POST']);
		return reply({ form: { ...form, draft: body, published: null, slug_locked: false } }, 201);
	});
	render(Editor);
	await fireEvent.input(await screen.findByLabelText('Name', { exact: true }), { target: { value: 'Contact team' } });
	expect(screen.getByLabelText('Slug')).toHaveValue('contact-team');
	await fireEvent.click(screen.getByRole('button', { name: 'Add field' }));
	await fireEvent.input(screen.getByLabelText('Field label'), { target: { value: 'First name' } });
	expect(screen.getByLabelText('Field key')).toHaveValue('first_name');
	await fireEvent.click(screen.getByRole('button', { name: 'Add field' }));
	await fireEvent.input(screen.getByLabelText('Field label'), { target: { value: 'Company' } });
	await fireEvent.keyDown(screen.getByRole('button', { name: 'Field type' }), { key: 'ArrowDown' });
	await fireEvent.pointerUp(await screen.findByRole('option', { name: 'Dropdown' }), { pointerType: 'mouse' });
	await fireEvent.input(screen.getByLabelText('Options (one per line)'), { target: { value: 'Studio\nAgency' } });
	await fireEvent.click(screen.getByRole('checkbox', { name: 'Required' }));
	await fireEvent.click(screen.getByRole('button', { name: 'Move field 2 up' }));
	await fireEvent.input(screen.getByLabelText('Submit button label'), { target: { value: 'Contact us' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Preview draft' }));
	const preview = within(await screen.findByRole('dialog', { name: 'Draft preview' }));
	expect(preview.getByLabelText('First name')).toBeInTheDocument();
	await fireEvent.keyDown(preview.getByRole('button', { name: 'Company' }), { key: 'ArrowDown' });
	await fireEvent.pointerUp(await screen.findByRole('option', { name: 'Studio' }), { pointerType: 'mouse' });
	await fireEvent.click(preview.getByRole('button', { name: 'Contact us' }));
	expect(await preview.findByText('Thank you for your response.')).toBeInTheDocument();
	expect(fetch).not.toHaveBeenCalled();
	await fireEvent.click(preview.getByRole('button', { name: 'Close' }));
	await fireEvent.click(screen.getByRole('button', { name: 'Save draft' }));
	await waitFor(() => expect(goto).toHaveBeenCalledWith('/forms/form1', { replaceState: true }));
	const saved = JSON.parse(String(fetch.mock.calls[0][1]?.body));
	expect(saved.fields.map((f: { key: string }) => f.key)).toEqual(['company', 'first_name']);
	expect(saved.fields[0]).toMatchObject({ type: 'select', required: true, options: ['Studio', 'Agency'] });
	expect(saved.submit_label).toBe('Contact us');
});

it('keeps the live form shareable and retains the saved draft when publishing fails', async () => {
	let saved = definition;
	const fetch = api((url, method, body) => {
		if (method === 'PUT') {
			saved = body as unknown as FormDefinition;
			return reply({ form: { ...form, draft: saved } });
		}
		if (url.endsWith('/publish')) return reply({ error: { code: 'unavailable', message: 'Try publishing again.' } }, 503);
		return reply({ form });
	});
	render(Editor, { props: { id: form.id } });
	const name = await screen.findByLabelText('Name', { exact: true });
	expect(screen.getByLabelText('Slug')).toBeDisabled();
	expect(screen.getByRole('link', { name: 'Open form' })).toHaveAttribute('href', new URL('/f/contact', window.location.origin).href);
	await fireEvent.input(name, { target: { value: 'Contact sales' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Save draft' }));
	await fireEvent.click(await screen.findByRole('button', { name: 'Publish changes' }));
	expect(await screen.findByRole('alert')).toHaveTextContent('Try publishing again.');
	expect(name).toHaveValue('Contact sales');
	expect(fetch.mock.calls.filter(([, init]) => init?.method === 'PUT')).toHaveLength(1);
	await fireEvent.click(screen.getByRole('button', { name: 'Embed' }));
	expect((screen.getByLabelText('Embed code') as HTMLTextAreaElement).value).toContain('title="Contact"');
	await fireEvent.click(screen.getByRole('button',{name:'Shortcode'}));
	expect(screen.getByLabelText('Form shortcode')).toHaveValue('[form slug="contact"]');
	expect(screen.queryByRole('button', { name: 'Delete form' })).not.toBeInTheDocument();
});

it('shows snapshot labels and typed answers, and returns to the previous page after deleting its last response', async () => {
	let removed = false;
	const fetch = api((url, method) => {
		if (method === 'DELETE') {
			expect(url).toBe(base + '/form1/submissions/response-21');
			removed = true;
			return new Response(null, { status: 204 });
		}
		if (!url.includes('/submissions')) return reply({ form });
		const page = Number(new URL(url, 'http://cms.test').searchParams.get('page'));
		const schema = { ...definition, fields: [
			{ key: 'name', label: 'Original label', type: 'text', required: true },
			{ key: 'terms', label: 'Opt-in', type: 'checkbox', required: false },
			{ key: 'count', label: 'Count', type: 'number', required: false }
		] };
		return reply({
			submissions: [{
				id: page === 2 ? 'response-21' : 'response-1', form_id: form.id, created_at: form.created_at, schema,
				values: { name: page === 2 ? '<strong>hello</strong>' : 'Ada', count: 0, terms: false }
			}], total_items: removed ? 20 : 21, page, per_page: 20
		});
	});
	render(Inbox, { props: { data: { id: form.id } } });
	await fireEvent.click(await screen.findByRole('button', { name: 'Next' }));
	await fireEvent.click(await screen.findByRole('button', { name: /<strong>hello<\/strong>/ }));
	expect(screen.getByText('Original label')).toBeVisible();
	expect(screen.getByText('No')).toBeVisible();
	expect(screen.getByText('0')).toBeVisible();
	await fireEvent.click(screen.getByRole('button', { name: 'Delete response' }));
	expect(fetch.mock.calls.some(([, init]) => init?.method === 'DELETE')).toBe(false);
	await fireEvent.click(screen.getByRole('button', { name: 'Confirm delete' }));
	expect(await screen.findByText('20 submissions')).toBeInTheDocument();
	expect(await screen.findByRole('button', { name: /Ada/ })).toBeInTheDocument();
	expect(screen.queryByRole('button', { name: 'Next' })).not.toBeInTheDocument();
});

it('requires confirmation to take a live form offline or delete an empty form', async () => {
	const empty = { ...form, submission_count: 0 };
	const fetch = api((url, method) => {
		if (method === 'DELETE') return new Response(null, { status: 204 });
		return reply({ form: url.endsWith('/unpublish') ? { ...empty, published: null } : empty });
	});
	render(Editor, { props: { id: form.id } });
	await fireEvent.click(await screen.findByRole('button', { name: 'Unpublish' }));
	expect(fetch.mock.calls.some(([, init]) => init?.method === 'POST')).toBe(false);
	await fireEvent.click(screen.getByRole('button', { name: 'Confirm unpublish' }));
	await waitFor(() => expect(screen.queryByRole('link', { name: 'Open form' })).not.toBeInTheDocument());
	expect(screen.getByLabelText('Slug')).toBeDisabled();
	await fireEvent.click(screen.getByRole('button', { name: 'Delete form' }));
	await fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
	expect(fetch.mock.calls.some(([, init]) => init?.method === 'DELETE')).toBe(false);
	await fireEvent.click(screen.getByRole('button', { name: 'Delete form' }));
	await fireEvent.click(screen.getByRole('button', { name: 'Confirm delete' }));
	await waitFor(() => expect(goto).toHaveBeenCalledWith('/forms'));
});

it('links to the editor, submission inbox and new form from the list', async () => {
	api(() => reply({ forms: [form] }));
	render(Forms);
	expect(await screen.findByRole('link', { name: 'Contact' })).toHaveAttribute('href', '/forms/form1');
	expect(screen.getByRole('link', { name: 'View submissions for Contact' })).toHaveAttribute('href', '/forms/form1/submissions');
	expect(screen.getByRole('link', { name: 'New form' })).toHaveAttribute('href', '/forms/new');
});

async function drag(source: HTMLElement, target: HTMLElement) {
	const dataTransfer = { effectAllowed: '', dropEffect: '', setData: vi.fn() };
	await fireEvent.dragStart(source, { dataTransfer });
	await fireEvent.dragOver(target, { dataTransfer });
	await fireEvent.drop(target, { dataTransfer });
	await fireEvent.dragEnd(source, { dataTransfer });
}

it('inserts from the palette, reorders across steps, and preserves constraints and layout in saved JSON', async () => {
	const original: FormDefinition = {
		...definition, steps: [{ id:'intro',title:'Introduction' }, { id:'finish',title:'Finish' }],
		fields: [
			{ key:'name',label:'Name',type:'text',required:true,step_id:'intro',width:'half',help_text:'As shown on ID',min_length:2 },
			{ key:'choice',label:'Color',type:'radio',required:false,options:['Red','Blue'],step_id:'intro',width:'half' }
		]
	};
	let saved: FormDefinition | undefined;
	api((_url,method,body) => {
		if (method === 'PUT') saved = body as unknown as FormDefinition;
		return reply({ form:{ ...form, draft:saved ?? original } });
	});
	const { container } = render(Editor, { props:{ id:form.id } });
	const target = (selector:string) => {
		const element = container.querySelector<HTMLElement>(selector);
		expect(element,selector).not.toBeNull();
		return element!;
	};
	const nameTile = await screen.findByRole('button', { name:'Edit Name' });
	expect(nameTile.parentElement?.querySelectorAll('[data-field-tile]')).toHaveLength(2);
	await drag(screen.getByRole('button',{name:'Add Number field'}),nameTile);
	await fireEvent.input(screen.getByLabelText('Field label'), {target:{value:'Quantity'}});
	await fireEvent.input(screen.getByLabelText('Minimum value'), {target:{value:'0'}});
	await fireEvent.input(screen.getByLabelText('Maximum value'), {target:{value:'10'}});
	await fireEvent.input(screen.getByLabelText('Placeholder'), {target:{value:'Enter a quantity'}});
	await fireEvent.click(screen.getByRole('button', {name:'1/2'}));
	await fireEvent.click(screen.getByRole('checkbox', {name:'Start new row'}));
	expect([...target('[data-step="intro"]').querySelectorAll<HTMLElement>('[data-field-tile]')].map(el => el.dataset.fieldTile)).toEqual(['quantity','name','choice']);
	await fireEvent.click(screen.getByRole('button', {name:'Duplicate field 1'}));
	await drag(target('[data-field-tile="quantity_copy"]'), target('[data-append="finish"]'));
	await drag(target('[data-field-tile="choice"]'), target('[data-field-tile="quantity_copy"]'));
	await drag(target('[data-field-tile="name"]'),target('[data-field-tile="quantity"]'));
	await drag(screen.getByRole('button',{name:'Drag step 2'}),target('[data-step="intro"]'));
	await fireEvent.click(screen.getByRole('button',{name:'Save draft'}));
	await waitFor(() => expect(saved).toBeDefined());
	expect(saved!.steps?.map(step=>step.id)).toEqual(['finish','intro']);
	expect(saved!.fields.map(field=>[field.key,field.step_id])).toEqual([
		['choice','finish'],['quantity_copy','finish'],['name','intro'],['quantity','intro']
	]);
	expect(saved!.fields[0].options).toEqual(['Red','Blue']);
	expect(saved!.fields[1]).toMatchObject({min:0,max:10,width:'half',new_row:true,placeholder:'Enter a quantity'});
	expect(saved!.fields[2]).toMatchObject({help_text:'As shown on ID',min_length:2});
});

it('keeps legacy fields when adding, renaming and removing steps, including the last step', async () => {
	let saved:FormDefinition | undefined;
	api((_url,method,body) => {
		if (method === 'PUT') saved = body as unknown as FormDefinition;
		return reply({form:{...form,draft:saved ?? definition}});
	});
	render(Editor,{props:{id:form.id}});
	await fireEvent.click(await screen.findByRole('button',{name:'Add step'}));
	await fireEvent.input(screen.getByLabelText('Step title'),{target:{value:'More information'}});
	await fireEvent.input(screen.getByLabelText('Step description'),{target:{value:'One final detail.'}});
	await fireEvent.click(screen.getByRole('button',{name:'Add Date field'}));
	await fireEvent.input(screen.getByLabelText('Field label'),{target:{value:'Birthday'}});
	await fireEvent.click(screen.getByRole('button',{name:'Remove step 2'}));
	await fireEvent.click(screen.getByRole('button',{name:'Cancel'}));
	expect(screen.getByRole('group',{name:'More information'})).toBeInTheDocument();
	await fireEvent.click(screen.getByRole('button',{name:'Remove step 2'}));
	await fireEvent.click(screen.getByRole('button',{name:'Confirm remove step'}));
	await fireEvent.click(screen.getByRole('button',{name:'Remove step 1'}));
	await fireEvent.click(screen.getByRole('button',{name:'Confirm remove step'}));
	await fireEvent.click(screen.getByRole('button',{name:'Save draft'}));
	await waitFor(() => expect(saved).toBeDefined());
	expect(saved!.steps).toBeUndefined();
	expect(saved!.fields.map(field=>field.step_id)).toEqual([undefined,undefined]);
	expect(saved!.fields.map(field=>field.key)).toEqual(['email','birthday']);
});

it('requires confirmation before applying a template over unsaved edits', async () => {
	const fetch = api(() => reply({}));
	render(Editor);
	await fireEvent.input(await screen.findByLabelText('Name',{exact:true}),{target:{value:'My unsaved draft'}});
	async function choose() {
		await fireEvent.click(screen.getByRole('button',{name:'Templates'}));
		await fireEvent.click(await screen.findByRole('button',{name:/^Demo request/}));
	}
	await choose();
	await fireEvent.click(screen.getByRole('button',{name:'Keep editing'}));
	expect(screen.getByLabelText('Name',{exact:true})).toHaveValue('My unsaved draft');
	await choose();
	await fireEvent.click(screen.getByRole('button',{name:'Use template'}));
	expect(screen.getByLabelText('Name',{exact:true})).toHaveValue('Request a demo');
	expect(screen.getByRole('group',{name:'About your team'})).toBeInTheDocument();
	expect(fetch).not.toHaveBeenCalled();
});

it('drops new fields into a vacant column and can deliberately start another row', async () => {
	const draft:FormDefinition = { ...definition, fields:[
		{key:'first',label:'First name',type:'text',required:false,width:'half'},
		{key:'last',label:'Last field',type:'textarea',required:false}
	] };
	let saved:FormDefinition | undefined;
	api((_url,method,body) => {
		if (method === 'PUT') saved = body as unknown as FormDefinition;
		return reply({form:{...form,draft:saved ?? draft}});
	});
	const {container} = render(Editor,{props:{id:form.id}});
	const first = await screen.findByRole('button',{name:'Edit First name'});
	await drag(screen.getByRole('button',{name:'Add Phone field'}),container.querySelector<HTMLElement>('[data-column-after="first"]')!);
	await fireEvent.input(screen.getByLabelText('Field label'),{target:{value:'Phone number'}});
	expect(first.parentElement?.querySelectorAll('[data-field-tile]')).toHaveLength(2);
	expect(screen.getByRole('button',{name:'1/2'})).toHaveAttribute('aria-pressed','true');
	await fireEvent.click(screen.getByRole('checkbox',{name:'Start new row'}));
	expect(first.parentElement?.querySelectorAll('[data-field-tile]')).toHaveLength(1);
	await fireEvent.click(screen.getByRole('button',{name:'Save draft'}));
	await waitFor(() => expect(saved).toBeDefined());
	expect(saved!.fields.map(field=>field.key)).toEqual(['first','phone_number','last']);
	expect(saved!.fields[1]).toMatchObject({ type:'tel',width:'half',new_row:true });
});
