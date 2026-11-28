import { fireEvent, render, screen } from '@testing-library/svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { CustomFieldGroup } from '$lib/api';
import PrepublishChecklist from './PrepublishChecklist.svelte';
import PostEditor from './PostEditor.svelte';
import { prepublishIssues } from './prepublish-checklist';
vi.mock('$app/navigation', () => ({ goto: vi.fn(), beforeNavigate: vi.fn() }));

const form = {
	contentJson: '{}', contentHtml: '', coverImage: null, customFields: {},
	seoTitle: 'Product guide', seoDescription: 'A guide to choosing a grinder.'
};

describe('pre-publish checks', () => {
	afterEach(() => vi.unstubAllGlobals());

	it('uses persisted defaults and accepts false and zero in required fields', () => {
		const groups: CustomFieldGroup[] = [{
			id: 'campaign', kind: 'page', name: 'Campaign', fields: [
				{ key: 'active', label: 'Active', type: 'boolean', required: true },
				{ key: 'count', label: 'Count', type: 'number', required: true, default: 0 },
				{ key: 'cta', label: 'CTA', type: 'text', required: true },
				{ key: 'notes', label: 'Notes', type: 'long_text', required: false }
			]
		}];
		expect(prepublishIssues({ ...form, customFields: { active: false, count: null, cta: '  ' } }, groups))
			.toEqual([{ required: true, label: 'Complete CTA', target: { field: 'cta' } }]);
	});

	it('checks nested image blocks and only uses legacy HTML when no Lexical tree exists', () => {
		const document = { root: { children: [
			{ type: 'image', altText: ' ' },
			{ type: 'list', children: [{ type: 'image' }, { type: 'image', altText: 'Map' }] }
		] } };
		const contentHtml = '<p><img src="map" alt="Map"><img src="campus" alt=" "></p>';
		expect(prepublishIssues({ ...form, contentJson: JSON.stringify(document), contentHtml }, []))
			.toEqual([{ required: false, label: 'Review alt text for 2 body images', target: 'body-images' }]);
		expect(prepublishIssues({ ...form, contentJson: '{}', contentHtml }, [])[0].label).toContain('1 body image');
		expect(prepublishIssues({ ...form, contentJson: 'invalid', contentHtml }, [])[0].label).toContain('1 body image');
	});

	it('treats cover and SEO suggestions as optional, and an absent cover is valid', () => {
		expect(prepublishIssues(form, [])).toEqual([]);
		const issues = prepublishIssues({ ...form, coverImage: { alt: ' ' }, seoTitle: '', seoDescription: ' ' }, []);
		expect(issues.map(issue => issue.target)).toEqual(['cover', 'seo-title', 'seo-description']);
		expect(issues.some(issue => issue.required)).toBe(false);
	});

	it('does not report a pass before required fields could be checked', async () => {
		const result = render(PrepublishChecklist, { props: { issues: [], fieldStatus: 'loading' } });
		expect(screen.getByRole('status')).toHaveTextContent('Checking required fields');
		await result.rerender({ issues: [], fieldStatus: 'unavailable' });
		expect(screen.getByRole('status')).toHaveTextContent('Required field checks are unavailable');
		expect(screen.queryByText('Pre-publish checks passed')).not.toBeInTheDocument();
	});

	it('reveals suggestions, opens a collapsed panel and focuses the requested control', async () => {
		const issues = prepublishIssues({ ...form, seoTitle: '' }, []);
		const layout = document.createElement('div');
		layout.dataset.editorLayout = '';
		document.body.append(layout);
		try {
			layout.innerHTML = '<div data-editor-panel="seo"><h2><button aria-expanded="false">SEO and social</button></h2><div hidden><input id="seo-title"></div></div>';
			const panelToggle = layout.querySelector('button')!;
			panelToggle.onclick = () => { layout.querySelector('[hidden]')?.removeAttribute('hidden'); };
			render(PrepublishChecklist, { props: { issues }, target: layout });
			await fireEvent.click(screen.getByRole('button', { name: /Pre-publish checks.*1 suggestion/ }));
			await fireEvent.click(screen.getByRole('button', { name: 'Add an SEO title' }));
			expect(layout.querySelector('#seo-title')).toHaveFocus();
		} finally {
			layout.remove();
		}
	});

	it.each(['post', 'page'] as const)('connects a required field to its control and scheduling in the %s editor', async kind => {
		vi.stubGlobal('fetch', vi.fn(async (url: string) => {
			if (url.endsWith('/custom-field-groups?kind=' + kind)) {
				return Response.json({ groups: [{ id: 'group1', kind, name: 'Campaign', fields: [
					{ key: 'cta', label: 'Button text', type: 'text', required: true }
				] }] });
			}
			return Response.json({ authors: [], tags: [], categories: [] });
		}));
		render(PostEditor, { props: { kind } });
		const checks = await screen.findByRole('button', { name: /Pre-publish checks.*1 required/ });
		const schedule = screen.getByRole('button', { name: 'Schedule…' });
		expect(schedule).toBeDisabled();
		expect(screen.getByRole('button', { name: 'Save draft' })).toBeEnabled();
		await fireEvent.click(checks);
		await fireEvent.click(screen.getByRole('button', { name: 'Complete Button text' }));
		const field = screen.getByLabelText('Button text *');
		expect(field).toHaveFocus();
		await fireEvent.input(field, { target: { value: 'Join now' } });
		expect(schedule).toBeEnabled();
		expect(screen.getByRole('button', { name: /Pre-publish checks.*2 suggestions/ })).toBeInTheDocument();
	});
});
