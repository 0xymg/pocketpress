import type { CustomFieldGroup, CustomFieldValue, PostFull, PostMediaRef } from '$lib/api';

interface ChecklistForm {
	contentJson: string;
	contentHtml: string;
	coverImage: Pick<PostMediaRef, 'alt'> | null;
	customFields: Record<string, CustomFieldValue>;
	seoTitle: string;
	seoDescription: string;
}

export interface PrepublishIssue {
	required: boolean;
	label: string;
	target: { field: string } | 'body-images' | 'cover' | 'seo-title' | 'seo-description';
}

function missingImageDescriptions(json: string, html: string): number {
	try {
		const root = JSON.parse(json)?.root;
		if (Array.isArray(root?.children)) {
			let missing = 0;
			const nodes: unknown[] = [...root.children];
			while (nodes.length) {
				const node = nodes.pop();
				if (!node || typeof node !== 'object') continue;
				if ('type' in node && node.type === 'image') {
					if (!('altText' in node) || typeof node.altText !== 'string' || !node.altText.trim()) missing++;
				}
				if ('children' in node && Array.isArray(node.children)) {
					for (const child of node.children) nodes.push(child);
				}
			}
			return missing;
		}
	} catch {
		// Imported or older entries may only have an HTML body.
	}
	if (!html || !/<img\b/i.test(html)) return 0;
	const template = document.createElement('template');
	template.innerHTML = html;
	return Array.from(template.content.querySelectorAll('img')).filter(image => !image.alt.trim()).length;
}

export function prepublishIssues(form: ChecklistForm, groups: CustomFieldGroup[]): PrepublishIssue[] {
	const issues: PrepublishIssue[] = [];
	for (const group of groups) {
		for (const field of group.fields) {
			if (!field.required) continue;
			const value = form.customFields[field.key] ?? field.default;
			if (value == null || (typeof value === 'string' && !value.trim()) || (Array.isArray(value) && !value.length)) {
				issues.push({ required: true, label: `Complete ${field.label}`, target: { field: field.key } });
			}
		}
	}
	const missing = missingImageDescriptions(form.contentJson, form.contentHtml);
	if (missing) {
		issues.push({
			required: false,
			label: missing === 1 ? 'Review alt text for 1 body image' : `Review alt text for ${missing} body images`,
			target: 'body-images'
		});
	}
	if (form.coverImage && !form.coverImage.alt.trim()) {
		issues.push({ required: false, label: 'Choose a cover with alt text, or add it in Media', target: 'cover' });
	}
	if (!form.seoTitle.trim()) {
		issues.push({ required: false, label: 'Add an SEO title', target: 'seo-title' });
	}
	if (!form.seoDescription.trim()) {
		issues.push({ required: false, label: 'Add an SEO description', target: 'seo-description' });
	}
	return issues;
}

export function postPrepublishIssues(post: PostFull, groups: CustomFieldGroup[]): PrepublishIssue[] {
	return prepublishIssues({
		contentJson: post.content_json,
		contentHtml: post.content_html,
		coverImage: post.cover_image,
		customFields: post.custom_fields ?? {},
		seoTitle: post.seo_title,
		seoDescription: post.seo_description
	}, groups);
}
