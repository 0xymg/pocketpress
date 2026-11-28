import { adminFetch, ApiError } from '$lib/api';
import type { FormDefinition } from '$lib/public-forms';

export interface ManagedForm {
	id: string;
	draft: FormDefinition;
	published: FormDefinition | null;
	published_at: string | null;
	slug_locked: boolean;
	created_at: string;
	updated_at: string;
	submission_count: number;
}

export interface FormSubmission {
	id: string;
	form_id: string;
	created_at: string;
	schema: FormDefinition;
	values: Record<string, string | number | boolean>;
}

const pathFor = (id: string) => '/forms/' + encodeURIComponent(id);
export const formEditHref = pathFor;
export const formSubmissionsHref = (id: string) => pathFor(id) + '/submissions';

export function formStatus(form: ManagedForm) {
	if (!form.published) return 'Draft';
	return JSON.stringify(form.draft) === JSON.stringify(form.published) ? 'Published' : 'Unpublished changes';
}

export function formError(error: unknown) {
	if (error instanceof ApiError && error.details && Object.keys(error.details).length) {
		return Object.values(error.details).join(' ');
	}
	return error instanceof Error ? error.message : 'Unable to complete the request.';
}

export function listForms(): Promise<{ forms: ManagedForm[] }> {
	return adminFetch('/forms');
}

export function getForm(id: string): Promise<{ form: ManagedForm }> {
	return adminFetch(pathFor(id));
}

export function saveForm(id: string, definition: FormDefinition): Promise<{ form: ManagedForm }> {
	return adminFetch(id ? pathFor(id) : '/forms', {
		method: id ? 'PUT' : 'POST', body: JSON.stringify(definition)
	});
}

export function setFormPublished(id: string, publish: boolean): Promise<{ form: ManagedForm }> {
	return adminFetch(pathFor(id) + (publish ? '/publish' : '/unpublish'), { method: 'POST' });
}

export function deleteForm(id: string): Promise<void> {
	return adminFetch(pathFor(id), { method: 'DELETE' });
}

export function listFormSubmissions(id: string, page = 1, perPage = 20): Promise<{
	submissions: FormSubmission[]; total_items: number; page: number; per_page: number;
}> {
	return adminFetch(pathFor(id) + '/submissions?' + new URLSearchParams({ page: String(page), per_page: String(perPage) }));
}

export function deleteFormSubmission(id: string, submissionID: string): Promise<void> {
	return adminFetch(pathFor(id) + '/submissions/' + encodeURIComponent(submissionID), { method: 'DELETE' });
}
