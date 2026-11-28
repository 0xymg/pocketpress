import { fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, expect, it, vi } from 'vitest';
import { auth } from '$lib/auth.svelte';
import Page from './+page.svelte';

afterEach(() => {
	auth.user = null;
	vi.unstubAllGlobals();
});

it('saves a required page field with a false default', async () => {
	auth.user = {
		id: 'owner-1', name: 'Owner', email: 'owner@example.test', role: 'owner', active: true,
		last_login_at: null, created_at: '2026-11-20T00:00:00Z'
	};
	const fetchMock = vi.fn(async (_input: RequestInfo | URL, init?: RequestInit) => {
		if (init?.method !== 'POST') return Response.json({ groups: [] });
		const group = JSON.parse(String(init.body));
		return Response.json({ group: { ...group, id: 'group-1' } }, { status: 201 });
	});
	vi.stubGlobal('fetch', fetchMock);
	render(Page);

	await fireEvent.input(await screen.findByRole('textbox', { name: 'Group name' }), { target: { value: 'Hero' } });
	await fireEvent.input(screen.getByRole('textbox', { name: 'Label' }), { target: { value: 'Show button' } });
	await fireEvent.input(screen.getByRole('textbox', { name: 'Key' }), { target: { value: 'show_cta' } });
	await fireEvent.keyDown(screen.getByRole('button', { name: 'Type' }), { key: 'ArrowDown' });
	await fireEvent.pointerUp(await screen.findByRole('option', { name: 'True / False' }), { pointerType: 'mouse' });
	await fireEvent.keyDown(screen.getByRole('button', { name: 'Default' }), { key: 'ArrowDown' });
	await fireEvent.pointerUp(await screen.findByRole('option', { name: 'No' }), { pointerType: 'mouse' });
	await fireEvent.click(screen.getByRole('checkbox', { name: 'Required to publish' }));
	await fireEvent.click(screen.getByRole('button', { name: 'Save group' }));

	expect(await screen.findByRole('status')).toHaveTextContent('Field group saved.');
	const submitted = fetchMock.mock.calls.find(([, init]) => init?.method === 'POST')?.[1];
	expect(JSON.parse(String(submitted?.body))).toEqual({
		name: 'Hero', kind: 'page', fields: [
			{ key: 'show_cta', label: 'Show button', type: 'boolean', required: true, default: false }
		]
	});
});

it('starts a post group from the post editor link', async () => {
	auth.user = { id:'owner',name:'Owner',email:'owner@example.test',role:'owner',active:true,last_login_at:null,created_at:'2026-01-01T00:00:00Z' };
	const original = window.location.href;
	try {
		window.history.replaceState(null,'','/settings/custom-fields?kind=post');
		vi.stubGlobal('fetch',vi.fn(async () => Response.json({groups:[]})));
		render(Page);
		expect(await screen.findByRole('button',{name:'Content type'})).toHaveTextContent('Posts');
	} finally {
		window.history.replaceState(null,'',original);
	}
});

it('shows no schema controls or requests for an editor at the settings URL', async () => {
	auth.user = { id:'editor',name:'Editor',email:'editor@example.test',role:'editor',active:true,last_login_at:null,created_at:'2026-01-01T00:00:00Z' };
	const fetch = vi.fn();
	vi.stubGlobal('fetch',fetch);
	render(Page);
	expect(await screen.findByText('Ask an owner to manage custom field groups.')).toBeVisible();
	expect(screen.queryByRole('button',{name:'Save group'})).not.toBeInTheDocument();
	expect(fetch).not.toHaveBeenCalled();
});

it('creates a shared group with a repeater and typed subfields', async () => {
	auth.user = { id:'owner',name:'Owner',email:'owner@example.test',role:'owner',active:true,last_login_at:null,created_at:'2026-01-01T00:00:00Z' };
	const fetchMock = vi.fn(async (_input: RequestInfo | URL, init?: RequestInit) => {
		if (init?.method !== 'POST') return Response.json({ groups: [] });
		return Response.json({ group: { ...JSON.parse(String(init.body)), id: 'shared' } }, { status: 201 });
	});
	vi.stubGlobal('fetch', fetchMock);
	render(Page);
	await fireEvent.input(await screen.findByRole('textbox', { name: 'Group name' }), { target: { value: 'Shared details' } });
	await fireEvent.keyDown(screen.getByRole('button', { name: 'Content type' }), { key: 'ArrowDown' });
	await fireEvent.pointerUp(await screen.findByRole('option', { name: 'Posts and pages' }), { pointerType: 'mouse' });
	await fireEvent.input(screen.getByRole('textbox', { name: 'Label' }), { target: { value: 'Contacts' } });
	await fireEvent.input(screen.getByRole('textbox', { name: 'Key' }), { target: { value: 'contacts' } });
	await fireEvent.keyDown(screen.getByRole('button', { name: 'Type' }), { key: 'ArrowDown' });
	expect(screen.getByRole('option', { name: 'Flexible Content' })).toBeVisible();
	await fireEvent.pointerUp(screen.getByRole('option', { name: 'Repeater' }), { pointerType: 'mouse' });
	const [, label] = screen.getAllByRole('textbox', { name: 'Label' });
	const [, key] = screen.getAllByRole('textbox', { name: 'Key' });
	await fireEvent.input(label, { target: { value: 'Email address' } });
	await fireEvent.input(key, { target: { value: 'email' } });
	await fireEvent.keyDown(screen.getAllByRole('button', { name: 'Type' })[1], { key: 'ArrowDown' });
	await fireEvent.pointerUp(await screen.findByRole('option', { name: 'Email' }), { pointerType: 'mouse' });
	await fireEvent.click(screen.getByRole('button', { name: 'Save group' }));
	expect(await screen.findByRole('status')).toHaveTextContent('Field group saved.');
	const submitted = fetchMock.mock.calls.find(([, init]) => init?.method === 'POST')?.[1];
	expect(JSON.parse(String(submitted?.body))).toMatchObject({
		kind: 'both', fields: [{ key: 'contacts', type: 'repeater', fields: [{ key: 'email', type: 'email' }] }]
	});
});
